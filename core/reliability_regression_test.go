package core

import (
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBalancerRequiresConfiguredAuthentication(t *testing.T) {
	client, server := net.Pipe()
	b := NewBalancer("127.0.0.1", 1080, NewManager("", ""), "user", "pass")
	done := make(chan struct{})
	go func() {
		b.handle(server)
		close(done)
	}()
	if _, err := client.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 2)
	if _, err := client.Read(reply); err != nil {
		t.Fatal(err)
	}
	if reply[0] != 5 || reply[1] != 0xff {
		t.Fatalf("unexpected method selection: %v", reply)
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler did not exit")
	}
}

func TestBalancerRejectsTruncatedSOCKSRequest(t *testing.T) {
	client, server := net.Pipe()
	b := NewBalancer("127.0.0.1", 1080, NewManager("", ""), "", "")
	done := make(chan struct{})
	go func() {
		b.handle(server)
		close(done)
	}()
	if _, err := client.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 2)
	if _, err := client.Read(reply); err != nil {
		t.Fatal(err)
	}
	if reply[1] != 0 {
		t.Fatalf("unexpected method selection: %v", reply)
	}
	if _, err := client.Write([]byte{5, 1, 0, 3, 10, 'x'}); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler did not exit")
	}
}

func TestBalancerPickSkipsUnhealthyInstances(t *testing.T) {
	m := NewManager("", "")
	m.instances["online"] = &Instance{Name: "online", Mode: "run", Status: "online", Port: 18001}
	m.instances["unhealthy"] = &Instance{Name: "unhealthy", Mode: "run", Status: "unhealthy", Port: 18002}
	m.instances["dead"] = &Instance{Name: "dead", Mode: "run", Status: "dead", Port: 18003}
	b := NewBalancer("127.0.0.1", 1080, m, "", "")
	got := b.pick(nil)
	if got == nil || got.Name != "online" {
		t.Fatalf("picked %#v, want online instance", got)
	}
}

func TestStartTestRejectsActiveRunInstances(t *testing.T) {
	m := NewManager(t.TempDir(), t.TempDir())
	m.instances["active"] = &Instance{Name: "active", Mode: "run", Status: "online"}
	ok, msg := m.StartTest(nil)
	if ok || msg == "" {
		t.Fatalf("StartTest = %v, %q; want rejection", ok, msg)
	}
	if m.busy {
		t.Fatal("rejected test must not set busy")
	}
}

func TestRankIgnoresStaleResults(t *testing.T) {
	m := NewManager("", "")
	m.results = map[string]map[string]any{
		"stale-fast": {"alive": true, "loss_pct": 0.0, "median_ms": 1.0, "tested_at": float64(time.Now().Add(-20 * time.Minute).Unix())},
		"fresh-slow": {"alive": true, "loss_pct": 5.0, "median_ms": 500.0, "tested_at": float64(time.Now().Unix())},
	}
	got := m.rank([]Server{{Name: "stale-fast"}, {Name: "fresh-slow"}})
	if len(got) != 2 || got[0].Name != "fresh-slow" {
		t.Fatalf("rank order = %#v", got)
	}
}

func TestValidateSoarPublicKey(t *testing.T) {
	valid := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if err := validateEngineKey("soar", valid); err != nil {
		t.Fatalf("valid key rejected: %v", err)
	}
	if err := validateEngineKey("soar", "not-a-key"); err == nil {
		t.Fatal("invalid Soar key accepted")
	}
	if err := validateEngineKey("masterdns", "any-key-format"); err != nil {
		t.Fatalf("non-Soar key validation changed: %v", err)
	}
}

func TestShutdownClosesMonitorAndWaits(t *testing.T) {
	m := NewManager(t.TempDir(), t.TempDir())
	m.startMonitor()
	m.Shutdown()
	select {
	case <-m.monStop:
	default:
		t.Fatal("monitor stop signal was not closed")
	}
	m.startMonitor()
}

func TestSoarRequiresConcreteResolvers(t *testing.T) {
	if hasConcreteResolverText("10.0.0.0/24\n# resolver") {
		t.Fatal("CIDR-only resolver list must not be accepted by Soar")
	}
	if !hasConcreteResolverText("# comment\n1.1.1.1:53") {
		t.Fatal("concrete resolver address was not recognized")
	}
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if hasSoarResolverSource(profiles, data, "", "") {
		t.Fatal("empty Soar resolver sources must be rejected")
	}
	if err := os.WriteFile(filepath.Join(root, "resolvers.txt"), []byte("9.9.9.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !hasSoarResolverSource(profiles, data, "", "") {
		t.Fatal("shared resolver file was not recognized")
	}
	if hasSoarResolverSource(profiles, data, "10.0.0.0/24", "") {
		t.Fatal("shared resolver must not override a local CIDR-only list")
	}
	local := filepath.Join(profiles, "local-resolvers.txt")
	if err := os.WriteFile(local, []byte("10.0.0.0/24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if hasSoarResolverSource(profiles, data, "", local) {
		t.Fatal("shared resolver must not override an existing local CIDR-only list")
	}
	template, err := TOMLPatchChecked(defaultTemplates["soar"], map[string]any{"RESOLVERS": []string{"1.1.1.1:53"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveTemplate(data, "soar", template); err != nil {
		t.Fatal(err)
	}
	loadedTemplate, err := GetTemplate(data, "soar")
	if err != nil {
		t.Fatal(err)
	}
	parsedTemplate, err := TOMLParseChecked(loadedTemplate)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Soar template resolver parse: %#v", parsedTemplate["RESOLVERS"])
	if !hasTemplateResolverField(parsedTemplate) {
		t.Fatal("template resolver field was not found after TOML parse")
	}
	if !hasSoarResolverSource(profiles, data, "10.0.0.0/24", "") {
		t.Fatal("concrete resolver in custom Soar template was not recognized")
	}
}
