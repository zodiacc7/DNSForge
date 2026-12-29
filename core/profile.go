package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Server is one tunnel profile: the engine template + the only three things
// that differ per server (domains, key, method) + optional overrides.
type Server struct {
	Name             string   `json:"name"`
	Dir              string   `json:"-"`
	ConfigPath       string   `json:"-"`
	Domains          []string `json:"domains"`
	Port             int      `json:"port"`
	ListenIP         string   `json:"listen_ip"`
	EncryptionMethod any      `json:"encryption_method"`
	KeyMasked        string   `json:"key_masked"`
	HasKey           bool     `json:"has_key"`
	Duplication      any      `json:"duplication"`
	Engine           string   `json:"engine"`
	EngineLabel      string   `json:"engine_label"`
	ResolversCount   int      `json:"resolvers_count"`
	ResolversFile    string   `json:"-"`
	ResolverSet      string   `json:"resolver_set"`
	ResolverSetMissing bool   `json:"resolver_set_missing,omitempty"`
	InsecureOpen     bool     `json:"insecure_open_proxy"`
}

type serverMeta struct {
	Engine        string          `json:"engine"`
	ExtraOverride json.RawMessage `json:"extra_overrides,omitempty"`
	Method        int             `json:"method,omitempty"`
	ResolverSet   string          `json:"resolver_set,omitempty"`
}

func MaskKey(k string) string {
	if k == "" { return "" }
	return "••••••••"
}

// ListServers reads every profile under profilesDir.
func ListServers(profilesDir, dataDir string) []Server {
	engines := LoadEngines(dataDir)
	out := []Server{}
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		dir := filepath.Join(profilesDir, name)
		cfgPath := filepath.Join(dir, "client_config.toml")
		b, err := os.ReadFile(cfgPath)
		if err != nil {
			continue
		}
		cfg, parseErr := TOMLParseChecked(string(b))
		if parseErr != nil { continue }
		meta := serverMeta{Engine: "masterdns"}
		if mb, err := os.ReadFile(filepath.Join(dir, "server.json")); err == nil {
			if json.Unmarshal(mb, &meta) != nil { continue }
		} else if !os.IsNotExist(err) { continue }
		sv := Server{
			Name: name, Dir: dir, ConfigPath: cfgPath,
			Domains:          toStrSlice(cfg["DOMAINS"]),
			Port:             int(toInt(cfg["LISTEN_PORT"], 18000)),
			ListenIP:         toString2(cfg["LISTEN_IP"], "127.0.0.1"),
			EncryptionMethod: cfg["DATA_ENCRYPTION_METHOD"],
			KeyMasked:        MaskKey(toString2(cfg["ENCRYPTION_KEY"], "")),
			HasKey:           toString2(cfg["ENCRYPTION_KEY"], "") != "",
			Duplication:      cfg["PACKET_DUPLICATION_COUNT"],
			Engine:           meta.Engine,
			ResolverSet:      meta.ResolverSet,
		}
		if eng, ok := engines[meta.Engine]; ok {
			sv.EngineLabel = eng.Label
		} else {
			sv.EngineLabel = meta.Engine
		}
		if meta.ResolverSet != "" {
			rp := filepath.Join(dataDir, "resolver-sets", SafeName(meta.ResolverSet)+".txt")
			sv.ResolversFile = rp
			if fileExists(rp) { sv.ResolversCount = len(readNonEmptyLines(rp)) } else { sv.ResolverSetMissing = true }
		} else if sv.ResolversFile == "" {
			if rp := filepath.Join(dir, "client_resolvers.txt"); fileExists(rp) {
				sv.ResolversFile = rp
				sv.ResolversCount = len(readNonEmptyLines(rp))
			} else {
				rp = filepath.Join(filepath.Dir(profilesDir), "resolvers.txt")
				if fileExists(rp) {
					sv.ResolversFile = rp
					sv.ResolversCount = len(readNonEmptyLines(rp))
				}
			}
		}
		sv.InsecureOpen = sv.ListenIP == "0.0.0.0" && toString2(cfg["SOCKS5_AUTH"], "false") != "true" && cfg["SOCKS5_AUTH"] != true
		out = append(out, sv)
	}
	return out
}

func GetServer(profilesDir, dataDir, name string) *Server {
	for _, s := range ListServers(profilesDir, dataDir) {
		if s.Name == name {
			return &s
		}
	}
	return nil
}

