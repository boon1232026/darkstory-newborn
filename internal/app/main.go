package app

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var indexHTML []byte

var (
	backend Backend

	mu           sync.Mutex
	slots        map[string]*SlotConfig
	events       []string
	history      []sample
	prevCPU      = map[uint32]cpuSample{}
	proxyBackup  *ProxyState
	lastScan     []Proc
	lastTotalCPU *float64
	lastTotalMem float64

	// Server-side fingerprint quota: when the game server NACKs a login
	// with DS_CLIENTLIMIT (seen in Player.log) the machine group behind it
	// is marked full for serverFullTTL — auto-pick then skips it even if
	// local process counting still shows room (zombie sessions).
	lastLaunchMu sync.Mutex
	lastLaunch   struct {
		slot  string
		group int
		at    time.Time
	}
	serverFull   = map[int]time.Time{}
	serverFullMu sync.Mutex

	// recentExits: game processes that exited within sessionLingerTTL.
	// Their sessions may still count server-side (zombie sessions).
	recentExits []exitRec
	// procGroup: group each live pid belonged to on its last sample, so a
	// corpse is counted against the group it actually ran in — not the
	// slot's current group (which may have moved on a relaunch).
	procGroup = map[uint32]int{}
)

const serverFullTTL = 20 * time.Minute
const sessionLingerTTL = 15 * time.Minute

type exitRec struct {
	group int
	at    time.Time
}

type cpuSample struct {
	at  time.Time
	cpu float64
}

type sample struct {
	T   int64    `json:"t"`
	CPU *float64 `json:"cpu"`
	Mem float64  `json:"mem"`
}

func logEvent(format string, args ...interface{}) {
	mu.Lock()
	defer mu.Unlock()
	events = append([]string{time.Now().Format("15:04:05") + "    " + fmt.Sprintf(format, args...)}, events...)
	if len(events) > 200 {
		events = events[:200]
	}
}

