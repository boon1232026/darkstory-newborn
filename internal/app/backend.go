package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

var slotNameRe = regexp.MustCompile(`^DS\d{1,3}$`)

const (
	LauncherExe = "DarkStory NewBorn.exe"
	GameExe     = "DarkstoryMobile.exe"
	GameDir     = "Game"
	SlotsFile   = "session-network.json"
)

// GamesRoot is where slot folders (DS1, DS2, ...) live; override with
// DS_GAMES_ROOT if the games are installed elsewhere (e.g. D:\Games).
var GamesRoot = func() string {
	if v := os.Getenv("DS_GAMES_ROOT"); v != "" {
		return v
	}
	return `C:\Games`
}()

var (
	slotsMu   sync.RWMutex
	slotNames = []string{"DS1", "DS2"}
)

func detectedSlots() []string {
	slotsMu.RLock()
	defer slotsMu.RUnlock()
	return append([]string{}, slotNames...)
}

func setSlotNames(names []string) {
	slotsMu.Lock()
	slotNames = names
	slotsMu.Unlock()
}

// ---------- shared types ----------

type rawProc struct {
	PID        uint32
	Name       string
	Path       string
	CPUTime    float64 // kernel+user seconds
	MemMB      float64
	CreateUnix int64
	HasWindow  bool
}

type Proc struct {
	PID       uint32   `json:"pid"`
	Name      string   `json:"name"`
	Slot      string   `json:"slot"`
	Path      string   `json:"path"`
	CPU       *float64 `json:"cpu"`
	MemMB     float64  `json:"memMB"`
	Uptime    string   `json:"uptime"`
	HasWindow bool     `json:"hasWindow"`
}

type Adapter struct {
	GUID     string   `json:"guid"`
	Name     string   `json:"name"`
	Desc     string   `json:"desc"`
	MAC      string   `json:"mac"`
	SpoofMAC string   `json:"spoofMAC"`
	Up       bool     `json:"up"`
	IPs      []string `json:"ips"`
}

type ProxyState struct {
	Enabled    bool   `json:"enabled"`
	Server     string `json:"server"`
	Override   string `json:"override"`
	AutoDetect bool   `json:"autoDetect"`
	AutoConfig bool   `json:"autoConfig"`
}

type SlotConfig struct {
	AdapterGUID   string `json:"adapter"`
	MAC           string `json:"mac"`         // desired spoofed MAC for the slot's adapter
	MacAtLaunch   bool   `json:"macAtLaunch"` // apply MAC to the adapter when opening the game
	Proxy         string `json:"proxy"`
	AtLaunch      bool   `json:"atLaunch"`
	HoldSec       int    `json:"hold"`
	HoldUntilExit bool   `json:"holdUntilExit"` // keep proxy/machine-id until the game exits
	Bind          bool   `json:"bind"`
	MachineID     string `json:"machineID"`              // fake machine GUID for this slot
	FakeID        bool   `json:"fakeID"`                 // apply MachineID at launch
	KeyID         int    `json:"keyID"`                  // this slot's fingerprint key index — allocated once, never reused (the server remembers keys)
	NoFake        bool   `json:"noFake"`                 // launch as the real machine — no fingerprint spoofing
	ShareWith     string `json:"shareWith,omitempty"`    // launch as a second window of this slot's machine — same key+GUID+MAC ("" = own machine)
	Server        string `json:"server"`                 // preferred game server addr (-darkServer) — "" = auto
	MachineGroup  int    `json:"machineGroup,omitempty"` // legacy field — migrated into KeyID on load
}

// VMInfo describes a VMware Workstation VM known to this machine.
type VMInfo struct {
	Name        string `json:"name"`
	Path        string `json:"path"` // .vmx path
	Running     bool   `json:"running"`
	MAC         string `json:"mac"`     // guest NIC MAC from .vmx
	GuestIP     string `json:"guestIP"` // discovered or manually set
	Hidden      bool   `json:"hidden"`  // .vmx already patched by vm-hide
	Online      bool   `json:"online"`  // guest monitor reachable
	Fingerprint string `json:"guestFp"` // guest machine fingerprint (remote)
	Games       int    `json:"games"`   // game windows running in the guest
}

// VMSpec is a request to create a blank VM ready for OS install.
type VMSpec struct {
	Name   string `json:"name"`
	ISO    string `json:"iso"` // Windows installer ISO path
	Dir    string `json:"dir"` // folder for the VM; "" = Documents\Virtual Machines
	RAMMB  int    `json:"ramMB"`
	CPUs   int    `json:"cpus"`
	DiskGB int    `json:"diskGB"`
}

// IdentitySnapshot captures the registry machine-identity values so they can
// be restored after a launch window.
type IdentitySnapshot struct {
	MachineGuid    string `json:"machineGuid"`
	MachineGuidSet bool   `json:"machineGuidSet"`
	SqmMachineID   string `json:"sqmMachineId"`
	SqmSet         bool   `json:"sqmSet"`
	HwProfileGuid  string `json:"hwProfileGuid"`
	HwProfileSet   bool   `json:"hwProfileSet"`
}

