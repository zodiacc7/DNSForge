package core

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// buildFakeEngine compiles core/testdata/fakeengine: a SOCKS5 server that
// answers HTTP with 204, standing in for a real tunnel client.
func buildFakeEngine(t *testing.T) string {
	t.Helper()
	name := "fake-engine"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", out, "./testdata/fakeengine")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake engine: %v\n%s", err, b)
	}
	return out
}

func waitUntil(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// fixturePorts picks the engine port base and a separate balancer port for a test.
// Engines take up to 256 ports from port_base, so the balancer port must sit outside
// [base, base+256). Two freePort calls can land on overlapping ports (the balancer
// port is released before it is bound), so the pair is re-drawn until it is disjoint.
func fixturePorts(t *testing.T) (base, bport int) {
	t.Helper()
	for i := 0; i < 64; i++ {
		base = freePort(t)
		bport = freePort(t)
		if bport < base || bport >= base+256 {
			return base, bport
		}
	}
	t.Fatal("could not pick disjoint fixture ports")
	return 0, 0
}

func portOpen(p int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 300*time.Millisecond)
	if err == nil {
		c.Close()
	}
	return err == nil
}

// settingPort reads a port saved by the fixture (JSON numbers come back as float64).
func settingPort(t *testing.T, data, key string) int {
	t.Helper()
	switch v := LoadSettings(data)[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	t.Fatalf("setting %s is not a port", key)
	return 0
}

func newFakeProfiles(t *testing.T, names ...string) (profiles, data, bin string) {
	t.Helper()
	profiles, data = setup(t)
	base, bport := fixturePorts(t)
	SaveSettings(data, map[string]any{"port_base": base, "balancer_port": bport})
	bin = buildFakeEngine(t)
	SaveEngine(data, "masterdns", map[string]any{"binary": bin})
	for _, n := range names {
		if ok, msg := CreateServer(profiles, data, map[string]any{"name": n, "engine": "masterdns",
			"domains": n + ".test.com", "key": "k12345678", "method": 1}); !ok {
			t.Fatal(msg)
		}
	}
	return
}

// dumpOnFailure attaches the manager state and each server's launcher log to a
// failing test, so a platform-only failure can be diagnosed from CI output.
// Cleanups run last-in first-out: register the stop before calling this so the
// dump runs while the state is still populated, then the engines are stopped.
func dumpOnFailure(t *testing.T, m *Manager, profiles string, servers ...string) {
	t.Helper()
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		b, _ := json.MarshalIndent(m.State(), "", "  ")
		t.Logf("manager state:\n%s", b)
		for _, n := range servers {
			lg, err := os.ReadFile(filepath.Join(profiles, n, "run", "launcher.log"))
			if err != nil {
				t.Logf("%s launcher.log: %v", n, err)
				continue
			}
			if len(lg) > 4000 {
				lg = lg[len(lg)-4000:]
			}
			t.Logf("%s launcher.log tail:\n%s", n, lg)
		}
	})
}

