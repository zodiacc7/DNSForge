# Engines

DNSForge drives four tunnel clients. Each one is built from a **pinned upstream
commit** listed in [`lock.json`](lock.json), and the binaries ship next to
`DNSForge.exe` in the release ZIP. Upstream licenses are copied alongside them
(see [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)).

| Engine | Upstream | Pinned commit | Client | License |
|---|---|---|---|---|
| MasterDNS | masterking32/MasterDnsVPN | `f6432df` | `cmd/client` (`-config -log -resolvers`) | MIT |
| StormDNS | nullroute1970/StormDNS | `a9a8e92` | `cmd/client` (`-config -resolvers`) | MIT |
| CottenDNS / CottenMax | TaJirax/cottenDNS | `ac8e86e` | `cmd/client` (`-config -resolvers`) | MIT |
| Soar | getlantern/soar **v0.2.6** | `2a113bf` | `engines/soar-client` (DNSForge wrapper) | Apache-2.0 |

## Layout

```
clients/                                  ← build output (gitignored)
  masterdns-client-windows-amd64.exe
  stormdns-client-windows-amd64.exe
  cottendns-client-windows-amd64.exe
  soar-client-windows-amd64.exe
  SHA256SUMS-windows-amd64.txt
  licenses/<engine>/LICENSE …
.engines-src/                             ← upstream checkouts (gitignored)
```

The release ZIP is `DNSForge-<version>-windows-amd64.zip`:
`DNSForge.exe`, `clients/`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, `README.md`.

## Build

```
scripts/build-engines.sh               # windows amd64 (default)
scripts/build-engines.sh linux amd64
```

Needs `git`, `go` (matching each upstream's `go.mod`) and `node` (reads
`lock.json`). The script fetches each commit at depth 1, refuses unpinned
entries, builds with `-trimpath`, and writes `SHA256SUMS`.

CI runs the same script on `windows-latest` before packaging.

## Updating a pin

1. Pick the upstream commit, then set `commit` in `lock.json`.
2. Check the CLI flags in `cmd/client` (`flag.*` definitions). If the flags changed,
   update `enginePresets` in `core/engine.go` and `core/engine_presets_test.go`.
3. Check the TOML keys used by the config patch (`DOMAINS`, `ENCRYPTION_KEY`,
   `DATA_ENCRYPTION_METHOD`, `LISTEN_IP`, `LISTEN_PORT`) still exist in the
   upstream `client_config.toml.simple`.
4. Run `scripts/build-engines.sh` and `go test ./core/` before merging.

## Soar wrapper (`engines/soar-client`)

The Soar upstream is a Go library, not a client. This wrapper exposes it as a
local SOCKS5 proxy so DNSForge can launch it like the other engines.

- Reads the TOML that DNSForge writes: `DOMAINS` (zone), `ENCRYPTION_KEY`
  (server public key from `soar-server pubkey key`), `LISTEN_IP`, `LISTEN_PORT`.
- Reads resolvers from `-resolvers <file>` (one `host[:port]` per line, CIDR
  entries are skipped) and from `RESOLVERS` in the config.
- Serves SOCKS5 CONNECT (no auth) and relays each connection through
  `soar.Client.DialContext`.

Tested end to end locally: `soar-server` on UDP loopback, the wrapper, and an HTTP
target fetched through SOCKS5. Stopping the server makes the request fail, and it
recovers after the server restarts.

## Resolution order at runtime

1. binary set per profile (`server.json`)
2. binary set per engine (Engines section, saved in `engines.json`)
3. `DNSFORGE_ENGINES_DIR` env
4. `clients/` next to the executable (the release ZIP layout)

Embedding the binaries into `DNSForge.exe` with `go:embed` is still planned (Phase 2).
