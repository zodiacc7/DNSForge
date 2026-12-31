# Changelog

All notable changes to DNSForge are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.2] - 2026-12-31

The UI redesign, the review fixes and the vendored-source cleanup since 0.1.1.

### Changed
- UI redesign (concept C): charcoal theme with amber accents, an icon-rail sidebar, a compact toolbar, a segmented status filter, and a dense config table with checkboxes and a bulk-action bar. All features and element IDs are kept.
- The vendored CottenDNS sources no longer carry the excluded product's name. Links to that product's own apps and channel are removed, and the remaining URLs point at the pinned upstream repository. The rewrite is part of `scripts/vendor-engines.sh`, so a refresh reproduces it and the source manifest matches.

### Fixed
- Imported configs whose name collides with an existing one get a `-N` suffix that fits the 48-character name limit. Before, a long name plus the suffix was rejected and the row was dropped silently.
- Engines are started suspended, put into the job object, and only then resumed. An engine can no longer start a child process before it is inside the job, so the child cannot outlive DNSForge.
- The end-to-end test fixture keeps the engine port range and the balancer port disjoint.
### Known limitations
- Non-Windows builds store secrets unencrypted. Only Windows builds are released, and there DPAPI protects them.

## [0.1.1] - 2026-12-30

Line-by-line review of the resolver-set branch (`feat/dnsforge-workspace-resolver-sets`).

### Removed

- The "delete all servers" action, end to end: the backend method, the balancing manager's
  delete-all path, the JavaScript bridge and its preview stub. Deleting selected servers is
  unchanged.

### Fixed

- Engine ports are no longer allocated on the balancer's port. An engine could take the port
  the balancer was about to bind, so the balancer failed to start.
- Testing a single server no longer erases the stored results of the other servers, in memory
  and in `results.json`. Results of deleted servers are dropped.
- The import of a method named `None` (in share links and plain lines) was read as XOR. Method
  names (`None`, `XOR`, `ChaCha20`, `AES-…-GCM`) and numbers 0–5 are now parsed the same way
  everywhere; any other value is rejected instead of being replaced by a default.
- Saving a server update writes its config, resolver file and metadata as one group. If a
  step fails, the files already written are restored.
- Atomic file writes no longer delete the original file before a failed replace.
- The resolver dropdown returns to the stored value when a save fails, and a profile whose
  resolver set no longer exists shows that as an explicit option.
- The Resolver column is no longer hidden on narrow windows; the table scrolls sideways.
- Tag builds and `release_tag` dispatches: the version was never parsed (the workflow
  escaped `${TAG#v}`), so those builds failed at version validation.
- The single-instance guard existed but was never called. A second copy of DNSForge now
  shows a message and exits instead of sharing the data directory.
- Data race in the engine wait: it read the process state while `cmd.Wait` wrote it on
  another goroutine. The wait now uses the exit channel.
- Importing servers is refused during a Smart Test or connection, like creating one.
- A saved SOCKS password that cannot be decrypted (for example after the file was copied
  to another Windows account) no longer blocks every settings change. Enter the password
  again to fix it.
- Server edits: a rejected update no longer leaves a partial write; an empty resolver list
  no longer writes the text `<nil>`; overrides removed in the edit form are reverted in the
  profile; overrides cannot replace the domains, key, method or listen address.
- TOML: string values use only escapes TOML accepts; a multi-line array that is not being
  patched no longer hides the keys after it.
- UI: Escape inside a form field no longer stops running tunnels. The per-server resolver
  list refreshes after a resolver set is saved or deleted.
- The UI showed no text and no working language switch. `frontend/app.js` declared `$` twice (as a `const` and as a `function`), so the whole script failed to parse.
- The window opened blank because the embedded frontend was rooted at `frontend/`, not at `index.html`. `main.go` now serves the directory contents through `fs.Sub`.
- Table headers used `data-i="col-*"` keys that did not match the i18n keys.
- The browser-preview banner did not update when the language changed.

### Changed

- Interface redesign: new colour system (dark and light), cleaner navigation, status tiles,
  tables, forms and dialogs, and a top navigation bar on small screens. Behaviour changes
  are listed under Fixed and Removed above.
- CI checks `gofmt` for the project's Go files and syntax-checks `frontend/app.js`.
- The Windows release publishes only the inner ZIP, not the bare EXE or the SHA-256 file.
- The Windows test step is blocking again (it had been made non-blocking while a port
  collision was being investigated).

## [0.4.0] - 2026-12-27

The engine embedding shipped in the v0.3.0 pre-release, which had no changelog entry at
the time; it is listed here too.

### Changed

- The engines are embedded in `DNSForge.exe`. Their sources are vendored in
  `engines/src/` at the commits in `engines/lock.json` (MasterDNS `f6432df`, StormDNS
  `a9a8e92`, CottenDNS `ac8e86e`) and built by `scripts/build-engines.sh` into
  `engines/bundle/bin/`, which `main.go` embeds. At launch the needed engine is
  extracted to the user cache (`%LOCALAPPDATA%\DNSForge\engines\<hash>\`). Nothing has
  to sit next to the exe any more.
- The ZIP now contains `DNSForge.exe`, `licenses/`, `LICENSE`, `THIRD_PARTY_NOTICES.md`
  and `README.md`. The `clients/` folder is gone.
- Engine lookup order: the Engines setting (only while the file exists), `DNSFORGE_ENGINES_DIR`
  or `EnginesDir`, embedded engine, then `clients/` (development builds only).
  Profiles no longer store an engine path, so older profiles cannot pin a stale binary.
  The Engines section shows where each engine runs from and has a button to drop a custom path.
- `scripts/vendor-engines.sh` refreshes `engines/src` from `lock.json`. The build fails
  when a vendored tree does not match its pin.

### Fixed

- "Smart test" and "Stop" did nothing in some cases. A stopped test kept running and
  left the UI busy. Stop now cancels the test and any connection start, and the UI
  returns to idle at once. A test that cannot start an engine now shows the reason
  under the server.
- "Connect multi-server" and deleting a server did nothing because the WebView does not
  support `prompt()` and `confirm()`. The count is an input next to the button, and
  delete asks for a second click.
- Deleting a server with an invalid name could remove the whole profiles folder.
- Data races: instances, the balancer state and the test results are now guarded by the
  manager lock. `go test -race ./core/` passes; CI runs the tests without `-race`.
- A busy balancer port is reported instead of being ignored.
- Connecting again replaces the earlier connection instead of leaving it running.
- Typing an engine path no longer gets wiped by the 2-second refresh.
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

[0.4.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.4.0
[0.2.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.2.0
[0.1.2]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.2
[0.1.1]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.1
[0.1.0]: https://github.com/zodiacc7/DNSForge/releases/tag/v0.1.0
