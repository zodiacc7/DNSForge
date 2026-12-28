# Changelog

All notable changes to DNSForge are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- The engines are embedded in `DNSForge.exe`. Their sources are vendored in
  `engines/src/` at the commits in `engines/lock.json` (MasterDNS `f6432df`, StormDNS
  `a9a8e92`, CottenDNS `ac8e86e`) and built by `scripts/build-engines.sh` into
  `engines/bundle/bin/`, which `main.go` embeds. At launch the needed engine is
  extracted to the user cache (`%LOCALAPPDATA%\DNSForge\engines\<hash>\`). Nothing has
  to sit next to the exe any more.
- The ZIP now contains `DNSForge.exe`, `licenses/`, `LICENSE`, `THIRD_PARTY_NOTICES.md`
  and `README.md`. The `clients/` folder is gone.
- Engine lookup order: profile binary, Engines setting, `DNSFORGE_ENGINES_DIR` or
  `EnginesDir`, embedded engine, then `clients/` (development builds only).
  The app no longer sets `EnginesDir` to `clients/` next to the exe.
- `scripts/vendor-engines.sh` refreshes `engines/src` from `lock.json`. The build fails
  when a vendored tree does not match its pin.

### Fixed

- `.gitignore` anchored `data/` and `profiles/` to the repo root. The unanchored `data/`
  hid CottenDNS's embedded resolver data from git.

## [0.2.0] - 2026-12-27

### Added

- All four engines are built from pinned upstream commits (`engines/lock.json`):
  MasterDNS `f6432df`, StormDNS `a9a8e92`, CottenDNS `ac8e86e`, Soar v0.2.6 `2a113bf`.
- `engines/soar-client`: a local SOCKS5 wrapper around the Soar library. It reads the
  DNSForge TOML config and the resolver file, and serves CONNECT through the Soar tunnel.
  Tested end to end on loopback (`soar-server` + wrapper + HTTP fetch, plus recovery
  after a server restart).
- CI builds all engine clients on `windows-latest` and ships a ZIP
  (`DNSForge-<version>-windows-amd64.zip`) with `DNSForge.exe`, `clients/`, and the
  upstream licenses.
- Tests for the engine presets (`core/engine_presets_test.go`) and for the wrapper.

### Changed

- `scripts/build-engines.sh` reads `lock.json` with node (no jq), fetches each pinned
  commit, refuses unpinned entries, and writes SHA-256 sums.

### Fixed

- StormDNS and CottenDNS presets passed `-log`, which their CLIs do not define, so the
  process exited on start. The presets now use `-config` and `-resolvers` only.
- Soar preset: now uses the TOML format and the wrapper, instead of a placeholder.

## [0.1.1] - 2026-12-27

### Fixed

- The UI showed no text and no working language switch. `frontend/app.js` declared `$` twice (as a `const` and as a `function`), so the whole script failed to parse.
- The window opened blank because the embedded frontend was rooted at `frontend/`, not at `index.html`. `main.go` now serves the directory contents through `fs.Sub`.
- Table headers used `data-i="col-*"` keys that did not match the i18n keys.
- The browser-preview banner did not update when the language changed.

## [0.1.0] - 2026-12-27

First public release — **Phase 0 scaffold**.

### Added

- **Core (`core/`, pure Go, stdlib only)**
  - TOML parser and patcher that keeps comments and unrelated keys intact.
  - Engine registry with presets for MasterDNS, StormDNS, CottenDNS (incl. the
    CottenMax override) and Soar (placeholder). User overrides via `engines.json`.
  - Profile CRUD: one shared template per engine; only domains, key and
    encryption method differ per server.
  - 3-phase test funnel to pick the best server/resolver pair.
  - SOCKS5 single-port balancer with per-connection failover.
  - Auto-restart monitor for running tunnel instances.
  - Settings and test-result persistence.
  - 11 unit tests.
- **Wails desktop shell** (`main.go`, `app.go`) bound to the frontend.
- **Frontend** (static, no build step): bilingual Persian / English with
  RTL/LTR switching, live dashboard, add / edit / delete servers, engine
  binary configuration, and per-server logs.
- Repository hygiene: `.gitignore` for build output, engine binaries and user data.

### Known limitations

- Engine binaries are **not embedded yet** (Phase 2). They must be placed in
  `clients/` next to the executable, or configured per engine in the app.
- `engines/lock.json` still contains `PIN_BEFORE_RELEASE`. Upstream commits are
  not pinned, so `scripts/build-engines.sh` builds from upstream HEAD.
- The Windows binary is not code-signed (Phase 3).
- Soar has no working client yet (library-only upstream).
- No automated release CI yet (Phase 3).

[0.2.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.2.0
[0.1.1]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.1
[0.1.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.0
