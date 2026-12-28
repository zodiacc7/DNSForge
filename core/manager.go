package core

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Instance is one running client process (test or run mode).
type Instance struct {
	Name        string  `json:"name"`
	Port        int     `json:"port"`
	Mode        string  `json:"mode"` // "test" | "run"
	Status      string  `json:"status"`
	MedianMS    float64 `json:"median_ms,omitempty"`
	LossPct     float64 `json:"loss_pct,omitempty"`
	SpeedBPS    float64 `json:"speed_bps,omitempty"`
	LastError   string  `json:"last_error,omitempty"`
	Restarts    int     `json:"restart_count"`
	ResolversOK int     `json:"resolvers_alive,omitempty"`
	ResolversN  int     `json:"resolvers_total,omitempty"`

	proc        *exec.Cmd
	latencies   []float64
	losses      []int
	startedAt   time.Time
	kill        func()
	resolverOvr string
}

type Manager struct {
	mu         sync.Mutex
	Profiles   string // profiles dir
	Data       string // data dir (results/settings/templates)
	EnginesDir string

	busy      bool
	mode      string // idle|testing|best|multi
	detail    string
	progress  string
	cancel    chan struct{}
	results   map[string]map[string]any
	lastTest  float64
	instances map[string]*Instance
	balancer  *Balancer
	monStop   chan struct{}
	monOnce   sync.Once
}

func NewManager(profilesDir, dataDir string) *Manager {
	return &Manager{
		Profiles: profilesDir, Data: dataDir,
		results:   LoadResults(dataDir),
		instances: map[string]*Instance{},
		cancel:    make(chan struct{}),
		monStop:   make(chan struct{}),
	}
}

// ---------------------------------------------------------------- state
type State struct {
	Mode      string                    `json:"mode"`
	Detail    string                    `json:"mode_detail"`
	Busy      bool                      `json:"busy"`
	Progress  string                    `json:"test_progress"`
	LastTest  float64                   `json:"last_test_ts"`
	Servers   []Server                  `json:"servers"`
	Instances []*Instance               `json:"instances"`
	Balancer  BalancerState             `json:"balancer"`
	Settings  map[string]any            `json:"settings"`
	Results   map[string]map[string]any `json:"results"`
	Engines   map[string]Engine         `json:"engines"`
	Version   string                    `json:"version"`
}

const Version = "0.2.0"

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	insts := make([]*Instance, 0, len(m.instances))
	for _, i := range m.instances {
		insts = append(insts, i)
	}
	sort.Slice(insts, func(a, b int) bool { return insts[a].Name < insts[b].Name })
	bst := BalancerState{}
	if m.balancer != nil {
		bst = m.balancer.State()
	}
	return State{
		Mode: m.mode, Detail: m.detail, Busy: m.busy,
		Progress: m.progress, LastTest: m.lastTest,
		Servers:   ListServers(m.Profiles, m.Data),
		Instances: insts,
		Balancer:  bst,
		Settings:  LoadSettings(m.Data),
		Results:   m.results,
		Engines:   LoadEngines(m.Data),
		Version:   Version,
	}
}

// ---------------------------------------------------------------- launch
func (m *Manager) resolveBinary(sv *Server) string {
	// 1) profile server.json binary  2) Engines setting
	// 3) explicit override dirs (EnginesDir, DNSFORGE_ENGINES_DIR)
	// 4) engine embedded in DNSForge.exe, extracted to the user cache
	// 5) clients/ next to the exe or in the working dir (dev builds)
	if sv.Binary != "" {
		return sv.Binary
	}
	engines := LoadEngines(m.Data)
	if e, ok := engines[sv.Engine]; ok && e.Binary != "" {
		return e.Binary
	}
	name := sv.Engine + "-client-" + platformTag() + exeExt()
	for _, base := range m.overrideEngineDirs() {
		if cand := filepath.Join(base, name); fileExists(cand) {
			return cand
		}
	}
	if p, ok := extractEmbeddedEngine(name); ok {
		return p
	}
	for _, base := range m.devEngineDirs() {
		if cand := filepath.Join(base, name); fileExists(cand) {
			return cand
		}
	}
	return ""
}

// overrideEngineDirs are user-chosen directories; they win over the embedded engines.
func (m *Manager) overrideEngineDirs() []string {
	out := []string{}
	if m.EnginesDir != "" {
		out = append(out, m.EnginesDir)
	}
	if env := os.Getenv("DNSFORGE_ENGINES_DIR"); env != "" {
		out = append(out, env)
	}
	return out
}