// scanProcesses takes raw samples, computes CPU%, updates history.
func scanProcesses() ([]Proc, *float64, float64) {
	raw, err := backend.Processes()
	if err != nil {
		return nil, nil, 0
	}
	now := time.Now()
	var out []Proc
	var totalCPU float64
	allCPU := true
	var totalMem float64
	for _, r := range raw {
		p := Proc{
			PID: r.PID, Name: r.Name, Path: r.Path,
			Slot:  slotOfPath(r.Path),
			MemMB: r.MemMB, Uptime: fmtUptime(float64(now.Unix() - r.CreateUnix)),
			HasWindow: r.HasWindow,
		}
		if prev, ok := prevCPU[r.PID]; ok {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0.2 {
				cpu := 100 * (r.CPUTime - prev.cpu) / dt / float64(runtime.NumCPU())
				if cpu < 0 {
					cpu = 0
				}
				if cpu > 100 {
					cpu = 100
				}
				p.CPU = &cpu
			}
		}
		if p.CPU == nil {
			allCPU = false
		} else {
			totalCPU += *p.CPU
		}
		totalMem += p.MemMB
		prevCPU[r.PID] = cpuSample{at: now, cpu: r.CPUTime}
		out = append(out, p)
	}
	// drop vanished pids
	seen := map[uint32]bool{}
	for _, p := range out {
		seen[p.PID] = true
	}
	for pid := range prevCPU {
		if !seen[pid] {
			delete(prevCPU, pid)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	if !allCPU || len(out) == 0 {
		return out, nil, totalMem
	}
	return out, &totalCPU, totalMem
}

// sampler runs every 2s to keep history + CPU deltas warm.
// It also records process exits: a closed game leaves a lingering
// server-side session (~minutes) that still counts toward the
// fingerprint key's 2-window quota — pickMachineGroup counts them.
func sampler() {
	for {
		procs, cpu, mem := scanProcesses()
		mu.Lock()
		alive := map[uint32]bool{}
		for _, p := range procs {
			alive[p.PID] = true
			if c := slots[p.Slot]; c != nil {
				procGroup[p.PID] = c.MachineGroup
			}
		}
		for _, p := range lastScan {
			if !alive[p.PID] {
				recentExits = append(recentExits, exitRec{group: procGroup[p.PID], at: time.Now()})
				delete(procGroup, p.PID)
			}
		}
		cut := time.Now().Add(-sessionLingerTTL)
		keep := recentExits[:0]
		for _, e := range recentExits {
			if e.at.After(cut) {
				keep = append(keep, e)
			}
		}
		recentExits = keep
		lastScan, lastTotalCPU, lastTotalMem = procs, cpu, mem
		history = append(history, sample{T: time.Now().Unix(), CPU: cpu, Mem: mem})
		if len(history) > 180 {
			history = history[len(history)-180:]
		}
		mu.Unlock()
		time.Sleep(2 * time.Second)
	}
}

func status() Status {
	mu.Lock()
	defer mu.Unlock()
	// keep slot list fresh (new DS* folders appear when copied)
	names := backend.DetectSlots()
	for k := range slots {
		found := false
		for _, n := range names {
			if n == k {
				found = true
			}
		}
		if !found {
			names = append(names, k)
		}
	}
	setSlotNames(names)
	for _, n := range names {
		if slots[n] == nil {
			slots[n] = defaultSlotConfig()
		}
	}
	ads, _ := backend.Adapters()
	sl := map[string]SlotConfig{}
	for k, v := range slots {
		sl[k] = *v
	}
	ev := make([]string, len(events))
	copy(ev, events)
	st := Status{
		Mode: backend.Platform(), Admin: backend.IsAdmin(), Time: time.Now().Format("15:04:05"),
		Procs: lastScan, TotalCPU: lastTotalCPU, TotalMemMB: lastTotalMem,
		Adapters: ads, Proxy: backend.ReadProxy(), Slots: sl, Events: ev,
		ForceBindIP: backend.FindForceBindIP(), WireGuard: backend.FindWireGuard(),
		VMRun:       backend.FindVMRun(),
		Platform:    runtime.GOOS,
		Fingerprint: backend.Fingerprint(),
	}
	st.VMs, _ = backend.VMs()
	probeGuests(st.VMs)
	return st
}

// vmIPs maps .vmx path -> manually entered guest IP (bridged setups where
// the DHCP lease table has no record).
var vmIPs = map[string]string{}

func loadVMIPs() {
	data, err := os.ReadFile("vm-ips.json")
	if err == nil {
		_ = json.Unmarshal(data, &vmIPs)
	}
}

func saveVMIPs() {
	data, _ := json.MarshalIndent(vmIPs, "", "  ")
	_ = os.WriteFile("vm-ips.json", data, 0644)
}

// probeGuests fills Online/Fingerprint/Games from the last probe instantly,
// then refreshes in the background at most every 4s — a dead VM address must
// never stall the status endpoint (an unreachable guest can hang a TCP dial
// for a minute+ and pile up sockets until the server runs out of fds).
var (
	probeMu    sync.Mutex
	probeLast  time.Time
	probeBusy  bool
	probeCache = map[string]VMInfo{}
)

var probeClient = &http.Client{
	Timeout: 1500 * time.Millisecond,
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 700 * time.Millisecond}).DialContext,
		DisableKeepAlives: true,
	},
}

func probeGuests(vms []VMInfo) {
	var need []string
	for i := range vms {
		if ip := vmIPs[vms[i].Path]; ip != "" {
			vms[i].GuestIP = ip // manual override wins over lease discovery
		}
		if vms[i].Running && vms[i].GuestIP != "" {
			need = append(need, vms[i].Path)
		}
	}
	probeMu.Lock()
	for i := range vms {
		c := probeCache[vms[i].Path]
		vms[i].Online, vms[i].Fingerprint, vms[i].Games = c.Online, c.Fingerprint, c.Games
	}
	if len(need) == 0 || probeBusy || time.Since(probeLast) < 4*time.Second {
		probeMu.Unlock()
		return
	}
	probeLast = time.Now()
	probeBusy = true
	probeMu.Unlock()

	ips := map[string]string{}
	for _, v := range vms {
		ips[v.Path] = v.GuestIP
	}
	go func() {
		var wg sync.WaitGroup
		var mu sync.Mutex
		found := map[string]VMInfo{}
		for _, path := range need {
			wg.Add(1)
			go func(path, ip string) {
				defer wg.Done()
				r, err := probeClient.Get("http://" + ip + ":47190/api/status")
				if err != nil {
					return
				}
				defer r.Body.Close()
				var rem struct {
					Fingerprint string `json:"fingerprint"`
					Procs       []Proc `json:"procs"`
				}
				if json.NewDecoder(r.Body).Decode(&rem) != nil {
					return
				}
				mu.Lock()
				found[path] = VMInfo{Online: true, Fingerprint: rem.Fingerprint, Games: len(rem.Procs)}
				mu.Unlock()
			}(path, ips[path])
		}
		wg.Wait()
		probeMu.Lock()
		for _, path := range need {
			c := found[path]
			c.Path = path
			probeCache[path] = c
		}
		probeBusy = false
		probeMu.Unlock()
	}()
}

