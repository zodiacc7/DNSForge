package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TOMLValue must only emit escapes that TOML accepts (strconv.Quote emits \a, \v, \xNN).
func TestTOMLValueStringRoundTripsControlCharacters(t *testing.T) {
	in := "a\x07b\vc\x1fd\x7fe\"f\\g\th\nі\u200cj"
	parsed, err := TOMLParseChecked("K = " + TOMLValue(in) + "\n")
	if err != nil {
		t.Fatalf("quoted value is not valid TOML: %v; value=%s", err, TOMLValue(in))
	}
	if parsed["K"] != in {
		t.Fatalf("round trip = %q, want %q", parsed["K"], in)
	}
}

// A multi-line array that is not being patched must not hide the next top-level
// key when one of its continuation lines starts with "[".
func TestTOMLPatchSkipsContinuationLinesOfUntouchedArray(t *testing.T) {
	source := "NESTED = [\n  [\"a\"],\n  \"b\"\n]\nB = 1\n"
	patched, err := TOMLPatchChecked(source, map[string]any{"B": 2})
	if err != nil {
		t.Fatalf("patch failed: %v\n%s", err, patched)
	}
	values, err := TOMLParseChecked(patched)
	if err != nil {
		t.Fatal(err)
	}
	if values["B"] != int64(2) {
		t.Fatalf("B = %#v, want 2; patched:\n%s", values["B"], patched)
	}
	if _, ok := values["NESTED"]; !ok {
		t.Fatalf("NESTED was lost; patched:\n%s", patched)
	}
}