// devEngineDirs are used only when the engine is not embedded (development builds).
func (m *Manager) devEngineDirs() []string {
	out := []string{}
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), "clients"))
	}
	return append(out, "clients")
}

func (m *Manager) launch(sv *Server, inst *Instance) bool {
	bin := m.resolveBinary(sv)
	if bin == "" {
		inst.LastError = "engine binary not found (not embedded in this build and no Engines setting)"
		return false
	}
	runDir := filepath.Join(sv.Dir, "run")
	_ = os.MkdirAll(runDir, 0o755)
	cfgRaw, _ := os.ReadFile(sv.ConfigPath)
	overrides := map[string]any{"LISTEN_PORT": inst.Port, "LISTEN_IP": "127.0.0.1"}
	if inst.Mode == "test" {
		for k, v := range map[string]any{
			"LOCAL_DNS_ENABLED": false, "PACKET_DUPLICATION_COUNT": 1,
			"SETUP_PACKET_DUPLICATION_COUNT": 1, "SESSION_INIT_RACING_COUNT": 1,
			"MTU_TEST_RETRIES": 1, "RESOLVER_BALANCING_STRATEGY": 4,
			"LOG_LEVEL": "WARN",
		} {
			overrides[k] = v
		}
	}
	runCfg := filepath.Join(runDir, "client_config.toml")
	_ = os.WriteFile(runCfg, []byte(TOMLPatch(string(cfgRaw), overrides)), 0o644)

	res := inst.resolverOvr
	if res == "" {
		if sv.ResolversFile != "" {
			res = sv.ResolversFile
		} else if shared := filepath.Join(m.Data, "..", "resolvers.txt"); fileExists(shared) {
			res = shared
		} else if shared := filepath.Join(filepath.Dir(m.Profiles), "resolvers.txt"); fileExists(shared) {
			res = shared
		}
	}
	engines := LoadEngines(m.Data)
	eng := engines[sv.Engine]
	spec := eng.Args
	if len(spec) == 0 {
		spec = []string{"-config", "{config}", "-log", "{log}"}
	}
	args := []string{}
	for _, a := range spec {
		switch a {
		case "{config}":
			args = append(args, runCfg)
		case "{log}":
			args = append(args, filepath.Join(runDir, "client.log"))
		case "{resolvers}":
			if res != "" {
				args = append(args, res)
			}
		default:
			args = append(args, a)
		}
	}
	if len(eng.ResolversArgs) > 0 && res != "" {
		for _, a := range eng.ResolversArgs {
			if a == "{resolvers}" {
				args = append(args, res)
			} else {
				args = append(args, a)
			}
		}
	}
	logFile, _ := os.OpenFile(filepath.Join(runDir, "launcher.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	cmd := exec.Command(bin, args...)
	cmd.Dir = runDir
	cmd.Stdout, cmd.Stderr = logFile, logFile
	inst.proc = cmd
	inst.kill = func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = logFile.Close()
	}
	if err := cmd.Start(); err != nil {
		inst.LastError = "launch failed: " + err.Error()
		_ = logFile.Close()
		return false
	}
	go func() { _ = cmd.Wait(); _ = logFile.Close() }()
	return true
}

func (m *Manager) waitPort(inst *Instance, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-m.cancel:
			return false
		default:
		}
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(inst.Port), 600*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
		time.Sleep(400 * time.Millisecond)
	}
	return false
}

func (m *Manager) stopInstance(name string) {
	inst, ok := m.instances[name]
	if !ok {
		return
	}
	if inst.kill != nil {
		inst.kill()
	}
	inst.Status = "stopped"
	delete(m.instances, name)
}

// StopInstance stops one instance (public for the binding layer).
func (m *Manager) StopInstance(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopInstance(name)
}

func (m *Manager) StopAll() bool {
	m.mu.Lock()
	wasTesting := m.busy && m.mode == "testing"
	if wasTesting {
		select {
		case <-m.cancel:
		default:
			close(m.cancel)
		}
	}
	for n := range m.instances {
		m.stopInstance(n)
	}
	m.mode, m.detail = "idle", ""
	if m.balancer != nil {
		m.balancer.Stop()
		m.balancer = nil
	}
	m.mu.Unlock()
	return wasTesting
}

// ---------------------------------------------------------------- funnel test
func (m *Manager) StartTest(only []string) (bool, string) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return false, ErrBusy.Error()
	}
	m.busy = true
	m.mode, m.detail = "testing", "smart test"
	m.cancel = make(chan struct{})
	m.mu.Unlock()
	go m.runFunnel(only)
	return true, "started"
}