// ---------- HTTP ----------

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func apiFail(w http.ResponseWriter, msg string) {
	writeJSON(w, map[string]string{"error": msg})
}

func apiOK(w http.ResponseWriter, msg string) {
	writeJSON(w, map[string]string{"ok": msg})
}

func handleOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slot string `json:"slot"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Slot == "" {
		apiFail(w, "bad request")
		return
	}
	cfg := slots[req.Slot]
	if cfg == nil {
		cfg = &SlotConfig{}
	}
	var proxySnap *ProxyState
	var idSnap *IdentitySnapshot
	appliedProxy, appliedID := "", ""
	if cfg.AtLaunch && cfg.Proxy != "" {
		b := backend.ReadProxy()
		if err := backend.ApplyProxy(cfg.Proxy); err != nil {
			logEvent("%s    proxy apply failed: %s", req.Slot, err)
		} else {
			proxySnap = &b
			appliedProxy = cfg.Proxy
			logEvent("%s    proxy %s applied for %ds", req.Slot, cfg.Proxy, cfg.HoldSec)
		}
	}
	// Auto machine group: if the requested group's server fingerprint quota
	// is already full (2 running sessions), move this slot to the first
	// group that still has room. Skipped while the slot's game is running.
	if !slotRunning(req.Slot) {
		if g := pickMachineGroup(cfg.MachineGroup); g != cfg.MachineGroup {
			logEvent("%s    เครื่อง %d เต็ม 2 จอ -> auto ย้ายไปเครื่องเสมือน #%d", req.Slot, cfg.MachineGroup, g)
			mu.Lock()
			cfg.MachineGroup = g
			slots[req.Slot] = cfg
			saveSlots(slots)
			mu.Unlock()
		}
	}
	if msg, err := ensureMachineKey(req.Slot, cfg.MachineGroup); err != nil {
		logEvent("%s    machine-group %d: %s", req.Slot, cfg.MachineGroup, err)
	} else if msg != "" {
		logEvent("%s    machine key -> %s", req.Slot, msg)
	}
	// Auto per-group MAC: group >0 gets a stable random MAC (one per
	// virtual machine) so the game's DeviceMac fingerprint differs per
	// group — like Wine where no real adapter exists.
	if cfg.MachineGroup > 0 {
		cfg.MAC = autoGroupMAC(req.Slot, cfg)
		if cfg.AdapterGUID == "" {
			cfg.AdapterGUID = defaultAdapterGUID()
		}
		cfg.MacAtLaunch = true
	}
	if cfg.MacAtLaunch && cfg.MAC != "" && cfg.AdapterGUID != "" {
		if !backend.IsAdmin() {
			logEvent("%s    mac-at-launch skipped: admin required", req.Slot)
		} else if m, err := normalizeMAC(cfg.MAC); err != nil {
			logEvent("%s    mac invalid: %s", req.Slot, err)
		} else if err := backend.SetAdapterMAC(cfg.AdapterGUID, m); err != nil {
			logEvent("%s    mac apply failed: %s", req.Slot, err)
		} else {
			logEvent("%s    MAC %s applied to adapter (เครื่องเสมือน #%d)", req.Slot, m, cfg.MachineGroup)
			time.Sleep(1500 * time.Millisecond) // let the link come back up
		}
	}
	// Machine identity: group >0 always gets a stable per-group fake GUID
	// (one GUID per virtual machine, held until the game exits) so the
	// server sees each group as a separate machine — like Wine where the
	// real hardware ID is absent.
	fake, autoID := cfg.MachineID, false
	if cfg.MachineGroup > 0 {
		fake = autoGroupMachineID(req.Slot, cfg)
		autoID = true
	}
	if fake != "" && (cfg.FakeID || autoID) {
		if !backend.IsAdmin() {
			logEvent("%s    machine-id skipped: admin required", req.Slot)
		} else {
			snap := backend.CaptureIdentity()
			if err := backend.ApplyIdentity(fake, "{"+fake+"}", "{"+fake+"}"); err != nil {
				logEvent("%s    machine-id apply failed: %s", req.Slot, err)
			} else {
				idSnap = &snap
				appliedID = fake
				logEvent("%s    machine-id %s applied (เครื่องเสมือน #%d)", req.Slot, fake, cfg.MachineGroup)
			}
		}
	}
	if proxySnap != nil || idSnap != nil {
		go watchLaunchRestore(req.Slot, proxySnap, appliedProxy, idSnap,
			appliedID, cfg.HoldSec, cfg.HoldUntilExit || autoID)
	}
	msg, err := backend.OpenGame(req.Slot, *cfg)
	if err != nil {
		apiFail(w, err.Error())
		return
	}
	lastLaunchMu.Lock()
	lastLaunch.slot, lastLaunch.group, lastLaunch.at = req.Slot, cfg.MachineGroup, time.Now()
	lastLaunchMu.Unlock()
	logEvent("%s    %s", req.Slot, msg)
	apiOK(w, msg)
}

// autoGroupMachineID returns the stable fake MachineGuid for the slot's
// machine group: every slot in the group shares one GUID (one virtual
// machine), generated on first use and never colliding with another
// group's ID. Persists the choice into the slot's config.
func autoGroupMachineID(slot string, cfg *SlotConfig) string {
	mu.Lock()
	defer mu.Unlock()
	used := map[string]bool{}
	mateID := ""
	for s, c := range slots {
		if c == nil || c.MachineID == "" {
			continue
		}
		if c.MachineGroup == cfg.MachineGroup && s != slot {
			if mateID == "" {
				mateID = c.MachineID
			}
		} else if c.MachineGroup != cfg.MachineGroup {
			used[strings.ToLower(c.MachineID)] = true
		}
	}
	mine := mateID
	if mine == "" {
		mine = cfg.MachineID
	}
	for mine == "" || used[strings.ToLower(mine)] {
		mine = newGUID()
	}
	if cfg.MachineID != mine || !cfg.FakeID || !cfg.HoldUntilExit {
		cfg.MachineID = mine
		cfg.FakeID = true
		cfg.HoldUntilExit = true
		slots[slot] = cfg
		saveSlots(slots)
	}
	return mine
}

// autoGroupMAC returns the stable spoofed MAC for the slot's machine
// group (one per virtual machine, unique across groups), persisted to
// the slot's config.
func autoGroupMAC(slot string, cfg *SlotConfig) string {
	mu.Lock()
	defer mu.Unlock()
	used := map[string]bool{}
	mateID := ""
	for s, c := range slots {
		if c == nil || c.MAC == "" {
			continue
		}
		if c.MachineGroup == cfg.MachineGroup && s != slot {
			if mateID == "" {
				mateID = c.MAC
			}
		} else if c.MachineGroup != cfg.MachineGroup {
			used[strings.ToUpper(c.MAC)] = true
		}
	}
	mine := mateID
	if mine == "" {
		mine = cfg.MAC
	}
	for mine == "" || used[strings.ToUpper(mine)] {
		mine = randomMAC()
	}
	if cfg.MAC != mine || !cfg.MacAtLaunch {
		cfg.MAC = mine
		cfg.MacAtLaunch = true
		slots[slot] = cfg
		saveSlots(slots)
	}
	return mine
}

// defaultAdapterGUID picks the first adapter that is up and has an IPv4.
func defaultAdapterGUID() string {
	ads, err := backend.Adapters()
	if err != nil {
		return ""
	}
	for _, a := range ads {
		if a.Up && backend.AdapterIPv4(a.GUID) != "" {
			return a.GUID
		}
	}
	return ""
}

// slotRunning reports whether the slot currently has a running game process.
func slotRunning(slot string) bool {
	mu.Lock()
	defer mu.Unlock()
	for _, p := range lastScan {
		if p.Slot == slot {
			return true
		}
	}
	return false
}

// pickMachineGroup returns the smallest machine-group number whose server
// fingerprint quota still has room (fewer than 2 running game sessions).
// Slots without a config and games launched outside the app count toward
// group 0 (the real machine). The requested group wins while it has room.
func pickMachineGroup(want int) int {
	mu.Lock()
	defer mu.Unlock()
	count := map[int]int{}
	for _, p := range lastScan {
		g := 0
		if p.Slot != "" {
			if c := slots[p.Slot]; c != nil {
				g = c.MachineGroup
			}
		}
		count[g]++
	}
	// Recently-closed games still occupy their group: the server keeps
	// their sessions alive briefly, so count them too.
	for _, e := range recentExits {
		count[e.group]++
	}
	if count[want] < 2 && !groupFullServer(want) {
		return want
	}
	for g := 0; g < 100; g++ {
		if count[g] < 2 && !groupFullServer(g) {
			return g
		}
	}
	return want
}

func groupFullServer(g int) bool {
	serverFullMu.Lock()
	defer serverFullMu.Unlock()
	t, ok := serverFull[g]
	return ok && time.Since(t) < serverFullTTL
}

func markGroupFull(g int) {
	serverFullMu.Lock()
	serverFull[g] = time.Now()
	serverFullMu.Unlock()
}

func clearGroupFull(g int) {
	serverFullMu.Lock()
	delete(serverFull, g)
	serverFullMu.Unlock()
}

// ---------- Player.log watcher ----------
//
// All game instances share one Player.log at
// %USERPROFILE%\AppData\LocalLow\DarkStory\Darkstory Mobile\Player.log.
// The watcher tails it: a DS_CLIENTLIMIT line means the last-launched
// slot's fingerprint group is full SERVER-SIDE (e.g. killed windows whose
// sessions still linger) — the group is marked so auto-pick skips it.
// A following LOGIN_ACK clears the mark again.

func playerLogPath() string {
	up := os.Getenv("USERPROFILE")
	if up == "" {
		return ""
	}
	return filepath.Join(up, "AppData", "LocalLow", "DarkStory", "Darkstory Mobile", "Player.log")
}

func playerLogWatcher() {
	path := playerLogPath()
	if path == "" {
		return
	}
	var off int64 = -1 // -1 = first open: seek to end (ignore stale history)
	for {
		time.Sleep(1500 * time.Millisecond)
		f, err := os.Open(path)
		if err != nil {
			off = -1
			continue
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			continue
		}
		if off < 0 || st.Size() < off {
			off = st.Size() // rotated or first open — start fresh
		}
		_, _ = f.Seek(off, io.SeekStart)
		data, _ := io.ReadAll(f)
		off = st.Size()
		f.Close()
		for _, line := range strings.Split(string(data), "\n") {
			switch {
			case strings.Contains(line, "CLIENTLIMIT"):
				lastLaunchMu.Lock()
				slot, g, fresh := lastLaunch.slot, lastLaunch.group, time.Since(lastLaunch.at) < 10*time.Minute
				lastLaunchMu.Unlock()
				if fresh {
					markGroupFull(g)
					logEvent("%s    server เตะ: เครื่องเสมือน #%d เต็มฝั่ง server — รอบเปิดถัดไปข้ามเครื่องนี้ให้เอง", slot, g)
				} else {
					logEvent("server เตะจอที่เพิ่งล็อกอิน (clientlimit) — เปิดจอถัดไประบบจะข้ามเครื่องที่เต็มให้เอง")
				}
			case strings.Contains(line, "LOGIN_ACK"):
				lastLaunchMu.Lock()
				g, fresh := lastLaunch.group, time.Since(lastLaunch.at) < 10*time.Minute
				lastLaunchMu.Unlock()
				if fresh {
					clearGroupFull(g)
				}
			}
		}
	}
}

// watchLaunchRestore restores the pre-launch proxy and machine identity.
// Timed mode: restore after hold seconds. Until-exit mode: wait for the
// slot's game process to appear (up to hold seconds), then restore when it
// exits. Values are only restored if they still match what this launch
// applied, so a later launch's settings are never clobbered.
func watchLaunchRestore(slot string, px *ProxyState, appliedProxy string,
	id *IdentitySnapshot, appliedID string, hold int, untilExit bool) {
	if untilExit {
		deadline := time.Now().Add(time.Duration(hold) * time.Second)
		seen := false
		for {
			time.Sleep(2 * time.Second)
			running := slotRunning(slot)
			if !seen {
				if running {
					seen = true
				} else if time.Now().After(deadline) {
					break // game never started
				}
			} else if !running {
				break // game exited
			}
		}
	} else {
		time.Sleep(time.Duration(hold) * time.Second)
	}
	if px != nil {
		cur := backend.ReadProxy()
		if cur.Enabled && cur.Server == appliedProxy {
			if err := backend.RestoreProxy(*px); err == nil {
				logEvent("%s    Windows proxy restored", slot)
			}
		}
	}
	if id != nil {
		cur := backend.CaptureIdentity()
		if cur.MachineGuidSet && strings.EqualFold(cur.MachineGuid, appliedID) {
			if err := backend.RestoreIdentity(*id); err == nil {
				logEvent("%s    machine identity restored", slot)
			}
		}
	}
}

func handleStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slot string `json:"slot"`
		PID  uint32 `json:"pid"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	var targets []uint32
	if req.PID != 0 {
		targets = []uint32{req.PID}
	} else {
		raw, _ := backend.Processes()
		for _, p := range raw {
			if req.Slot == "all" || slotOfPath(p.Path) == req.Slot {
				targets = append(targets, p.PID)
			}
		}
	}
	if len(targets) == 0 {
		apiFail(w, "no running process")
		return
	}
	for _, pid := range targets {
		if err := backend.Kill(pid); err != nil {
			logEvent("PID %d    kill failed: %s", pid, err)
		} else {
			logEvent("PID %d    terminated", pid)
		}
	}
	apiOK(w, fmt.Sprintf("terminated %d process(es)", len(targets)))
}

