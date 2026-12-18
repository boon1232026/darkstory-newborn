package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var slotNameRe = regexp.MustCompile(`^DS\d{1,3}$`)

const (
	GamesRoot   = `C:\Games`
	LauncherExe = "DarkStory NewBorn.exe"
	SlotsFile   = "session-network.json"
)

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
	AdapterGUID string `json:"adapter"`
	Proxy       string `json:"proxy"`
	AtLaunch    bool   `json:"atLaunch"`
	HoldSec     int    `json:"hold"`
	Bind        bool   `json:"bind"`
}

type Status struct {
	Mode        string                `json:"mode"` // "windows" or "demo"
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
	Platform    string                `json:"platform"`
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
	SetAdapterMAC(guid, mac string) error // mac "" = restore hardware MAC
	OpenSystemPage(page string) error     // "proxy" | "adapters"
	FindForceBindIP() string
	DetectSlots() []string
	CreateSlot(name string) (string, error)
}

// ---------- helpers ----------

func slotOfPath(path string) string {
	p := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	for _, s := range detectedSlots() {
		if strings.HasPrefix(p, `c:\games\`+strings.ToLower(s)+`\`) {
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
	return &SlotConfig{AtLaunch: true, HoldSec: 45}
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