func hasConcreteResolverText(text string) bool {
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line != "" && !strings.Contains(line, "/") {
			return true
		}
	}
	return false
}

func hasConcreteResolverValue(value any) bool {
	switch v := value.(type) {
	case string:
		return hasConcreteResolverText(v)
	case []string:
		for _, item := range v { if hasConcreteResolverText(item) { return true } }
	case []any:
		for _, item := range v { if hasConcreteResolverValue(item) { return true } }
	case map[string]any:
		return hasTemplateResolverField(v)
	}
	return false
}

func hasTemplateResolverField(values map[string]any) bool {
	for key, value := range values {
		if strings.EqualFold(key, "RESOLVERS") && hasConcreteResolverValue(value) { return true }
		if nested, ok := value.(map[string]any); ok && hasTemplateResolverField(nested) { return true }
	}
	return false
}

func hasTemplateSoarResolvers(dataDir string) bool {
	tpl, err := GetTemplate(dataDir, "soar")
	if err != nil { return false }
	values, err := TOMLParseChecked(tpl)
	return err == nil && hasTemplateResolverField(values)
}

func hasSoarResolverSource(profilesDir, dataDir, candidateText, existingPath string) bool {
	if strings.TrimSpace(candidateText) != "" {
		return hasConcreteResolverText(candidateText) || hasTemplateSoarResolvers(dataDir)
	}
	if existingPath != "" {
		if b, err := os.ReadFile(existingPath); err == nil {
			return hasConcreteResolverText(string(b)) || hasTemplateSoarResolvers(dataDir)
		}
	}
	for _, path := range []string{
		filepath.Join(filepath.Dir(profilesDir), "resolvers.txt"),
		filepath.Join(dataDir, "resolvers.txt"),
	} {
		if b, err := os.ReadFile(path); err == nil && hasConcreteResolverText(string(b)) {
			return true
		}
	}
	return hasTemplateSoarResolvers(dataDir)
}

func validateEngineKey(engine, key string) error {
	if engine != "soar" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(decoded) != 32 {
		return fmt.Errorf("Soar requires a base64-encoded Ed25519 public key (32 bytes)")
	}
	return nil
}