func handleSlot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slot string     `json:"slot"`
		Cfg  SlotConfig `json:"cfg"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || slots[req.Slot] == nil {
		apiFail(w, "bad request")
		return
	}
	if req.Cfg.HoldSec < 5 {
		req.Cfg.HoldSec = 5
	}
	mu.Lock()
	slots[req.Slot] = &req.Cfg
	mu.Unlock()
	saveSlots(slots)
	apiOK(w, "saved")
}

func handleMAC(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GUID string `json:"guid"`
		MAC  string `json:"mac"` // "" restores hardware MAC
		Slot string `json:"slot"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.GUID == "" {
		apiFail(w, "bad request")
		return
	}
	if !backend.IsAdmin() {
		apiFail(w, "Administrator required - restart elevated")
		return
	}
	mac := ""
	if req.MAC != "" {
		m, err := normalizeMAC(req.MAC)
		if err != nil {
			apiFail(w, err.Error())
			return
		}
		mac = m
	}
	if err := backend.SetAdapterMAC(req.GUID, mac); err != nil {
		apiFail(w, err.Error())
		return
	}
	msg := "hardware MAC restored"
	if mac != "" {
		msg = "MAC set to " + mac
	}
	if req.Slot != "" {
		msg = req.Slot + "  " + msg
	}
	logEvent("%s", msg)
	apiOK(w, msg)
}

