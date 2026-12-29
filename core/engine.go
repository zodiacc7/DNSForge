package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// Engine describes how to launch one tunnel client family. Binary paths are
// user-settable; at launch, args templates with {config} {log} {resolvers}
// placeholders are expanded (mirrors the manager design; embedding the
// engines replaces only the binary lookup).
type Engine struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	Format        string   `json:"format"` // "toml" | "text"
	Args          []string `json:"args"`
	ResolversArgs []string `json:"resolvers_args"`
	Binary        string   `json:"binary"`
	Note          string   `json:"note"`
}

var enginePresets = map[string]Engine{
	"masterdns": {
		Key: "masterdns", Label: "MasterDNS", Format: "toml",
		Args:          []string{"-config", "{config}", "-log", "{log}"},
		ResolversArgs: []string{"-resolvers", "{resolvers}"},
		Note:          "MasterDnsVPN Go client (MIT)",
	},
	"stormdns": {
		Key: "stormdns", Label: "StormDNS", Format: "toml",
		// upstream CLI has no -log flag; the launcher captures stdout/stderr itself
		Args:          []string{"-config", "{config}"},
		ResolversArgs: []string{"-resolvers", "{resolvers}"},
		Note:          "StormDNS client (MIT); resolvers via client_resolvers.txt",
	},
	"cottendns": {
		Key: "cottendns", Label: "CottenDNS / CottenMax", Format: "toml",
		Args:          []string{"-config", "{config}"},
		ResolversArgs: []string{"-resolvers", "{resolvers}"},
		Note:          `CottenMax = override {"TUNNEL_MODE":"cottenmax"} (MIT)`,
	},
	"soar": {
		Key: "soar", Label: "Soar", Format: "toml",
		Args:          []string{"-config", "{config}"},
		ResolversArgs: []string{"-resolvers", "{resolvers}"},
		Note:          "Soar DNS tunnel (Apache-2.0) via engines/soar-client, a local SOCKS5 wrapper over github.com/getlantern/soar v0.2.6",
	},
}

// engines.json user overrides live in the app data dir.
func LoadEngines(dataDir string) map[string]Engine {
	out := map[string]Engine{}
	for k, v := range enginePresets {
		out[k] = v
	}
	b, err := os.ReadFile(filepath.Join(dataDir, "engines.json"))
	if err == nil {
		var user map[string]map[string]any
		if json.Unmarshal(b, &user) == nil {
			for name, patch := range user {
				e, ok := out[name]
				if !ok {
					continue
				}
				if s, ok := patch["binary"].(string); ok {
					e.Binary = s
				}
				if s, ok := patch["label"].(string); ok {
					e.Label = s
				}
				if a, ok := patch["args"].([]any); ok {
					e.Args = toStringSlice(a)
				}
				if a, ok := patch["resolvers_args"].([]any); ok {
					e.ResolversArgs = toStringSlice(a)
				}
				out[name] = e
			}
		}
	}
	return out
}

var engineSettingsMu sync.Mutex

func SaveEngineChecked(dataDir, name string, patch map[string]any) (map[string]Engine, error) {
	engineSettingsMu.Lock()
	defer engineSettingsMu.Unlock()
	if _, ok := enginePresets[name]; !ok {
		return LoadEngines(dataDir), ErrUnknownEngine
	}
	path := filepath.Join(dataDir, "engines.json")
	user := map[string]map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &user); err != nil {
			return LoadEngines(dataDir), err
		}
	} else if !os.IsNotExist(err) {
		return LoadEngines(dataDir), err
	}
	cur := map[string]any{}
	if prev, ok := user[name]; ok {
		cur = prev
	}
	for _, k := range []string{"binary", "args", "resolvers_args", "label"} {
		if v, ok := patch[k]; ok {
			cur[k] = v
		}
	}
	if s, _ := cur["binary"].(string); s == "" {
		delete(cur, "binary")
	}
	user[name] = cur
	b, err := json.MarshalIndent(user, "", "  ")
	if err != nil {
		return LoadEngines(dataDir), err
	}
	if err := atomicWriteFile(path, b, 0o600); err != nil {
		return LoadEngines(dataDir), err
	}
	return LoadEngines(dataDir), nil
}

func SaveEngine(dataDir, name string, patch map[string]any) map[string]Engine {
	engines, _ := SaveEngineChecked(dataDir, name, patch)
	return engines
}

