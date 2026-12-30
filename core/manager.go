package core

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Instance is one running client process (test or run mode).
//
// Every field is guarded by Manager.mu. Readers outside the lock work on a copy
// (see Manager.State).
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

	proc      *exec.Cmd
	latencies []float64
	losses    []int
	startedAt time.Time
	kill      func()
	done      chan struct{}
}

// Manager runs the engine instances, the smart test and the single-port balancer.
type Manager struct {
	mu         sync.Mutex // guards every field below and every Instance
	Profiles   string     // profiles dir
	Data       string     // data dir (results/settings/templates)
	EnginesDir string     // optional override dir (DNSFORGE_ENGINES_DIR also works)

	busy            bool
	mode            string // idle | testing | connecting | best | multi
	detail          string
	progress        string
	progressPercent int
	testing         map[string]bool // servers whose tunnel probe is running now
	cancel          chan struct{}   // of the running operation; closed by StopAll
	results         map[string]map[string]any
	lastTest        float64
	instances       map[string]*Instance
	balancer        *Balancer
	monStop         chan struct{}
	monMu           sync.Mutex
	monStarted      bool
	monClosing      bool
	monWG           sync.WaitGroup
	opWG            sync.WaitGroup
	restartWG       sync.WaitGroup
	closing         bool
	deleting        bool
	stopping        bool
}

const (
	msgCancelled = "test cancelled — previous results kept"
	msgStopping  = "stopping…"
)

func NewManager(profilesDir, dataDir string) *Manager {
	results, resultsErr := LoadResultsChecked(dataDir)
	lastTest := float64(0)
	for _, result := range results {
		if ts, ok := result["tested_at"].(float64); ok && ts > lastTest {
			lastTest = ts
		}
	}
	manager := &Manager{
		Profiles: profilesDir, Data: dataDir,
		mode: "idle", results: results, lastTest: lastTest,
		instances: map[string]*Instance{},
		cancel:    make(chan struct{}),
		monStop:   make(chan struct{}),
	}
	if resultsErr != nil {
		manager.detail = "results load failed: " + resultsErr.Error()
	}
	return manager
}

// ---------------------------------------------------------------- state
type State struct {
	Mode            string                    `json:"mode"`
	Detail          string                    `json:"mode_detail"`
	Busy            bool                      `json:"busy"`
	Progress        string                    `json:"test_progress"`
	ProgressPercent int                       `json:"test_progress_percent"`
	TestingServers  []string                  `json:"testing_servers"`
	LastTest        float64                   `json:"last_test_ts"`
	Servers         []Server                  `json:"servers"`
	Instances       []*Instance               `json:"instances"`
	Balancer        BalancerState             `json:"balancer"`
	Settings        map[string]any            `json:"settings"`
	Results         map[string]map[string]any `json:"results"`
	Engines         map[string]EngineView     `json:"engines"`
	Version         string                    `json:"version"`
}

var Version = "0.1.1"

// State is a snapshot for the UI. The lock is held only while copying
// in-memory state; disk reads happen after it is released.
func (m *Manager) State() State {
	m.mu.Lock()
	insts := make([]*Instance, 0, len(m.instances))
	for _, i := range m.instances {
		cp := *i
		insts = append(insts, &cp)
	}
	st := State{
		Mode: m.mode, Detail: m.detail, Busy: m.busy,
		Progress: m.progress, ProgressPercent: m.progressPercent, LastTest: m.lastTest,
		Results: m.results, Version: Version,
	}
	for name, on := range m.testing {
		if on {
			st.TestingServers = append(st.TestingServers, name)
		}
	}
	sort.Strings(st.TestingServers)
	if m.balancer != nil {
		st.Balancer = m.balancer.State()
		// the healthy set is derived from the instances, not from traffic
		st.Balancer.Healthy = []string{}
		for _, i := range insts {
			if i.Mode == "run" && i.Status == "online" {
				st.Balancer.Healthy = append(st.Balancer.Healthy, i.Name)
			}
		}
		sort.Strings(st.Balancer.Healthy)
	}
	m.mu.Unlock()

	sort.Slice(insts, func(a, b int) bool { return insts[a].Name < insts[b].Name })
	st.Instances = insts
	st.Servers = ListServers(m.Profiles, m.Data)
	st.Settings = LoadSettings(m.Data)
	st.Engines = m.engineInfo()
	return st
}

// EngineView is an engine preset plus where it will run from (see engineBinary).
type EngineView struct {
	Engine
	Source        string `json:"source"`         // custom | embedded | dev | missing
	CustomMissing bool   `json:"custom_missing"` // a saved custom path no longer exists
}

func (m *Manager) engineInfo() map[string]EngineView {
	out := map[string]EngineView{}
	for k, e := range LoadEngines(m.Data) {
		_, src, missing := m.engineBinary(k, false)
		out[k] = EngineView{Engine: e, Source: src, CustomMissing: missing}
	}
	return out
}

