package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A name that is already taken gets the next free -N suffix.
func TestUniqueImportNameSkipsTakenNames(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"x", "x-2"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := uniqueImportName(dir, "x"); got != "x-3" {
		t.Fatalf("got %q, want x-3", got)
	}
	if got := uniqueImportName(dir, "free"); got != "free" {
		t.Fatalf("free name changed to %q", got)
	}
}

// The suffix must fit in the 48-character limit; otherwise CreateServer rejects the name.
func TestUniqueImportNameKeepsLengthLimit(t *testing.T) {
	dir := t.TempDir()
	base := strings.Repeat("a", 48)
	if err := os.Mkdir(filepath.Join(dir, base), 0o755); err != nil {
		t.Fatal(err)
	}
	got := uniqueImportName(dir, base)
	if got == base || SafeName(got) != got {
		t.Fatalf("got %q: must differ from the taken name and pass SafeName", got)
	}
	if !strings.HasSuffix(got, "-2") || len([]rune(got)) > 48 {
		t.Fatalf("got %q: expected a -2 suffix within 48 characters", got)
	}
}
