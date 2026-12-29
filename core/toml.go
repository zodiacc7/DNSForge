package core

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

var tomlKeyRe = regexp.MustCompile("^[A-Za-z0-9_]+$")

func normalizeTOMLValue(value any) any {
	switch v := value.(type) {
	case []any:
		allStrings := true
		for i := range v {
			v[i] = normalizeTOMLValue(v[i])
			if _, ok := v[i].(string); !ok {
				allStrings = false
			}
		}
		if allStrings {
			out := make([]string, len(v))
			for i := range v {
				out[i] = v[i].(string)
			}
			return out
		}
		return v
	case map[string]any:
		for key, item := range v {
			v[key] = normalizeTOMLValue(item)
		}
		return v
	default:
		return value
	}
}

func TOMLParseChecked(text string) (map[string]any, error) {
	out := map[string]any{}
	if err := toml.Unmarshal([]byte(text), &out); err != nil {
		return nil, fmt.Errorf("parse TOML: %w", err)
	}
	for key, value := range out {
		out[key] = normalizeTOMLValue(value)
	}
	return out, nil
}

func TOMLParse(text string) map[string]any {
	out, err := TOMLParseChecked(text)
	if err != nil {
		return map[string]any{}
	}
	return out
}

// tomlQuote returns a TOML basic string. strconv.Quote is not used: it can emit
// \a, \v and \xNN escapes, which TOML does not accept.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func TOMLValue(value any) string {
	switch v := value.(type) {
	case string:
		return tomlQuote(v)
	case []string:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = tomlQuote(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = TOMLValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		data, err := toml.Marshal(map[string]any{"value": value})
		if err != nil {
			return ""
		}
		_, encoded, ok := strings.Cut(string(data), "=")
		if !ok {
			return ""
		}
		return strings.TrimSpace(encoded)
	}
}

func validTOMLValue(value any) bool {
	switch v := value.(type) {
	case string, bool, int, int64:
		return true
	case float64:
		return !math.IsNaN(v) && !math.IsInf(v, 0)
	case []string:
		return true
	case []any:
		for _, item := range v {
			switch x := item.(type) {
			case string, bool, int, int64:
			case float64:
				if math.IsNaN(x) || math.IsInf(x, 0) {
					return false
				}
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

func splitTOMLComment(line string) (string, string) {
	quoted, escaped := false, false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && quoted {
			escaped = true
			continue
		}
		if ch == '"' {
			quoted = !quoted
			continue
		}
		if ch == '#' && !quoted {
			j := i
			for j > 0 && (line[j-1] == ' ' || line[j-1] == '\t') {
				j--
			}
			return line[:j], line[j:]
		}
	}
	return line, ""
}

func unquotedIndex(line string, target byte) int {
	quoted, escaped := false, false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && quoted {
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

func tomlArrayComplete(value string) bool {
	depth, quoted, escaped := 0, false, false
	started := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if quoted {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				quoted = false
			}
			continue
		}
		switch ch {
		case '"':
			quoted = true
		case '[':
			depth++
			started = true
		case ']':
			depth--
			if started && depth == 0 {
				return true
			}
		}
	}
	return started && depth == 0
}

// tomlValueEnd returns the index of the last line of the value that starts on
// line i (rawFirst is the text after '=' on that line, comments included) and
// the value text joined across those lines, comments removed.
func tomlValueEnd(lines []string, i int, rawFirst string) (int, string) {
	raw, _ := splitTOMLComment(rawFirst)
	end := i
	if strings.HasPrefix(strings.TrimSpace(raw), "[") && !tomlArrayComplete(raw) {
		for j := i + 1; j < len(lines); j++ {
			next, _ := splitTOMLComment(lines[j])
			raw += " " + strings.TrimSpace(next)
			end = j
			if tomlArrayComplete(raw) {
				break
			}
		}
	}
	return end, raw
}

// TOMLRemoveKeysChecked deletes top-level assignments for the given keys (table
// bodies are left alone) and returns the validated result.
func TOMLRemoveKeysChecked(text string, keys []string) (string, error) {
	if len(keys) == 0 {
		return text, nil
	}
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[k] = true
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	kept := make([]string, 0, len(lines))
	inTable := false
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimLeft(lines[i], " \t")
		if strings.HasPrefix(trimmed, "[") {
			inTable = true
		}
		eq := -1
		if !inTable && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			eq = unquotedIndex(trimmed, '=')
		}
		if eq < 1 {
			kept = append(kept, lines[i])
			continue
		}
		key := strings.TrimSpace(trimmed[:eq])
		end, _ := tomlValueEnd(lines, i, trimmed[eq+1:])
		if !drop[key] {
			kept = append(kept, lines[i:end+1]...)
		}
		i = end
	}
	patched := strings.Join(kept, "\n")
	if _, err := TOMLParseChecked(patched); err != nil {
		return "", fmt.Errorf("validate TOML after removing keys: %w", err)
	}
	return patched, nil
}

func TOMLPatchChecked(text string, overrides map[string]any) (string, error) {
	if err := validateTOMLOverrides(overrides); err != nil {
		return "", err
	}
	if _, err := TOMLParseChecked(text); err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	used := map[string]bool{}
	inTable := false
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimLeft(lines[i], " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			inTable = true
			continue
		}
		if inTable {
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
		value, ok := overrides[key]
		if !ok {
			// a multi-line array that is not being patched: skip its continuation
			// lines so one of them (e.g. "[...]") is not read as a table header
			if end, _ := tomlValueEnd(lines, i, trimmed[eq+1:]); end > i {
				i = end
			}
			continue
		}
		raw, comment := splitTOMLComment(trimmed[eq+1:])
		endLine := i
		if strings.HasPrefix(strings.TrimSpace(raw), "[") && !tomlArrayComplete(raw) {
			for j := i + 1; j < len(lines); j++ {
				next, nextComment := splitTOMLComment(lines[j])
				raw += " " + strings.TrimSpace(next)
				endLine = j
				if nextComment != "" && comment == "" {
					comment = nextComment
				}
				if tomlArrayComplete(raw) {
					break
				}
			}
		}
		after := trimmed[eq+1:]
		spacesAfterEq := after[:len(after)-len(strings.TrimLeft(after, " \t"))]
		sep := trimmed[len(key):eq+1] + spacesAfterEq
		indent := lines[i][:len(lines[i])-len(trimmed)]
		lines[i] = indent + key + sep + TOMLValue(value) + comment
		if endLine > i {
			lines = append(lines[:i+1], lines[endLine+1:]...)
		}
		used[key] = true
	}
	missing := make([]string, 0)
	for key := range overrides {
		if !used[key] {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		insertAt := len(lines)
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "[") {
				insertAt = i
				break
			}
		}
		added := []string{"", "# --- added by DNSForge ---"}
		for _, key := range missing {
			added = append(added, key+" = "+TOMLValue(overrides[key]))
		}
		lines = append(lines[:insertAt], append(added, lines[insertAt:]...)...)
	}
	patched := strings.Join(lines, "\n")
	if _, err := TOMLParseChecked(patched); err != nil {
		return "", fmt.Errorf("validate patched TOML: %w", err)
	}
	return patched, nil
}

func TOMLPatch(text string, overrides map[string]any) string {
	patched, err := TOMLPatchChecked(text, overrides)
	if err != nil {
		return text
	}
	return patched
}
