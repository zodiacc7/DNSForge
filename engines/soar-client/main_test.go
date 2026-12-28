package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func testKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pub)
}

func TestLoadConfigDNSForgeShape(t *testing.T) {
	key := testKey(t)
	p := writeFile(t, "client_config.toml", `# written by DNSForge
DOMAINS = ["t1.example.com", "t2.example.com"]
DATA_ENCRYPTION_METHOD = 1
ENCRYPTION_KEY = "`+key+`"
LISTEN_IP = "127.0.0.1"
LISTEN_PORT = 18123
RESOLVERS = ["8.8.8.8:53", "[2001:db8::1]:53"]
LOG_LEVEL = "INFO"
`)
	cfg, err := loadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.zone != "t1.example.com" || cfg.listenPort != 18123 || cfg.listenIP != "127.0.0.1" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if len(cfg.serverKey) != ed25519.PublicKeySize {
		t.Fatal("server key length")
	}
	if len(cfg.resolvers) != 2 {
		t.Fatalf("resolvers = %v", cfg.resolvers)
	}
}

func TestLoadConfigAliasesAndErrors(t *testing.T) {
	key := testKey(t)
	p := writeFile(t, "a.toml", "ZONE = \"z.example.com.\"\nSERVER_PUBLIC_KEY = \""+key+"\"\nLISTEN_PORT = 1080\n")
	cfg, err := loadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.zone != "z.example.com" {
		t.Fatalf("zone = %q", cfg.zone)
	}

	for name, body := range map[string]string{
		"no port":     "DOMAINS = [\"z.example.com\"]\nENCRYPTION_KEY = \"" + key + "\"\n",
		"no zone":     "ENCRYPTION_KEY = \"" + key + "\"\nLISTEN_PORT = 1080\n",
		"bad key":     "DOMAINS = [\"z.example.com\"]\nENCRYPTION_KEY = \"abc\"\nLISTEN_PORT = 1080\n",
		"missing key": "DOMAINS = [\"z.example.com\"]\nLISTEN_PORT = 1080\n",
	} {
		if _, err := loadConfig(writeFile(t, name+".toml", body)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestResolverNormalization(t *testing.T) {
	cases := map[string]string{
		"1.1.1.1":          "1.1.1.1:53",
		"8.8.8.8:5300":     "8.8.8.8:5300",
		"[2001:db8::1]:53": "[2001:db8::1]:53",
		"2001:db8::1":      "[2001:db8::1]:53",
	}
	for in, want := range cases {
		got, ok := normalizeResolver(in)
		if !ok || got != want {
			t.Errorf("normalizeResolver(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
}

func TestResolversFromFileSkipsCIDRAndDuplicates(t *testing.T) {
	file := writeFile(t, "r.txt", "# list\n1.1.1.1\n\n192.168.10.0/24:5300\n1.1.1.1:53 # dup\n8.8.8.8:5300\n")
	cfg := &config{resolvers: []string{"8.8.8.8:5300", "9.9.9.9"}}
	got, err := resolversFrom(cfg, file)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.1.1.1:53", "8.8.8.8:5300", "9.9.9.9:53"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSOCKS5ConnectRelaysThroughDialer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var gotTarget string
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		gotTarget = network + " " + addr
		client, server := net.Pipe()
		go func() { // echo server behind the "tunnel"
			defer server.Close()
			_, _ = io.Copy(server, server)
		}()
		return client, nil
	}
	go func() { _ = serveSOCKS5(ln, dial, nil) }()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)

	// greeting: no-auth
	mustWrite(t, conn, []byte{5, 1, 0})
	resp := mustRead(t, r, 2)
	if resp[0] != 5 || resp[1] != 0 {
		t.Fatalf("method reply %v", resp)
	}

	// CONNECT example.com:443 (domain address type)
	host := "example.com"
	req := append([]byte{5, 1, 0, 3, byte(len(host))}, []byte(host)...)
	req = append(req, 0x01, 0xBB)
	mustWrite(t, conn, req)
	rep := mustRead(t, r, 10)
	if rep[0] != 5 || rep[1] != 0 {
		t.Fatalf("connect reply %v", rep)
	}
	if gotTarget != "tcp example.com:443" {
		t.Fatalf("dialed %q", gotTarget)
	}

	// data round-trips through the relay
	mustWrite(t, conn, []byte("hello soar"))
	echo := mustRead(t, r, len("hello soar"))
	if string(echo) != "hello soar" {
		t.Fatalf("echo %q", echo)
	}
}

func TestSOCKS5RejectsAuthOnlyClients(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { _ = serveSOCKS5(ln, nil, nil) }()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mustWrite(t, conn, []byte{5, 1, 2}) // only username/password offered
	resp := mustRead(t, bufio.NewReader(conn), 2)
	if resp[1] != 0xFF {
		t.Fatalf("expected no-acceptable-method, got %v", resp)
	}
}

func mustWrite(t *testing.T, c net.Conn, b []byte) {
	t.Helper()
	if _, err := c.Write(b); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, r io.Reader, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	return b
}