func domainKey(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

func duplicateDomains(profilesDir, dataDir, current string, domains []string) string {
	seen := map[string]bool{}
	for _, sv := range ListServers(profilesDir, dataDir) {
		if sv.Name == current { continue }
		for _, d := range sv.Domains { seen[domainKey(d)] = true }
	}
	local := map[string]bool{}
	for _, d := range domains {
		k := domainKey(d)
		if k == "" || seen[k] || local[k] { return d }
		local[k] = true
	}
	return ""
}

func splitDomains(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
	out := []string{}
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// CreateServer generates a profile from the engine template.
func CreateServer(profilesDir, dataDir string, p map[string]any) (bool, string) {
	name := SafeName(toString2(p["name"], ""))
	if name == "" {
		return false, ErrInvalidName.Error()
	}
	engine := toString2(p["engine"], "masterdns")
	engines := LoadEngines(dataDir)
	eng, ok := engines[engine]
	if !ok {
		return false, ErrUnknownEngine.Error()
	}
	dir := filepath.Join(profilesDir, name)
	if fileExists(dir) {
		return false, ErrExists.Error()
	}
	created := false
	defer func() { if !created { _ = os.RemoveAll(dir) } }()
	domains := splitDomains(toString2(p["domains"], ""))
	if len(domains) == 0 {
		return false, ErrNoDomains.Error()
	}
	for _, domain := range domains {
		if !validDomainName(domain) { return false, fmt.Sprintf("invalid domain: %s", domain) }
	}
	if dup := duplicateDomains(profilesDir, dataDir, "", domains); dup != "" {
		return false, fmt.Sprintf("domain already exists: %s", dup)
	}
	key := strings.TrimSpace(toString2(p["key"], ""))
	method := int(toInt(p["method"], float64(1)))
	if method != 0 && key == "" {
		return false, ErrKeyRequired.Error()
	}
	if err := validateEngineKey(engine, key); err != nil {
		return false, err.Error()
	}
	resolverText := strings.TrimSpace(toString2(p["resolvers_text"], ""))
	resolverSet := SafeName(toString2(p["resolver_set"], ""))
	resolverPath := ""
	if resolverSet != "" {
		resolverPath = filepath.Join(dataDir, "resolver-sets", resolverSet+".txt")
		if !fileExists(resolverPath) { return false, "selected resolver set does not exist" }
	}
	if engine == "soar" && !hasSoarResolverSource(profilesDir, dataDir, resolverText, resolverPath) {
		return false, "Soar requires at least one concrete resolver address; CIDR-only lists are not supported"
	}
	overrides := map[string]any{}
	if raw := toString2(p["overrides"], ""); raw != "" {
		if err := json.Unmarshal([]byte(raw), &overrides); err != nil {
			return false, ErrBadOverrides.Error()
		}
	}
	if err := validateTOMLOverrides(overrides); err != nil { return false, err.Error() }
	tpl, err := GetTemplate(dataDir, engine)
	if err != nil {
		return false, err.Error()
	}
	port := int(toInt(p["listen_port"], float64(18100+len(ListServers(profilesDir, dataDir))+1)))
	patch := map[string]any{
		"DOMAINS":                domains,
		"ENCRYPTION_KEY":         key,
		"DATA_ENCRYPTION_METHOD": method,
		"LISTEN_PORT":            port,
		"LISTEN_IP":              "127.0.0.1",
	}
	for k, v := range overrides {
		if k == "LISTEN_IP" || k == "LISTEN_PORT" || k == "SOCKS5_AUTH" { continue }
		patch[k] = v
	}
	var text string
	if eng.Format == "toml" {
		text, err = TOMLPatchChecked(tpl, patch)
		if err != nil { return false, err.Error() }
	} else {
		text = tpl
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err.Error()
	}
	if err := atomicWriteFile(filepath.Join(dir, "client_config.toml"), []byte(text), 0o600); err != nil {
		return false, err.Error()
	}
	if res := resolverText; res != "" {
		if err := atomicWriteFile(filepath.Join(dir, "client_resolvers.txt"), []byte(res+"\n"), 0o600); err != nil { return false, err.Error() }
	}
	// The engine binary is deliberately NOT stored per profile: it is resolved
	// at launch time (see Manager.engineBinary), so profiles never pin a stale path.
	extraRaw, _ := json.Marshal(overrides)
	meta := serverMeta{Engine: engine, Method: method, ResolverSet: resolverSet, ExtraOverride: extraRaw}
	mb, err := json.MarshalIndent(meta, "", "  ")
	if err != nil { return false, err.Error() }
	if err := atomicWriteFile(filepath.Join(dir, "server.json"), mb, 0o600); err != nil { return false, err.Error() }
	created = true
	return true, fmt.Sprintf("server %s created", name)
}

// UpdateServer patches only the differing keys (manual edits are preserved).
func UpdateServer(profilesDir, dataDir string, p map[string]any) (bool, string) {
	name := SafeName(toString2(p["name"], ""))
	dir := filepath.Join(profilesDir, name)
	cfgPath := filepath.Join(dir, "client_config.toml")
	if !fileExists(cfgPath) {
		return false, ErrNotFound.Error()
	}
	b, err := os.ReadFile(cfgPath)
	if err != nil { return false, err.Error() }
	sv := GetServer(profilesDir, dataDir, name)
	if sv == nil {
		return false, ErrNotFound.Error()
	}
	if sv.Engine == "soar" {
		candidate := ""
		existing := sv.ResolversFile
		if rawSet, ok := p["resolver_set"]; ok {
			existing = ""
			if set := SafeName(toString2(rawSet, "")); set != "" {
				existing = filepath.Join(dataDir, "resolver-sets", set+".txt")
			}
		}
		if raw, ok := p["resolvers_text"]; ok {
			candidate = toString2(raw, "")
			if strings.TrimSpace(candidate) == "" {
				existing = ""
			}
		}
		if !hasSoarResolverSource(profilesDir, dataDir, candidate, existing) {
			return false, "Soar requires at least one concrete resolver address; CIDR-only lists are not supported"
		}
	}
	patch := map[string]any{}
	if rawDomains, ok := p["domains"]; ok {
		domains := splitDomains(toString2(rawDomains, ""))
		if len(domains) == 0 { return false, ErrNoDomains.Error() }
		for _, domain := range domains {
			if !validDomainName(domain) { return false, fmt.Sprintf("invalid domain: %s", domain) }
		}
		if dup := duplicateDomains(profilesDir, dataDir, name, domains); dup != "" {
			return false, fmt.Sprintf("domain already exists: %s", dup)
		}
		patch["DOMAINS"] = domains
	}
	if k := strings.TrimSpace(toString2(p["key"], "")); k != "" {
		if err := validateEngineKey(sv.Engine, k); err != nil {
			return false, err.Error()
		}
		patch["ENCRYPTION_KEY"] = k
	}
	if m, ok := p["method"]; ok && m != nil {
		patch["DATA_ENCRYPTION_METHOD"] = int(toInt(m, float64(1)))
	}
	ov := map[string]any{}
	if raw := toString2(p["overrides"], ""); raw != "" && raw != "{}" {
		if err := json.Unmarshal([]byte(raw), &ov); err != nil {
			return false, ErrBadOverrides.Error()
		}
		if err := validateTOMLOverrides(ov); err != nil { return false, err.Error() }
		for k, v := range ov {
			if k == "LISTEN_IP" || k == "LISTEN_PORT" || k == "SOCKS5_AUTH" { continue }
			patch[k] = v
		}
	}
	if len(patch) > 0 {
		patched, patchErr := TOMLPatchChecked(string(b), patch)
		if patchErr != nil { return false, patchErr.Error() }
		if err := atomicWriteFile(cfgPath, []byte(patched), 0o600); err != nil { return false, err.Error() }
	}
	if raw, ok := p["overrides"]; ok {
		meta := serverMeta{Engine: sv.Engine}
		if mb, err := os.ReadFile(filepath.Join(dir, "server.json")); err == nil { _ = json.Unmarshal(mb, &meta) }
		if strings.TrimSpace(toString2(raw, "")) == "" { ov = map[string]any{} }
		extraRaw, err := json.Marshal(ov)
		if err != nil { return false, err.Error() }
		meta.ExtraOverride = extraRaw
		mb, err := json.MarshalIndent(meta, "", "  ")
		if err != nil { return false, err.Error() }
		if err := os.WriteFile(filepath.Join(dir, "server.json"), mb, 0o600); err != nil { return false, err.Error() }
	}
	if raw, ok := p["resolver_set"]; ok {
		meta := serverMeta{Engine: sv.Engine}
		if mb, err := os.ReadFile(filepath.Join(dir, "server.json")); err == nil { _ = json.Unmarshal(mb, &meta) }
		meta.ResolverSet = SafeName(toString2(raw, ""))
		if meta.ResolverSet != "" && !fileExists(filepath.Join(dataDir, "resolver-sets", meta.ResolverSet+".txt")) { return false, "selected resolver set does not exist" }
		if mb, err := json.MarshalIndent(meta, "", "  "); err == nil {
			if err := os.WriteFile(filepath.Join(dir, "server.json"), mb, 0o600); err != nil { return false, err.Error() }
		}
	}
	if res, ok := p["resolvers_text"]; ok {
		rp := filepath.Join(dir, "client_resolvers.txt")
		if s := strings.TrimSpace(fmt.Sprintf("%v", res)); s != "" {
			if err := atomicWriteFile(rp, []byte(s+"\n"), 0o600); err != nil { return false, err.Error() }
		} else if fileExists(rp) {
			if err := os.Remove(rp); err != nil && !os.IsNotExist(err) { return false, err.Error() } // fall back to the shared resolvers file
		}
	}
	return true, "server updated"
}

func DeleteServer(profilesDir, name string) (bool, string) {
	safe := SafeName(name)
	if safe == "" {
		// An invalid name must never resolve to the profiles dir itself.
		return false, ErrInvalidName.Error()
	}
	dir := filepath.Join(profilesDir, safe)
	if !fileExists(dir) {
		return false, ErrNotFound.Error()
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, err.Error()
	}
	return true, "deleted"
}

// ---------------------------------------------------------------- helpers
func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func readNonEmptyLines(p string) []string {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if ln != "" && !strings.HasPrefix(ln, "#") {
			out = append(out, ln)
		}
	}
	return out
}

func toStrSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		return toStringSlice(t)
	default:
		return nil
	}
}

func toInt(v any, def float64) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err == nil {
			return f
		}
	}
	return def
}

func toString2(v any, def string) string {
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	default:
		if v == nil {
			return def
		}
		return fmt.Sprintf("%v", v)
	}
}
