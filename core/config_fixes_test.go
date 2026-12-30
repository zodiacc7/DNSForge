package core

import (
	"os"
	"path/filepath"
	"testing"
)

// "None" must stay None; it used to fall through to the XOR default.
func TestParseMethodNamesAndRange(t *testing.T) {
	cases := map[any]int{
		"None": 0, "none": 0, "0": 0,
		"XOR": 1, "1": 1, "ChaCha20": 2,
		"AES-128-GCM": 3, "AES-192-GCM": 4, "aes-256-gcm": 5, "5": 5,
		float64(0): 0, float64(5): 5,
	}
	for in, want := range cases {
		got, ok := parseMethod(in)
		if !ok || got != want {
			t.Fatalf("parseMethod(%v) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, bad := range []any{"6", "-1", "bogus", "AES-512-GCM", float64(9), float64(1.5), true} {
		if _, ok := parseMethod(bad); ok {
			t.Fatalf("parseMethod(%v) accepted an invalid method", bad)
		}
	}
}

func TestParseCodingMethodKeepsNone(t *testing.T) {
	if n, ok := parseCodingMethod("None"); !ok || n != 0 {
		t.Fatalf("None -> %d, %v", n, ok)
	}
	if n, ok := parseCodingMethod(`"method": "XOR"`); !ok || n != 1 {
		t.Fatalf("XOR -> %d, %v", n, ok)
	}
	if _, ok := parseCodingMethod("nonsense"); ok {
		t.Fatal("nonsense accepted")
	}
}

// A failed group write must put back the files that were already changed.
func TestApplyFileChangesRollsBackOnFailure(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.toml")
	if err := os.WriteFile(a, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory at b makes the second replace fail.
	b := filepath.Join(dir, "b.json")
	if err := os.Mkdir(b, 0o700); err != nil {
		t.Fatal(err)
	}
	err := applyFileChanges([]fileChange{
		{path: a, data: []byte("new")},
		{path: b, data: []byte("x")},
	})
	if err == nil {
		t.Fatal("expected the second write to fail")
	}
	got, _ := os.ReadFile(a)
	if string(got) != "old" {
		t.Fatalf("first file not restored, got %q", got)
	}
}

// A failed rename must not delete the file it was replacing.
func TestAtomicWriteFileKeepsOriginalOnFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "config.json")
	if err := os.Mkdir(target, 0o700); err != nil { // rename onto a directory fails
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep.txt"), []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicWriteFile(target, []byte("data"), 0o600); err == nil {
		t.Fatal("expected atomicWriteFile to fail")
	}
	if _, err := os.Stat(filepath.Join(target, "keep.txt")); err != nil {
		t.Fatalf("original content was removed: %v", err)
	}
}