func toStringSlice(a []any) []string {
	out := make([]string, 0, len(a))
	for _, v := range a {
		out = append(out, toString(v))
	}
	return out
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// ---------------------------------------------------------------- templates
var defaultTemplates = map[string]string{
	"masterdns": `# DNSForge shared MasterDNS base template (per-server keys injected)
DOMAINS = ["t1.example.com"]
DATA_ENCRYPTION_METHOD = 1
ENCRYPTION_KEY = ""
PROTOCOL_TYPE = "SOCKS5"
LISTEN_IP = "127.0.0.1"
LISTEN_PORT = 18001
SOCKS5_AUTH = false
LOCAL_DNS_ENABLED = false
RESOLVER_BALANCING_STRATEGY = 9
PACKET_DUPLICATION_COUNT = 2
SETUP_PACKET_DUPLICATION_COUNT = 2
RECHECK_INACTIVE_SERVERS_ENABLED = true
AUTO_SAVE_RANKED_RESOLVERS = true
AUTO_DISABLE_TIMEOUT_SERVERS = true
BASE_ENCODE_DATA = false
UPLOAD_COMPRESSION_TYPE = 0
DOWNLOAD_COMPRESSION_TYPE = 0
MIN_UPLOAD_MTU = 20
MIN_DOWNLOAD_MTU = 300
MAX_UPLOAD_MTU = 150
MAX_DOWNLOAD_MTU = 1232
MTU_TEST_RETRIES = 2
MTU_TEST_PARALLELISM = 50
SESSION_INIT_RACING_COUNT = 3
LOG_LEVEL = "INFO"
`,
	"stormdns": `# DNSForge shared StormDNS base template
DOMAINS = ["t1.example.com"]
DATA_ENCRYPTION_METHOD = 1
ENCRYPTION_KEY = ""
PROTOCOL_TYPE = "SOCKS5"
LISTEN_IP = "127.0.0.1"
LISTEN_PORT = 18000
STARTUP_MODE = "resolvers"
LOG_LEVEL = "INFO"
`,
	"cottendns": `# DNSForge shared CottenDNS base template
# CottenMax: add override {"TUNNEL_MODE":"cottenmax"} in the add-server form
TUNNEL_MODE = "legacy"
CONFIG_PRESET = "default"
DOMAINS = ["t1.example.com"]
DATA_ENCRYPTION_METHOD = 1
ENCRYPTION_KEY = ""
PROTOCOL_TYPE = "SOCKS5"
LISTEN_IP = "127.0.0.1"
LISTEN_PORT = 18000
QUERY_TYPES = ["TXT"]
STANDBY_DOMAINS = []
LOG_LEVEL = "INFO"
`,
	"soar": `# DNSForge shared Soar base template (wrapper: engines/soar-client)
# DOMAINS = the tunnel zone delegated to soar-server; ENCRYPTION_KEY = the
# server public key printed by: soar-server pubkey key   (base64)
DOMAINS = ["t1.example.com"]
DATA_ENCRYPTION_METHOD = 1
ENCRYPTION_KEY = ""
LISTEN_IP = "127.0.0.1"
LISTEN_PORT = 18000
RESOLVERS = []
`,
}

func TemplatePath(dataDir, engine string) string {
	return filepath.Join(dataDir, "templates", engine+".client.toml")
}

func GetTemplate(dataDir, engine string) (string, error) {
	if _, ok := enginePresets[engine]; !ok {
		return "", ErrUnknownEngine
	}
	p := TemplatePath(dataDir, engine)
	if _, err := os.Stat(p); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return "", err
		}
		if err := atomicWriteFile(p, []byte(defaultTemplates[engine]), 0o600); err != nil {
			return "", err
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func SaveTemplate(dataDir, engine, text string) error {
	if _, ok := enginePresets[engine]; !ok {
		return ErrUnknownEngine
	}
	return atomicWriteFile(TemplatePath(dataDir, engine), []byte(text), 0o600)
}

// SafeName validates a profile directory name.
func SafeName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, " ", "-"))
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' ||
			(r >= 0x0600 && r <= 0x06FF)
		if !ok {
			return ""
		}
	}
	if name == "" || utf8.RuneCountInString(name) > 48 {
		return ""
	}
	reserved := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if reserved == "CON" || reserved == "PRN" || reserved == "AUX" || reserved == "NUL" {
		return ""
	}
	for i := 1; i <= 9; i++ {
		if reserved == fmt.Sprintf("COM%d", i) || reserved == fmt.Sprintf("LPT%d", i) {
			return ""
		}
	}
	return name
}
