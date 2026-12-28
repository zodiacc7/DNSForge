package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func firstItem(v any) any {
	if a, ok := v.([]any); ok && len(a) > 0 { return a[0] }
	if a, ok := v.([]string); ok && len(a) > 0 { return a[0] }
	return v
}

func firstValue(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		if len(x) > 0 { return firstValue(x[0]) }
	case []string:
		if len(x) > 0 { return strings.TrimSpace(x[0]) }
	}
	return ""
}

func decodeSharePayload(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{") {
		var v map[string]any
		err := json.Unmarshal([]byte(raw), &v)
		return v, err
	}
	raw = strings.TrimPrefix(raw, "//")
	raw, _ = url.PathUnescape(raw)
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		b, err := enc.DecodeString(raw)
		if err != nil { continue }
		var v map[string]any
		if json.Unmarshal(b, &v) == nil { return v, nil }
	}
	return nil, fmt.Errorf("invalid Base64/JSON payload")
}

func importPlainPairs(profilesDir, dataDir, input, selectedEngine string) (bool, string) {
	engine := strings.ToLower(strings.TrimSpace(selectedEngine))
	if engine == "" || engine == "auto" { engine = "masterdns" }
	lines := make([]string, 0)
	for _, raw := range strings.Split(strings.ReplaceAll(input, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line != "" && !strings.HasPrefix(line, "#") { lines = append(lines, line) }
	}
	if len(lines) < 2 || len(lines)%2 != 0 {
		return false, "plain config format requires domain/key pairs, one value per line"
	}
	created := 0
	for i := 0; i < len(lines); i += 2 {
		domain, key := lines[i], lines[i+1]
		name := SafeName(strings.ReplaceAll(domain, ".", "-"))
		if name == "" { name = fmt.Sprintf("imported-%d", i/2+1) }
		base := name
		for n := 2; fileExists(filepath.Join(profilesDir, name)); n++ { name = fmt.Sprintf("%s-%d", base, n) }
		ok, _ := CreateServer(profilesDir, dataDir, map[string]any{
			"name": name, "engine": engine, "domains": domain, "key": key,
			"method": 1, "overrides": "{}",
		})
		if ok { created++ }
	}
	if created == 0 { return false, "no configs imported; check engine and key format" }
	return true, fmt.Sprintf("%d imported", created)
}

func ImportShareLinks(profilesDir, dataDir, input, selectedEngine string) (bool, string) {
	if !strings.Contains(input, "://") {
		return importPlainPairs(profilesDir, dataDir, input, selectedEngine)
	}
	lines := strings.FieldsFunc(input, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) == 0 { return false, "no config links" }
	created, skipped := 0, 0
	resolverSet := map[string]bool{}
	resolverPath := filepath.Join(filepath.Dir(profilesDir), "resolvers.txt")
	if b, err := os.ReadFile(resolverPath); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line != "" { resolverSet[line] = true }
		}
	}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") { continue }
		pos := strings.Index(line, "://")
		if pos < 1 { skipped++; continue }
		scheme := strings.ToLower(line[:pos])
		payload, err := decodeSharePayload(line[pos+3:])
		if err != nil { skipped++; continue }
		profile, _ := payload["profile"].(map[string]any)
		if profile == nil { profile = payload }
		server, _ := profile["server"].(map[string]any)
		if server == nil { skipped++; continue }
		engine := map[string]string{
			"soar": "soar", "cottendns": "cottendns", "cotten": "cottendns",
			"masterdns": "masterdns", "stormdns": "stormdns",
		}[scheme]
		if engine == "" {
			if x, ok := profile["engine"].(string); ok { engine = strings.ToLower(x) }
		}
		if selectedEngine != "" && selectedEngine != "auto" { engine = selectedEngine }
		if engine == "" { skipped++; continue }
		domain := firstValue(server["domain"])
		key := firstValue(server["public_key"])
		if key == "" { key = firstValue(server["encryption_key"]) }
		if key == "" { key = firstValue(server["key"]) }
		methodValue := firstItem(server["encryption_method"])
		if methodValue == nil { methodValue = firstItem(server["method"]) }
		method := int(toInt(methodValue, 1))
		name := SafeName(firstValue(profile["name"]))
		if name == "" { name = SafeName(fmt.Sprintf("%s-%d", strings.ReplaceAll(domain, ".", "-"), i+1)) }
		if name == "" { name = fmt.Sprintf("imported-%d", i+1) }
		baseName := name
		for n := 2; fileExists(filepath.Join(profilesDir, name)); n++ { name = fmt.Sprintf("%s-%d", baseName, n) }
		resolvers, _ := profile["resolvers"].([]any)
		for _, r := range resolvers {
			v := strings.TrimSpace(firstValue(r))
			if v != "" && v != "auto" { resolverSet[v] = true }
		}
		if len(resolverSet) > 0 {
			_ = os.MkdirAll(filepath.Dir(resolverPath), 0755)
			all := make([]string, 0, len(resolverSet))
			for r := range resolverSet { all = append(all, r) }
			sort.Strings(all)
			_ = os.WriteFile(resolverPath, []byte(strings.Join(all, "\n")+"\n"), 0644)
		}
		if domain == "" || key == "" { skipped++; continue }
		ok, _ := CreateServer(profilesDir, dataDir, map[string]any{
			"name": name, "engine": engine, "domains": domain, "key": key,
			"method": method, "resolvers_text": "", "overrides": "{}",
		})
		if ok { created++ } else { skipped++ }
	}
	if len(resolverSet) > 0 {
		_ = os.MkdirAll(filepath.Dir(resolverPath), 0755)
		all := make([]string, 0, len(resolverSet))
		for r := range resolverSet { all = append(all, r) }
		sort.Strings(all)
		_ = os.WriteFile(resolverPath, []byte(strings.Join(all, "\n")+"\n"), 0644)
	}
	if created == 0 { return false, fmt.Sprintf("no configs imported (%d skipped)", skipped) }
	return true, fmt.Sprintf("%d imported, %d skipped", created, skipped)
}
