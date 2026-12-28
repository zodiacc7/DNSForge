# Third-Party Notices

DNSForge embeds engine clients built from the following upstream projects. The
sources of MasterDNS, StormDNS and CottenDNS are vendored unmodified in
`engines/src/` (each at the commit in `engines/lock.json`). Their licenses are
embedded in `DNSForge.exe` and shipped in the release ZIP under `licenses/`.
DNSForge's own code (MIT) is separate from them.

| Engine | Upstream | License | Use |
|---|---|---|---|
| MasterDNS | https://github.com/masterking32/MasterDnsVPN | MIT | tunnel engine client |
| StormDNS | https://github.com/nullroute1970/StormDNS | MIT | tunnel engine client |
| CottenDNS | https://github.com/TaJirax/cottenDNS | MIT | tunnel engine client (incl. CottenMax) |
| Soar | https://github.com/getlantern/soar (v0.2.6) | Apache-2.0 | tunnel engine, used through the DNSForge wrapper `engines/soar-client` (MIT) |

Each engine is built from the vendored copy of the commit pinned in
`engines/lock.json`. Its license files are copied into `engines/bundle/bin/licenses/<engine>/`,
embedded in `DNSForge.exe` and included in the release ZIP under `licenses/`.
CottenDNS also bundles the QPACK, QUIC-go and Soar licenses, which are shipped with it.

GUI framework: [Wails v2](https://github.com/wailsapp/wails) (MIT) — used as a
Go module dependency, not redistributed in source form.

Any trademarks or project names above belong to their respective owners and are
used for identification only.
