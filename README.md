# DNSForge

<p align="center"><b>Multi-engine DNS tunnel desktop manager</b><br>
Go + Wails v2 · Windows-first · فارسی + English<br>
All engines in one app: MasterDNS · StormDNS · CottenDNS/CottenMax · Soar
</p>

---

A desktop application in the spirit of proven DNS-tunnel clients — **written
from scratch** — whose differentiator is **running several tunnel servers at
once**: a bandwidth-saving 3-phase test funnel picks the best server/resolver
pair, and a **single-port balancer** spreads your traffic across live tunnels
with automatic failover.

> Engines are built from their upstream sources at pinned commits
> (`engines/lock.json`) and shipped with the app; all are MIT / Apache-2.0.
> This project contains no third-party UI code.

## Status

**Phase 0 — scaffold complete** ✅

| Component | State |
|---|---|
| `core/` (pure Go) | ✅ compiles, 11 unit tests green — TOML engine, engine registry, profile CRUD (templates + domain/key/method injection, CottenMax override), funnel test, SOCKS5 balancer with per-connection failover, auto-restart monitor, settings/results persistence |
| Wails shell (`main.go`, `app.go`) | ✅ compiles (`go build ./...`) |
| Frontend (static, no build step) | ✅ bilingual fa/en, RTL/LTR, live dashboard, add/edit/delete servers, engine binaries, logs |
| Engines | ✅ 4 engines pinned (`engines/lock.json`), built by CI and shipped next to the exe in the ZIP (Soar via `engines/soar-client`). Embedding into the exe: 🔜 Phase 2 |

## Build (Windows, first target)

```
# once
winget install GoLang.Go
go install github.com/wailsapp/wails/v2/cmd/wails@latest

# dev / build
wails dev
wails build -tags desktop,production
```

The produced `build/bin/DNSForge.exe` is a single file; engine binaries
belong next to it in `clients/` (until Phase 2 embeds them).

Linux/macOS builds follow the Wails docs (GTK/WebKitGTK dev packages on Linux).

**CI build:** `.github/workflows/build-windows.yml` builds `DNSForge.exe` on a
Windows runner. It runs on every `v*` tag (the exe and `SHA256SUMS` are attached
to the release) and can be started manually from the Actions tab.

## Engine binaries

```
scripts/build-engines.sh          # builds the pinned engines into clients/
```

Each engine is built from the commit pinned in `engines/lock.json`. See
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