func TestTOMLRemoveKeysDropsOnlyTopLevelAssignments(t *testing.T) {
	source := "A = [\n  \"1\",\n  \"2\"\n]\nB = 2 # keep\n[table]\nA = 3\n"
	out, err := TOMLRemoveKeysChecked(source, []string{"A"})
	if err != nil {
		t.Fatal(err)
	}
	values, err := TOMLParseChecked(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := values["A"]; ok {
		t.Fatalf("top-level A still present:\n%s", out)
	}
	if values["B"] != int64(2) {
		t.Fatalf("B lost: %#v", values["B"])
	}
	table, _ := values["table"].(map[string]any)
	if table["A"] != int64(3) {
		t.Fatalf("table key A was removed too: %#v", values["table"])
	}
}

// A saved password that cannot be decrypted must not lock the user out of
// settings changes: the other settings load and a new password can be saved.
func TestUnreadableSavedPasswordDoesNotBlockSettings(t *testing.T) {
	data := t.TempDir()
	raw := `{"balancer_port": 1081, "socks_user": "u", "socks_pass_protected": "dpapi:AAAA"}`
	if err := os.WriteFile(filepath.Join(data, "settings.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSettings(data)
	if loaded["balancer_port"] != float64(1081) || loaded["socks_user"] != "u" {
		t.Fatalf("other settings were not loaded: %#v", loaded)
	}
	if loaded["socks_pass"] != "" {
		t.Fatalf("unreadable password must load as empty, got %#v", loaded["socks_pass"])
	}
	if _, err := LoadSettingsChecked(data); err == nil {
		t.Fatal("checked loader should still report the unreadable password")
	}
	if _, err := SaveSettingsChecked(data, map[string]any{"socks_user": "u", "socks_pass": "fresh-secret"}); err != nil {
		t.Fatalf("saving a new password failed: %v", err)
	}
	settings, err := LoadSettingsChecked(data)
	if err != nil {
		t.Fatalf("settings still unreadable after re-saving: %v", err)
	}
	if settings["socks_pass"] != "fresh-secret" {
		t.Fatalf("password not stored: %#v", settings["socks_pass"])
	}
}

func newProfileForTest(t *testing.T) (profiles, data string) {
	t.Helper()
	root := t.TempDir()
	profiles = filepath.Join(root, "profiles")
	data = filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0o700); err != nil {
		t.Fatal(err)
	}
	ok, msg := CreateServer(profiles, data, map[string]any{
		"name": "srv1", "engine": "masterdns", "domains": "t1.example.com",
		"key": "secret-key", "method": 1, "overrides": "{}", "resolvers_text": "1.1.1.1:53",
	})
	if !ok {
		t.Fatalf("CreateServer: %s", msg)
	}
	return profiles, data
}

func TestUpdateServerNilResolversTextDoesNotWriteNilLiteral(t *testing.T) {
	profiles, data := newProfileForTest(t)
	rp := filepath.Join(profiles, "srv1", "client_resolvers.txt")
	if !fileExists(rp) {
		t.Fatal("setup: resolver file was not created")
	}
	if ok, msg := UpdateServer(profiles, data, map[string]any{"name": "srv1", "resolvers_text": nil}); !ok {
		t.Fatalf("UpdateServer: %s", msg)
	}
	if fileExists(rp) {
		b, _ := os.ReadFile(rp)
		if strings.Contains(string(b), "<nil>") {
			t.Fatalf("resolver file contains <nil>: %q", b)
		}
	}
}

func TestUpdateServerRevertsRemovedOverrides(t *testing.T) {
	profiles, data := newProfileForTest(t)
	cfgPath := filepath.Join(profiles, "srv1", "client_config.toml")
	tpl, err := GetTemplate(data, "masterdns")
	if err != nil {
		t.Fatal(err)
	}
	tplValues, _ := TOMLParseChecked(tpl)

	if ok, msg := UpdateServer(profiles, data, map[string]any{
		"name": "srv1", "overrides": `{"PACKET_DUPLICATION_COUNT": 7, "CUSTOM_KNOB": "x"}`,
	}); !ok {
		t.Fatalf("set overrides: %s", msg)
	}
	b, _ := os.ReadFile(cfgPath)
	values, _ := TOMLParseChecked(string(b))
	if values["PACKET_DUPLICATION_COUNT"] != int64(7) || values["CUSTOM_KNOB"] != "x" {
		t.Fatalf("overrides not applied: %s", b)
	}

	if ok, msg := UpdateServer(profiles, data, map[string]any{"name": "srv1", "overrides": "{}"}); !ok {
		t.Fatalf("remove overrides: %s", msg)
	}
	b, _ = os.ReadFile(cfgPath)
	values, err = TOMLParseChecked(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if values["PACKET_DUPLICATION_COUNT"] != tplValues["PACKET_DUPLICATION_COUNT"] {
		t.Fatalf("removed override not reverted to template: got %#v", values["PACKET_DUPLICATION_COUNT"])
	}
	if _, ok := values["CUSTOM_KNOB"]; ok {
		t.Fatalf("custom key from removed override is still in the config:\n%s", b)
	}
}

func TestUpdateServerRejectsBeforeWriting(t *testing.T) {
	profiles, data := newProfileForTest(t)
	cfgPath := filepath.Join(profiles, "srv1", "client_config.toml")
	before, _ := os.ReadFile(cfgPath)
	ok, msg := UpdateServer(profiles, data, map[string]any{
		"name": "srv1", "domains": "t2.example.com", "resolver_set": "does-not-exist",
	})
	if ok {
		t.Fatal("update with a missing resolver set was accepted")
	}
	after, _ := os.ReadFile(cfgPath)
	if string(after) != string(before) {
		t.Fatalf("rejected update changed the config (%s)", msg)
	}
}

func TestManagedOverridesCannotReplaceFormFields(t *testing.T) {
	profiles, data := newProfileForTest(t)
	if ok, msg := UpdateServer(profiles, data, map[string]any{
		"name": "srv1", "overrides": `{"DOMAINS": ["evil.example.com"]}`,
	}); !ok {
		t.Fatalf("UpdateServer: %s", msg)
	}
	sv := GetServer(profiles, data, "srv1")
	if sv == nil || len(sv.Domains) != 1 || sv.Domains[0] != "t1.example.com" {
		t.Fatalf("domains replaced by an override: %#v", sv)
	}
}
