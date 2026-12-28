package core

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
)

// embeddedEngines holds the engine clients compiled into DNSForge.exe
// (see engines/bundle). It is nil when no bundle is registered.
var embeddedEngines fs.FS

// SetEmbeddedEngines registers the embedded engine files. Call once at startup,
// before the first tunnel is started.
func SetEmbeddedEngines(fsys fs.FS) {
	embeddedEngines = fsys
}

// embeddedHas reports whether the engine file `name` is compiled into this build.
func embeddedHas(name string) bool {
	if embeddedEngines == nil {
		return false
	}
	_, err := fs.Stat(embeddedEngines, name)
	return err == nil
}

// extractEmbeddedEngine writes the embedded engine `name` to the per-user cache
// and returns the path to run. The cache directory is named after the first 8
// bytes of the SHA-256 of the content, so a new DNSForge build never reuses an
// older engine, and an existing copy of the same build is reused without being
// written again. ok is false when the engine is not embedded.
func extractEmbeddedEngine(name string) (path string, ok bool) {
	if embeddedEngines == nil {
		return "", false
	}
	data, err := fs.ReadFile(embeddedEngines, name)
	if err != nil || len(data) == 0 {
		return "", false
	}
	sum := sha256.Sum256(data)
	dir := filepath.Join(engineCacheRoot(), hex.EncodeToString(sum[:8]))
	target := filepath.Join(dir, name)
	if st, err := os.Stat(target); err == nil && st.Size() == int64(len(data)) {
		return target, true
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false
	}
	// Write to a temp file and rename, so a half-written engine is never used.
	tmp, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return "", false
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		return "", false
	}
	_ = os.Chmod(tmpName, 0o755)
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return "", false
	}
	return target, true
}

// engineCacheRoot is %LOCALAPPDATA%\DNSForge\engines on Windows (the OS user
// cache directory elsewhere). The temp dir is the last resort.
func engineCacheRoot() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "DNSForge", "engines")
}