func (m *Manager) cancelled() bool {
	select {
	case <-m.cancel:
		return true
	default:
		return false
	}
}

func (m *Manager) runFunnel(only []string) {
	defer func() {
		m.mu.Lock()
		m.busy = false
		if m.mode == "testing" {
			m.mode = "idle"
		}
		m.mu.Unlock()
	}()
	s := LoadSettings(m.Data)
	servers := []Server{}
	for _, sv := range ListServers(m.Profiles, m.Data) {
		if len(only) == 0 || contains(only, sv.Name) {
			servers = append(servers, sv)
		}
	}
	if len(servers) == 0 {
		m.setProgress("no servers found")
		return
	}
	// Phase 1 — cheap resolver prefilter (informational; never disqualifies)
	m.setProgress("phase 1: resolver prefilter")
	alive := map[string][]string{}
	for _, sv := range servers {
		var lines []string
		src := sv.ResolversFile
		if src == "" {
			src = m.sharedResolvers()
		}
		if src != "" {
			lines = readNonEmptyLines(src)
		}
		okAlive := []string{}
		for _, ln := range lines {
			if ip, port, valid := ParseResolverEntry(ln); valid {
				if DNSAlive(ip, port, "www.google.com", 2500*time.Millisecond) {
					okAlive = append(okAlive, ln)
				}
			}
		}
		alive[sv.Name] = okAlive
		m.setProgress(fmt.Sprintf("phase 1: %s — %d/%d alive", sv.Name, len(okAlive), len(lines)))
		if m.cancelled() {
			return
		}
	}
	// Phase 2 — one light instance per server
	m.setProgress("phase 2: tunnel probe per server")
	type res struct {
		name string
		data map[string]any
	}
	results := map[string]map[string]any{}
	var wg sync.WaitGroup
	sem := make(chan struct{}, int(toInt(s["test_concurrency"], float64(3))))
	var mu sync.Mutex
	basePort := int(toInt(s["port_base"], float64(18100))) + 500
	nextPort := basePort
	for _, sv := range servers {
		if m.cancelled() {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(sv Server) {
			defer wg.Done()
			defer func() { <-sem }()
			inst := &Instance{Name: sv.Name, Mode: "test", Status: "starting", startedAt: time.Now()}
			m.mu.Lock()
			inst.Port = nextPort
			nextPort++
			m.instances[sv.Name] = inst
			// reduced resolver list only when prefilter confidently found >=3
			if a := alive[sv.Name]; len(a) > 0 && sv.ResolversFile != "" {
				total := len(readNonEmptyLines(sv.ResolversFile))
				if len(a) < total && len(a) >= 3 {
					ovf := filepath.Join(sv.Dir, "run", "resolvers_test.txt")
					_ = os.WriteFile(ovf, []byte(strings.Join(a, "\n")+"\n"), 0o644)
					inst.resolverOvr = ovf
				}
			}
			ok := m.launch(&sv, inst)
			m.mu.Unlock()
			if !ok {
				mu.Lock()
				results[sv.Name] = map[string]any{"alive": false, "reason": inst.LastError, "resolvers_alive": len(alive[sv.Name])}
				mu.Unlock()
				m.stopInstance(sv.Name)
				return
			}
			up := m.waitPort(inst, time.Duration(toInt(s["test_instance_wait_s"], float64(75)))*time.Second)
			lat := []float64{}
			fails := 0
			nProbes := int(toInt(s["probes"], float64(5)))
			if up && !m.cancelled() {
				inst.Status = "online"
				for i := 0; i < nProbes && !m.cancelled(); i++ {
					m.setProgress(fmt.Sprintf("phase 2: %s — probe %d/%d", sv.Name, i+1, nProbes))
					ok2, ms := ProbeViaSocks(inst.Port, "cp.cloudflare.com", "/generate_204", 8*time.Second)
					if ok2 {
						lat = append(lat, ms)
					} else {
						fails++
					}
					time.Sleep(200 * time.Millisecond)
				}
			}
			loss := 100.0 * float64(fails) / float64(nProbes)
			median := 0.0
			if len(lat) > 0 {
				sort.Float64s(lat)
				median = lat[len(lat)/2]
			}
			data := map[string]any{
				"alive":     len(lat) > 0 && !m.cancelled(),
				"latencies": lat, "median_ms": median, "loss_pct": loss,
				"resolvers_alive": len(alive[sv.Name]), "resolvers_total": len(readNonEmptyLines(sv.ResolversFile)),
			}
			if m.cancelled() {
				data["reason"] = "test cancelled"
			} else if len(lat) == 0 {
				if up {
					data["reason"] = "all probes failed"
				} else {
					data["reason"] = "port never came up"
				}
			}
			mu.Lock()
			results[sv.Name] = data
			mu.Unlock()
			inst.Status = "online"
			inst.MedianMS, inst.LossPct = median, loss
			if len(lat) == 0 {
				inst.Status = "dead"
			}
		}(sv)
	}
	wg.Wait()
	if m.cancelled() {
		m.setProgress("test cancelled — previous results kept")
		for n, i := range m.instances {
			if i.Mode == "test" {
				m.stopInstance(n)
			}
		}
		return
	}
	// Phase 3 — speed test for finalists
	ranked := []string{}
	for n, r := range results {
		if r["alive"] == true {
			ranked = append(ranked, n)
		}
	}
	sort.Slice(ranked, func(a, b int) bool {
		la, _ := results[ranked[a]]["loss_pct"].(float64)
		lb, _ := results[ranked[b]]["loss_pct"].(float64)
		ma, _ := results[ranked[a]]["median_ms"].(float64)
		mb, _ := results[ranked[b]]["median_ms"].(float64)
		if la != lb {
			return la < lb
		}
		return ma < mb
	})
	dlKB := int(toInt(s["download_kb"], float64(200)))
	finalists := ranked
	if len(finalists) > 3 {
		finalists = finalists[:3]
	}
	for _, n := range finalists {
		inst := m.instances[n]
		if inst == nil {
			continue
		}
		m.setProgress(fmt.Sprintf("phase 3: speed test %s", n))
		ok, got, secs := DownloadViaSocks(inst.Port, "speed.cloudflare.com",
			fmt.Sprintf("/__down?bytes=%d", dlKB*1024), dlKB*1024, 40*time.Second)
		if ok && secs > 0 {
			results[n]["speed_bps"] = float64(got) / secs
			inst.SpeedBPS = results[n]["speed_bps"].(float64)
		}
	}
	for n, i := range m.instances {
		if i.Mode == "test" {
			m.stopInstance(n)
		}
	}
	m.mu.Lock()
	m.results = results
	m.lastTest = float64(time.Now().Unix())
	m.mu.Unlock()
	SaveResults(m.Data, results)
	m.setProgress(fmt.Sprintf("done — %d/%d servers alive", len(ranked), len(servers)))
}

func (m *Manager) setProgress(p string) {
	m.mu.Lock()
	m.progress = p
	m.mu.Unlock()
}

func (m *Manager) sharedResolvers() string {
	for _, c := range []string{
		filepath.Join(filepath.Dir(m.Profiles), "resolvers.txt"),
		filepath.Join(m.Data, "resolvers.txt"),
	} {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// ---------------------------------------------------------------- connect
func (m *Manager) Connect(mode string, count int) (bool, string) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return false, ErrBusy.Error()
	}
	all := ListServers(m.Profiles, m.Data)
	for _, sv := range all {
		if m.resolveBinary(&sv) == "" {
			m.mu.Unlock()
			return false, "engine binary missing for: " + sv.Name
		}
	}
	m.busy = true
	m.mu.Unlock()
	go m.runConnect(mode, count, all)
	return true, "connecting"
}

func (m *Manager) runConnect(mode string, count int, all []Server) {
	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
	}()
	s := LoadSettings(m.Data)
	picks := m.rank(all, mode, count)
	started := []*Instance{}
	nextPort := int(toInt(s["port_base"], float64(18100)))
	taken := map[int]bool{}
	for _, sv := range picks {
		inst := &Instance{Name: sv.Name, Mode: "run", Status: "starting", startedAt: time.Now()}
		for taken[nextPort] {
			nextPort++
		}
		inst.Port = nextPort
		taken[nextPort] = true
		m.mu.Lock()
		m.instances[sv.Name] = inst
		ok := m.launch(&sv, inst)
		m.mu.Unlock()
		if !ok {
			inst.Status = "dead"
			continue
		}
		if m.waitPort(inst, time.Duration(toInt(s["test_instance_wait_s"], float64(75)))*time.Second) {
			inst.Status = "online"
		} else {
			inst.Status = "unhealthy"
		}
		started = append(started, inst)
	}
	online := 0
	for _, i := range started {
		if i.Status == "online" {
			online++
		}
	}
	if online == 0 {
		m.mu.Lock()
		m.detail = "no instance came online — check logs"
		m.mu.Unlock()
		return
	}
	m.mu.Lock()
	m.mode = mode
	bind := toString2(s["balancer_bind"], "127.0.0.1")
	bport := int(toInt(s["balancer_port"], float64(1080)))
	m.detail = fmt.Sprintf("%d instance(s) up — balancer on %s:%d", online, bind, bport)
	m.balancer = NewBalancer(bind, bport, m,
		toString2(s["socks_user"], ""), toString2(s["socks_pass"], ""))
	m.mu.Unlock()
	m.balancer.Start()
	m.monOnce.Do(func() { go m.monitor() })
}

