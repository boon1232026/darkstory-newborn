//go:build windows

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	classKey = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	inetKey  = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

	procQueryLimited = 0x1000
	procVMRead       = 0x0010
	procTerminate    = 0x0001
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	iphlp    = windows.NewLazySystemDLL("iphlpapi.dll")
	advapi   = windows.NewLazySystemDLL("advapi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	wininet  = windows.NewLazySystemDLL("wininet.dll")

	pMemInfo        = kernel32.NewProc("K32GetProcessMemoryInfo")
	pEnumWindows    = user32.NewProc("EnumWindows")
	pWindowPID      = user32.NewProc("GetWindowThreadProcessId")
	pWindowVisible  = user32.NewProc("IsWindowVisible")
	pSetForeground  = user32.NewProc("SetForegroundWindow")
	pIsIconic       = user32.NewProc("IsIconic")
	pShowWindow     = user32.NewProc("ShowWindowAsync")
	pGuidToLuid     = iphlp.NewProc("ConvertInterfaceGuidToLuid")
	pLuidToIndex    = iphlp.NewProc("ConvertInterfaceLuidToIndex")
	pLuidToName     = iphlp.NewProc("ConvertInterfaceLuidToNameW")
	pCheckToken     = advapi.NewProc("CheckTokenMembership")
	pShellExecute   = shell32.NewProc("ShellExecuteW")
	pInternetOption = wininet.NewProc("InternetSetOptionW")
)

type memCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type winBackend struct{}

func newBackend() Backend { return &winBackend{} }

func (w *winBackend) Platform() string { return "windows" }

func (w *winBackend) IsAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(&windows.SECURITY_NT_AUTHORITY, 2,
		windows.SECURITY_BUILTIN_DOMAIN_RID, windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0, &sid)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)
	var member int32
	r, _, _ := pCheckToken.Call(0, uintptr(unsafe.Pointer(sid)), uintptr(unsafe.Pointer(&member)))
	return r != 0 && member != 0
}

func (w *winBackend) Elevate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	r, _, _ := pShellExecute.Call(0, uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("elevation refused (code %d)", r)
	}
	return nil
}

// ---------- processes ----------

func ftSec(f windows.Filetime) float64 {
	return float64(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) / 1e7
}

// The EnumWindows callback is registered ONCE: the Go runtime allows only
// 2000 syscall callbacks per process and never frees them, so creating one
// per scan (every 2s) killed the whole program after ~67 minutes with
// "too many callback functions" — taking every slot's proxy relay with it.
var enumWin struct {
	sync.Mutex
	once sync.Once
	cb   uintptr
	out  map[uint32]uintptr
}

func visibleWindows() map[uint32]uintptr {
	enumWin.Lock()
	defer enumWin.Unlock()
	enumWin.once.Do(func() {
		enumWin.cb = syscall.NewCallback(func(hwnd, l uintptr) uintptr {
			var pid uint32
			pWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
			if _, ok := enumWin.out[pid]; !ok {
				if v, _, _ := pWindowVisible.Call(hwnd); v != 0 {
					enumWin.out[pid] = hwnd
				}
			}
			return 1
		})
	})
	enumWin.out = map[uint32]uintptr{}
	pEnumWindows.Call(enumWin.cb, 0)
	out := enumWin.out
	enumWin.out = nil
	return out
}

func processImagePath(h windows.Handle) string {
	var buf [windows.MAX_LONG_PATH]uint16
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func (w *winBackend) Processes() ([]rawProc, error) {
	targets := map[string]bool{
		"darkstorymobile.exe":   true,
		"darkstory newborn.exe": true,
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	hwnds := visibleWindows()
	var out []rawProc
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		name := strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))
		if !targets[name] {
			continue
		}
		p := rawProc{PID: e.ProcessID, Name: syscall.UTF16ToString(e.ExeFile[:])}
		_, p.HasWindow = hwnds[e.ProcessID]
		h, err := windows.OpenProcess(procQueryLimited|procVMRead, false, e.ProcessID)
		if err == nil {
			p.Path = processImagePath(h)
			var c, x, k, u windows.Filetime
			if windows.GetProcessTimes(h, &c, &x, &k, &u) == nil {
				p.CPUTime = ftSec(k) + ftSec(u)
				p.CreateUnix = int64(ftSec(c)) - 11644473600
			}
			var m memCounters
			m.cb = uint32(unsafe.Sizeof(m))
			if r, _, _ := pMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); r != 0 {
				p.MemMB = float64(m.WorkingSetSize) / 1048576
			}
			windows.CloseHandle(h)
		}
		out = append(out, p)
	}
	return out, nil
}

func (w *winBackend) Focus(pid uint32) error {
	hwnd, ok := visibleWindows()[pid]
	if !ok {
		return fmt.Errorf("no window for PID %d", pid)
	}
	if v, _, _ := pIsIconic.Call(hwnd); v != 0 {
		pShowWindow.Call(hwnd, 9) // SW_RESTORE
	}
	pSetForeground.Call(hwnd)
	return nil
}

