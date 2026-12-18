//go:build !windows

package main

import (
	"fmt"
	"math/rand"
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

func (d *demoBackend) OpenSystemPage(page string) error {
	return fmt.Errorf("demo mode - Windows only")
}

func (d *demoBackend) FindForceBindIP() string { return "" }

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