func handleAdapter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GUID string `json:"guid"`
		Up   bool   `json:"up"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.GUID == "" {
		apiFail(w, "bad request")
		return
	}
	if !backend.IsAdmin() {
		apiFail(w, "Administrator required")
		return
	}
	if err := backend.SetAdapterState(req.GUID, req.Up); err != nil {
		apiFail(w, err.Error())
		return
	}
	state := "disabled"
	if req.Up {
		state = "enabled"
	}
	logEvent("adapter %s", state)
	apiOK(w, "adapter "+state)
}

func handleTunnel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // "add" | "remove"
		Path   string `json:"path"`
		Name   string `json:"name"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		apiFail(w, "bad request")
		return
	}
	if !backend.IsAdmin() {
		apiFail(w, "Administrator required")
		return
	}
	var msg string
	var err error
	switch req.Action {
	case "add":
		msg, err = backend.AddTunnel(req.Path)
	case "remove":
		msg, err = backend.RemoveTunnel(req.Name)
	default:
		apiFail(w, "bad action")
		return
	}
	if err != nil {
		apiFail(w, err.Error())
		return
	}
	logEvent("%s", msg)
	apiOK(w, msg)
}

func handleVM(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path   string `json:"path"`
		Action string `json:"action"` // "start" | "stop"
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Path == "" ||
		(req.Action != "start" && req.Action != "stop") {
		apiFail(w, "bad request")
		return
	}
	if err := backend.VMControl(req.Path, req.Action); err != nil {
		apiFail(w, err.Error())
		return
	}
	logEvent("VM %s %s", filepath.Base(req.Path), req.Action)
	apiOK(w, "vm "+req.Action+" requested")
}