func (w *winBackend) Kill(pid uint32) error {
	var openErr error
	if h, err := windows.OpenProcess(procTerminate, false, pid); err == nil {
		openErr = windows.TerminateProcess(h, 1)
		windows.CloseHandle(h)
		if openErr == nil {
			return nil
		}
	} else {
		openErr = err
	}
	// fallback: taskkill kills the whole tree (launcher -> game child) and
	// sometimes succeeds where OpenProcess was denied
	out, err := exec.Command("taskkill", "/F", "/T", "/PID",
		strconv.Itoa(int(pid))).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v / taskkill: %s", openErr, strings.TrimSpace(string(out)))
	}
	return nil
}

// ---------- network adapters ----------

func parseGUID(s string) (windows.GUID, error) {
	var g windows.GUID
	s = strings.Trim(strings.TrimSpace(s), "{}")
	p := strings.Split(s, "-")
	if len(p) != 5 {
		return g, fmt.Errorf("bad guid %q", s)
	}
	d1, _ := strconv.ParseUint(p[0], 16, 32)
	d2, _ := strconv.ParseUint(p[1], 16, 16)
	d3, _ := strconv.ParseUint(p[2], 16, 16)
	var d4 [8]byte
	for i := 0; i < 2; i++ {
		v, _ := strconv.ParseUint(p[3][2*i:2*i+2], 16, 8)
		d4[i] = byte(v)
	}
	for i := 0; i < 6; i++ {
		v, _ := strconv.ParseUint(p[4][2*i:2*i+2], 16, 8)
		d4[2+i] = byte(v)
	}
	return windows.GUID{Data1: uint32(d1), Data2: uint16(d2), Data3: uint16(d3), Data4: d4}, nil
}

func guidToIndex(guidStr string) (uint32, bool) {
	g, err := parseGUID(guidStr)
	if err != nil {
		return 0, false
	}
	var luid int64
	if r, _, _ := pGuidToLuid.Call(uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&luid))); r != 0 {
		return 0, false
	}
	var idx uint32
	if r, _, _ := pLuidToIndex.Call(uintptr(unsafe.Pointer(&luid)), uintptr(unsafe.Pointer(&idx))); r != 0 {
		return 0, false
	}
	return idx, true
}

func guidToName(guidStr string) string {
	g, err := parseGUID(guidStr)
	if err != nil {
		return ""
	}
	var luid int64
	if r, _, _ := pGuidToLuid.Call(uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&luid))); r != 0 {
		return ""
	}
	var buf [256]uint16
	if r, _, _ := pLuidToName.Call(uintptr(unsafe.Pointer(&luid)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// adapterInfo merges registry entries (GUID, spoof MAC) with net.Interfaces.
func (w *winBackend) Adapters() ([]Adapter, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, classKey,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}
	byIndex := map[uint32]*Adapter{}
	var order []uint32
	var orphan []*Adapter
	for _, n := range names {
		sk, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		guid, _, _ := sk.GetStringValue("NetCfgInstanceId")
		desc, _, _ := sk.GetStringValue("DriverDesc")
		spoof, _, _ := sk.GetStringValue("NetworkAddress")
		sk.Close()
		if guid == "" {
			continue
		}
		ad := &Adapter{GUID: guid, Desc: desc, SpoofMAC: spoof}
		if idx, ok := guidToIndex(guid); ok {
			byIndex[idx] = ad
			order = append(order, idx)
		} else {
			orphan = append(orphan, ad)
		}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		ad, ok := byIndex[uint32(ifc.Index)]
		if !ok {
			continue
		}
		ad.Name = ifc.Name
		ad.MAC = ifc.HardwareAddr.String()
		ad.Up = ifc.Flags&net.FlagUp != 0
		if addrs, err := ifc.Addrs(); err == nil {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok {
					ad.IPs = append(ad.IPs, ipn.IP.String())
				}
			}
		}
	}
	var out []Adapter
	for _, idx := range order {
		ad := byIndex[idx]
		if ad.Name == "" {
			ad.Name = guidToName(ad.GUID)
		}
		out = append(out, *ad)
	}
	for _, ad := range orphan {
		ad.Name = guidToName(ad.GUID)
		out = append(out, *ad)
	}
	// up adapters first, then by name
	sortAdapters(out)
	return out, nil
}

