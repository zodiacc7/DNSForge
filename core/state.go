package core

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings + results persistence in the app data dir (Phase 0: the data dir
// path is provided by the desktop shell; later it moves to the OS user config
// directory, WhiteDNS-style).

const defaultSettingsJSON = `{
  "balancer_port": 1080,
  "balancer_bind": "127.0.0.1",
  "probes": 5,
  "probe_timeout_s": 8,
  "download_kb": 200,
  "test_concurrency": 3,
  "test_instance_wait_s": 75,
  "port_base": 18100,
  "auto_restart": true,
  "auto_restart_max": 3,
  "monitor_interval_s": 20,
  "socks_user": "",
  "socks_pass": ""
}`

func LoadSettings(dataDir string) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(defaultSettingsJSON), &out)
	if b, err := os.ReadFile(filepath.Join(dataDir, "settings.json")); err == nil {
		user := map[string]any{}
		if json.Unmarshal(b, &user) == nil {
			for k, v := range user {
				out[k] = v
			}
		}
	}
	return out
}

func SaveSettings(dataDir string, updates map[string]any) map[string]any {
	s := LoadSettings(dataDir)
	for k, v := range updates {
		s[k] = v
	}
	// normalize through JSON so every caller sees the same types (float64 etc.)
	if b, err := json.Marshal(s); err == nil {
		norm := map[string]any{}
		if json.Unmarshal(b, &norm) == nil {
			s = norm
		}
	}
	_ = os.MkdirAll(dataDir, 0o755)
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dataDir, "settings.json"), b, 0o644)
	}
	return s
}

func SaveResults(dataDir string, results map[string]map[string]any) {
	_ = os.MkdirAll(dataDir, 0o755)
	b, err := json.MarshalIndent(results, "", "  ")
	if err == nil {
		_ = os.WriteFile(filepath.Join(dataDir, "results.json"), b, 0o644)
	}
}

func LoadResults(dataDir string) map[string]map[string]any {
	out := map[string]map[string]any{}
	if b, err := os.ReadFile(filepath.Join(dataDir, "results.json")); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}