type Status struct {
	Mode        string                `json:"mode"` // "windows" or "demo"
	Version     string                `json:"version"`
	Admin       bool                  `json:"admin"`
	Time        string                `json:"time"`
	Procs       []Proc                `json:"procs"`
	TotalCPU    *float64              `json:"totalCpu"`
	TotalMemMB  float64               `json:"totalMem"`
	Adapters    []Adapter             `json:"adapters"`
	Proxy       ProxyState            `json:"proxy"`
	Slots       map[string]SlotConfig `json:"slots"`
	Events      []string              `json:"events"`
	ForceBindIP string                `json:"forceBindIP"`
	WireGuard   string                `json:"wireguard"`
	VMRun       string                `json:"vmrun"`
	VMs         []VMInfo              `json:"vms"`
	Platform    string                `json:"platform"`
	Fingerprint string                `json:"fingerprint"`
}

// Backend is implemented per-OS: real calls on Windows, demo on others.
type Backend interface {
	Platform() string
	IsAdmin() bool
	Elevate() error
	Processes() ([]rawProc, error)
	Adapters() ([]Adapter, error)
	AdapterIPv4(guid string) string
	OpenGame(slot string, cfg SlotConfig) (string, error)
	Focus(pid uint32) error
	Kill(pid uint32) error
	ReadProxy() ProxyState
	ApplyProxy(server string) error
	RestoreProxy(s ProxyState) error
	SetAdapterMAC(guid, mac string) error       // mac "" = restore hardware MAC
	SetAdapterState(guid string, up bool) error // enable/disable adapter
	AddTunnel(confPath string) (string, error)  // WireGuard tunnel from .conf
	RemoveTunnel(name string) (string, error)
	VMs() ([]VMInfo, error)               // registered VMs + state + guest IPs
	VMControl(path, action string) error  // "start" | "stop" via vmrun
	CreateVM(spec VMSpec) (string, error) // blank VM: .vmx + disk + ISO + register
	HideVM(path string) error             // patch .vmx to hide virtualization
	FindVMRun() string                    // path to vmrun.exe, "" if missing
	OpenFirewallPort(port int) error      // allow inbound TCP (remote monitor)
	OpenSystemPage(page string) error     // "proxy" | "adapters"
	FindForceBindIP() string
	FindWireGuard() string // path to wireguard.exe, "" if missing
	DetectSlots() []string
	CreateSlot(name string) (string, error)
	Fingerprint() string // short hash of the real machine identity
	CaptureIdentity() IdentitySnapshot
	ApplyIdentity(machineGuid, sqmID, hwProfile string) error
	RestoreIdentity(snap IdentitySnapshot) error
}

// ---------- helpers ----------

