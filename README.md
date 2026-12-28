# DNSForge

<p align="center"><b>Multi-engine DNS tunnel desktop manager</b><br>
Go + Wails v2 · Windows-first · فارسی + English<br>
All engines in one app: MasterDNS · StormDNS · CottenDNS/CottenMax · Soar
</p>

---

A desktop application in the spirit of proven DNS-tunnel clients — **written
from scratch** — whose differentiator is **running several tunnel servers at
once**: a 3-phase test funnel ranks server/resolver pairs, and a **single-port
SOCKS5 balancer** distributes new TCP connections across healthy tunnels with
connection-establishment failover. Multi mode is connection-level load
balancing: an existing TCP stream stays on its selected tunnel; it does not
stripe one stream across engines or combine their bandwidth into one transfer.
See [Engine integration](docs/ENGINE_INTEGRATION.md) for the exact contract.

> Engines are vendored from their upstream sources at pinned commits
> (`engines/lock.json`), built, and embedded into `DNSForge.exe`; all are
> MIT / Apache-2.0. This project contains no third-party UI code.

## Status

**Phase 0 — scaffold complete** ✅

| Component | State |
|---|---|
| `core/` (pure Go) | ✅ compiles, 11 unit tests green — TOML engine, engine registry, profile CRUD (templates + domain/key/method injection, CottenMax override), funnel test, SOCKS5 balancer with per-connection failover, auto-restart monitor, settings/results persistence |
| Wails shell (`main.go`, `app.go`) | ✅ compiles (`go build ./...`) |
| Frontend (static, no build step) | ✅ bilingual fa/en, RTL/LTR, live dashboard, add/edit/delete servers, engine binaries, logs |
| Engines | ✅ 4 engines vendored at pinned commits (`engines/src`, `engines/lock.json`), embedded into `DNSForge.exe` and extracted on demand (Soar via `engines/soar-client`) |

## Build (Windows, first target)

```
# once
winget install GoLang.Go
go install github.com/wailsapp/wails/v2/cmd/wails@latest

# dev / build
wails dev
wails build -tags desktop,production
```

The produced `build/bin/DNSForge.exe` is a single file. The engines are built
first with `scripts/build-engines.sh` and embedded into it; nothing has to sit
next to the exe.

Linux/macOS builds follow the Wails docs (GTK/WebKitGTK dev packages on Linux).

**CI build:** `.github/workflows/build-windows.yml` builds the engines and
`DNSForge.exe` (with the engines embedded) on a Windows runner. It runs on every `v*` tag (the exe and `SHA256SUMS` are attached
to the release) and can be started manually from the Actions tab.

## Engine integration

All engine clients are adapted to the same local SOCKS5 TCP CONNECT interface.
The balancer currently supports SOCKS5 CONNECT, not UDP ASSOCIATE. Multi mode
distributes separate client connections among available engine instances; it
does not aggregate a single TCP flow. Failover is available while establishing
a connection, not as transparent migration of an already established stream.

Soar uses a DNSForge-owned wrapper around the pinned Soar library. Its server
key must be a base64-encoded 32-byte Ed25519 public key. Engine-specific
differences and current limitations are documented in
[docs/ENGINE_INTEGRATION.md](docs/ENGINE_INTEGRATION.md).

## Engine binaries

```
scripts/build-engines.sh          # builds the vendored engines into engines/bundle/bin/
```

Each engine is built from the vendored copy of its commit pinned in
`engines/lock.json`, and `main.go` embeds the result. See
[engines/README.md](engines/README.md) for pins, the Soar wrapper and the
runtime lookup order.

## Roadmap

- **Phase 1** — funnel + balancer polish (latency chart, weighted routing)
- **Phase 2** — embed engine binaries from pinned sources; add StormDNS/CottenMax UI toggles
- **Phase 3** — subscriptions, backup/restore, Windows code-signing, release CI matrix
- **Phase 4** — TUN mode (Windows, elevated)

## License

[MIT](LICENSE). Third-party engine licenses ship alongside their binaries —
see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

فارسی: [README_FA.md](README_FA.md)
