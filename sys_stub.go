//go:build !windows

package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// demoBackend simulates the Windows backend so the UI can be previewed
// on macOS/Linux. All actions work against in-memory state.

type demoProc struct {
	slot      string
	started   time.Time
	cpu       float64
	hasWindow bool
}

type demoBackend struct {
	procs   map[string]*demoProc // slot -> fake process
	slots   []string
	ads     []Adapter
	proxy   ProxyState
	nextPID uint32
}

func newBackend() Backend { return newDemoBackend() }

func newDemoBackend() Backend {
	return &demoBackend{
		procs:   map[string]*demoProc{},
		slots:   []string{"DS1", "DS2", "DS3", "DS4"},
		nextPID: 9000,
		ads: []Adapter{
			{GUID: "{A1B2C3D4-0000-0000-0000-000000000001}", Name: "Ethernet", Desc: "Intel(R) Ethernet Controller",
				MAC: "3c:52:82:aa:bb:01", Up: true, IPs: []string{"192.168.1.50", "fe80::1"}},
			{GUID: "{A1B2C3D4-0000-0000-0000-000000000002}", Name: "Wi-Fi", Desc: "Intel(R) Wi-Fi 6E AX210",
				MAC: "3c:52:82:aa:bb:02", Up: true, IPs: []string{"192.168.1.51"}},
			{GUID: "{A1B2C3D4-0000-0000-0000-000000000003}", Name: "Bluetooth Network", Desc: "Bluetooth Device (PAN)",
				MAC: "3c:52:82:aa:bb:03", Up: false},
		},
	}
}

func (d *demoBackend) Platform() string { return "demo" }
func (d *demoBackend) IsAdmin() bool    { return true }
func (d *demoBackend) Elevate() error   { return fmt.Errorf("demo mode") }

func (d *demoBackend) Processes() ([]rawProc, error) {
	var out []rawProc
	for slot, p := range d.procs {
		p.cpu += 0.2 + rand.Float64()*0.4 // seconds of CPU per scan tick
		out = append(out, rawProc{
			PID:        d.nextPIDFor(slot),
			Name:       "DarkstoryMobile.exe",
			Path:       fmt.Sprintf(`C:\Games\%s\DarkstoryMobile.exe`, slot),
			CPUTime:    p.cpu,
			MemMB:      480 + rand.Float64()*40,
			CreateUnix: p.started.Unix(),
			HasWindow:  p.hasWindow,
		})
	}
	return out, nil
}

var demoPIDs = map[string]uint32{}

func (d *demoBackend) nextPIDFor(slot string) uint32 {
	if demoPIDs[slot] == 0 {
		d.nextPID++
		demoPIDs[slot] = d.nextPID
	}
	return demoPIDs[slot]
}

func (d *demoBackend) Adapters() ([]Adapter, error) { return d.ads, nil }

func (d *demoBackend) AdapterIPv4(guid string) string {
	for _, a := range d.ads {
		if a.GUID == guid && len(a.IPs) > 0 {
			return a.IPs[0]
		}
	}
	return ""
}

func (d *demoBackend) OpenGame(slot string, cfg SlotConfig) (string, error) {
	if p, ok := d.procs[slot]; ok {
		if p.hasWindow {
			return "Activated", nil
		}
		p.hasWindow = true
		return "Window ready", nil
	}
	d.procs[slot] = &demoProc{slot: slot, started: time.Now(), hasWindow: true}
	if cfg.Bind {
		return "Launch requested via ForceBindIP " + d.AdapterIPv4(cfg.AdapterGUID), nil
	}
	return "Launch requested (demo)", nil
}

func (d *demoBackend) Focus(pid uint32) error { return nil }

func (d *demoBackend) Kill(pid uint32) error {
	for slot, p := range d.procs {
		if d.nextPIDFor(slot) == pid {
			_ = p
			delete(d.procs, slot)
			delete(demoPIDs, slot)
			return nil
		}
	}
	return fmt.Errorf("pid %d not found", pid)
}

func (d *demoBackend) ReadProxy() ProxyState { return d.proxy }

func (d *demoBackend) ApplyProxy(server string) error {
	d.proxy.Enabled = server != ""
	if server != "" {
		d.proxy.Server = server
	}
	return nil
}

func (d *demoBackend) RestoreProxy(s ProxyState) error {
	d.proxy = s
	return nil
}

func (d *demoBackend) SetAdapterMAC(guid, mac string) error {
	for i, a := range d.ads {
		if a.GUID == guid {
			d.ads[i].SpoofMAC = mac
			if mac != "" {
				d.ads[i].MAC = mac
			} else {
				d.ads[i].MAC = "3c:52:82:aa:bb:0" + string(rune('1'+i))
			}
			d.ads[i].Up = false
			go func(idx int) { // simulate bounce
				time.Sleep(1200 * time.Millisecond)
				d.ads[idx].Up = true
			}(i)
			return nil
		}
	}
	return fmt.Errorf("adapter %s not found", guid)
}