// handleVMHide stops the VM if needed, patches its .vmx for hiding, then
// restarts it if it was running — one click in the UI does everything.
func handleVMHide(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Path == "" {
		apiFail(w, "bad request")
		return
	}
	if !backend.IsAdmin() {
		apiFail(w, "Administrator required")
		return
	}
	vms, _ := backend.VMs()
	wasRunning := false
	for _, v := range vms {
		if v.Path == req.Path {
			wasRunning = v.Running
		}
	}
	if wasRunning {
		if err := backend.VMControl(req.Path, "stop"); err != nil {
			apiFail(w, "stop before hide failed: "+err.Error())
			return
		}
		time.Sleep(4 * time.Second)
	}
	if err := backend.HideVM(req.Path); err != nil {
		apiFail(w, err.Error())
		return
	}
	logEvent("VM %s hidden (.vmx patched)", filepath.Base(req.Path))
	if wasRunning {
		_ = backend.VMControl(req.Path, "start")
		logEvent("VM %s restarted", filepath.Base(req.Path))
	}
	apiOK(w, "vm hidden")
}

func handleVMCreate(w http.ResponseWriter, r *http.Request) {
	var spec VMSpec
	if json.NewDecoder(r.Body).Decode(&spec) != nil || spec.Name == "" {
		apiFail(w, "bad request")
		return
	}
	if !backend.IsAdmin() {
		apiFail(w, "Administrator required")
		return
	}
	msg, err := backend.CreateVM(spec)
	if err != nil {
		apiFail(w, err.Error())
		return
	}
	logEvent("%s", msg)
	apiOK(w, msg)
}

