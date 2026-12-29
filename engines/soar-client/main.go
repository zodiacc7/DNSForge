// soar-client is a local SOCKS5 front-end for the Soar DNS tunnel library
// (github.com/getlantern/soar), so DNSForge can launch it like the other
// engines: it reads the same TOML config DNSForge writes, optionally a resolver
// file, and serves SOCKS5 CONNECT on LISTEN_IP:LISTEN_PORT.
//
// Config keys (DNSForge fills DOMAINS / ENCRYPTION_KEY from the add-server form;
// the ZONE / SERVER_PUBLIC_KEY aliases are accepted too):
//
//	DOMAINS = ["t.example.com"]     or  ZONE = "t.example.com"
//	ENCRYPTION_KEY = "<base64 ed25519 public key from `soar-server pubkey`>"
//	LISTEN_IP = "127.0.0.1"
//	LISTEN_PORT = 18100
//
// Usage: soar-client -config client_config.toml [-resolvers client_resolvers.txt]
package main

import (
	"flag"
	"fmt"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/getlantern/soar"
)

const version = "0.2.6"

func main() {
	configPath := flag.String("config", "client_config.toml", "path to the TOML config DNSForge writes")
	resolversPath := flag.String("resolvers", "", "optional resolver list (one host[:port] per line)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("soar-client", version, "(github.com/getlantern/soar v"+version+")")
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := loadConfig(*configPath)
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(2)
	}
	resolvers, err := resolversFrom(cfg, *resolversPath)
	if err != nil {
		logger.Error("resolvers", "err", err)
		os.Exit(2)
	}
	if cfg.listenIP != "localhost" {
		ip := net.ParseIP(cfg.listenIP)
		if ip == nil || !ip.IsLoopback() {
			logger.Error("listen address must be loopback; Soar local SOCKS5 must not be exposed to the LAN", "ip", cfg.listenIP)
			os.Exit(2)
		}
	}
	if len(resolvers) == 0 {
		logger.Error("no usable resolvers: set the resolver file or RESOLVERS in the config")
		os.Exit(2)
	}

	client, err := soar.NewClient(soar.Config{
		Zone:      cfg.zone,
		ServerKey: cfg.serverKey,
		Resolvers: resolvers,
		Logger:    logger,
	})
	if err != nil {
		logger.Error("soar client", "err", err)
		os.Exit(1)
	}
	defer client.Close()

	addr := net.JoinHostPort(cfg.listenIP, strconv.Itoa(cfg.listenPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("listen", "addr", addr, "err", err)
		os.Exit(1)
	}
	logger.Info("soar-client listening", "socks5", addr, "zone", cfg.zone, "resolvers", len(resolvers))

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		_ = ln.Close()
	}()

	if err := serveSOCKS5(ln, client.DialContext, logger); err != nil && !errors.Is(err, net.ErrClosed) {
		logger.Error("socks5 server", "err", err)
		os.Exit(1)
	}
}

// resolversFrom merges the resolver file with RESOLVERS from the config.
// Entries are host, host:port or [v6]:port; the port defaults to 53.
// CIDR entries (10.0.0.0/24) are skipped: soar needs concrete resolver addresses.
func resolversFrom(cfg *config, path string) ([]string, error) {
	var lines []string
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		lines = append(lines, strings.Split(string(b), "\n")...)
	}
	lines = append(lines, cfg.resolvers...)

	seen := map[string]bool{}
	var out []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if strings.Contains(line, "/") {
			continue // CIDR range: not a concrete resolver
		}
		addr, ok := normalizeResolver(line)
		if !ok || seen[addr] {
			continue
		}
		seen[addr] = true
		out = append(out, addr)
	}
	return out, nil
}

func normalizeResolver(s string) (string, bool) {
	if host, port, err := net.SplitHostPort(s); err == nil {
		if host == "" || port == "" {
			return "", false
		}
		return net.JoinHostPort(host, port), true
	}
	h := strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	if h == "" {
		return "", false
	}
	return net.JoinHostPort(h, "53"), true
}
