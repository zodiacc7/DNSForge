package core

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var tomlKeyRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
var tomlArrayRe = regexp.MustCompile(`"(?:\\\\.|[^"\\\\])*"`)

func splitTOMLComment(s string) (string, string) {
	quoted, escaped := false, false
	for i, r := range s {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\\\' && quoted {
			escaped = true
			continue
		}
		if r == '"' {
			quoted = !quoted
			continue
		}
		if r == '#' && !quoted {
			return strings.TrimRight(s[:i], " \\t"), s[i-len(strings.TrimLeft(s[i-len(s[:i]):i], " \\t")):]
		}
	}
	return s, ""
}

func unquotedIndex(s string, target byte) int {
	quoted, escaped := false, false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\\\' && quoted {
			escaped = true
			continue
		}
		if ch == '"' {
			quoted = !quoted
			continue
		}
		if ch == target && !quoted {
			return i
		}
	}
	return -1
}

func parseTOMLScalar(raw string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "[") {
		items := tomlArrayRe.FindAllString(raw, -1)
		vals := make([]string, 0, len(items))
		for _, item := range items {
			if value, err := strconv.Unquote(item); err == nil {
				vals = append(vals, value)
			}
		}
		return vals
	}
	if strings.HasPrefix(raw, "`") && strings.HasSuffix(raw, "`") && len(raw) >= 2 {
		return raw[1:len(raw)-1]
	}
	if strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
		if value, err := strconv.Unquote(raw); err == nil {
			return value
		}
		return raw[1:len(raw)-1]
	}
	if raw == "true" || raw == "false" {
		return raw == "true"
	}
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f
	}
	return raw
}

// TOMLParse reads the flat TOML subset used by the DNS tunnel clients.
func TOMLParse(text string) map[string]any {
	out := map[string]any{}
	lines := strings.Split(strings.ReplaceAll(text, "\\r", ""), "\\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		eq := unquotedIndex(line, '=')
		if eq < 1 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if !tomlKeyRe.MatchString(key) {
			continue
		}
		raw, _ := splitTOMLComment(strings.TrimSpace(line[eq+1:]))
		if strings.HasPrefix(raw, "[") && !strings.Contains(raw, "]") {
			for i+1 < len(lines) {
				i++
				next, _ := splitTOMLComment(strings.TrimSpace(lines[i]))
				raw += " " + next
				if strings.Contains(next, "]") {
					break
				}
			}
		}
		out[key] = parseTOMLScalar(raw)
	}
	return out
}

func TOMLValue(v any) string {
	switch t := v.(type) {
	case bool:
		if t { return "true" }
		return "false"
	case string:
		return strconv.Quote(t)
	case []string:
		parts := make([]string, len(t))
		for i, s := range t { parts[i] = strconv.Quote(s) }
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, len(t))
		for i, s := range t { parts[i] = TOMLValue(s) }
		return "[" + strings.Join(parts, ", ") + "]"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func validTOMLValue(v any) bool {
	switch t := v.(type) {
	case string, bool, int, int64, float64:
		return true
	case []string:
		return true
	case []any:
		for _, item := range t {
			switch item.(type) {
			case string, bool, int, int64, float64:
			default:
				return false
			}
		}
		return true
	default:
		return false
	}
}

func validateTOMLOverrides(overrides map[string]any) error {
	for key, value := range overrides {
		if !tomlKeyRe.MatchString(key) {
			return fmt.Errorf("invalid TOML key: %s", key)
		}
		if !validTOMLValue(value) {
			return fmt.Errorf("unsupported TOML value for key: %s", key)
		}
	}
	return nil
}

func TOMLPatch(text string, overrides map[string]any) string {
	used := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(text, "\\r", ""), "\\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \\t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "[") {
			continue
		}
		eq := unquotedIndex(trimmed, '=')
		if eq < 1 {
			continue
		}
		key := strings.TrimSpace(trimmed[:eq])
		if !tomlKeyRe.MatchString(key) {
			continue
		}
		if value, ok := overrides[key]; ok {
			_, comment := splitTOMLComment(trimmed[eq+1:])
			sep := trimmed[len(strings.TrimRight(trimmed[:eq], " \\t")):eq+1]
			indent := line[:len(line)-len(trimmed)]
			lines[i] = indent + key + sep + TOMLValue(value)
			if comment != "" { lines[i] += " " + strings.TrimSpace(comment) }
			used[key] = true
		}
	}
	missing := make([]string, 0)
	for key := range overrides {
		if !used[key] { missing = append(missing, key) }
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		out := strings.TrimRight(strings.Join(lines, "\\n"), "\\r\\n")
		out += "\\n\\n# --- added by DNSForge ---\\n"
		for _, key := range missing {
			out += key + " = " + TOMLValue(overrides[key]) + "\\n"
		}
		return out
	}
	return strings.Join(lines, "\\n")
}
