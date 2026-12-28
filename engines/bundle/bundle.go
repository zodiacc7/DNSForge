// Package bundle embeds the engine clients built from the vendored sources in
// engines/src by scripts/build-engines.sh. Those binaries end up inside
// DNSForge.exe; core extracts the one it needs when a tunnel starts.
//
// Before the engines are built, bin/ holds only the .gitkeep placeholder, so
// the package still compiles and the core falls back to clients/ (dev builds).
package bundle

import (
	"embed"
	"io/fs"
)

//go:embed all:bin
var binFS embed.FS

// FS returns the embedded files rooted at bin/: "<engine>-client-<os>-<arch>[.exe]"
// and "licenses/<engine>/...".
func FS() fs.FS {
	sub, err := fs.Sub(binFS, "bin")
	if err != nil {
		// Unreachable: bin is embedded above.
		panic(err)
	}
	return sub
}
