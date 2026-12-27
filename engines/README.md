# Engines

Every engine client is built from its upstream source at a **pinned commit**
(recorded in `lock.json`, verified with sha256) and shipped with the app,
mirroring how established clients embed their engines. All four upstreams are
permissively licensed (MIT / Apache-2.0) — their licenses travel with the
binaries (see THIRD_PARTY_NOTICES).

## Layout

```
clients/                      ← build output (gitignored)
  masterdns-client-windows-amd64.exe
  stormdns-client-windows-amd64.exe
  cottendns-client-windows-amd64.exe
  SHA256SUMS-windows-amd64.txt
```

## Build

```
scripts/build-engines.sh            # windows amd64 (default)
scripts/build-engines.sh linux arm64
```

## Resolution order at runtime

1. binary set per profile (`server.json`)
2. binary set per engine (Engines section)
3. `DNSFORGE_ENGINES_DIR` env
4. `clients/` next to the executable
5. **Phase 2 (planned):** binaries embedded with `go:embed` and extracted to a
   temp dir on first run — the shell then always carries its engines, like a
   single-file release.