func slotOfPath(path string) string {
	p := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	for _, s := range detectedSlots() {
		if strings.Contains(p, `\`+strings.ToLower(s)+`\`) {
			return s
		}
	}
	return "--"
}

var macClean = func(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			b.WriteRune(r)
		}
	}
	return strings.ToUpper(b.String())
}

// normalizeMAC returns "AA:BB:CC:DD:EE:FF" or error.
func normalizeMAC(s string) (string, error) {
	h := macClean(s)
	if len(h) != 12 {
		return "", fmt.Errorf("MAC must be 12 hex digits, got %d", len(h))
	}
	var parts []string
	for i := 0; i < 12; i += 2 {
		parts = append(parts, h[i:i+2])
	}
	return strings.Join(parts, ":"), nil
}

func randomMAC() string {
	b := make([]byte, 6)
	rand.New(rand.NewSource(time.Now().UnixNano())).Read(b)
	b[0] = (b[0] & 0xFE) | 0x02 // locally administered, unicast
	var parts []string
	for _, x := range b {
		parts = append(parts, fmt.Sprintf("%02X", x))
	}
	return strings.Join(parts, ":")
}

func newGUID() string {
	b := make([]byte, 16)
	rand.New(rand.NewSource(time.Now().UnixNano())).Read(b)
	b[6] = (b[6] & 0x0F) | 0x40 // version 4
	b[8] = (b[8] & 0x3F) | 0x80 // variant
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7],
		b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15])
}

// locallyAdministered reports whether bit 0x02 of the first octet is set.
func locallyAdministered(mac string) bool {
	h := macClean(mac)
	if len(h) < 2 {
		return false
	}
	var v int
	fmt.Sscanf(h[:2], "%02x", &v)
	return v&0x02 != 0
}

func fmtUptime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	d := time.Duration(sec) * time.Second
	h := int(d.Hours())
	return fmt.Sprintf("%d:%02d:%02d", h, int(d.Minutes())%60, int(d.Seconds())%60)
}

// ---------- slot config persistence ----------

var slotsFile = filepath.Join(appDir(), SlotsFile)

func appDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func defaultSlotConfig() *SlotConfig {
	return &SlotConfig{AtLaunch: true, HoldSec: 45, MachineID: newGUID()}
}

func loadSlots() map[string]*SlotConfig {
	m := map[string]*SlotConfig{}
	for _, s := range detectedSlots() {
		m[s] = defaultSlotConfig()
	}
	data, err := os.ReadFile(slotsFile)
	if err != nil {
		return m
	}
	var stored map[string]SlotConfig
	if json.Unmarshal(data, &stored) != nil {
		return m
	}
	for _, s := range detectedSlots() {
		if c, ok := stored[s]; ok {
			if c.HoldSec <= 0 {
				c.HoldSec = 45
			}
			if c.MachineID == "" {
				c.MachineID = newGUID()
			}
			if c.KeyID == 0 && c.MachineGroup > 0 {
				c.KeyID = c.MachineGroup
			}
			m[s] = &c
		}
	}
	return m
}

func saveSlots(m map[string]*SlotConfig) {
	out := map[string]SlotConfig{}
	for k, v := range m {
		out[k] = *v
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	_ = os.WriteFile(slotsFile, data, 0644)
}

// ---------- virtual machine key (per-slot server fingerprint) ----------
//
// The game builds its login-limit key as sha256("DSCL1|" + deviceUniqueId)
// inside DarkMobile.ClientFingerprint::Build. Rewriting that 6-char prefix in
// the slot's own copy of Assembly-CSharp.dll makes the slot report a different
// key while keeping flags/detail clean, so the server counts it as a separate
// machine with its own 2-window quota. Each slot owns one key index forever;
// key 0 restores the stock prefix (real machine).

const stockKeyPrefix = "DSCL1|"

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[i*2] = byte(c)
		b[i*2+1] = byte(c >> 8)
	}
	return b
}

func keyPrefixFor(keyID int) string {
	return keyPrefixForFamily(0, keyID)
}

// keyFamilies: every fingerprint token the game sends. All must be unique
// per slot key — the server may count any of them toward the quota.
var keyFamilies = []struct{ stock, vm string }{
	{stockKeyPrefix, "DSV%02d|"},
	{"dslc1|", "dsv%02d|"},
	{"dsrm1|", "dsm%02d|"},
	{"dsrm1-bind|", "dsm%02d-bind|"},
}

func keyPrefixForFamily(fam, keyID int) string {
	f := keyFamilies[fam]
	if keyID <= 0 || keyID > 999 {
		return f.stock
	}
	return fmt.Sprintf(f.vm, keyID)
}

func gameDLLPath(slot string) string {
	return filepath.Join(GamesRoot, slot, "Game", "DarkstoryMobile_Data",
		"Managed", "Assembly-CSharp.dll")
}

// vmKeyPrefixRes matches an already-patched token per family (same order as
// keyFamilies) so re-patching to another group finds the previous value.
var vmKeyPrefixRes = []*regexp.Regexp{
	regexp.MustCompile(`D\x00S\x00V\x00[0-9]\x00[0-9]\x00([0-9]\x00)?\|\x00`),
	regexp.MustCompile(`d\x00s\x00v\x00[0-9]\x00[0-9]\x00([0-9]\x00)?\|\x00`),
	regexp.MustCompile(`d\x00s\x00m\x00[0-9]\x00[0-9]\x00([0-9]\x00)?\|\x00`),
	regexp.MustCompile(`d\x00s\x00m\x00[0-9]\x00[0-9]\x00([0-9]\x00)?-\x00b\x00i\x00n\x00d\x00\|\x00`),
}

// ensureMachineKey patches the slot's Assembly-CSharp.dll so it reports the
// fingerprint keys of key index keyID (0 = the real machine). Every token
// family (DSCL1|, dslc1|, dsrm1|) gets its own per-key value.
// "" description means nothing changed.
func ensureMachineKey(slot string, keyID int) (string, error) {
	p := gameDLLPath(slot)
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	var changed []string
	for fam := range keyFamilies {
		want := utf16le(keyPrefixForFamily(fam, keyID))
		if bytes.Contains(data, want) {
			continue
		}
		patched := false
		for _, cur := range append([][]byte{utf16le(keyFamilies[fam].stock)}, vmKeyPrefixRes[fam].FindAll(data, -1)...) {
			if bytes.Contains(data, cur) {
				data = bytes.ReplaceAll(data, cur, want)
				patched = true
			}
		}
		if !patched {
			return "", fmt.Errorf("%s site not found (different game build?)", keyFamilies[fam].stock)
		}
		changed = append(changed, keyPrefixForFamily(fam, keyID))
	}
	if len(changed) == 0 {
		return "", nil
	}
	if err := os.WriteFile(p, data, 0644); err != nil {
		return "", err
	}
	return strings.Join(changed, "+"), nil
}
