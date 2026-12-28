package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const sample = "# comment\r\nDOMAINS = [\"a.test.com\", \"b.test.com\"]\r\nDATA_ENCRYPTION_METHOD = 1\r\nENCRYPTION_KEY = \"abc\"\r\nPACKET_DUPLICATION_COUNT = 2\r\nSOCKS5_AUTH = false\r\nMTU_TEST_TIMEOUT = 2.0\r\nLISTEN_PORT = 18001\r\n"

func TestTOMLParse(t *testing.T) {
	cfg := TOMLParse(sample)
	if got := cfg["DOMAINS"].([]string); len(got) != 2 || got[0] != "a.test.com" {
		t.Fatalf("DOMAINS parse: %#v", cfg["DOMAINS"])
	}
	if cfg["SOCKS5_AUTH"].(bool) != false {
		t.Fatal("bool parse")
	}
	if cfg["MTU_TEST_TIMEOUT"].(float64) != 2.0 {
		t.Fatal("float parse")
	}
	if cfg["LISTEN_PORT"].(int64) != 18001 {
		t.Fatal("int parse")
	}
}

func TestTOMLPatch(t *testing.T) {
	out := TOMLPatch(sample, map[string]any{
		"LISTEN_PORT": 18500, "PACKET_DUPLICATION_COUNT": 1,
	})
	if !strings.Contains(out, "LISTEN_PORT = 18500") ||
		!strings.Contains(out, "PACKET_DUPLICATION_COUNT = 1") ||
		!strings.Contains(out, "# comment") ||
		!strings.Contains(out, `ENCRYPTION_KEY = "abc"`) ||
		strings.Contains(out, "18001") {
		t.Fatalf("patch result:\n%s", out)
	}
}

func TestTOMLPatchAddsMissing(t *testing.T) {
	out := TOMLPatch(sample, map[string]any{"NEW_FLAG": true, "LIST": []string{"x", "y"}})
	if !strings.Contains(out, "NEW_FLAG = true") || !strings.Contains(out, `["x", "y"]`) {
		t.Fatalf("append missing failed:\n%s", out)
	}
}

func TestParseResolverEntry(t *testing.T) {
	cases := []struct {
		in   string
		host string
		port int
		ok   bool
	}{
		{"1.2.3.4", "1.2.3.4", 53, true},
		{"1.2.3.4:5300", "1.2.3.4", 5300, true},
		{"[2001:db8::1]:53", "2001:db8::1", 53, true},
		{"2001:db8::1", "2001:db8::1", 53, true},
		{"192.168.10.0/24:5300", "192.168.10.0", 5300, true},
		{"# c", "", 0, false},
		{"", "", 0, false},
	}
	for _, c := range cases {
		h, p, ok := ParseResolverEntry(c.in)
		if ok != c.ok || h != c.host || p != c.port {
			t.Errorf("ParseResolverEntry(%q) = %q,%d,%v want %q,%d,%v",
				c.in, h, p, ok, c.host, c.port, c.ok)
		}
	}
}

func setup(t *testing.T) (profiles, data string) {
	t.Helper()
	tmp := t.TempDir()
	profiles = filepath.Join(tmp, "profiles")
	data = filepath.Join(tmp, "data")
	_ = os.MkdirAll(profiles, 0o755)
	_ = os.MkdirAll(data, 0o755)
	return
}

func TestProfileCRUD(t *testing.T) {
	profiles, data := setup(t)
	ok, msg := CreateServer(profiles, data, map[string]any{
		"name": "srv1", "engine": "masterdns",
		"domains": "a.test.com, b.test.com", "key": strings.Repeat("k", 32), "method": 3,
	})
	if !ok {
		t.Fatal("create:", msg)
	}
	sv := GetServer(profiles, data, "srv1")
	if sv == nil {
		t.Fatal("server missing")
	}
	if !reflect.DeepEqual(sv.Domains, []string{"a.test.com", "b.test.com"}) {
		t.Fatalf("domains: %#v", sv.Domains)
	}
	if sv.EncryptionMethod != int64(3) && sv.EncryptionMethod != float64(3) {
		t.Fatalf("method: %#v", sv.EncryptionMethod)
	}
	if sv.KeyMasked != "kkkk…kkkk" || sv.InsecureOpen {
		t.Fatalf("mask/open: %q %v", sv.KeyMasked, sv.InsecureOpen)
	}
	// duplicate rejected
	if ok, _ := CreateServer(profiles, data, map[string]any{
		"name": "srv1", "engine": "masterdns", "domains": "x.test.com",
		"key": "k", "method": 1,
	}); ok {
		t.Fatal("duplicate accepted")
	}
	// update only given keys
	cfg := TOMLParse(readFile(t, sv.ConfigPath))
	if cfg["RECHECK_INACTIVE_SERVERS_ENABLED"] != true {
		t.Fatal("template missing managed key")
	}
	if ok, _ := UpdateServer(profiles, data, map[string]any{
		"name": "srv1", "domains": "z.test.com", "method": 5,
	}); !ok {
		t.Fatal("update failed")
	}
	cfg = TOMLParse(readFile(t, sv.ConfigPath))
	if cfg["DATA_ENCRYPTION_METHOD"].(int64) != 5 {
		t.Fatalf("method after update: %#v", cfg["DATA_ENCRYPTION_METHOD"])
	}
	if cfg["ENCRYPTION_KEY"].(string) != strings.Repeat("k", 32) {
		t.Fatal("key must be untouched by update")
	}
	// resolvers round-trip
	UpdateServer(profiles, data, map[string]any{"name": "srv1", "resolvers_text": "1.1.1.1\n8.8.8.8:53\n"})
	if sv := GetServer(profiles, data, "srv1"); sv.ResolversCount != 2 {
		t.Fatalf("resolvers count: %d", sv.ResolversCount)
	}
	UpdateServer(profiles, data, map[string]any{"name": "srv1", "resolvers_text": "  "})
	if sv := GetServer(profiles, data, "srv1"); sv.ResolversCount != 0 {
		t.Fatalf("resolvers fallback: %d", sv.ResolversCount)
	}
	// delete
	if ok, _ := DeleteServer(profiles, "srv1"); !ok {
		t.Fatal("delete failed")
	}
	if GetServer(profiles, data, "srv1") != nil {
		t.Fatal("still exists")
	}
}