// handleVMIP saves a manually entered guest IP for bridged setups.
func handleVMIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		IP   string `json:"ip"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Path == "" {
		apiFail(w, "bad request")
		return
	}
	mu.Lock()
	if req.IP == "" {
		delete(vmIPs, req.Path)
	} else {
		vmIPs[req.Path] = req.IP
	}
	mu.Unlock()
	saveVMIPs()
	apiOK(w, "saved")
}

// guestAPIs is the whitelist of API names that may be proxied into a
// registered VM guest — the same endpoints the remote control panel uses.
var guestAPIs = map[string]bool{
	"status": true, "open": true, "stop": true, "createslot": true,
}

// handleGuest forwards a control call to a running VM guest's own monitor
// (guestIP:47190). The IP must belong to a VM in the inventory so the page
// can't be used as an open HTTP proxy.
func handleGuest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP   string          `json:"ip"`
		API  string          `json:"api"`
		Body json.RawMessage `json:"body"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || !guestAPIs[req.API] {
		apiFail(w, "bad request")
		return
	}
	vms, _ := backend.VMs()
	ok := false
	mu.Lock()
	for i := range vms {
		if ip := vmIPs[vms[i].Path]; ip != "" {
			vms[i].GuestIP = ip
		}
		if vms[i].Running && vms[i].GuestIP == req.IP {
			ok = true
		}
	}
	mu.Unlock()
	if !ok {
		apiFail(w, "guest not registered or not running")
		return
	}
	url := "http://" + req.IP + ":47190/api/" + req.API
	var resp *http.Response
	var err error
	if req.API == "status" {
		resp, err = probeClient.Get(url)
	} else {
		body := req.Body
		if len(body) == 0 {
			body = []byte("{}")
		}
		resp, err = probeClient.Post(url, "application/json", bytes.NewReader(body))
	}
	if err != nil {
		apiFail(w, "guest unreachable: "+err.Error())
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func handleProxy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Server  string `json:"server"`
		Restore bool   `json:"restore"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	mu.Lock()
	backup := proxyBackup
	if backup == nil {
		b := backend.ReadProxy()
		backup = &b
		proxyBackup = backup
	}
	mu.Unlock()
	if req.Restore || req.Server == "" {
		if err := backend.RestoreProxy(*backup); err != nil {
			apiFail(w, err.Error())
			return
		}
		logEvent("Windows proxy restored")
		apiOK(w, "proxy restored")
		return
	}
	if err := backend.ApplyProxy(req.Server); err != nil {
		apiFail(w, err.Error())
		return
	}
	logEvent("Windows proxy set to %s", req.Server)
	apiOK(w, "proxy applied: "+req.Server)
}

func handleCreateSlot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	name := strings.ToUpper(strings.TrimSpace(req.Name))
	if !slotNameRe.MatchString(name) {
		apiFail(w, "slot name must look like DS3, DS4, …")
		return
	}
	msg, err := backend.CreateSlot(name)
	if err != nil {
		apiFail(w, err.Error())
		return
	}
	mu.Lock()
	if slots[name] == nil {
		slots[name] = defaultSlotConfig()
	}
	saveSlots(slots)
	names := detectedSlots()
	found := false
	for _, n := range names {
		if n == name {
			found = true
		}
	}
	if !found {
		setSlotNames(append(names, name))
	}
	mu.Unlock()
	logEvent("%s    %s", name, msg)
	apiOK(w, msg)
}

func handleElevate(w http.ResponseWriter, r *http.Request) {
	if backend.IsAdmin() {
		apiOK(w, "already elevated")
		return
	}
	if err := backend.Elevate(); err != nil {
		apiFail(w, err.Error())
		return
	}
	apiOK(w, "relaunching as administrator - close this window")
	go func() { time.Sleep(2 * time.Second); os.Exit(0) }()
}

func handleSysPage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Page string `json:"page"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := backend.OpenSystemPage(req.Page); err != nil {
		apiFail(w, err.Error())
		return
	}
	apiOK(w, "opened")
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, status())
}