func (d *demoBackend) SetAdapterState(guid string, up bool) error {
	for i, a := range d.ads {
		if a.GUID == guid {
			d.ads[i].Up = up
			return nil
		}
	}
	return fmt.Errorf("adapter %s not found", guid)
}

func (d *demoBackend) OpenSystemPage(page string) error {
	return fmt.Errorf("demo mode - Windows only")
}

func (d *demoBackend) FindWireGuard() string { return "C:\\Program Files\\WireGuard\\wireguard.exe" }

func (d *demoBackend) AddTunnel(confPath string) (string, error) {
	name := confPath
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '\\' || name[i] == '/' {
			name = name[i+1:]
			break
		}
	}
	name = strings.TrimSuffix(name, ".conf")
	d.ads = append(d.ads, Adapter{
		GUID: "{A1B2C3D4-0000-0000-0000-WG" + fmt.Sprintf("%010d", len(d.ads)) + "}",
		Name: name, Desc: "WireGuard Tunnel", MAC: "02:00:5e:10:02:0" + string(rune('0'+len(d.ads))),
		Up: true, IPs: []string{fmt.Sprintf("10.20.30.%d", len(d.ads)+1)},
	})
	return "tunnel " + name + " up (demo)", nil
}

func (d *demoBackend) RemoveTunnel(name string) (string, error) {
	for i, a := range d.ads {
		if a.Name == name {
			d.ads = append(d.ads[:i], d.ads[i+1:]...)
			return "tunnel " + name + " removed", nil
		}
	}
	return "", fmt.Errorf("tunnel %s not found", name)
}

var demoVMs = []VMInfo{
	{Name: "DSVM1", Path: `D:\VMs\DSVM1\DSVM1.vmx`, Running: true, MAC: "3C:52:82:11:22:33",
		GuestIP: "192.168.88.101", Hidden: true},
	{Name: "DSVM2", Path: `D:\VMs\DSVM2\DSVM2.vmx`, Running: false, MAC: "F4:8C:50:44:55:66"},
}

func (d *demoBackend) FindVMRun() string {
	return `C:\Program Files (x86)\VMware\VMware Workstation\vmrun.exe`
}

func (d *demoBackend) VMs() ([]VMInfo, error) { return demoVMs, nil }

func (d *demoBackend) VMControl(path, action string) error {
	for i := range demoVMs {
		if demoVMs[i].Path == path {
			demoVMs[i].Running = action == "start"
			if action == "start" && demoVMs[i].GuestIP == "" {
				demoVMs[i].GuestIP = fmt.Sprintf("192.168.88.%d", 100+i)
			}
			return nil
		}
	}
	return fmt.Errorf("vm %s not found", path)
}

func (d *demoBackend) CreateVM(spec VMSpec) (string, error) {
	demoVMs = append(demoVMs, VMInfo{
		Name: spec.Name, Path: `D:\VMs\` + spec.Name + `\` + spec.Name + `.vmx`,
		MAC: fmt.Sprintf("3C:52:82:AA:%02X:%02X", len(demoVMs), len(demoVMs)+7),
	})
	return spec.Name + " created (demo)", nil
}

func (d *demoBackend) HideVM(path string) error {
	for i := range demoVMs {
		if demoVMs[i].Path == path {
			demoVMs[i].Hidden = true
			return nil
		}
	}
	return fmt.Errorf("vm %s not found", path)
}

func (d *demoBackend) OpenFirewallPort(port int) error { return nil }

func (d *demoBackend) FindForceBindIP() string { return "" }

var demoIdentity = IdentitySnapshot{
	MachineGuid:    "9f8e7d6c-5b4a-3c2d-1e0f-9a8b7c6d5e4f",
	MachineGuidSet: true,
	SqmMachineID:   "{9F8E7D6C-5B4A-3C2D-1E0F-9A8B7C6D5E4F}",
	SqmSet:         true,
	HwProfileGuid:  "{1A2B3C4D-5E6F-7A8B-9C0D-1E2F3A4B5C6D}",
	HwProfileSet:   true,
}

func (d *demoBackend) Fingerprint() string { return "a1b2c3d4e5f60718" }

func (d *demoBackend) CaptureIdentity() IdentitySnapshot { return demoIdentity }

func (d *demoBackend) ApplyIdentity(machineGuid, sqmID, hwProfile string) error {
	demoIdentity.MachineGuid = machineGuid
	demoIdentity.SqmMachineID = sqmID
	demoIdentity.HwProfileGuid = hwProfile
	return nil
}

func (d *demoBackend) RestoreIdentity(s IdentitySnapshot) error {
	demoIdentity = s
	return nil
}

func (d *demoBackend) DetectSlots() []string { return append([]string{}, d.slots...) }

func (d *demoBackend) CreateSlot(name string) (string, error) {
	for _, s := range d.slots {
		if s == name {
			return name + " already exists", nil
		}
	}
	d.slots = append(d.slots, name)
	return "Slot " + name + " created (demo)", nil
}