// rank orders servers by cached results (alive first, low loss, low latency).
func (m *Manager) rank(all []Server, mode string, count int) []Server {
	m.mu.Lock()
	res := m.results
	m.mu.Unlock()
	score := func(sv Server) (float64, float64, float64) {
		r := res[sv.Name]
		if r == nil || r["alive"] != true {
			return 1, 1e9, 1e9
		}
		loss, _ := r["loss_pct"].(float64)
		med, _ := r["median_ms"].(float64)
		return 0, loss, med
	}
	out := append([]Server{}, all...)
	sort.Slice(out, func(i, j int) bool {
		a0, a1, a2 := score(out[i])
		b0, b1, b2 := score(out[j])
		if a0 != b0 {
			return a0 < b0
		}
		if a1 != b1 {
			return a1 < b1
		}
		return a2 < b2
	})
	aliveOnly := []Server{}
	for _, sv := range out {
		if r := res[sv.Name]; r != nil && r["alive"] == true {
			aliveOnly = append(aliveOnly, sv)
		}
	}
	if mode == "best" {
		if len(aliveOnly) > 0 {
			return aliveOnly[:1]
		}
		if len(out) > 0 {
			return out[:1]
		}
		return nil
	}
	if len(aliveOnly) > 0 {
		if len(aliveOnly) > count {
			aliveOnly = aliveOnly[:count]
		}
		return aliveOnly
	}
	if len(out) > count {
		out = out[:count]
	}
	return out
}

