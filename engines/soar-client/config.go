package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// config is the subset of the DNSForge TOML config that soar-client uses.
type config struct {
	zone       string
	serverKey  ed25519.PublicKey
	listenIP   string
	listenPort int
	resolvers  []string
}

// loadConfig reads a flat TOML file (KEY = value per line, single-line arrays),
// the same shape DNSForge writes and patches.
func loadConfig(path string) (*config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	kv, err := parseFlatTOML(string(raw))
	if err != nil {
		return nil, err
	}

	cfg := &config{listenIP: "127.0.0.1"}

	if ip := strOr(kv, "LISTEN_IP", ""); ip != "" {
		cfg.listenIP = ip
	}
	port, ok := intOf(kv, "LISTEN_PORT")
	if !ok || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("LISTEN_PORT missing or invalid")
	}
	cfg.listenPort = port

	// zone: ZONE, else the first DOMAINS entry
	cfg.zone = strOr(kv, "ZONE", "")
	if cfg.zone == "" {
		if d := listOf(kv, "DOMAINS"); len(d) > 0 {
			cfg.zone = d[0]
		}
	}
	cfg.zone = strings.TrimSuffix(strings.TrimSpace(cfg.zone), ".")
	if cfg.zone == "" {
		return nil, fmt.Errorf("zone missing: set DOMAINS or ZONE")
	}

	// server key: ENCRYPTION_KEY, else SERVER_PUBLIC_KEY
	keyStr := strOr(kv, "ENCRYPTION_KEY", "")
	if keyStr == "" {
		keyStr = strOr(kv, "SERVER_PUBLIC_KEY", "")
	}
	if keyStr == "" {
		return nil, fmt.Errorf("server public key missing: set ENCRYPTION_KEY (soar-server pubkey output)")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyStr))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("server public key must be base64 of %d bytes", ed25519.PublicKeySize)
	}
	cfg.serverKey = ed25519.PublicKey(key)

	cfg.resolvers = listOf(kv, "RESOLVERS")
	return cfg, nil
}

// parseFlatTOML parses KEY = value lines. Values: "string", integer, float,
// true/false, or a single-line array of those. Comments start with # outside quotes.
func parseFlatTOML(src string) (map[string]any, error) {
	out := map[string]any{}
	for n, line := range strings.Split(src, "\n") {
		line = stripComment(strings.TrimSpace(line))
		if line == "" || strings.HasPrefix(line, "[") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		v, err := parseValue(strings.TrimSpace(line[eq+1:]))
		if err != nil {
			return nil, fmt.Errorf("line %d (%s): %w", n+1, key, err)
		}
		out[key] = v
	}
	return out, nil
}

func stripComment(s string) string {
	inStr := false
	for i, r := range s {
		switch {
		case r == '"':
			inStr = !inStr
		case r == '#' && !inStr:
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

func parseValue(s string) (any, error) {
	switch {
	case s == "true":
		return true, nil
	case s == "false":
		return false, nil
	case strings.HasPrefix(s, "["):
		if !strings.HasSuffix(s, "]") {
			return nil, fmt.Errorf("unterminated array")
		}
		var items []string
		body := strings.TrimSpace(s[1 : len(s)-1])
		for _, part := range splitTopLevel(body) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			str, err := unquote(part)
			if err != nil {
				return nil, err
			}
			items = append(items, str)
		}
		return items, nil
	case strings.HasPrefix(s, `"`):
		return unquote(s)
	default:
		if i, err := strconv.Atoi(s); err == nil {
			return i, nil
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, nil
		}
		return s, nil
	}
}

// splitTopLevel splits on commas that are not inside quotes.
func splitTopLevel(s string) []string {
	var parts []string
	inStr := false
	start := 0
	for i, r := range s {
		switch {
		case r == '"':
			inStr = !inStr
		case r == ',' && !inStr:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func unquote(s string) (string, error) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", fmt.Errorf("expected quoted string, got %q", s)
	}
	return strings.ReplaceAll(s[1:len(s)-1], `\"`, `"`), nil
}

func strOr(kv map[string]any, key, def string) string {
	if v, ok := kv[key].(string); ok {
		return v
	}
	return def
}

func intOf(kv map[string]any, key string) (int, bool) {
	switch v := kv[key].(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	}
	return 0, false
}

func listOf(kv map[string]any, key string) []string {
	if v, ok := kv[key].([]string); ok {
		return v
	}
	return nil
}