// ---------------------------------------------------------------- launch

// engineBinary returns the file to run for an engine and where it comes from:
//
//  1. the path saved in the Engines setting, if that file exists
//  2. the override dirs (DNSFORGE_ENGINES_DIR, EnginesDir)
//  3. the copy embedded in DNSForge.exe (extracted to the user cache when extract is true)
//  4. clients/ next to the exe or in the working dir (development builds)
//
// customMissing reports that a saved path exists but its file is gone.
func (m *Manager) engineBinary(engine string, extract bool) (path, source string, customMissing bool) {
	name := engine + "-client-" + platformTag() + exeExt()
	if e, ok := LoadEngines(m.Data)[engine]; ok && e.Binary != "" {
		if fileExists(e.Binary) {
			return e.Binary, "custom", false
		}
		customMissing = true
	}
	for _, base := range m.overrideEngineDirs() {
		if cand := filepath.Join(base, name); fileExists(cand) {
			return cand, "custom", customMissing
		}
	}
	if embeddedHas(name) {
		if !extract {
			return "", "embedded", customMissing
		}
		if p, ok := extractEmbeddedEngine(name); ok {
			return p, "embedded", customMissing
		}
		return "", "embedded", customMissing // embedded but extraction failed
	}
	for _, base := range m.devEngineDirs() {
		if cand := filepath.Join(base, name); fileExists(cand) {
			return cand, "dev", customMissing
		}
	}
	return "", "missing", customMissing
}

func (m *Manager) resolveBinary(sv *Server) string {
	p, _, _ := m.engineBinary(sv.Engine, true)
	return p
}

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

// devEngineDirs are used only when the engine is not embedded.
func (m *Manager) devEngineDirs() []string {
	out := []string{}
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), "clients"))
	}
	return append(out, "clients")
}

// launch starts the engine process. The caller holds m.mu.
type launchedProcess struct {
	cmd        *exec.Cmd
	done       chan struct{}
	kill       func()
	logFile    *os.File
	releaseJob func()
}

// launch is called with m.mu held; it releases the lock for disk and process I/O.
func (m *Manager) launch(sv *Server, inst *Instance) bool {
	m.mu.Unlock()
	process, launchErr := m.launchUnlocked(sv, inst)
	m.mu.Lock()
	if launchErr != "" {
		if m.instances[inst.Name] == inst {
			inst.LastError = launchErr
		}
		return false
	}
	if isClosed(m.cancel) || m.stopping || m.closing || m.deleting || m.instances[inst.Name] != inst {
		m.mu.Unlock()
		process.kill()
		_ = process.cmd.Wait()
		_ = process.logFile.Close()
		close(process.done)
		m.mu.Lock()
		return false
	}
	inst.proc = process.cmd
	inst.done = process.done
	inst.kill = process.kill
	go func() {
		waitErr := process.cmd.Wait()
		if process.releaseJob != nil {
			process.releaseJob()
		}
		_ = process.logFile.Close()
		close(process.done)
		m.mu.Lock()
		if m.instances[inst.Name] == inst && inst.Status != "stopped" {
			inst.Status = "dead"
			if waitErr != nil {
				inst.LastError = "engine exited: " + waitErr.Error()
			} else {
				inst.LastError = "engine exited unexpectedly"
			}
		}
		m.mu.Unlock()
	}()
	return true
}

