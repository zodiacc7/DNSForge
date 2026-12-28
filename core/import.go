package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var domainLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var domainLabel = regexp.MustCompile()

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

func validDomainName(s string) bool {
	s = strings.TrimSuffix(strings.TrimSpace(s), ".")
	if s == "" || len(s) > 253 || strings.Contains(s, "/") || net.ParseIP(s) != nil { return false }
	parts := strings.Split(s, ".")
	if len(parts) < 2 { return false }
	for _, p := range parts {
		if len(p) > 63 || !domainLabel.MatchString(p) { return false }
	}
	return true
}

func parseDomainGroup(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if !validDomainName(p) { return nil }
		out = append(out, p)
	}
	return out
}

func parseCodingMethod(s string) (int, bool) {
	v := strings.TrimSpace(s)
	if i := strings.LastIndex(v, ":"); i >= 0 { v = strings.TrimSpace(v[i+1:]) }
	v = strings.Trim(strings.TrimSpace(v), "\\\"' ,{}")
	v = strings.ToLower(v)
	switch v {
	case "0", "none":
		return 0, true
	case "1", "xor":
		return 1, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 0
}

type plainConfig struct {
	domains []string
	key string
	method int
}

func parsePlainPairs(input string) ([]plainConfig, int) {
	lines := make([]string, 0)
	for _, raw := range strings.Split(strings.ReplaceAll(input, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.Trim(line, "-") == "" { continue }
		lines = append(lines, line)
	}
	out := make([]plainConfig, 0)
	for i := 0; i < len(lines); {
		domains := parseDomainGroup(lines[i])
		if domains == nil { i++; continue }
		i++
		if i >= len(lines) { break }
		key := strings.TrimSpace(lines[i])
		if key == "" || parseDomainGroup(key) != nil { continue }
		i++
		method := 1
		if i < len(lines) {
			if parsed, ok := parseCodingMethod(lines[i]); ok {
				method = parsed
				i++
			}
		}
		out = append(out, plainConfig{domains: domains, key: key, method: method})
	}
	return out, len(lines)
}

func importPlainPairs(profilesDir, dataDir, input, selectedEngine string) (bool, string) {
	engine := strings.ToLower(strings.TrimSpace(selectedEngine))
	if engine == "" || engine == "auto" { engine = "masterdns" }
	configs, _ := parsePlainPairs(input)
	if len(configs) == 0 { return false, "no valid domain/key groups found" }
	created, skipped := 0, 0
	seen := existingDomainSet(profilesDir, dataDir)
	for index, cfg := range configs {
		domains := make([]string, 0, len(cfg.domains))
		for _, d := range cfg.domains {
			k := strings.ToLower(strings.TrimSuffix(d, "."))
			if seen[k] { skipped++; continue }
			seen[k] = true
			domains = append(domains, d)
		}
		if len(domains) == 0 { continue }
		name := SafeName(strings.ReplaceAll(domains[0], ".", "-"))
		if name == "" { name = fmt.Sprintf("imported-%d", index+1) }
		base := name
		for n := 2; fileExists(filepath.Join(profilesDir, name)); n++ { name = fmt.Sprintf("%s-%d", base, n) }
		ok, _ := CreateServer(profilesDir, dataDir, map[string]any{
			"name": name, "engine": engine, "domains": strings.Join(domains, ","),
			"key": cfg.key, "method": cfg.method, "overrides": "{}",
		})
		if ok { created++ } else { skipped++ }
	}
	if created == 0 { return false, fmt.Sprintf("no new configs imported (%d skipped)", skipped) }
	return true, fmt.Sprintf("%d imported, %d skipped", created, skipped)
}

func existingDomainSet(profilesDir, dataDir string) map[string]bool {
	seen := map[string]bool{}
	for _, sv := range ListServers(profilesDir, dataDir) {
		for _, d := range sv.Domains {
			seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))] = true
		}
	}
	return seen
}

func ImportShareLinks(profilesDir, dataDir, input, selectedEngine string) (bool, string) {
	if !strings.Contains(input, "://") {
		return importPlainPairs(profilesDir, dataDir, input, selectedEngine)
	}
	lines := strings.FieldsFunc(input, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) == 0 { return false, "no config links" }
	created, skipped := 0, 0
	seen := existingDomainSet(profilesDir, dataDir)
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
		engine := map[string]string{"soar":"soar","cottendns":"cottendns","cotten":"cottendns","masterdns":"masterdns","stormdns":"stormdns"}[scheme]
		if engine == "" { engine = strings.ToLower(firstValue(profile["engine"])) }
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
		resolvers, _ := profile["resolvers"].([]any)
		for _, r := range resolvers {
			v := strings.TrimSpace(firstValue(r))
			if v != "" && v != "auto" { resolverSet[v] = true }
		}
		if domain == "" || key == "" { skipped++; continue }
		domains := parseDomainGroup(domain)
		if len(domains) == 0 { skipped++; continue }
		unique := make([]string, 0, len(domains))
		for _, d := range domains {
			k := strings.ToLower(strings.TrimSuffix(d, "."))
			if seen[k] { skipped++; continue }
			seen[k] = true
			unique = append(unique, d)
		}
		if len(unique) == 0 { continue }
		baseName := name
		for n := 2; fileExists(filepath.Join(profilesDir, name)); n++ { name = fmt.Sprintf("%s-%d", baseName, n) }
		ok, _ := CreateServer(profilesDir, dataDir, map[string]any{
			"name": name, "engine": engine, "domains": strings.Join(unique, ","),
			"key": key, "method": method, "overrides": "{}",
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
