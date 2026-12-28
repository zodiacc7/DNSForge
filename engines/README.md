# Engines

DNSForge drives four tunnel clients. Their source is vendored in this repository
(`engines/src/`), built by `scripts/build-engines.sh`, and **embedded into
`DNSForge.exe`**. Nothing has to sit next to the app: when a tunnel starts, the
engine it needs is extracted to the user cache and run from there.

Each vendored tree is an exact copy of a **pinned upstream commit** listed in
[`lock.json`](lock.json). The licenses travel with the code and are also embedded.

| Engine | Upstream | Pinned commit | Source | Client | License |
|---|---|---|---|---|---|
| MasterDNS | masterking32/MasterDnsVPN | `f6432df` | `engines/src/masterdns` | `cmd/client` (`-config -log -resolvers`) | MIT |
| StormDNS | nullroute1970/StormDNS | `a9a8e92` | `engines/src/stormdns` | `cmd/client` (`-config -resolvers`) | MIT |
| CottenDNS / CottenMax | TaJirax/cottenDNS | `ac8e86e` | `engines/src/cottendns` | `cmd/client` (`-config -resolvers`) | MIT |
| Soar | getlantern/soar **v0.2.6** | `2a113bf` | `engines/soar-client` (DNSForge wrapper) | DNSForge wrapper over the Soar library | Apache-2.0 |

## Layout

```
engines/
  src/<engine>/            vendored upstream tree (no .git, no per-directory .gitignore)
    .upstream-commit       the commit the tree was taken from
  soar-client/             DNSForge wrapper (Go module), LICENSE from upstream
  bundle/                  Go package that embeds bin/ into the app
    bin/                   build output, gitignored (only .gitkeep is tracked)
      <engine>-client-<os>-<arch>[.exe]
      licenses/<engine>/...
      SHA256SUMS-<os>-<arch>.txt
  lock.json                the pins
```

`core/embedded.go` extracts an embedded engine to
`%LOCALAPPDATA%\DNSForge\engines\<hash>\` (the OS user cache elsewhere). The
directory name is a hash of the file content, so a new build never reuses an old
engine, and an existing copy is reused without being written again.

## Build

```
scripts/build-engines.sh               # windows amd64 (default), writes engines/bundle/bin/
scripts/build-engines.sh linux amd64   # for a local Linux run of the engines
```

Needs `go` (each engine's `go.mod` decides the toolchain) and `node` (reads
`lock.json`). The script refuses an engine whose `.upstream-commit` differs from
its pin. It builds with `-trimpath -ldflags "-s -w"` and writes `SHA256SUMS`.

Then build the app. `main.go` embeds `engines/bundle/bin`, so the exe carries the
engines. Without the build step the app still compiles, and the engines are looked
up in `clients/` (development only).

CI runs the same script on `windows-latest` before `wails build`, and the Linux
job builds the engines from source as well.

## Updating a pin

1. Pick the upstream commit, then set `commit` in `lock.json`.
2. Refresh the vendored tree: `scripts/vendor-engines.sh <engine>` (it reads the pin).
   It copies `git archive` of that commit and writes `.upstream-commit`.
3. Check the CLI flags in `cmd/client` (`flag.*` definitions). If they changed,
   update `enginePresets` in `core/engine.go` and `core/engine_presets_test.go`.
4. Check the TOML keys used by the config patch (`DOMAINS`, `ENCRYPTION_KEY`,
   `DATA_ENCRYPTION_METHOD`, `LISTEN_IP`, `LISTEN_PORT`) still exist in the
   upstream `client_config.toml.simple`.
5. Run `scripts/build-engines.sh` and `go test ./core/`, then review the diff of
   `engines/src` before merging.

Local edits to `engines/src` are not allowed. A change to an engine goes upstream
first, then the pin moves.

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

Profiles do not store an engine path. The engine is resolved at every launch:

1. the path saved in the Engines section (`engines.json`), only if that file exists.
   An empty path (the "use built-in copy" button, ↺) removes the override. A saved
   path that no longer exists is ignored and reported in the UI.
2. explicit override directories: `DNSFORGE_ENGINES_DIR` and the Manager's `EnginesDir`
3. the engine embedded in `DNSForge.exe`, extracted to the user cache
4. `clients/` next to the executable or in the working directory (development builds only)

Profiles created by earlier versions may still hold a `binary` key in `server.json`.
It is ignored.
