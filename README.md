# DNSForge

<p align="center"><b>Multi-engine DNS tunnel desktop manager</b><br>
Go + Wails v2 · Windows-first · Persian + English<br>
MasterDNS · StormDNS · CottenDNS/CottenMax · Soar
</p>

---

DNSForge runs multiple DNS tunnel engines and ranks server configurations with a three-phase Smart Test. Its single-port SOCKS5 balancer distributes new TCP connections across healthy engines. Each established TCP stream remains on its selected engine; DNSForge does not stripe one stream across engines or combine their bandwidth.

## Current capabilities

- Smart Test with live phase, server/resolver counters and an animated progress indicator.
- Named resolver sets; each server can select its own set.
- Import share links and plain-text resolver groups.
- SOCKS5 sharing on a selected LAN interface, with mandatory username/password authentication when bound beyond loopback.
- Automatic engine monitoring and a bounded restart policy.
- Per-server logs and an aggregated **Show all** log view.
- Server search and sorting by name, latency and speed.
- Native executable picker for custom engine binaries.
- Portable data stored beside the executable in **DNSForge_Data/**.

## Resolver list format

A plain-text group consists of a domain line, a fixed 32-byte key line, and an optional coding-method line. A comma-separated domain line represents one group and therefore one server. Blank lines and separator lines are ignored.

Example:

    t1.example.com
    c8328f9d541860df1637b9b3ed7b990e

    t3.example.com
    9d7aedcaf1f94e784a24fdfc1348a337

Coding methods may be numeric (0, 1, or another supported method number) or names such as None and xor. A value following the key is interpreted as the coding method; key contents are not restricted to hexadecimal or Base64. Duplicate domains are skipped across imports, even if a duplicate is supplied with a different key. Comma-separated domains stay together as one server.

## Data and security

The portable data directory is created beside DNSForge.exe:

- **DNSForge_Data/data/** — settings, resolver sets, engine preferences and test results.
- **DNSForge_Data/profiles/** — server profiles and their private resolver files.
- Runtime logs are kept under each profile's run/ directory.

Configuration and credential files are written with private file permissions where the operating system supports them. On Windows, the SOCKS password is protected with the current user's DPAPI; on other platforms it is stored in the private settings file. The frontend does not receive the stored SOCKS password; leaving its password field blank preserves the saved value. LAN binding is rejected unless both SOCKS5 username and password are configured.

The bundled engines are built from pinned upstream commits in engines/lock.json. The build verifies the vendored source manifest and the pinned Soar module version. Engine executables are embedded in the desktop app and extracted to a versioned cache after their SHA-256 is checked.

## Build and test

The supported desktop build is Windows x64. Install Go and Wails CLI v2.17.5, then:

    scripts/vendor-engines.sh
    scripts/build-engines.sh windows amd64
    wails build -platform windows/amd64 -tags desktop,production

The CI workflow runs Go vet, unit tests, race tests, Soar wrapper tests, builds the vendored engines, and creates the Windows x64 executable and ZIP. Actions are pinned to commit SHAs. Workflow artifacts (kept for 14 days) contain the ZIP, the executable and `SHA256SUMS-windows-amd64.txt`. A tag build attaches only the Windows ZIP (`DNSForge-<version>-windows-amd64.zip`) to a GitHub Release, creating the release if needed.

For a reproducible build, use the workflow rather than installing the latest Wails CLI.

## Engine integration

All engines expose a local SOCKS5 TCP CONNECT endpoint. The balancer does not support UDP ASSOCIATE. Failover is available only while establishing a connection; an established stream is not transparently migrated. See [Engine integration](docs/ENGINE_INTEGRATION.md).

Soar uses a DNSForge-owned wrapper around the pinned Soar library. Its local SOCKS listener is restricted to loopback. Its server key must be a Base64-encoded 32-byte Ed25519 public key.

## Third-party licenses

The engine build collects nested LICENSE and NOTICE files while preserving their relative paths. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and the licenses/ directory in the Windows ZIP.

## Roadmap

- TUN mode for transparent device routing.
- Subscription import/export and backup/restore.
- Signed Windows releases and expanded platform CI.
- Weighted routing and richer connection diagnostics.

فارسی: [README_FA.md](README_FA.md)
