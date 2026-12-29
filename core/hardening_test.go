package core

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTOMLPatchEscapedStringsCommentsAndMultilineArrays(t *testing.T) {
	source := "HASH = \"old\" # keep this comment\nTEXT = \"old\"\nARRAY = [\n  \"one\",\n  \"two\"\n]\n"
	patched := TOMLPatch(source, map[string]any{
		"HASH": "new#value",
		"TEXT": "line one\n\"line two\"",
	})
	values := TOMLParse(patched)
	if values["HASH"] != "new#value" {
		t.Fatalf("hash value = %#v; patched=%s", values["HASH"], patched)
	}
	if values["TEXT"] != "line one\n\"line two\"" {
		t.Fatalf("text value = %#v; patched=%s", values["TEXT"], patched)
	}
	if got, ok := values["ARRAY"].([]string); !ok || len(got) != 2 || got[1] != "two" {
		t.Fatalf("multiline array = %#v", values["ARRAY"])
	}
	if !strings.Contains(patched, "# keep this comment") {
		t.Fatal("inline comment was not preserved")
	}
}

func TestTOMLOverridesRejectUnsafeKeysAndValues(t *testing.T) {
	if err := validateTOMLOverrides(map[string]any{"GOOD_KEY": "value"}); err != nil {
		t.Fatal(err)
	}
	if err := validateTOMLOverrides(map[string]any{"BAD = 1\nINJECT": "value"}); err == nil {
		t.Fatal("TOML key injection was accepted")
	}
	if err := validateTOMLOverrides(map[string]any{"BAD": map[string]any{"nested": true}}); err == nil {
		t.Fatal("nested object was accepted")
	}
	if err := validateTOMLOverrides(map[string]any{"BAD": nil}); err == nil {
		t.Fatal("null was accepted")
	}
}

func TestValidateSettingsProtectsLANProxyAndRanges(t *testing.T) {
	settings := LoadSettings(t.TempDir())
	settings["balancer_bind"] = "0.0.0.0"
	if err := ValidateSettings(settings); err == nil {
		t.Fatal("unauthenticated LAN proxy was accepted")
	}
	settings["socks_user"] = "dnsforge"
	settings["socks_pass"] = "secret"
	if err := ValidateSettings(settings); err != nil {
		t.Fatalf("authenticated LAN proxy rejected: %v", err)
	}
	settings["balancer_port"] = 70000
	if err := ValidateSettings(settings); err == nil {
		t.Fatal("out-of-range port was accepted")
	}
}

func TestSafeNameUsesRunesAndRejectsWindowsDevices(t *testing.T) {
	if SafeName(strings.Repeat("ا", 48)) == "" {
		t.Fatal("48-rune name rejected")
	}
	if SafeName(strings.Repeat("ا", 49)) != "" {
		t.Fatal("49-rune name accepted")
	}
	for _, name := range []string{"CON", "PRN", "AUX", "NUL", "COM1", "LPT9"} {
		if SafeName(name) != "" {
			t.Fatalf("reserved Windows name accepted: %s", name)
		}
	}
}

func TestParsePlainPairsRequiresFixedLengthKeyAndReadsCodingMethod(t *testing.T) {
	input := "bad.example.com\nnot-a-key\nok.example.com\n0123456789abcdef0123456789abcdef\nNone"
	got, _ := parsePlainPairs(input)
	if len(got) != 1 {
		t.Fatalf("got %d groups: %#v", len(got), got)
	}
	if got[0].key != "0123456789abcdef0123456789abcdef" || got[0].method != 0 {
		t.Fatalf("parsed group = %#v", got[0])
	}
	grouped := "a.example.com,b.example.com\nTelegramChannel@link_dakheli_app\nxor"
	got, _ = parsePlainPairs(grouped)
	if len(got) != 1 || len(got[0].domains) != 2 || got[0].method != 1 {
		t.Fatalf("comma group/coding method = %#v", got)
	}
}

func TestEnsureLocalPortAvailableRejectsOccupiedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ensureLocalPortAvailable(port); err == nil {
		t.Fatal("occupied port was accepted")
	}
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ensureLocalPortAvailable(port); err != nil {
		t.Fatalf("released port still rejected: %v", err)
	}
}

func TestWaitPortReturnsWhenProcessExits(t *testing.T) {
	done := make(chan struct{})
	close(done)
	start := time.Now()
	if waitPortOrExit(65534, 5*time.Second, nil, done) {
		t.Fatal("closed process reported a ready port")
	}
	if time.Since(start) > time.Second {
		t.Fatal("wait did not stop promptly after process exit")
	}
}