func sortAdapters(list []Adapter) {
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if (list[i].Up == list[j].Up && list[i].Name > list[j].Name) ||
				(!list[i].Up && list[j].Up) {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
}

func (w *winBackend) AdapterIPv4(guid string) string {
	ads, err := w.Adapters()
	if err != nil {
		return ""
	}
	for _, a := range ads {
		if !strings.EqualFold(a.GUID, guid) {
			continue
		}
		for _, ip := range a.IPs {
			if strings.Count(ip, ":") == 0 { // IPv4 only
				return ip
			}
		}
	}
	return ""
}

// SetAdapterMAC writes/deletes the NetworkAddress registry override and
// bounces the adapter with netsh.
func (w *winBackend) SetAdapterMAC(guid, mac string) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, classKey,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return err
	}
	for _, n := range names {
		probe, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		id, _, _ := probe.GetStringValue("NetCfgInstanceId")
		probe.Close()
		if !strings.EqualFold(id, guid) {
			continue
		}
		sk, err := registry.OpenKey(k, n, registry.SET_VALUE|registry.QUERY_VALUE)
		if err != nil {
			return fmt.Errorf("open %s: %w (admin required)", n, err)
		}
		if mac == "" {
			_ = sk.DeleteValue("NetworkAddress")
		} else {
			if err := sk.SetStringValue("NetworkAddress", strings.ReplaceAll(mac, ":", "")); err != nil {
				sk.Close()
				return err
			}
		}
		sk.Close()
		name := guidToName(guid)
		if name == "" {
			return fmt.Errorf("MAC written, adapter name not found - toggle it manually")
		}
		runNetsh(name, "disable")
		time.Sleep(1200 * time.Millisecond)
		// netsh likes to exit 259 "No more data is available" even when the
		// enable worked - retry, then trust the reported admin state instead
		// of the exit code so a working adapter isn't flagged as failed.
		var out string
		for i := 0; i < 3; i++ {
			out = runNetsh(name, "enable")
			if out == "" {
				return nil
			}
			time.Sleep(800 * time.Millisecond)
		}
		if adapterEnabled(name) {
			return nil
		}
		return fmt.Errorf("MAC written, re-enable failed: %s", out)
	}
	return fmt.Errorf("adapter %s not found in registry", guid)
}

// adapterEnabled reports the connection's admin state from netsh.
func adapterEnabled(name string) bool {
	out, err := exec.Command("netsh", "interface", "show", "interface",
		"name="+name).CombinedOutput()
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(out))
	return strings.Contains(lower, "administrative state") &&
		strings.Contains(lower, "enabled")
}

// SetAdapterState enables/disables an adapter with netsh (admin required).
func (w *winBackend) SetAdapterState(guid string, up bool) error {
	name := guidToName(guid)
	if name == "" {
		return fmt.Errorf("adapter %s not found", guid)
	}
	state := "disable"
	if up {
		state = "enable"
	}
	if out := runNetsh(name, state); out != "" {
		return fmt.Errorf("netsh %s: %s", state, out)
	}
	return nil
}

func runNetsh(name, state string) string {
	cmd := exec.Command("netsh", "interface", "set", "interface",
		"name="+name, "admin="+state)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)) + " " + err.Error()
	}
	return ""
}

// ---------- proxy (WinINet / per-user LAN) ----------

func (w *winBackend) ReadProxy() ProxyState {
	var st ProxyState
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return st
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		st.Enabled = v != 0
	}
	st.Server, _, _ = k.GetStringValue("ProxyServer")
	st.Override, _, _ = k.GetStringValue("ProxyOverride")
	if u, _, err := k.GetStringValue("AutoConfigURL"); err == nil {
		st.AutoConfig = u != ""
	}
	// auto-detect lives in DefaultConnectionSettings flags byte
	if b, _, err := k.GetBinaryValue("DefaultConnectionSettings"); err == nil && len(b) > 8 {
		st.AutoDetect = b[8]&0x08 != 0
	}
	return st
}

func notifyProxyChanged() {
	pInternetOption.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	pInternetOption.Call(0, 41, 0, 0) // INTERNET_OPTION_REFRESH
}

func (w *winBackend) ApplyProxy(server string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if server == "" {
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
	} else {
		if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyServer", server); err != nil {
			return err
		}
	}
	notifyProxyChanged()
	return nil
}

func (w *winBackend) RestoreProxy(s ProxyState) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	var en uint32
	if s.Enabled {
		en = 1
	}
	if err := k.SetDWordValue("ProxyEnable", en); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyServer", s.Server); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyOverride", s.Override); err != nil {
		return err
	}
	notifyProxyChanged()
	return nil
}

// ---------- launching ----------

