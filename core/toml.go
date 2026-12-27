// Package core: minimal TOML subset parse/patch for engine client configs.
// Engine configs are flat key = value TOML files; we preserve comments and
// formatting and only replace the keys we manage (same approach as the
// DNSForge manager design).
package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var tomlLineRe = regexp.MustCompile(`^([ \t]*)([A-Za-z0-9_]+)([ \t]*=[ \t]*)(.*?)([ \t]*(?:#[^\n\r]*)?)(\r?\n)?$`)
var tomlArrayRe = regexp.MustCompile(`"([^"]*)"`)

// TOMLParse reads the flat subset of TOML used by the DNS tunnel clients.
func TOMLParse(text string) map[string]any {
	out := map[string]any{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		raw := strings.TrimSpace(line[i+1:])
		if c := strings.Index(raw, " #"); c >= 0 && !strings.HasPrefix(raw, `"`) {
			raw = strings.TrimSpace(raw[:c])
		}
		switch {
		case strings.HasPrefix(raw, "["):
			items := tomlArrayRe.FindAllStringSubmatch(raw, -1)
			vals := make([]string, 0, len(items))
			for _, m := range items {
				vals = append(vals, m[1])
			}
			out[key] = vals
		case strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`) && len(raw) >= 2:
			out[key] = raw[1 : len(raw)-1]
		case raw == "true" || raw == "false":
			out[key] = raw == "true"
		case strings.Contains(raw, "."):
			if f, err := strconv.ParseFloat(raw, 64); err == nil {
				out[key] = f
			} else {
				out[key] = raw
			}
		default:
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
				out[key] = n
			} else {
				out[key] = raw
			}
		}
	}
	return out
}

// TOMLValue renders a Go value as TOML text.
func TOMLValue(v any) string {
	switch t := v.(type) {
	case bool:
		if t {
			return "true"
		}
		return "false"
	case string:
		return `"` + t + `"`
	case []string:
		parts := make([]string, len(t))
		for i, s := range t {
			parts[i] = `"` + s + `"`
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, len(t))
		for i, s := range t {
			parts[i] = TOMLValue(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// TOMLPatch replaces managed keys in-place, keeping comments/formatting; keys
// missing from the file are appended under a marker comment.
func TOMLPatch(text string, overrides map[string]any) string {
	used := map[string]bool{}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if m := tomlLineRe.FindStringSubmatch(line); m != nil {
			key := m[2]
			if v, ok := overrides[key]; ok {
				lines[i] = m[1] + key + m[3] + TOMLValue(v) + m[5]
				used[key] = true
			}
		}
	}
	var missing []string
	for k := range overrides {
		if !used[k] {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		out := strings.TrimRight(strings.Join(lines, "\n"), "\r\n")
		out += "\n\n# --- added by DNSForge ---\n"
		for _, k := range missing {
			out += k + " = " + TOMLValue(overrides[k]) + "\n"
		}
		return out
	}
	return strings.Join(lines, "\n")
}
