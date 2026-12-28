package core

import (
	"strings"
	"testing"
)

// Upstream CLIs (checked at the pinned commits in engines/lock.json):
//
//	MasterDnsVPN: -config, -log, -resolvers
//	StormDNS / CottenDNS: -config, -resolvers   (no -log)
//	soar-client (engines/soar-client): -config, -resolvers
func TestPresetArgsMatchUpstreamFlags(t *testing.T) {
	cases := map[string]struct {
		args   []string
		hasLog bool
	}{
		"masterdns": {[]string{"-config", "{config}", "-log", "{log}"}, true},
		"stormdns":  {[]string{"-config", "{config}"}, false},
		"cottendns": {[]string{"-config", "{config}"}, false},
		"soar":      {[]string{"-config", "{config}"}, false},
	}
	for name, c := range cases {
		e, ok := enginePresets[name]
		if !ok {
			t.Fatalf("preset %s missing", name)
		}
		if strings.Join(e.Args, " ") != strings.Join(c.args, " ") {
			t.Errorf("%s args = %v, want %v", name, e.Args, c.args)
		}
		hasLog := false
		for _, a := range e.Args {
			if a == "-log" {
				hasLog = true
			}
		}
		if hasLog != c.hasLog {
			t.Errorf("%s: -log present = %v", name, hasLog)
		}
		if strings.Join(e.ResolversArgs, " ") != "-resolvers {resolvers}" {
			t.Errorf("%s resolvers args = %v", name, e.ResolversArgs)
		}
	}
	if enginePresets["soar"].Format != "toml" {
		t.Errorf("soar format = %q, want toml so DOMAINS/ENCRYPTION_KEY are injected", enginePresets["soar"].Format)
	}
}

func TestSoarTemplateHasWrapperKeys(t *testing.T) {
	tpl := defaultTemplates["soar"]
	for _, k := range []string{"DOMAINS", "ENCRYPTION_KEY", "LISTEN_IP", "LISTEN_PORT", "RESOLVERS"} {
		if !strings.Contains(tpl, k+" =") {
			t.Errorf("soar template missing %s", k)
		}
	}
	// the patched config must still carry the wrapper's required keys
	out := TOMLPatch(tpl, map[string]any{
		"DOMAINS":        []string{"t.example.com"},
		"ENCRYPTION_KEY": "AAAA",
		"LISTEN_PORT":    18200,
	})
	cfg := TOMLParse(out)
	if d, _ := cfg["DOMAINS"].([]string); len(d) != 1 || d[0] != "t.example.com" {
		t.Fatalf("patched DOMAINS = %#v", cfg["DOMAINS"])
	}
	if cfg["LISTEN_PORT"].(int64) != 18200 {
		t.Fatalf("patched LISTEN_PORT = %#v", cfg["LISTEN_PORT"])
	}
}