func (w *winBackend) FindForceBindIP() string {
	dir := filepath.Dir(mustExe())
	for _, n := range []string{"ForceBindIP64.exe", "ForceBindIP.exe"} {
		p := filepath.Join(dir, n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, n := range []string{"ForceBindIP64.exe", "ForceBindIP.exe"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func mustExe() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return exe
}

// ---------- WireGuard tunnels (software adapters) ----------

// FindWireGuard locates wireguard.exe (WireGuard for Windows must be
// installed separately).
func (w *winBackend) FindWireGuard() string {
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base == "" {
			continue
		}
		p := filepath.Join(base, "WireGuard", "wireguard.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("wireguard.exe"); err == nil {
		return p
	}
	return ""
}

// AddTunnel installs a WireGuard tunnel service from a .conf file. The
// tunnel name is the conf file's base name; its adapter then shows up in
// the adapter list like any other NIC.
func (w *winBackend) AddTunnel(confPath string) (string, error) {
	wg := w.FindWireGuard()
	if wg == "" {
		return "", fmt.Errorf("wireguard.exe not found - install WireGuard for Windows first")
	}
	if _, err := os.Stat(confPath); err != nil {
		return "", fmt.Errorf("conf file not found: %s", confPath)
	}
	out, err := exec.Command(wg, "/installtunnelservice", confPath).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("wireguard: %s (%v)", strings.TrimSpace(string(out)), err)
	}
	name := strings.TrimSuffix(filepath.Base(confPath), filepath.Ext(confPath))
	return "tunnel " + name + " up - it appears as a new adapter", nil
}

// RemoveTunnel uninstalls a WireGuard tunnel service by name.
func (w *winBackend) RemoveTunnel(name string) (string, error) {
	wg := w.FindWireGuard()
	if wg == "" {
		return "", fmt.Errorf("wireguard.exe not found")
	}
	out, err := exec.Command(wg, "/uninstalltunnelservice", name).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("wireguard: %s (%v)", strings.TrimSpace(string(out)), err)
	}
	return "tunnel " + name + " removed", nil
}

// ---------- VMware Workstation VMs ----------

func (w *winBackend) FindVMRun() string {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		for _, sub := range []string{
			`VMware\VMware Workstation\vmrun.exe`,
			`VMware\VMware Player\vmrun.exe`,
		} {
			p := filepath.Join(base, sub)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	if p, err := exec.LookPath("vmrun.exe"); err == nil {
		return p
	}
	return ""
}

var vmxLine = regexp.MustCompile(`vmlist\d+\.config\s*=\s*"([^"]+\.vmx)"`)

func vmxGet(raw, key string) string {
	re := regexp.MustCompile(`(?im)^\s*` + regexp.QuoteMeta(key) + `\s*=\s*"([^"]*)"`)
	if m := re.FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	return ""
}

// guestMAC reads the VM's primary NIC MAC from its .vmx.
func guestMAC(vmxPath string) string {
	data, err := os.ReadFile(vmxPath)
	if err != nil {
		return ""
	}
	raw := string(data)
	if m := vmxGet(raw, "ethernet0.generatedAddress"); m != "" {
		return m
	}
	return vmxGet(raw, "ethernet0.address")
}

// dhcpLeases maps MAC -> IPv4 from VMware's NAT DHCP lease file.
func dhcpLeases() map[string]string {
	out := map[string]string{}
	for _, p := range []string{
		`C:\ProgramData\VMware\vmnetdhcp.leases`,
		filepath.Join(os.Getenv("ALLUSERSPROFILE"), "VMware", "vmnetdhcp.leases"),
	} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		re := regexp.MustCompile(`(?s)lease\s+(\d+\.\d+\.\d+\.\d+)\s*\{[^}]*hardware\s+ethernet\s+([0-9a-fA-F:]+)`)
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			out[strings.ToUpper(m[2])] = m[1]
		}
	}
	return out
}

// VMs lists VMs registered in the VMware Workstation inventory and marks
// which are running (via vmrun list), their NIC MAC, guest IP (from the
// NAT DHCP leases) and whether the .vmx has been patched already.
func (w *winBackend) VMs() ([]VMInfo, error) {
	out := []VMInfo{}
	inv := filepath.Join(os.Getenv("APPDATA"), "VMware", "inventory.vmls")
	if data, err := os.ReadFile(inv); err == nil {
		for _, m := range vmxLine.FindAllStringSubmatch(string(data), -1) {
			p := m[1]
			out = append(out, VMInfo{
				Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)),
				Path: p, MAC: guestMAC(p), Hidden: vmIsHidden(p),
			})
		}
	}
	leases := dhcpLeases()
	for i := range out {
		if out[i].MAC != "" {
			out[i].GuestIP = leases[strings.ToUpper(out[i].MAC)]
		}
	}
	if vr := w.FindVMRun(); vr != "" {
		if data, err := exec.Command(vr, "-T", "ws", "list").Output(); err == nil {
			running := map[string]bool{}
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasSuffix(strings.ToLower(line), ".vmx") {
					running[line] = true
				}
			}
			for i := range out {
				out[i].Running = running[out[i].Path]
			}
		}
	}
	return out, nil
}

var hideVMXKeys = []struct{ key, val string }{
	{"hypervisor.cpuid.v0", `"FALSE"`},
	{"monitor_control.restrict_backdoor", `"TRUE"`},
	{"isolation.tools.getPtrLocation.disable", `"TRUE"`},
	{"isolation.tools.setPtrLocation.disable", `"TRUE"`},
	{"isolation.tools.setVersion.disable", `"TRUE"`},
	{"isolation.tools.getVersion.disable", `"TRUE"`},
	{"isolation.tools.setPriorPointer.disable", `"TRUE"`},
	{"mks.gl.allowBlacklistedDrivers", `"TRUE"`},
	{"ethernet0.checkMACAddress", `"FALSE"`},
	{"scsi0:0.vendorID", `"INTEL"`},
	{"scsi0:0.productID", `"SSD 660P SERIES"`},
	{"sata0:0.vendorID", `"INTEL"`},
	{"sata0:0.productID", `"SSD 660P SERIES"`},
	{"nvme0:0.vendorID", `"INTEL"`},
	{"nvme0:0.productID", `"SSD 660P SERIES"`},
}

// vmIsHidden reports whether the .vmx already carries the hide patch.
func vmIsHidden(vmxPath string) bool {
	data, err := os.ReadFile(vmxPath)
	return err == nil && strings.Contains(string(data), `hypervisor.cpuid.v0`)
}