func TestShutdownWaitsForOperations(t *testing.T) {
	root := t.TempDir()
	m := NewManager(filepath.Join(root, "profiles"), filepath.Join(root, "data"))
	m.opWG.Add(1)
	go func() {
		time.Sleep(60 * time.Millisecond)
		m.opWG.Done()
	}()
	start := time.Now()
	m.Shutdown()
	if time.Since(start) < 50*time.Millisecond {
		t.Fatal("Shutdown returned before the operation finished")
	}
}

func TestNewManagerRestoresLastTestTimestamp(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	stamp := float64(time.Now().Unix())
	SaveResults(data, map[string]map[string]any{"srv": {"tested_at": stamp}})
	m := NewManager(filepath.Join(root, "profiles"), data)
	if m.State().LastTest != stamp {
		t.Fatalf("last test timestamp = %v, want %v", m.State().LastTest, stamp)
	}
}

func TestStopAllWaitsForOperationsAndBlocksNewStarts(t *testing.T) {
	root := t.TempDir()
	m := NewManager(filepath.Join(root, "profiles"), filepath.Join(root, "data"))
	m.mu.Lock()
	m.busy = true
	m.mode = "testing"
	m.cancel = make(chan struct{})
	m.mu.Unlock()
	m.opWG.Add(1)
	go func() {
		time.Sleep(70 * time.Millisecond)
		m.opWG.Done()
	}()
	start := time.Now()
	done := make(chan struct{})
	go func() {
		m.StopAll()
		close(done)
	}()
	deadline := time.Now().Add(time.Second)
	for {
		m.mu.Lock()
		stopping := m.stopping
		m.mu.Unlock()
		if stopping {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("StopAll did not enter stopping state")
		}
		time.Sleep(time.Millisecond)
	}
	if ok, _ := m.StartTest(nil); ok {
		t.Fatal("new Smart Test started while StopAll was draining")
	}
	<-done
	if time.Since(start) < 60*time.Millisecond {
		t.Fatal("StopAll returned before the active operation finished")
	}
	if state := m.State(); state.Busy || state.Mode != "idle" {
		t.Fatalf("state after StopAll = busy:%v mode:%s", state.Busy, state.Mode)
	}
}

func TestSettingsPersistPasswordOutsidePlaintextField(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	_, err := SaveSettingsChecked(data, map[string]any{
		"socks_user": "dnsforge",
		"socks_pass": "test-secret-value",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(data, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"socks_pass":`) {
		t.Fatal("password was written to the plaintext settings field")
	}
	settings, err := LoadSettingsChecked(data)
	if err != nil {
		t.Fatal(err)
	}
	if settings["socks_pass"] != "test-secret-value" {
		t.Fatalf("password round trip = %#v", settings["socks_pass"])
	}
}

func TestClearSavedSOCKSCredentials(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if _, err := SaveSettingsChecked(data, map[string]any{"socks_user": "u", "socks_pass": "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveSettingsChecked(data, map[string]any{"clear_socks_auth": true}); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadSettingsChecked(data)
	if err != nil {
		t.Fatal(err)
	}
	if settings["socks_user"] != "" || settings["socks_pass"] != "" {
		t.Fatalf("credentials were not cleared: %#v", settings)
	}
}

func TestTOMLPatchReplacesMultilineArrayAndPreservesFollowingKeys(t *testing.T) {
	source := "ARRAY = [\n  \"old-one\",\n  \"old-two\" # end comment\n]\nAFTER = 7\n"
	patched, err := TOMLPatchChecked(source, map[string]any{"ARRAY": []string{"new"}})
	if err != nil {
		t.Fatal(err)
	}
	values, err := TOMLParseChecked(patched)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := values["ARRAY"].([]string); !ok || len(got) != 1 || got[0] != "new" {
		t.Fatalf("patched array = %#v; source=%s", values["ARRAY"], patched)
	}
	if values["AFTER"] != int64(7) {
		t.Fatalf("following key was lost: %#v", values["AFTER"])
	}
	if !strings.Contains(patched, "# end comment") {
		t.Fatal("closing-line comment was not preserved")
	}
}

func TestTOMLPatchCheckedRejectsInvalidInput(t *testing.T) {
	if _, err := TOMLPatchChecked("BROKEN = [\n", map[string]any{"GOOD": true}); err == nil {
		t.Fatal("invalid source TOML was accepted")
	}
}
