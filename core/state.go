package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

var settingsMu sync.Mutex
var resultsMu sync.Mutex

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
  "monitor_interval_s": 5,
  "socks_user": "",
  "socks_pass": ""
}`

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dnsforge-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// os.Rename replaces an existing file on Windows too (MoveFileEx). Never delete the
	// original first: if the rename keeps failing, the previous file must stay in place.
	var renameErr error
	for attempt := 0; attempt < 3; attempt++ {
		if renameErr = os.Rename(tmpName, path); renameErr == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 50 * time.Millisecond)
	}
	return renameErr
}

func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	return atomicWriteFile(path, data, mode)
}

// errSecretUnreadable means the saved SOCKS password is present but cannot be
// decrypted (for example the file was copied from another Windows account). The
// other settings still load; the password is treated as not set so the user can
// enter it again instead of being locked out of every settings change.
var errSecretUnreadable = errors.New("saved SOCKS password cannot be decrypted; enter the password again")

func LoadSettingsChecked(dataDir string) (map[string]any, error) {
	out := map[string]any{}
	if err := json.Unmarshal([]byte(defaultSettingsJSON), &out); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, "settings.json")
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	user := map[string]any{}
	if err := json.Unmarshal(b, &user); err != nil {
		return out, fmt.Errorf("decode settings.json: %w", err)
	}
	var secretErr error
	if protected, ok := user["socks_pass_protected"].(string); ok && protected != "" {
		pass, err := unprotectSecret(protected)
		if err != nil {
			secretErr = fmt.Errorf("%w: %v", errSecretUnreadable, err)
			user["socks_pass"] = ""
		} else {
			user["socks_pass"] = pass
		}
	}
	delete(user, "socks_pass_protected")
	for k, v := range user {
		out[k] = v
	}
	return out, secretErr
}

func LoadSettings(dataDir string) map[string]any {
	settings, err := LoadSettingsChecked(dataDir)
	if err != nil && !errors.Is(err, errSecretUnreadable) {
		out := map[string]any{}
		_ = json.Unmarshal([]byte(defaultSettingsJSON), &out)
		return out
	}
	return settings
}

func settingInt(s map[string]any, key string) int {
	switch v := s[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	default:
		return 0
	}
}

func ValidateSettings(s map[string]any) error {
	checks := []struct {
		key string
		min int
		max int
	}{
		{"balancer_port", 1, 65535},
		{"probes", 1, 50},
		{"probe_timeout_s", 1, 120},
		{"download_kb", 1, 50000},
		{"test_concurrency", 1, 32},
		{"test_instance_wait_s", 5, 300},
		{"port_base", 1024, 60000},
		{"auto_restart_max", 0, 20},
		{"monitor_interval_s", 1, 300},
	}
	for _, c := range checks {
		n := settingInt(s, c.key)
		if n < c.min || n > c.max {
			return fmt.Errorf("%s must be between %d and %d", c.key, c.min, c.max)
		}
	}
	if _, ok := s["auto_restart"].(bool); !ok {
		return fmt.Errorf("auto_restart must be boolean")
	}
	bind, ok := s["balancer_bind"].(string)
	if !ok || bind == "" {
		return fmt.Errorf("balancer_bind is required")
	}
	ip := net.ParseIP(bind)
	loopback := bind == "localhost" || (ip != nil && ip.IsLoopback())
	if bind != "0.0.0.0" && bind != "::" && ip == nil && bind != "localhost" {
		return fmt.Errorf("balancer_bind must be a valid IP address or localhost")
	}
	user, _ := s["socks_user"].(string)
	pass, _ := s["socks_pass"].(string)
	if len(user) > 255 || len(pass) > 255 {
		return fmt.Errorf("SOCKS5 credentials must not exceed 255 bytes")
	}
	if (user == "") != (pass == "") {
		return fmt.Errorf("SOCKS5 username and password must both be set or both be empty")
	}
	if !loopback && (user == "" || pass == "") {
		return fmt.Errorf("LAN proxy sharing requires both SOCKS5 username and password")
	}
	return nil
}

func SaveSettingsChecked(dataDir string, updates map[string]any) (map[string]any, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, loadErr := LoadSettingsChecked(dataDir)
	if loadErr != nil && !errors.Is(loadErr, errSecretUnreadable) {
		return nil, loadErr
	}
	storedPass, _ := s["socks_pass"].(string)
	clearAuth, _ := updates["clear_socks_auth"].(bool)
	if clearAuth {
		s["socks_user"], s["socks_pass"] = "", ""
	}
	for k, v := range updates {
		if k == "clear_socks_auth" || (clearAuth && (k == "socks_user" || k == "socks_pass")) {
			continue
		}
		if k == "socks_pass" {
			if value, ok := v.(string); ok && value == "" && storedPass != "" {
				continue
			}
		}
		s[k] = v
	}
	normalized, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(normalized, &s); err != nil {
		return s, err
	}
	if err := ValidateSettings(s); err != nil {
		return s, err
	}
	persisted := make(map[string]any, len(s))
	for k, v := range s {
		persisted[k] = v
	}
	pass, _ := s["socks_pass"].(string)
	delete(persisted, "socks_pass")
	delete(persisted, "socks_pass_protected")
	if pass != "" {
		protected, err := protectSecret(pass)
		if err != nil {
			return s, err
		}
		persisted["socks_pass_protected"] = protected
	}
	b, err := json.MarshalIndent(persisted, "", "  ")
	if err != nil {
		return s, err
	}
	if err := atomicWriteFile(filepath.Join(dataDir, "settings.json"), b, 0o600); err != nil {
		return s, err
	}
	return s, nil
}

func SaveSettings(dataDir string, updates map[string]any) map[string]any {
	s, _ := SaveSettingsChecked(dataDir, updates)
	return s
}

func SaveResultsChecked(dataDir string, results map[string]map[string]any) error {
	resultsMu.Lock()
	defer resultsMu.Unlock()
	b, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(filepath.Join(dataDir, "results.json"), b, 0o600)
}

func SaveResults(dataDir string, results map[string]map[string]any) {
	_ = SaveResultsChecked(dataDir, results)
}

func LoadResultsChecked(dataDir string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	b, err := os.ReadFile(filepath.Join(dataDir, "results.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("decode results.json: %w", err)
	}
	return out, nil
}

func LoadResults(dataDir string) map[string]map[string]any {
	out, _ := LoadResultsChecked(dataDir)
	return out
}