// The smart test, connect, balancer traffic, reconnect and stop, end to end.
func TestEndToEndTestConnectStop(t *testing.T) {
	if testing.Short() {
		t.Skip("builds an engine and runs real sockets")
	}
	profiles, data, _ := newFakeProfiles(t, "s1", "s2")
	bport := settingPort(t, data, "balancer_port")
	SaveSettings(data, map[string]any{"probes": 2, "download_kb": 1,
		"test_instance_wait_s": 10, "monitor_interval_s": 1, "auto_restart": false})

	// a profile must not pin an engine binary any more
	sj, _ := os.ReadFile(filepath.Join(profiles, "s1", "server.json"))
	if strings.Contains(string(sj), "binary") {
		t.Fatalf("server.json pins a binary: %s", sj)
	}

	m := NewManager(profiles, data)
	t.Cleanup(func() { m.StopAll() })
	dumpOnFailure(t, m, profiles, "s1", "s2")
	if ok, msg := m.StartTest(nil); !ok {
		t.Fatal(msg)
	}
	waitUntil(t, 90*time.Second, "smart test", func() bool { return !m.State().Busy })
	for _, n := range []string{"s1", "s2"} {
		if r := m.State().Results[n]; r["alive"] != true {
			t.Fatalf("%s not alive: %#v", n, r)
		}
	}

	if ok, msg := m.Connect("multi", 2); !ok {
		t.Fatal(msg)
	}
	waitUntil(t, 60*time.Second, "balancer", func() bool {
		st := m.State()
		return st.Balancer.Running && !st.Busy
	})
	if h := m.State().Balancer.Healthy; len(h) != 2 {
		t.Fatalf("healthy = %v, want 2 servers", h)
	}
	if ok, _ := ProbeViaSocks(bport, "cp.cloudflare.com", "/generate_204", 5*time.Second); !ok {
		t.Fatal("probe through balancer failed")
	}

	// Connecting again replaces the earlier connection.
	if ok, msg := m.Connect("best", 1); !ok {
		t.Fatal(msg)
	}
	waitUntil(t, 60*time.Second, "reconnect", func() bool { return !m.State().Busy })
	if n := len(m.State().Instances); n != 1 {
		t.Fatalf("after reconnect instances = %d, want 1", n)
	}

	m.StopAll()
	waitUntil(t, 5*time.Second, "instances stopped", func() bool { return len(m.State().Instances) == 0 })
	if m.State().Balancer.Running {
		t.Fatal("balancer still running after stop")
	}
	waitUntil(t, 5*time.Second, "balancer port released", func() bool { return !portOpen(bport) })
}

// Stop during the smart test must cancel it promptly and leave the manager reusable.
func TestStopDuringSmartTest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds an engine and runs real sockets")
	}
	profiles, data, _ := newFakeProfiles(t, "a1", "a2", "a3")
	SaveSettings(data, map[string]any{"probes": 3, "test_instance_wait_s": 10, "download_kb": 1})
	m := NewManager(profiles, data)
	if ok, msg := m.StartTest(nil); !ok {
		t.Fatal(msg)
	}
	time.Sleep(150 * time.Millisecond)
	if !m.StopAll() {
		t.Fatal("StopAll during a test must report a cancellation")
	}
	waitUntil(t, 10*time.Second, "idle after stop", func() bool { return !m.State().Busy })
	st := m.State()
	if st.Mode != "idle" || len(st.Instances) != 0 {
		t.Fatalf("after stop: mode=%q instances=%d", st.Mode, len(st.Instances))
	}
	if !strings.Contains(st.Progress, "cancelled") {
		t.Fatalf("progress after stop = %q", st.Progress)
	}
	if ok, msg := m.StartTest(nil); !ok {
		t.Fatalf("restart after stop: %s", msg)
	}
	m.StopAll()
	waitUntil(t, 10*time.Second, "idle again", func() bool { return !m.State().Busy })
}

// A stale engine path must not block the test: the embedded/dev copy is used,
// and when nothing runs, the reason reaches the UI.
func TestMissingEngineReportsReason(t *testing.T) {
	profiles, data := setup(t)
	SaveEngine(data, "masterdns", map[string]any{"binary": filepath.Join(t.TempDir(), "gone.exe")})
	SaveSettings(data, map[string]any{"port_base": freePort(t)})
	CreateServer(profiles, data, map[string]any{"name": "x1", "engine": "masterdns",
		"domains": "a.test.com", "key": "k12345678", "method": 1})
	m := NewManager(profiles, data)
	if ok, msg := m.StartTest(nil); !ok {
		t.Fatal(msg)
	}
	waitUntil(t, 60*time.Second, "test end", func() bool { return !m.State().Busy })
	st := m.State()
	if st.Engines["masterdns"].CustomMissing != true {
		t.Fatal("stale custom path not reported")
	}
	if r := st.Results["x1"]; r["alive"] == true || r["reason"] == nil {
		t.Fatalf("result = %#v", r)
	}
	if !strings.Contains(st.Progress, "x1") {
		t.Fatalf("progress does not name the failing server: %q", st.Progress)
	}
}