// ---------------------------------------------------------------- monitor
func (m *Manager) monitor() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.monStop:
			return
		case <-t.C:
		}
		s := LoadSettings(m.Data)
		m.mu.Lock()
		insts := map[string]*Instance{}
		for n, i := range m.instances {
			if i.Mode == "run" {
				insts[n] = i
			}
		}
		m.mu.Unlock()
		if len(insts) == 0 {
			continue
		}
		for _, inst := range insts {
			ok, ms := ProbeViaSocks(inst.Port, "cp.cloudflare.com", "/generate_204",
				time.Duration(toInt(s["probe_timeout_s"], float64(8)))*time.Second)
			if ok {
				inst.losses = append(inst.losses, 0)
				inst.latencies = append(inst.latencies, ms)
				if inst.Status != "online" {
					inst.Status = "online"
				}
			} else {
				inst.losses = append(inst.losses, 1)
				recent := inst.losses
				if len(recent) > 3 {
					recent = recent[len(recent)-3:]
				}
				sum := 0
				for _, v := range recent {
					sum += v
				}
				if len(recent) >= 3 && sum >= 3 {
					inst.Status = "dead"
				} else if len(recent) >= 2 && sum >= 2 {
					inst.Status = "unhealthy"
				}
			}
			if len(inst.latencies) > 20 {
				inst.latencies = inst.latencies[len(inst.latencies)-20:]
			}
			if len(inst.losses) > 20 {
				inst.losses = inst.losses[len(inst.losses)-20:]
			}
		}
		if s["auto_restart"] == true {
			for n, inst := range insts {
				if inst.Status == "dead" && inst.Restarts < int(toInt(s["auto_restart_max"], float64(3))) {
					m.restartInstance(n, inst)
				}
			}
		}
	}
}

func (m *Manager) restartInstance(name string, old *Instance) {
	sv := GetServer(m.Profiles, m.Data, name)
	if sv == nil {
		return
	}
	m.mu.Lock()
	m.stopInstance(name)
	inst := &Instance{Name: name, Port: old.Port, Mode: "run", Status: "starting",
		Restarts: old.Restarts + 1, startedAt: time.Now()}
	m.instances[name] = inst
	ok := m.launch(sv, inst)
	m.mu.Unlock()
	if ok && m.waitPort(inst, 75*time.Second) {
		inst.Status = "online"
	} else {
		inst.Status = "unhealthy"
	}
}

// Shutdown stops everything (called on app exit).
func (m *Manager) Shutdown() {
	m.monOnce.Do(func() { close(m.monStop) })
	m.StopAll()
}

// ---------------------------------------------------------------- helpers
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func platformTag() string { return "windows-amd64" } // Phase 0: Windows-first
func exeExt() string      { return ".exe" }

var _ = json.Marshal // keep for future use
