package core

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"time"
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
	if st, err := os.Stat(target); err == nil && st.Mode().IsRegular() && st.Size() == int64(len(data)) {
		if cached, readErr := os.ReadFile(target); readErr == nil {
			cachedSum := sha256.Sum256(cached)
			if cachedSum == sum {
				return target, true
			}
		}
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", false
	}
	// Write to a temp file and rename, so a half-written engine is never used.
	tmp, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return "", false
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o700); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", false
	}
	_, werr := tmp.Write(data)
	syncErr := tmp.Sync()
	cerr := tmp.Close()
	if werr != nil || syncErr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		return "", false
	}
	if err := os.Rename(tmpName, target); err != nil {
		if removeErr := os.Remove(target); removeErr != nil && !os.IsNotExist(removeErr) {
			_ = os.Remove(tmpName)
			return "", false
		}
		if retryErr := os.Rename(tmpName, target); retryErr != nil {
			_ = os.Remove(tmpName)
			return "", false
		}
	}
	cleanupEngineCache(engineCacheRoot(), dir)
	return target, true
}

func cleanupEngineCache(root, keep string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name())
		if path == keep {
			continue
		}
		if st, err := os.Stat(path); err == nil && st.ModTime().Before(cutoff) {
			_ = os.RemoveAll(path)
		}
	}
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
