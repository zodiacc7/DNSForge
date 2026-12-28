# Engine integration contract

DNSForge does not merge the internal protocols of the tunnel engines. It runs
each engine as an independent process and adapts each process to one common
local interface: a SOCKS5 TCP listener on 127.0.0.1 and a per-instance port.

## Engine adapters

| Engine | Launch contract | Profile-specific requirements |
|---|---|---|
| MasterDNS | `-config <file> -log <file> -resolvers <file>` | Uses the MasterDNS TOML template and its native client. |
| StormDNS | `-config <file> -resolvers <file>` | Uses the StormDNS TOML template; stdout/stderr are captured by the launcher. |
| CottenDNS / CottenMax | `-config <file> -resolvers <file>` | One client binary. CottenMax is selected with the profile override `TUNNEL_MODE=cottenmax`. |
| Soar | `-config <file> -resolvers <file>` | Runs the DNSForge-owned `soar-client` wrapper. The key must be a base64-encoded 32-byte Ed25519 server public key. CIDR resolver entries are ignored by this wrapper. |

The argument templates are defined in `core/engine.go`; the Soar adapter is
implemented in `engines/soar-client`. A Soar profile must have at least one
concrete resolver address in its profile resolver file, shared resolver file,
or custom template; a CIDR-only list is not sufficient. The app must keep
these command-line contracts and config templates aligned with the pinned
engine revisions in `engines/lock.json`.

## What Multi mode actually does

Each selected engine is started as an independent local SOCKS5 upstream. The
front-end SOCKS5 listener selects one healthy upstream for each new CONNECT
request, using round-robin selection. The chosen upstream carries that
connection for its lifetime.

Consequences:

- Multiple independent TCP connections can be distributed across different
  engines. Aggregate throughput across many simultaneous connections may
  therefore improve.
- A single long-lived TCP connection uses one engine. Its bandwidth is not
  added to the bandwidth of the other engines.
- Failover happens before the front-end sends SOCKS5 success to the client.
  There is no transparent migration or replay of an established TCP stream
  when its selected tunnel dies.
- The front-end currently implements SOCKS5 CONNECT only. UDP ASSOCIATE is not
  supported by the DNSForge balancer.
- An upstream marked unhealthy is excluded from new connection selection. It
  can become eligible again after health probes succeed.

## Important boundaries

1. **Independent engine processes:** there is no shared session, resolver pool,
   encryption state, or packet scheduler across different engine families.
2. **Resolver semantics differ:** the app passes a resolver file using each
   engine's CLI contract. Soar's wrapper accepts concrete resolver addresses
   and skips CIDR entries; other engines may support additional resolver
   syntax or transports.
3. **CottenMax is a CottenDNS mode:** it is not a fifth independent engine.
4. **No transparent stream recovery:** retrying a failed CONNECT is safe before
   SOCKS5 success. Replaying arbitrary bytes from an already-used TCP stream is
   not generally safe and needs a separate protocol-aware design.

## Verification required when changing an engine

- Confirm the pinned upstream commit and license in `engines/lock.json`.
- Verify CLI flags against that exact source revision.
- Verify the profile template keys and key format.
- Build the binary for the target `GOOS/GOARCH`.
- Run an engine-specific smoke test through the local SOCKS5 listener.
- Test startup failure, early process exit, resolver failure, and recovery.
- Test the common balancer independently from each engine adapter.

## Resolver prefilter semantics

The generic Phase 1 resolver check currently probes UDP/53. That is only a
quick diagnostic signal; it is not proof that a resolver can or cannot carry
a particular engine's tunnel transport. DNSForge therefore reports these
counts but does not remove entries from the configured resolver list based
on this generic check. The engine's own startup and the Phase 2 SOCKS probe
remain the meaningful end-to-end checks.