var vmwareOUI = regexp.MustCompile(`(?i)^(00:0C:29|00:50:56|00:05:69|52:54:00)`)

func randomRealMAC() string {
	ouis := []string{"3C:52:82", "F4:8C:50", "00:E0:4C", "AC:22:0B", "A8:A1:59", "D8:CB:8A"}
	return fmt.Sprintf("%s:%02X:%02X:%02X", ouis[rand.Intn(len(ouis))],
		rand.Intn(256), rand.Intn(256), rand.Intn(256))
}

// HideVM applies the anti-detection .vmx patch (same as vm-hide-host.ps1).
// The VM should be powered off; the caller (handleVMHide) stops it first.
// SMBIOS.reflectHost is intentionally left alone so the guest keeps its own
// fingerprint.
func (w *winBackend) HideVM(vmxPath string) error {
	data, err := os.ReadFile(vmxPath)
	if err != nil {
		return err
	}
	raw := string(data)
	set := func(key, val string) {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s*=.*$`)
		if re.MatchString(raw) {
			raw = re.ReplaceAllString(raw, key+" = "+val)
		} else {
			raw += "\n" + key + " = " + val
		}
	}
	for _, kv := range hideVMXKeys {
		set(kv.key, kv.val)
	}
	// MAC must not carry a VMware OUI
	mac := vmxGet(raw, "ethernet0.generatedAddress")
	if mac == "" {
		mac = vmxGet(raw, "ethernet0.address")
	}
	if mac == "" || vmwareOUI.MatchString(mac) {
		set("ethernet0.generatedAddress", "") // clears it
		set("ethernet0.addressType", `"static"`)
		set("ethernet0.address", `"`+randomRealMAC()+`"`)
	}
	return os.WriteFile(vmxPath, []byte(raw), 0644)
}

// OpenFirewallPort adds an inbound allow rule so the monitor page is
// reachable from the LAN (needed for the guest's remote UI).
func (w *winBackend) OpenFirewallPort(port int) error {
	name := fmt.Sprintf("DarkStorySessions %d", port)
	cmd := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		"name="+name, "dir=in", "action=allow", "protocol=TCP",
		fmt.Sprintf("localport=%d", port))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("firewall rule: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// findVdiskManager locates vmware-vdiskmanager.exe (ships with Workstation,
// sits next to vmrun.exe).
func findVdiskManager() string {
	if vr := (&winBackend{}).FindVMRun(); vr != "" {
		p := filepath.Join(filepath.Dir(vr), "vmware-vdiskmanager.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("vmware-vdiskmanager.exe"); err == nil {
		return p
	}
	return ""
}

// writeBlankVMDK creates a growable virtual disk. Prefers
// vmware-vdiskmanager; falls back to a monolithic-flat descriptor plus a
// lazily-allocated extent made with fsutil (instant on NTFS).
func writeBlankVMDK(vmdkPath string, diskGB int) error {
	if vdm := findVdiskManager(); vdm != "" {
		out, err := exec.Command(vdm, "-c", "-s", fmt.Sprintf("%dGB", diskGB),
			"-a", "lsilogic", "-t", "0", vmdkPath).CombinedOutput()
		if err == nil {
			return nil
		} else {
			return fmt.Errorf("vdiskmanager: %s", strings.TrimSpace(string(out)))
		}
	}
	// fallback: monolithicFlat + fsutil-created extent
	base := strings.TrimSuffix(vmdkPath, filepath.Ext(vmdkPath))
	flat := base + "-flat.vmdk"
	sectors := int64(diskGB) * 1024 * 1024 * 1024 / 512
	cylinders := sectors / (255 * 63)
	desc := fmt.Sprintf(`# Disk DescriptorFile
version=1
CID=fffffffe
parentCID=ffffffff
createType="monolithicFlat"

# Extent description
RW %d FLAT "%s" 0

# The Disk Data Base
#DDB
ddb.virtualHWVersion = "19"
ddb.adapterType = "lsilogic"
ddb.geometry.cylinders = "%d"
ddb.geometry.heads = "255"
ddb.geometry.sectors = "63"
`, sectors, filepath.Base(flat), cylinders)
	if err := os.WriteFile(vmdkPath, []byte(desc), 0644); err != nil {
		return err
	}
	out, err := exec.Command("fsutil", "file", "createnew", flat,
		fmt.Sprintf("%d", sectors*512)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("fsutil: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// registerVM adds the .vmx to the Workstation inventory so it shows up in
// the library (and our VM table).
func registerVM(vmxPath, name string) {
	dir := filepath.Join(os.Getenv("APPDATA"), "VMware")
	inv := filepath.Join(dir, "inventory.vmls")
	_ = os.MkdirAll(dir, 0755)
	raw, _ := os.ReadFile(inv)
	txt := string(raw)
	if strings.Contains(txt, vmxPath) {
		return
	}
	max := 0
	for _, m := range regexp.MustCompile(`vmlist(\d+)\.`).FindAllStringSubmatch(txt, -1) {
		if n, _ := strconv.Atoi(m[1]); n > max {
			max = n
		}
	}
	n := max + 1
	txt += fmt.Sprintf(`
vmlist%d.config = "%s"
vmlist%d.DisplayName = "%s"
vmlist%d.ItemID = "%d"
vmlist%d.Index = "%d"
vmlist%d.Policy = "vm.user"
`, n, vmxPath, n, name, n, n, n, n, n)
	_ = os.WriteFile(inv, []byte(txt), 0644)
}

var vmxTmpl = `.encoding = "windows-1252"
config.version = "8"
virtualHW.version = "19"
displayName = "%s"
guestOS = "windows9-64"
memsize = "%d"
numvcpus = "%d"
sata0.present = "TRUE"
sata0:0.present = "TRUE"
sata0:0.fileName = "%s"
sata0:0.deviceType = "disk"
sata0:1.present = "TRUE"
sata0:1.fileName = "%s"
sata0:1.deviceType = "cdrom-image"
sata0:1.startConnected = "TRUE"
ethernet0.present = "TRUE"
ethernet0.virtualDev = "e1000e"
ethernet0.networkType = "nat"
ethernet0.addressType = "generated"
usb.present = "TRUE"
ehci.present = "TRUE"
sound.present = "TRUE"
sound.virtualDev = "hdaudio"
floppy0.present = "FALSE"
mks.enable3d = "TRUE"
svga.graphicsMemoryKB = "1048576"
`

// CreateVM builds a blank VM: folder + .vmx + blank disk + ISO attached +
// inventory registration. The user then starts it and installs Windows.
func (w *winBackend) CreateVM(spec VMSpec) (string, error) {
	if spec.Name == "" || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(spec.Name) {
		return "", fmt.Errorf("ชื่อ VM ใช้ได้แค่ a-z 0-9 _ -")
	}
	if spec.RAMMB <= 0 {
		spec.RAMMB = 8192
	}
	if spec.CPUs <= 0 {
		spec.CPUs = 4
	}
	if spec.DiskGB <= 0 {
		spec.DiskGB = 80
	}
	if _, err := os.Stat(spec.ISO); err != nil {
		return "", fmt.Errorf("ไม่พบไฟล์ ISO: %s", spec.ISO)
	}
	dir := spec.Dir
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Documents", "Virtual Machines", spec.Name)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	vmdk := filepath.Join(dir, spec.Name+".vmdk")
	if err := writeBlankVMDK(vmdk, spec.DiskGB); err != nil {
		return "", err
	}
	vmx := filepath.Join(dir, spec.Name+".vmx")
	content := fmt.Sprintf(vmxTmpl, spec.Name, spec.RAMMB, spec.CPUs,
		filepath.Base(vmdk), spec.ISO)
	if err := os.WriteFile(vmx, []byte(content), 0644); err != nil {
		return "", err
	}
	registerVM(vmx, spec.Name)
	return spec.Name + " created at " + dir +
		" - press เปิด and install Windows, then ซ่อน VM before first login", nil
}

// VMControl starts/stops a VM headlessly through vmrun.
func (w *winBackend) VMControl(path, action string) error {
	vr := w.FindVMRun()
	if vr == "" {
		return fmt.Errorf("vmrun.exe not found - install VMware Workstation")
	}
	args := []string{"-T", "ws", action, path}
	if action == "start" {
		args = append(args, "nogui")
	}
	out, err := exec.Command(vr, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("vmrun: %s (%v)", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (w *winBackend) DetectSlots() []string {
	entries, err := os.ReadDir(GamesRoot)
	if err != nil {
		return []string{"DS1", "DS2"}
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && slotNameRe.MatchString(e.Name()) {
			out = append(out, strings.ToUpper(e.Name()))
		}
	}
	if len(out) == 0 {
		return []string{"DS1", "DS2"}
	}
	sort.Slice(out, func(i, j int) bool { return slotNum(out[i]) < slotNum(out[j]) })
	return out
}

func slotNum(s string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(s), "DS"))
	return n
}

func (w *winBackend) CreateSlot(name string) (string, error) {
	dst := filepath.Join(GamesRoot, name)
	if st, err := os.Stat(dst); err == nil && st.IsDir() {
		return "Folder " + dst + " already exists", nil
	}
	src := filepath.Join(GamesRoot, "DarkStory NewBorn")
	if _, err := os.Stat(filepath.Join(src, LauncherExe)); err != nil {
		return "", fmt.Errorf("template missing: %s - extract the game there or run 1_setup_folders.bat", src)
	}
	go func() {
		cmd := exec.Command("xcopy", src, dst+`\`, "/E", "/I", "/H", "/Y")
		if out, err := cmd.CombinedOutput(); err != nil {
			// xcopy dumps every copied file before the actual error —
			// keep only the tail where the cause is (disk full, etc.)
			msg := strings.TrimSpace(string(out))
			if len(msg) > 300 {
				msg = "…" + msg[len(msg)-300:]
			}
			logEvent("%s    copy failed: %s", name, msg)
		} else {
			logEvent("%s    folder copied - ready to open", name)
		}
	}()
	return "Copying " + src + " -> " + dst + " in background", nil
}

func (w *winBackend) OpenGame(slot string, cfg SlotConfig) (string, error) {
	// already running for this slot -> focus; a lone launcher with no game
	// is a leftover holding nothing useful -> kill it and relaunch
	raw, _ := w.Processes()
	count := 0
	now := time.Now().Unix()
	for _, p := range raw {
		count++
		if slotOfPath(p.Path) != slot {
			continue
		}
		if strings.EqualFold(p.Name, LauncherExe) {
			if now-p.CreateUnix < 120 {
				return "Already running - waiting for a window", nil
			}
			continue
		}
		if p.HasWindow {
			if err := w.Focus(p.PID); err == nil {
				return "Activated", nil
			}
			return "Already open - select it on the taskbar", nil
		}
		return "Already running - waiting for a window", nil
	}
	for _, p := range raw {
		if slotOfPath(p.Path) == slot && strings.EqualFold(p.Name, LauncherExe) {
			if err := w.Kill(p.PID); err == nil {
				logEvent("%s    killed stale launcher PID %d", slot, p.PID)
			}
		}
	}
	note := ""
	if count >= 2 {
		note = " (over official 2-window limit - server may reject login)"
	}
	folder := filepath.Join(GamesRoot, slot)
	// launch the game exe directly, skipping the launcher: it can outlive
	// the game and hold the server session, creating zombie slots
	exe := filepath.Join(folder, GameDir, GameExe)
	dir := filepath.Dir(exe)
	if !slotFolderComplete(folder) {
		// Slot folder absent or only partially copied (cloned while the
		// template was still extracting). Sync-clone the template to fill
		// it, then re-resolve.
		src := filepath.Join(GamesRoot, "DarkStory NewBorn")
		if _, serr := os.Stat(filepath.Join(src, LauncherExe)); serr != nil {
			return "", fmt.Errorf("missing %s - extract the game into %s first", exe, src)
		}
		logEvent("%s    slot folder incomplete - copying template -> %s (wait)", slot, folder)
		cmd := exec.Command("xcopy", src, folder+`\`, "/E", "/I", "/H", "/Y")
		if out, cerr := cmd.CombinedOutput(); cerr != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 300 {
				msg = "…" + msg[len(msg)-300:]
			}
			return "", fmt.Errorf("copy failed: %s", msg)
		}
		if _, serr := os.Stat(exe); serr != nil {
			exe = filepath.Join(folder, LauncherExe)
			dir = folder
			if _, serr := os.Stat(exe); serr != nil {
				return "", fmt.Errorf("copied %s but game exe still missing", folder)
			}
		}
		// The fresh copy restored the stock Assembly-CSharp.dll over any
		// earlier patch — re-apply this slot's key prefix now.
		keyID := cfg.KeyID
		if cfg.NoFake {
			keyID = 0
		}
		if msg, kerr := ensureMachineKey(slot, keyID); kerr != nil {
			logEvent("%s    key re-patch after copy: %s", slot, kerr)
		} else if msg != "" {
			logEvent("%s    machine key -> %s", slot, msg)
		}
		logEvent("%s    folder copied - launching", slot)
	}
	// Per-process fake machine identity (Doorstop + DSFakes): every window
	// in a virtual-machine group reads its own hwid/MAC/key in-process —
	// no shared registry or real-adapter changes, same as running on Wine.
	spoof := !cfg.NoFake && cfg.KeyID > 0
	// Per-window egress: DS_SOCKS routes this window's connections through
	// a loopback relay that forwards via the slot's upstream proxy — each
	// window can exit on a different public IP.
	socksPort := 0
	if cfg.AtLaunch && cfg.Proxy != "" {
		p, perr := ensureRelay(slot, cfg.Proxy)
		if perr != nil {
			return "", fmt.Errorf("proxy: %s", perr)
		}
		socksPort = p
	}
	var env []string
	if spoof || socksPort > 0 {
		if err := deployFakes(folder); err != nil {
			logEvent("%s    fakes deploy failed: %s", slot, err)
		} else {
			env = os.Environ()
			if spoof {
				env = append(env,
					"DS_HWID="+cfg.MachineID,
					"DS_MAC="+cfg.MAC,
					"DS_KEY="+keyPrefixFor(cfg.KeyID)+cfg.MachineID,
					// NOID off: each group sends its own fake hwid instead of
					// none - noid clients got capped at 2 per IP (reason 2)
					"DS_NOID=0",
				)
			}
			if socksPort > 0 {
				relay := "127.0.0.1:" + strconv.Itoa(socksPort)
				env = append(env,
					"DS_SOCKS="+relay,
					// native UnityWebRequest/curl paths bypass the managed
					// socket hook — libcurl honors these env vars.
					"HTTP_PROXY=http://"+relay,
					"HTTPS_PROXY=http://"+relay,
					"http_proxy=http://"+relay,
					"https_proxy=http://"+relay,
				)
				logEvent("%s    proxy tunnel 127.0.0.1:%d -> %s", slot, socksPort, cfg.Proxy)
			}
		}
	} else {
		removeFakes(folder)
	}
	// NOTE: -darkServer is a dev-only flag — a PUBLIC build quits on sight
	// ("test flag -darkServer refused (no developer key): quitting"), so the
	// per-slot server choice can't go through a launch arg.
	var args []string
	if cfg.Bind && cfg.AdapterGUID != "" {
		ip := w.AdapterIPv4(cfg.AdapterGUID)
		if ip == "" {
			return "", fmt.Errorf("slot adapter has no IPv4 to bind")
		}
		fbi := w.FindForceBindIP()
		if fbi == "" {
			return "", fmt.Errorf("ForceBindIP64.exe not found - place it next to this tool or on PATH")
		}
		fbargs := append([]string{ip, exe}, args...)
		cmd := exec.Command(fbi, fbargs...)
		cmd.Dir = dir
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			return "", err
		}
		return "Launch requested via ForceBindIP " + ip + note, nil
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		return "", err
	}
	return "Launch requested" + note, nil
}

// slotFolderComplete reports whether a slot folder looks fully cloned.
// The exe alone isn't enough - a folder copied mid-extract can have the
// exe but lack DarkstoryMobile_Data, which Unity reports as "Failed to
// load mono".
func slotFolderComplete(folder string) bool {
	data := filepath.Join(folder, GameDir, GameExe[:len(GameExe)-4]+"_Data")
	for _, p := range []string{
		filepath.Join(folder, GameDir, GameExe),
		filepath.Join(data, "Managed", "Assembly-CSharp.dll"),
		filepath.Join(folder, GameDir, "MonoBleedingEdge"),
		filepath.Join(data, "globalgamemanagers"),
	} {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// ---------- machine identity (fingerprint) ----------
//
// ClientGuard-style fingerprints read these OS values. Each slot can carry
// its own persistent fake GUID; at launch the real values are captured, the
// fake ones written, the game started, and the originals restored after the
// hold period. Requires admin (HKLM).

const (
	cryptoKeyPath = `SOFTWARE\Microsoft\Cryptography`                                    // MachineGuid
	sqmKeyPath    = `SOFTWARE\Microsoft\SQMClient`                                       // MachineId  {GUID}
	hwProfKeyPath = `SYSTEM\CurrentControlSet\Control\IDConfigDB\Hardware Profiles\0001` // HwProfileGuid {GUID}
)

func readRegStr(path, name string) (string, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return v, true
}

func writeRegStr(path, name, val string, present bool) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE)
	if err != nil {
		if !present {
			return nil // nothing to delete in a missing key
		}
		k, _, err = registry.CreateKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
	}
	defer k.Close()
	if !present {
		_ = k.DeleteValue(name)
		return nil
	}
	return k.SetStringValue(name, val)
}

func (w *winBackend) Fingerprint() string {
	raw, ok := readRegStr(cryptoKeyPath, "MachineGuid")
	if !ok {
		return ""
	}
	sum := sha256.Sum256([]byte("licfp:darkstory:" + raw))
	return hex.EncodeToString(sum[:8])
}

func (w *winBackend) CaptureIdentity() IdentitySnapshot {
	var s IdentitySnapshot
	s.MachineGuid, s.MachineGuidSet = readRegStr(cryptoKeyPath, "MachineGuid")
	s.SqmMachineID, s.SqmSet = readRegStr(sqmKeyPath, "MachineId")
	s.HwProfileGuid, s.HwProfileSet = readRegStr(hwProfKeyPath, "HwProfileGuid")
	return s
}

func (w *winBackend) ApplyIdentity(machineGuid, sqmID, hwProfile string) error {
	if machineGuid != "" {
		if err := writeRegStr(cryptoKeyPath, "MachineGuid", machineGuid, true); err != nil {
			return err
		}
	}
	if sqmID != "" {
		if err := writeRegStr(sqmKeyPath, "MachineId", sqmID, true); err != nil {
			return err
		}
	}
	if hwProfile != "" {
		if err := writeRegStr(hwProfKeyPath, "HwProfileGuid", hwProfile, true); err != nil {
			return err
		}
	}
	return nil
}

func (w *winBackend) RestoreIdentity(s IdentitySnapshot) error {
	var first error
	if err := writeRegStr(cryptoKeyPath, "MachineGuid", s.MachineGuid, s.MachineGuidSet); err != nil && first == nil {
		first = err
	}
	if err := writeRegStr(sqmKeyPath, "MachineId", s.SqmMachineID, s.SqmSet); err != nil && first == nil {
		first = err
	}
	if err := writeRegStr(hwProfKeyPath, "HwProfileGuid", s.HwProfileGuid, s.HwProfileSet); err != nil && first == nil {
		first = err
	}
	return first
}

func (w *winBackend) OpenSystemPage(page string) error {
	var cmd *exec.Cmd
	switch page {
	case "proxy":
		cmd = exec.Command("explorer", "ms-settings:network-proxy")
	case "adapters":
		cmd = exec.Command("rundll32", "shell32.dll,Control_RunDLL", "ncpa.cpl")
	default:
		return fmt.Errorf("unknown page")
	}
	return cmd.Start()
}
