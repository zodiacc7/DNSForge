package core

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// useEmbedded registers fsys for the duration of the test and points the user
// cache at a temp dir (LOCALAPPDATA on Windows, XDG_CACHE_HOME elsewhere).
func useEmbedded(t *testing.T, fsys fstest.MapFS) string {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	prev := embeddedEngines
	SetEmbeddedEngines(fsys)
	t.Cleanup(func() { SetEmbeddedEngines(prev) })
	return cache
}

func TestExtractEmbeddedEngineWritesAndReuses(t *testing.T) {
	name := "stormdns-client-windows-amd64.exe"
	useEmbedded(t, fstest.MapFS{name: {Data: []byte("engine-v1")}})

	p1, ok := extractEmbeddedEngine(name)
	if !ok {
		t.Fatal("embedded engine not extracted")
	}
	got, err := os.ReadFile(p1)
	if err != nil || string(got) != "engine-v1" {
		t.Fatalf("extracted content = %q, %v", got, err)
	}
	if filepath.Base(p1) != name {
		t.Fatalf("file name = %s, want %s", filepath.Base(p1), name)
	}

	// Same content: same path, no second copy.
	p2, ok := extractEmbeddedEngine(name)
	if !ok || p2 != p1 {
		t.Fatalf("second extraction = %q, %v; want %q", p2, ok, p1)
	}
	entries, _ := os.ReadDir(filepath.Dir(p1))
	if len(entries) != 1 {
		t.Fatalf("cache dir has %d entries, want 1", len(entries))
	}
}

func TestExtractEmbeddedEngineNewBuildGetsNewPath(t *testing.T) {
	name := "cottendns-client-windows-amd64.exe"
	fsys := fstest.MapFS{name: {Data: []byte("build-1")}}
	useEmbedded(t, fsys)
	p1, _ := extractEmbeddedEngine(name)

	fsys[name] = &fstest.MapFile{Data: []byte("build-2 is longer")}
	p2, ok := extractEmbeddedEngine(name)
	if !ok || p2 == p1 {
		t.Fatalf("new content reused old path: %q vs %q (ok=%v)", p2, p1, ok)
	}
	got, _ := os.ReadFile(p2)
	if string(got) != "build-2 is longer" {
		t.Fatalf("new build content = %q", got)
	}
}

func TestExtractEmbeddedEngineMissing(t *testing.T) {
	useEmbedded(t, fstest.MapFS{".gitkeep": {Data: []byte{}}})
	if _, ok := extractEmbeddedEngine("soar-client-windows-amd64.exe"); ok {
		t.Fatal("missing engine reported as embedded")
	}
	SetEmbeddedEngines(nil)
	if _, ok := extractEmbeddedEngine("soar-client-windows-amd64.exe"); ok {
		t.Fatal("no bundle registered but engine reported as embedded")
	}
}

func TestResolveBinaryPriority(t *testing.T) {
	name := "masterdns-client-" + platformTag() + exeExt()
	useEmbedded(t, fstest.MapFS{name: {Data: []byte("embedded")}})

	data := t.TempDir()
	m := NewManager(t.TempDir(), data)
	sv := &Server{Engine: "masterdns"}

	// Embedded engine is used when nothing else is configured.
	got := m.resolveBinary(sv)
	if got == "" || filepath.Base(got) != name {
		t.Fatalf("embedded: resolveBinary = %q", got)
	}
	if b, _ := os.ReadFile(got); string(b) != "embedded" {
		t.Fatalf("embedded path holds %q", b)
	}

	// An explicit override directory wins over the embedded engine.
	override := t.TempDir()
	overrideBin := filepath.Join(override, name)
	if err := os.WriteFile(overrideBin, []byte("override"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.EnginesDir = override
	if got := m.resolveBinary(sv); got != overrideBin {
		t.Fatalf("override: resolveBinary = %q, want %q", got, overrideBin)
	}

	// An Engines-setting path wins while the file exists...
	custom := filepath.Join(override, "custom.exe")
	if err := os.WriteFile(custom, []byte("custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	SaveEngine(data, "masterdns", map[string]any{"binary": custom})
	m.EnginesDir = ""
	if got, src, missing := m.engineBinary("masterdns", false); got != custom || src != "custom" || missing {
		t.Fatalf("custom: got %q src %q missing %v", got, src, missing)
	}

	// ...and a stale one is ignored: the embedded copy is used and the stale path is reported.
	if err := os.Remove(custom); err != nil {
		t.Fatal(err)
	}
	if got, src, missing := m.engineBinary("masterdns", false); src != "embedded" || !missing || got != "" {
		t.Fatalf("stale custom: got %q src %q missing %v", got, src, missing)
	}
	if got := m.resolveBinary(sv); got == "" || filepath.Base(got) != name {
		t.Fatalf("stale custom: resolveBinary = %q, want embedded", got)
	}
	// An empty binary clears the override.
	SaveEngine(data, "masterdns", map[string]any{"binary": ""})
	if _, _, missing := m.engineBinary("masterdns", false); missing {
		t.Fatal("cleared override still reported missing")
	}
}

func TestResolveBinaryMissingEverywhere(t *testing.T) {
	useEmbedded(t, fstest.MapFS{".gitkeep": {Data: []byte{}}})
	m := NewManager(t.TempDir(), t.TempDir())
	if got := m.resolveBinary(&Server{Engine: "soar"}); got != "" {
		t.Fatalf("resolveBinary = %q, want empty", got)
	}
}
