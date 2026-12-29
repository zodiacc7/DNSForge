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
	if err := os.MkdirAll(profiles, 0755); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"profile": map[string]any{
		"name":      "Imported Cotten",
		"resolvers": []string{"1.1.1.1", "8.8.8.8"},
		"server": map[string]any{
			"domain":            []string{"first.example.test", "second.example.test"},
			"encryption_key":    []string{"first-key", "second-key"},
			"encryption_method": []int{5, 3},
		},
	}}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	link := "cottendns://" + base64.RawURLEncoding.EncodeToString(raw)
	ok, msg := ImportShareLinks(profiles, data, link, "auto")
	if !ok {
		t.Fatalf("import failed: %s", msg)
	}
	sv := GetServer(profiles, data, "Imported-Cotten")
	if sv == nil {
		t.Fatal("imported profile not found")
	}
	if sv.Engine != "cottendns" {
		t.Fatalf("engine = %q", sv.Engine)
	}
	if len(sv.Domains) != 1 || sv.Domains[0] != "first.example.test" {
		t.Fatalf("domains = %#v", sv.Domains)
	}
	cfg, err := os.ReadFile(sv.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	values := TOMLParse(string(cfg))
	if values["ENCRYPTION_KEY"] != "first-key" {
		t.Fatalf("key = %#v", values["ENCRYPTION_KEY"])
	}
	if int(toInt(values["DATA_ENCRYPTION_METHOD"], -1)) != 5 {
		t.Fatalf("method = %#v", values["DATA_ENCRYPTION_METHOD"])
	}
	resolvers, err := os.ReadFile(filepath.Join(sv.Dir, "client_resolvers.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(resolvers) != "1.1.1.1\n8.8.8.8\n" {
		t.Fatalf("resolvers = %q", resolvers)
	}
}

func TestImportSoarShareLink(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0755); err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	payload := map[string]any{"profile": map[string]any{
		"name":      "Imported Soar",
		"resolvers": []string{"9.9.9.9"},
		"server":    map[string]any{"domain": "soar.example.test", "public_key": key},
	}}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	link := "soar://" + base64.RawURLEncoding.EncodeToString(raw)
	ok, msg := ImportShareLinks(profiles, data, link, "auto")
	if !ok {
		t.Fatalf("import failed: %s", msg)
	}
	sv := GetServer(profiles, data, "Imported-Soar")
	if sv == nil || sv.Engine != "soar" {
		t.Fatalf("profile = %#v", sv)
	}
	if len(sv.Domains) != 1 || sv.Domains[0] != "soar.example.test" {
		t.Fatalf("domains = %#v", sv.Domains)
	}
}

func TestImportPlainDomainKeyPairs(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0755); err != nil {
		t.Fatal(err)
	}
	input := "t1.example.com\nc8328f9d541860df1637b9b3ed7b990e\n\nt3.example.com\n9d7aedcaf1f94e784a24fdfc1348a337"
	ok, msg := ImportShareLinks(profiles, data, input, "masterdns")
	if !ok {
		t.Fatalf("import failed: %s", msg)
	}
	servers := ListServers(profiles, data)
	if len(servers) != 2 {
		t.Fatalf("got %d servers", len(servers))
	}
	if servers[0].ResolversCount != 0 {
		t.Fatalf("unexpected resolvers count: %d", servers[0].ResolversCount)
	}
}

func TestParsePlainGroupedResolversAndCodingMethods(t *testing.T) {
	input := "a.example.com,b.example.com\n0123456789abcdef0123456789abcdef\n\\\"data-encryption-method\\\": \\\"5\\\"\n\nc.example.com\nTelegramChannel@link_dakheli_app\nxor"
	got, _ := parsePlainPairs(input)
	if len(got) != 2 {
		t.Fatalf("got %d groups", len(got))
	}
	if len(got[0].domains) != 2 || got[0].domains[1] != "b.example.com" {
		t.Fatalf("first group = %#v", got[0])
	}
	if got[0].method != 5 {
		t.Fatalf("first method = %d", got[0].method)
	}
	if got[1].method != 1 {
		t.Fatalf("second method = %d", got[1].method)
	}
}

func TestImportPlainSkipsDuplicateDomainsAcrossKeys(t *testing.T) {
	root := t.TempDir()
	profiles := filepath.Join(root, "profiles")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(profiles, 0755); err != nil {
		t.Fatal(err)
	}
	input := "dup.example.com\nfirst-key-1234567890123456789012\n\nunique.example.com\nsecond-key-123456789012345678901\n\ndup.example.com\nthird-key-1234567890123456789012"
	ok, msg := ImportShareLinks(profiles, data, input, "masterdns")
	if !ok {
		t.Fatalf("import failed: %s", msg)
	}
	servers := ListServers(profiles, data)
	if len(servers) != 2 {
		t.Fatalf("expected 2 profiles, got %d", len(servers))
	}
	for _, sv := range servers {
		for _, d := range sv.Domains {
			if d == "dup.example.com" && sv.Name == "dup-example-com-2" {
				t.Fatal("duplicate domain imported twice")
			}
		}
	}
}
