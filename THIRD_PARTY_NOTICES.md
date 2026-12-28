# Third-Party Notices

DNSForge launches/bundles engine clients built from the following upstream
projects. Their licenses travel with their binaries. This project's own code
(MIT) contains no upstream engine code.

| Engine | Upstream | License | Use |
|---|---|---|---|
| MasterDNS | https://github.com/masterking32/MasterDnsVPN | MIT | tunnel engine client |
| StormDNS | https://github.com/nullroute1970/StormDNS | MIT | tunnel engine client |
| CottenDNS | https://github.com/TaJirax/cottenDNS | MIT | tunnel engine client (incl. CottenMax) |
| Soar | https://github.com/getlantern/soar (v0.2.6) | Apache-2.0 | tunnel engine, used through the DNSForge wrapper `engines/soar-client` (MIT) |

Each engine is built from the commit pinned in `engines/lock.json`. Its license
files are copied into `clients/licenses/<engine>/` and are included in the release
ZIP next to the executables. CottenDNS also bundles the QPACK, QUIC-go and Soar
licenses, which are shipped with it.

GUI framework: [Wails v2](https://github.com/wailsapp/wails) (MIT) — used as a
Go module dependency, not redistributed in source form.

Any trademarks or project names above belong to their respective owners and are
used for identification only.