func (m *Manager) launchUnlocked(sv *Server, inst *Instance) (*launchedProcess, string) {
	bin, _, _ := m.engineBinary(sv.Engine, true)
	if bin == "" {
		return nil, "engine not found: not embedded in this build and no valid Engines path"
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(inst.Port))
	if err := ensureLocalPortAvailable(inst.Port); err != nil {
		return nil, fmt.Sprintf("local port %s is already in use: %v", addr, err)
	}
	runDir := filepath.Join(sv.Dir, "run")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return nil, "create run directory: " + err.Error()
	}
	cfgRaw, err := os.ReadFile(sv.ConfigPath)
	if err != nil {
		return nil, "read profile config: " + err.Error()
	}
	overrides := map[string]any{"LISTEN_PORT": inst.Port, "LISTEN_IP": "127.0.0.1", "SOCKS5_AUTH": false}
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
	patchedConfig, patchErr := TOMLPatchChecked(string(cfgRaw), overrides)
	if patchErr != nil {
		return nil, "patch runtime config: " + patchErr.Error()
	}
	if err := atomicWriteFile(runCfg, []byte(patchedConfig), 0o600); err != nil {
		return nil, "write runtime config: " + err.Error()
	}
	res := sv.ResolversFile
	if sv.ResolverSet != "" && !fileExists(res) {
		return nil, "selected resolver set is missing: " + sv.ResolverSet
	}
	if res == "" {
		if shared := filepath.Join(m.Data, "..", "resolvers.txt"); fileExists(shared) {
			res = shared
		} else if shared := filepath.Join(filepath.Dir(m.Profiles), "resolvers.txt"); fileExists(shared) {
			res = shared
		}
	}
	eng := LoadEngines(m.Data)[sv.Engine]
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
	clientLogPath := filepath.Join(runDir, "client.log")
	rotateLog(clientLogPath, 5<<20, 3)
	clientLog, err := os.OpenFile(clientLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, "open client log: " + err.Error()
	}
	_ = clientLog.Close()
	logPath := filepath.Join(runDir, "launcher.log")
	rotateLog(logPath, 5<<20, 3)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, "open launcher log: " + err.Error()
	}
	m.mu.Lock()
	cancelled := m.stopping || m.closing || m.deleting || isClosed(m.cancel) || m.instances[inst.Name] != inst
	m.mu.Unlock()
	if cancelled {
		_ = logFile.Close()
		return nil, "launch cancelled"
	}
	cmd := exec.Command(bin, args...)
	configureChildProcess(cmd)
	cmd.Dir = runDir
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, "launch failed: " + err.Error()
	}
	releaseJob, err := attachChildProcess(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = logFile.Close()
		return nil, "attach engine process to job object: " + err.Error()
	}
	process := &launchedProcess{cmd: cmd, done: make(chan struct{}), logFile: logFile, releaseJob: releaseJob}
	process.kill = func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		if releaseJob != nil {
			releaseJob()
		}
	}
	return process, ""
}

// findFreeLocalPortExcept is findFreeLocalPort that never returns a port listed in skip.
// Engine ports are allocated from port_base; the balancer port must be excluded so an
// engine can never take the port the balancer is about to bind.
func findFreeLocalPortExcept(start, attempts int, skip ...int) (int, error) {
	if attempts < 1 {
		attempts = 1
	}
	for port, checked := start, 0; port <= 65535 && checked < attempts; port, checked = port+1, checked+1 {
		if slices.Contains(skip, port) {
			continue
		}
		if err := ensureLocalPortAvailable(port); err == nil {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free local port found from %d after %d attempts", start, attempts)
}

func ensureLocalPortAvailable(port int) error {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return ln.Close()
}

func rotateLog(path string, maxBytes int64, backups int) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < maxBytes || backups < 1 {
		return
	}
	oldest := fmt.Sprintf("%s.%d", path, backups)
	_ = os.Remove(oldest)
	for i := backups - 1; i >= 1; i-- {
		from, to := fmt.Sprintf("%s.%d", path, i), fmt.Sprintf("%s.%d", path, i+1)
		if fileExists(from) {
			_ = os.Remove(to)
			_ = os.Rename(from, to)
		}
	}
	_ = os.Remove(path + ".1")
	_ = os.Rename(path, path+".1")
}

// waitPort polls until the local port accepts connections, the timeout passes,
// or cancel is closed. A nil cancel never fires.
func waitPort(port int, timeout time.Duration, cancel <-chan struct{}) bool {
	return waitPortOrExit(port, timeout, cancel, nil)
}

func waitPortOrExit(port int, timeout time.Duration, cancel, done <-chan struct{}) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if isClosed(cancel) || isClosed(done) {
			return false
		}
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 600*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		select {
		case <-cancel:
			return false
		case <-done:
			return false
		case <-time.After(400 * time.Millisecond):
		}
	}
	return false
}

func waitPortProgress(port int, timeout time.Duration, cancel <-chan struct{}, progress func(time.Duration)) bool {
	return waitPortProgressOrExit(port, timeout, cancel, nil, progress)
}

func waitPortProgressOrExit(port int, timeout time.Duration, cancel, done <-chan struct{}, progress func(time.Duration)) bool {
	started := time.Now()
	deadline := started.Add(timeout)
	lastUpdate := time.Time{}
	for time.Now().Before(deadline) {
		if isClosed(cancel) || isClosed(done) {
			return false
		}
		if progress != nil && time.Since(lastUpdate) >= time.Second {
			progress(time.Since(started))
			lastUpdate = time.Now()
		}
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 600*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		select {
		case <-cancel:
			return false
		case <-done:
			return false
		case <-time.After(400 * time.Millisecond):
		}
	}
	return false
}

