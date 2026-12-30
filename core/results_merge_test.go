package core

import "testing"

// Testing one server must not erase the stored results of the others.
func TestMergeTestResultsKeepsUntestedServers(t *testing.T) {
	prev := map[string]map[string]any{
		"A": {"alive": true, "median_ms": 50.0},
		"B": {"alive": true, "median_ms": 70.0},
	}
	fresh := map[string]map[string]any{
		"A": {"alive": false, "reason": "down"},
	}
	known := map[string]bool{"A": true, "B": true}
	got := mergeTestResults(prev, fresh, known)
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d: %v", len(got), got)
	}
	if got["A"]["alive"] != false {
		t.Fatalf("tested server A was not updated: %v", got["A"])
	}
	if got["B"]["median_ms"] != 70.0 {
		t.Fatalf("untested server B lost its result: %v", got["B"])
	}
}

// A deleted server's stale result must not be kept.
func TestMergeTestResultsDropsDeletedServers(t *testing.T) {
	prev := map[string]map[string]any{"gone": {"alive": true}, "kept": {"alive": true}}
	got := mergeTestResults(prev, map[string]map[string]any{}, map[string]bool{"kept": true})
	if _, ok := got["gone"]; ok {
		t.Fatalf("deleted server result was kept: %v", got)
	}
	if _, ok := got["kept"]; !ok {
		t.Fatalf("existing server result was dropped")
	}
}

// The merged set must survive a save and reload (the restart case).
func TestMergedResultsPersistAcrossReload(t *testing.T) {
	dir := t.TempDir()
	prev := map[string]map[string]any{"A": {"alive": true}, "B": {"alive": true, "median_ms": 9.0}}
	if err := SaveResultsChecked(dir, prev); err != nil {
		t.Fatal(err)
	}
	merged := mergeTestResults(prev, map[string]map[string]any{"A": {"alive": false}}, map[string]bool{"A": true, "B": true})
	if err := SaveResultsChecked(dir, merged); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadResultsChecked(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded["B"]["median_ms"] != 9.0 || loaded["A"]["alive"] != false {
		t.Fatalf("reloaded results wrong: %v", loaded)
	}
}
