# Changelog

All notable changes to DNSForge are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/).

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

[0.1.1]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.1
[0.1.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.0