func handleHistory(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	pts := make([]sample, len(history))
	copy(pts, history)
	mu.Unlock()
	writeJSON(w, map[string]interface{}{"points": pts})
}

func handleRandomMAC(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]string{"mac": randomMAC()})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// Edge app mode = a real app window (no tabs/URL bar); Edge ships
		// with Windows 10/11. Fall back to the default browser if missing.
		edge := findEdge()
		if edge != "" {
			cmd = exec.Command(edge, "--app="+url)
			break
		}
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func findEdge() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if p, err := exec.LookPath("msedge.exe"); err == nil {
		return p
	}
	for _, p := range []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func Run() {
	backend = newBackend()
	// On Windows relaunch elevated automatically: MAC and machine-id
	// spoofing need admin. If the user declines UAC, keep running
	// non-elevated (those features will just report "admin required").
	if backend.Platform() == "windows" && !backend.IsAdmin() {
		if err := backend.Elevate(); err == nil {
			os.Exit(0)
		}
	}
	setSlotNames(backend.DetectSlots())
	slots = loadSlots()
	loadVMIPs()
	go sampler()
	go playerLogWatcher()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/history", handleHistory)
	mux.HandleFunc("/api/randommac", handleRandomMAC)
	mux.HandleFunc("/api/open", handleOpen)
	mux.HandleFunc("/api/stop", handleStop)
	mux.HandleFunc("/api/slot", handleSlot)
	mux.HandleFunc("/api/mac", handleMAC)
	mux.HandleFunc("/api/adapter", handleAdapter)
	mux.HandleFunc("/api/tunnel", handleTunnel)
	mux.HandleFunc("/api/vm", handleVM)
	mux.HandleFunc("/api/vm/hide", handleVMHide)
	mux.HandleFunc("/api/vm/create", handleVMCreate)
	mux.HandleFunc("/api/vmip", handleVMIP)
	mux.HandleFunc("/api/guest", handleGuest)
	mux.HandleFunc("/api/proxy", handleProxy)
	mux.HandleFunc("/api/elevate", handleElevate)
	mux.HandleFunc("/api/createslot", handleCreateSlot)
	mux.HandleFunc("/api/syspage", handleSysPage)

	// DS_BIND=0.0.0.0 makes the monitor reachable from the LAN so the host
	// can show + control a guest VM's sessions. Firewall opens automatically.
	bind := os.Getenv("DS_BIND")
	if bind == "" {
		bind = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", bind+":47190")
	if err != nil {
		ln, err = net.Listen("tcp", bind+":0")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if bind != "127.0.0.1" && bind != "::1" {
		if err := backend.OpenFirewallPort(47190); err != nil {
			logEvent("firewall rule: %s", err)
		} else {
			logEvent("firewall opened for remote monitor (port 47190)")
		}
	}
	url := "http://" + ln.Addr().String()
	if bind == "0.0.0.0" {
		url = "http://127.0.0.1:47190" // open local page even when bound to all
	}
	fmt.Printf("DarkStory Sessions  /  %s  (%s mode)\n", url, backend.Platform())
	logEvent("monitor started  /  %s", url)
	if len(os.Args) < 2 || os.Args[1] != "-no-browser" {
		go openBrowser(url)
	}
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	_ = srv.Serve(ln)
}