func isClosed(ch <-chan struct{}) bool {
	if ch == nil {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// stopInstance kills one instance. The caller holds m.mu.
func (m *Manager) stopInstance(name string) {
	inst, ok := m.instances[name]
	if !ok {
		return
	}
	if inst.kill != nil {
		inst.kill()
	}
	if inst.done != nil {
		select {
		case <-inst.done:
		case <-time.After(3 * time.Second):
		}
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

func (m *Manager) CanCreateProfile() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.busy && !m.deleting && !m.closing && !m.stopping
}

func (m *Manager) CanModifyServer(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy || m.deleting || m.closing || m.stopping {
		return false
	}
	return m.instances[name] == nil
}

func (m *Manager) BeginDeleteServer(name string) bool {
	m.mu.Lock()
	if m.busy || m.deleting || m.closing || m.stopping {
		m.mu.Unlock()
		return false
	}
	m.deleting = true
	m.stopInstance(name)
	m.mu.Unlock()
	m.restartWG.Wait()
	return true
}

func (m *Manager) EndDelete() {
	m.mu.Lock()
	m.deleting = false
	m.mu.Unlock()
}

// stopRunLocked stops the connected instances and the balancer. The caller holds m.mu.
func (m *Manager) stopRunLocked() {
	for n, i := range m.instances {
		if i.Mode == "run" {
			m.stopInstance(n)
		}
	}
	if m.balancer != nil {
		m.balancer.Stop()
		m.balancer = nil
	}
}

// StopAll cancels the running operation (test or connect), kills every instance
// and stops the balancer. It reports whether an operation was running. The
// operation ends on its own shortly after; the UI sees it as idle then.
func (m *Manager) StopAll() bool {
	m.mu.Lock()
	running := m.busy
	m.stopping = true
	if m.cancel != nil {
		select {
		case <-m.cancel:
		default:
			close(m.cancel)
		}
	}
	for n := range m.instances {
		m.stopInstance(n)
	}
	if m.balancer != nil {
		m.balancer.Stop()
		m.balancer = nil
	}
	if running {
		m.detail = msgStopping
	} else {
		m.mode, m.detail = "idle", "stopped"
	}
	m.mu.Unlock()
	m.opWG.Wait()
	m.restartWG.Wait()
	m.mu.Lock()
	m.busy = false
	m.mode = "idle"
	if m.detail == msgStopping {
		m.detail = "stopped"
	}
	m.stopping = false
	m.mu.Unlock()
	return running
}

// finishOp is deferred by every operation. It frees the busy flag and returns the
// mode to idle, unless a newer mode was already set (for example "best" after a connect).
func (m *Manager) finishOp(mode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.busy = false
	if m.mode == mode {
		m.mode = "idle"
	}
	if m.detail == msgStopping {
		m.detail = ""
	}
}

// ---------------------------------------------------------------- funnel test

// StartTest runs the smart test over all servers (or only the named ones).
func (m *Manager) StartTest(only []string) (bool, string) {
	m.mu.Lock()
	if m.closing || m.deleting || m.stopping {
		m.mu.Unlock()
		return false, "manager is shutting down or deleting profiles"
	}
	if m.busy {
		m.mu.Unlock()
		return false, ErrBusy.Error()
	}
	for _, inst := range m.instances {
		if inst.Mode == "run" && inst.Status != "stopped" {
			m.mu.Unlock()
			return false, "disconnect active tunnels before running Smart Test"
		}
	}
	m.busy = true
	m.mode, m.detail, m.progress, m.progressPercent = "testing", "smart test", "", 0
	m.testing = map[string]bool{}
	m.cancel = make(chan struct{})
	cancel := m.cancel
	m.opWG.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.opWG.Done()
		m.runFunnel(only, cancel)
	}()
	return true, "started"
}

// mergeTestResults returns the stored results with the freshly tested ones applied.
// Servers that were not tested in this run keep their previous result; results for
// servers that no longer exist (known[name] == false) are dropped.
func mergeTestResults(prev, fresh map[string]map[string]any, known map[string]bool) map[string]map[string]any {
	out := map[string]map[string]any{}
	for name, r := range prev {
		if known[name] {
			out[name] = r
		}
	}
	for name, r := range fresh {
		out[name] = r
	}
	return out
}

func (m *Manager) runFunnel(only []string, cancel chan struct{}) {
	defer m.finishOp("testing")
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
	phase1Lines := map[string][]string{}
	phase1Total := 0
	resolverTotals := map[string]int{}
	for _, sv := range servers {
		src := sv.ResolversFile
		if src == "" {
			src = m.sharedResolvers()
		}
		if src != "" {
			phase1Lines[sv.Name] = readNonEmptyLines(src)
		}
		resolverTotals[sv.Name] = len(phase1Lines[sv.Name])
		phase1Total += resolverTotals[sv.Name]
	}
	m.setProgressPercent("phase 1: resolver prefilter", 0)
	alive := map[string][]string{}
	var aliveMu sync.Mutex
	var phase1Mu sync.Mutex
	phase1Done := 0
	concurrency := int(toInt(s["test_concurrency"], float64(3)))
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 16 {
		concurrency = 16
	}
	type resolverJob struct{ server, line string }
	jobs := make(chan resolverJob)
	var resolverWG sync.WaitGroup
	for worker := 0; worker < concurrency; worker++ {
		resolverWG.Add(1)
		go func() {
			defer resolverWG.Done()
			for job := range jobs {
				if isClosed(cancel) {
					continue
				}
				if ip, port, valid := ParseResolverEntry(job.line); valid && DNSAlive(ip, port, "www.google.com", 2500*time.Millisecond) {
					aliveMu.Lock()
					alive[job.server] = append(alive[job.server], job.line)
					aliveMu.Unlock()
				}
				phase1Mu.Lock()
				phase1Done++
				done := phase1Done
				phase1Mu.Unlock()
				pct := 20
				if phase1Total > 0 {
					pct = done * 20 / phase1Total
				}
				m.setProgressPercent(fmt.Sprintf("phase 1: %d/%d resolvers checked", done, phase1Total), pct)
			}
		}()
	}
	cancelled := false
	for _, sv := range servers {
		for _, line := range phase1Lines[sv.Name] {
			select {
			case jobs <- resolverJob{server: sv.Name, line: line}:
			case <-cancel:
				cancelled = true
			}
			if cancelled {
				break
			}
		}
		if cancelled {
			break
		}
	}
	close(jobs)
	resolverWG.Wait()
	if isClosed(cancel) {
		m.setProgress(msgCancelled)
		return
	}
	for _, sv := range servers {
		m.setProgress(fmt.Sprintf("phase 1: %s — %d/%d resolvers alive", sv.Name, len(alive[sv.Name]), resolverTotals[sv.Name]))
	}
	if phase1Total == 0 {
		m.setProgressPercent("phase 1: no resolver prefilter configured", 20)
	}
	// Phase 2 — one light instance per server
	m.setProgressPercent("phase 2: tunnel probe per server", 20)
	results := map[string]map[string]any{}
	var resMu sync.Mutex
	var phase2Mu sync.Mutex
	phase2Done := 0
	var wg sync.WaitGroup
	conc := int(toInt(s["test_concurrency"], float64(3)))
	if conc < 1 {
		conc = 1
	}
	sem := make(chan struct{}, conc)
	nProbes := int(toInt(s["probes"], float64(5)))
	if nProbes < 1 {
		nProbes = 1
	}
	waitFor := time.Duration(toInt(s["test_instance_wait_s"], float64(75))) * time.Second
	nextPort := int(toInt(s["port_base"], float64(18100))) + 500
	reservedBalancerPort := int(toInt(s["balancer_port"], float64(1080)))

	for _, sv := range servers {
		if isClosed(cancel) {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(sv Server) {
			defer wg.Done()
			defer func() { <-sem }()
			m.setTesting(sv.Name, true)
			defer m.setTesting(sv.Name, false)
			defer func() {
				phase2Mu.Lock()
				phase2Done++
				done := phase2Done
				phase2Mu.Unlock()
				m.setProgressPercent(fmt.Sprintf("phase 2: %d/%d servers tested", done, len(servers)), 20+65*done/len(servers))
			}()
			inst := &Instance{Name: sv.Name, Mode: "test", Status: "starting", startedAt: time.Now()}
			m.mu.Lock()
			if isClosed(cancel) {
				m.mu.Unlock()
				return
			}
			port, portErr := findFreeLocalPortExcept(nextPort, 256, reservedBalancerPort)
			if portErr != nil {
				m.mu.Unlock()
				resMu.Lock()
				results[sv.Name] = map[string]any{"alive": false, "reason": portErr.Error(), "resolvers_alive": len(alive[sv.Name]), "resolvers_total": resolverTotals[sv.Name]}
				resMu.Unlock()
				return
			}
			inst.Port = port
			nextPort = port + 1
			m.instances[sv.Name] = inst
			ok := m.launch(&sv, inst)
			if !ok {
				inst.Status = "dead"
			}
			lastErr := inst.LastError
			m.mu.Unlock()
			if !ok {
				resMu.Lock()
				results[sv.Name] = map[string]any{"alive": false, "reason": lastErr, "resolvers_alive": len(alive[sv.Name]), "resolvers_total": resolverTotals[sv.Name]}
				resMu.Unlock()
				m.mu.Lock()
				m.stopInstance(sv.Name)
				m.mu.Unlock()
				return
			}

			up := waitPortProgressOrExit(inst.Port, waitFor, cancel, inst.done, func(elapsed time.Duration) {
				m.setProgress(fmt.Sprintf("phase 2: %s — waiting for tunnel (%ds)", sv.Name, int(elapsed.Seconds())))
			})
			lat := []float64{}
			fails := 0
			if up && !isClosed(cancel) {
				m.mu.Lock()
				inst.Status = "online"
				m.mu.Unlock()
				for i := 0; i < nProbes && !isClosed(cancel); i++ {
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
			cancelledNow := isClosed(cancel)
			data := map[string]any{
				"alive":     len(lat) > 0 && !cancelledNow,
				"latencies": lat, "median_ms": median, "loss_pct": loss,
				"resolvers_alive": len(alive[sv.Name]), "resolvers_total": resolverTotals[sv.Name],
			}
			if cancelledNow {
				data["reason"] = "test cancelled"
			} else if len(lat) == 0 {
				if up {
					data["reason"] = "all probes failed"
				} else {
					data["reason"] = "port never came up"
				}
			}
			resMu.Lock()
			results[sv.Name] = data
			resMu.Unlock()

			m.mu.Lock()
			inst.Status = "online"
			inst.MedianMS, inst.LossPct = median, loss
			if len(lat) == 0 {
				inst.Status = "dead"
			}
			m.mu.Unlock()
		}(sv)
	}
	wg.Wait()
	if isClosed(cancel) {
		m.stopTestInstances()
		m.setProgress(msgCancelled)
		return
	}

	// Phase 3 — speed test for finalists
	m.setProgressPercent("phase 3: speed tests", 85)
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
	if dlKB < 1 {
		dlKB = 1
	}
	finalists := ranked
	if len(finalists) > 3 {
		finalists = finalists[:3]
	}
	for fi, n := range finalists {
		if isClosed(cancel) {
			break
		}
		m.mu.Lock()
		inst := m.instances[n]
		m.mu.Unlock()
		if inst == nil {
			continue
		}
		m.setProgress(fmt.Sprintf("phase 3: speed test %s", n))
		ok, got, secs := DownloadViaSocks(inst.Port, "speed.cloudflare.com",
			fmt.Sprintf("/__down?bytes=%d", dlKB*1024), dlKB*1024, 40*time.Second)
		if ok && secs > 0 {
			bps := float64(got) / secs
			results[n]["speed_bps"] = bps
			m.mu.Lock()
			inst.SpeedBPS = bps
			m.mu.Unlock()
		}
		if len(finalists) > 0 {
			m.setProgressPercent(fmt.Sprintf("phase 3: %d/%d speed tests complete", fi+1, len(finalists)), 85+15*(fi+1)/len(finalists))
		}
	}
	if isClosed(cancel) {
		m.stopTestInstances()
		m.setProgress(msgCancelled)
		return
	}
	m.stopTestInstances()
	testedAt := float64(time.Now().Unix())
	for _, result := range results {
		result["tested_at"] = testedAt
	}
	known := map[string]bool{}
	for _, sv := range ListServers(m.Profiles, m.Data) {
		known[sv.Name] = true
	}
	m.mu.Lock()
	merged := mergeTestResults(m.results, results, known)
	m.results = merged
	m.lastTest = testedAt
	m.mu.Unlock()
	saveErr := SaveResultsChecked(m.Data, merged)
	summary := fmt.Sprintf("done — %d/%d servers alive", len(ranked), len(servers))
	if saveErr != nil {
		summary += " — results save failed: " + saveErr.Error()
	}
	if len(ranked) == 0 {
		for _, sv := range servers {
			if r, _ := results[sv.Name]["reason"].(string); r != "" {
				summary += " — " + sv.Name + ": " + r
				break
			}
		}
	}
	m.setProgressPercent(summary, 100)
}

// stopTestInstances removes the test-mode instances.
func (m *Manager) stopTestInstances() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for n, i := range m.instances {
		if i.Mode == "test" {
			m.stopInstance(n)
		}
	}
}

// setTesting marks a server whose tunnel probe is running, so the UI can show it.
func (m *Manager) setTesting(name string, on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.testing == nil {
		m.testing = map[string]bool{}
	}
	if on {
		m.testing[name] = true
	} else {
		delete(m.testing, name)
	}
}

func (m *Manager) setProgress(p string) {
	m.mu.Lock()
	m.progress = p
	m.mu.Unlock()
}

func (m *Manager) setProgressPercent(p string, percent int) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	m.mu.Lock()
	if percent >= m.progressPercent {
		m.progressPercent = percent
		m.progress = p
	}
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

// Connect starts the best or the N best servers and the balancer. Any earlier
// connection is stopped first.
func (m *Manager) Connect(mode string, count int) (bool, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing || m.deleting || m.stopping {
		return false, "manager is shutting down, stopping or deleting profiles"
	}
	if m.busy {
		return false, ErrBusy.Error()
	}
	all := ListServers(m.Profiles, m.Data)
	if len(all) == 0 {
		return false, "no servers"
	}
	m.stopRunLocked()
	m.busy = true
	m.mode, m.detail = "connecting", ""
	m.cancel = make(chan struct{})
	cancel := m.cancel
	m.opWG.Add(1)
	go func() {
		defer m.opWG.Done()
		m.runConnect(mode, count, all, cancel)
	}()
	return true, "connecting"
}

func (m *Manager) runConnect(mode string, count int, all []Server, cancel chan struct{}) {
	defer m.finishOp("connecting")
	s := LoadSettings(m.Data)
	waitFor := time.Duration(toInt(s["test_instance_wait_s"], float64(75))) * time.Second
	picks := m.rank(all)
	target := count
	if mode == "best" {
		target = 1
	}
	if target < 1 {
		target = 1
	}

	nextPort := int(toInt(s["port_base"], float64(18100)))
	reservedBalancerPort := int(toInt(s["balancer_port"], float64(1080)))
	attempted := map[string]bool{}
	startOne := func(sv Server) (*Instance, bool) {
		inst := &Instance{Name: sv.Name, Mode: "run", Status: "starting", startedAt: time.Now()}
		m.mu.Lock()
		if isClosed(cancel) {
			m.mu.Unlock()
			return nil, false
		}
		port, portErr := findFreeLocalPortExcept(nextPort, 256, reservedBalancerPort)
		if portErr != nil {
			inst.LastError = portErr.Error()
			inst.Status = "failed"
			m.mu.Unlock()
			return inst, false
		}
		inst.Port = port
		nextPort = port + 1
		attempted[sv.Name] = true
		m.instances[sv.Name] = inst
		ok := m.launch(&sv, inst)
		if !ok {
			inst.Status = "failed"
		}
		m.mu.Unlock()
		return inst, ok
	}
	waitOne := func(inst *Instance) bool {
		up := waitPortOrExit(inst.Port, waitFor, cancel, inst.done)
		m.mu.Lock()
		switch {
		case isClosed(cancel):
			inst.Status = "stopped"
			up = false
		// inst.proc.ProcessState is written by cmd.Wait on another goroutine without
		// m.mu; the done channel (closed after Wait) is the race-free exit signal.
		case inst.Status == "dead" || inst.Status == "failed" || isClosed(inst.done):
			inst.Status = "dead"
			up = false
		case up:
			inst.Status = "online"
		default:
			inst.Status = "unhealthy"
		}
		ready := up && inst.Status == "online"
		m.mu.Unlock()
		return ready
	}

	// Start the requested number of engines before waiting for any one of them.
	started := []*Instance{}
	for _, sv := range picks {
		if isClosed(cancel) || len(started) >= target {
			break
		}
		inst, ok := startOne(sv)
		if ok {
			started = append(started, inst)
		}
	}

	var wg sync.WaitGroup
	for _, inst := range started {
		wg.Add(1)
		go func(inst *Instance) {
			defer wg.Done()
			waitOne(inst)
		}(inst)
	}
	wg.Wait()
	if isClosed(cancel) {
		m.mu.Lock()
		m.stopRunLocked()
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	online := 0
	for _, inst := range started {
		if inst.Status == "online" {
			online++
		}
	}
	m.mu.Unlock()

	// If a selected engine failed to start, try the next ranked candidates.
	for _, sv := range picks {
		if online >= target || isClosed(cancel) {
			break
		}
		if attempted[sv.Name] {
			continue
		}
		inst, ok := startOne(sv)
		if ok && waitOne(inst) {
			online++
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if isClosed(cancel) {
		m.stopRunLocked()
		return
	}
	online = 0
	for _, inst := range m.instances {
		if inst.Mode == "run" && inst.Status == "online" {
			online++
		}
	}
	if online == 0 {
		m.stopRunLocked()
		m.detail = "no instance came online — check logs"
		return
	}
	bind := toString2(s["balancer_bind"], "127.0.0.1")
	bport := int(toInt(s["balancer_port"], float64(1080)))
	user, pass := toString2(s["socks_user"], ""), toString2(s["socks_pass"], "")
	if bind != "127.0.0.1" && bind != "::1" && bind != "localhost" && (user == "" || pass == "") {
		m.stopRunLocked()
		m.detail = "LAN proxy sharing requires both SOCKS5 username and password"
		return
	}
	bal := NewBalancer(bind, bport, m, user, pass)
	if err := bal.Start(); err != nil {
		m.stopRunLocked()
		m.detail = fmt.Sprintf("balancer port %s:%d unavailable: %v", bind, bport, err)
		return
	}
	m.balancer = bal
	m.mode = mode
	m.detail = fmt.Sprintf("%d instance(s) up — balancer on %s:%d", online, bind, bport)
	m.startMonitor()
}

// rank orders servers by cached results (alive first, low loss, low latency).
func (m *Manager) rank(all []Server) []Server {
	m.mu.Lock()
	res := m.results
	m.mu.Unlock()
	score := func(sv Server) (float64, float64, float64) {
		r := res[sv.Name]
		testedAt, _ := r["tested_at"].(float64)
		if r == nil || r["alive"] != true || testedAt <= 0 || time.Since(time.Unix(int64(testedAt), 0)) > 15*time.Minute {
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
		if a2 != b2 {
			return a2 < b2
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ---------------------------------------------------------------- monitor

func (m *Manager) monitor() {
	for {
		s := LoadSettings(m.Data)
		wait := time.Duration(toInt(s["monitor_interval_s"], float64(5))) * time.Second
		if wait < time.Second {
			wait = time.Second
		}
		select {
		case <-m.monStop:
			return
		case <-time.After(wait):
		}
		m.mu.Lock()
		if m.deleting || m.closing || m.stopping {
			m.mu.Unlock()
			continue
		}
		insts := []*Instance{}
		for _, i := range m.instances {
			if i.Mode == "run" && (i.Status == "online" || i.Status == "unhealthy" || i.Status == "dead") {
				insts = append(insts, i)
			}
		}
		m.mu.Unlock()
		if len(insts) == 0 {
			continue
		}

		timeout := time.Duration(toInt(s["probe_timeout_s"], float64(8))) * time.Second
		concurrency := int(toInt(s["test_concurrency"], float64(3)))
		if concurrency < 1 {
			concurrency = 1
		}
		if concurrency > 16 {
			concurrency = 16
		}
		sem := make(chan struct{}, concurrency)
		var wg sync.WaitGroup
		for _, inst := range insts {
			select {
			case sem <- struct{}{}:
			case <-m.monStop:
				return
			}
			wg.Add(1)
			go func(inst *Instance) {
				defer wg.Done()
				defer func() { <-sem }()
				ok, ms := ProbeViaSocks(inst.Port, "cp.cloudflare.com", "/generate_204", timeout)
				m.mu.Lock()
				if m.instances[inst.Name] == inst {
					recordProbe(inst, ok, ms)
				}
				m.mu.Unlock()
			}(inst)
		}
		wg.Wait()
		if isClosed(m.monStop) {
			return
		}
		if s["auto_restart"] == true {
			maxRestarts := int(toInt(s["auto_restart_max"], float64(3)))
			for _, inst := range insts {
				m.mu.Lock()
				restart := !m.deleting && !m.closing && m.instances[inst.Name] == inst && inst.Status == "dead" && inst.Restarts < maxRestarts
				if restart {
					inst.Status = "restarting"
				}
				m.mu.Unlock()
				if restart {
					m.startRestart(inst.Name, inst)
				}
			}
		}
	}
}

func (m *Manager) startRestart(name string, old *Instance) {
	m.mu.Lock()
	if m.deleting || m.closing || m.stopping {
		m.mu.Unlock()
		return
	}
	m.monMu.Lock()
	if m.monClosing {
		m.monMu.Unlock()
		m.mu.Unlock()
		return
	}
	m.monWG.Add(1)
	m.restartWG.Add(1)
	m.monMu.Unlock()
	m.mu.Unlock()
	go func() {
		defer m.monWG.Done()
		defer m.restartWG.Done()
		m.restartInstance(name, old)
	}()
}

// recordProbe updates an instance after a health probe. The caller holds m.mu.
func recordProbe(inst *Instance, ok bool, ms float64) {
	if ok {
		inst.losses = append(inst.losses, 0)
		inst.latencies = append(inst.latencies, ms)
		inst.Status = "online"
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

func (m *Manager) restartInstance(name string, old *Instance) {
	sv := GetServer(m.Profiles, m.Data, name)
	if sv == nil {
		return
	}
	m.mu.Lock()
	if m.instances[name] != old || isClosed(m.monStop) {
		m.mu.Unlock()
		return
	}
	m.stopInstance(name)
	restarts := old.Restarts
	if time.Since(old.startedAt) >= 10*time.Minute {
		restarts = 0
	}
	inst := &Instance{Name: name, Port: old.Port, Mode: "run", Status: "starting",
		Restarts: restarts + 1, startedAt: time.Now()}
	m.instances[name] = inst
	ok := m.launch(sv, inst)
	if !ok {
		inst.Status = "unhealthy"
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	up := waitPortOrExit(inst.Port, 75*time.Second, m.monStop, inst.done)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.instances[name] != inst {
		return // stopped while it was starting
	}
	switch {
	case up:
		inst.Status = "online"
	case inst.Status != "dead":
		// keep "dead" if the engine exited while it was starting
		inst.Status = "unhealthy"
	}
}

func (m *Manager) startMonitor() {
	m.monMu.Lock()
	defer m.monMu.Unlock()
	if m.monClosing || m.monStarted {
		return
	}
	m.monStarted = true
	m.monWG.Add(1)
	go func() {
		defer m.monWG.Done()
		m.monitor()
	}()
}

// Shutdown stops everything (called on app exit).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closing = true
	m.mu.Unlock()
	m.monMu.Lock()
	if !m.monClosing {
		m.monClosing = true
		close(m.monStop)
	}
	m.monMu.Unlock()
	m.StopAll()
	m.opWG.Wait()
	m.monWG.Wait()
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

func platformTag() string { return runtime.GOOS + "-" + runtime.GOARCH }

func exeExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
