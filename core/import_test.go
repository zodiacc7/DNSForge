package core

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestImportCottenDNSShareLink(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0755); err != nil { t.Fatal(err) }
	payload := map[string]any{"profile": map[string]any{
		"name": "Imported Cotten",
		"resolvers": []string{"1.1.1.1", "8.8.8.8"},
		"server": map[string]any{
			"domain": []string{"first.example.test", "second.example.test"},
			"encryption_key": []string{"first-key", "second-key"},
			"encryption_method": []int{5, 3},
		},
	}}
	raw, err := json.Marshal(payload)
	if err != nil { t.Fatal(err) }
	link := "cottendns://" + base64.RawURLEncoding.EncodeToString(raw)
	ok, msg := ImportShareLinks(profiles, data, link, "auto")
	if !ok { t.Fatalf("import failed: %s", msg) }
	sv := GetServer(profiles, data, "Imported-Cotten")
	if sv == nil { t.Fatal("imported profile not found") }
	if sv.Engine != "cottendns" { t.Fatalf("engine = %q", sv.Engine) }
	if len(sv.Domains) != 1 || sv.Domains[0] != "first.example.test" { t.Fatalf("domains = %#v", sv.Domains) }
	cfg, err := os.ReadFile(sv.ConfigPath)
	if err != nil { t.Fatal(err) }
	values := TOMLParse(string(cfg))
	if values["ENCRYPTION_KEY"] != "first-key" { t.Fatalf("key = %#v", values["ENCRYPTION_KEY"]) }
	if int(toInt(values["DATA_ENCRYPTION_METHOD"], -1)) != 5 { t.Fatalf("method = %#v", values["DATA_ENCRYPTION_METHOD"]) }
	resolvers, err := os.ReadFile(filepath.Join(root, "resolvers.txt"))
	if err != nil { t.Fatal(err) }
	if string(resolvers) != "1.1.1.1\n8.8.8.8\n" { t.Fatalf("resolvers = %q", resolvers) }
}

func TestImportSoarShareLink(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0755); err != nil { t.Fatal(err) }
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	payload := map[string]any{"profile": map[string]any{
		"name": "Imported Soar",
		"resolvers": []string{"9.9.9.9"},
		"server": map[string]any{"domain": "soar.example.test", "public_key": key},
	}}
	raw, err := json.Marshal(payload)
	if err != nil { t.Fatal(err) }
	link := "soar://" + base64.RawURLEncoding.EncodeToString(raw)
	ok, msg := ImportShareLinks(profiles, data, link, "auto")
	if !ok { t.Fatalf("import failed: %s", msg) }
	sv := GetServer(profiles, data, "Imported-Soar")
	if sv == nil || sv.Engine != "soar" { t.Fatalf("profile = %#v", sv) }
	if len(sv.Domains) != 1 || sv.Domains[0] != "soar.example.test" { t.Fatalf("domains = %#v", sv.Domains) }
}