func TestCottenMaxOverride(t *testing.T) {
	profiles, data := setup(t)
	ok, msg := CreateServer(profiles, data, map[string]any{
		"name": "maxsrv", "engine": "cottendns", "domains": "c.test.com",
		"key": "x16-16-16-16", "method": 1,
		"overrides": `{"TUNNEL_MODE":"cottenmax"}`,
	})
	if !ok {
		t.Fatal("create:", msg)
	}
	sv := GetServer(profiles, data, "maxsrv")
	cfg := TOMLParse(readFile(t, sv.ConfigPath))
	if cfg["TUNNEL_MODE"].(string) != "cottenmax" {
		t.Fatalf("TUNNEL_MODE: %#v", cfg["TUNNEL_MODE"])
	}
	if cfg["DOMAINS"].([]string)[0] != "c.test.com" {
		t.Fatalf("domains: %#v", cfg["DOMAINS"])
	}
}

func TestTemplates(t *testing.T) {
	_, data := setup(t)
	tpl, err := GetTemplate(data, "masterdns")
	if err != nil || !strings.Contains(tpl, "LISTEN_PORT") {
		t.Fatalf("template: %v", err)
	}
	if err := SaveTemplate(data, "masterdns", tpl+"\n# edited\n"); err != nil {
		t.Fatal(err)
	}
	tpl2, _ := GetTemplate(data, "masterdns")
	if !strings.Contains(tpl2, "# edited") {
		t.Fatal("save/load template")
	}
	if _, err := GetTemplate(data, "nope"); err == nil {
		t.Fatal("unknown engine must fail")
	}
}

func TestEnginesAndSettings(t *testing.T) {
	_, data := setup(t)
	e := LoadEngines(data)
	for _, k := range []string{"masterdns", "stormdns", "cottendns", "soar"} {
		if _, ok := e[k]; !ok {
			t.Fatalf("engine %s missing", k)
		}
	}
	ne := SaveEngine(data, "stormdns", map[string]any{"binary": "C:/x/client.exe"})
	if ne["stormdns"].Binary != "C:/x/client.exe" || ne["masterdns"].Binary != "" {
		t.Fatal("engine save")
	}
	s := SaveSettings(data, map[string]any{"balancer_port": 2080})
	if s["balancer_port"].(float64) != 2080 || s["probes"].(float64) != 5 {
		t.Fatalf("settings: %#v", s)
	}
	if LoadSettings(data)["balancer_port"].(float64) != 2080 {
		t.Fatal("settings persistence")
	}
	SaveResults(data, map[string]map[string]any{"a": {"alive": true}})
	if LoadResults(data)["a"]["alive"] != true {
		t.Fatal("results persistence")
	}
}

func TestSafeName(t *testing.T) {
	if SafeName("ok-name_1") == "" {
		t.Fatal("valid name rejected")
	}
	if SafeName("bad name!") != "" || SafeName("") != "" {
		t.Fatal("invalid accepted")
	}
}

func TestRanking(t *testing.T) {
	m := NewManager("", "")
	testedAt := float64(time.Now().Unix())
	m.results = map[string]map[string]any{
		"fast":  {"alive": true, "loss_pct": 0.0, "median_ms": 90.0, "tested_at": testedAt},
		"slow":  {"alive": true, "loss_pct": 10.0, "median_ms": 300.0, "tested_at": testedAt},
		"dead1": {"alive": false, "tested_at": testedAt},
		"dead2": {"alive": false, "tested_at": testedAt},
	}
	all := []Server{{Name: "dead1"}, {Name: "fast"}, {Name: "slow"}, {Name: "dead2"}}
	ranked := m.rank(all)
	if len(ranked) != 4 || ranked[0].Name != "fast" || ranked[1].Name != "slow" {
		t.Fatalf("ranked: %#v", ranked)
	}
}

func TestStateJSON(t *testing.T) {
	profiles, data := setup(t)
	CreateServer(profiles, data, map[string]any{
		"name": "s1", "engine": "masterdns", "domains": "a.test.com",
		"key": "k12345678", "method": 1,
	})
	m := NewManager(profiles, data)
	st := m.State()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if json.Unmarshal(b, &back) != nil {
		t.Fatal("state not JSON-serializable")
	}
	if back["version"].(string) != Version {
		t.Fatal("version")
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
