package core

import "testing"

// The UI marks rows whose tunnel probe is running. The state must list exactly
// those servers, sorted, and drop a server as soon as its probe ends.
func TestStateListsServersUnderTest(t *testing.T) {
	m := NewManager(t.TempDir(), t.TempDir())
	m.setTesting("beta", true)
	m.setTesting("alpha", true)
	m.setTesting("gamma", true)
	m.setTesting("gamma", false)
	got := m.State().TestingServers
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("testing servers = %v, want [alpha beta]", got)
	}
	m.setTesting("alpha", false)
	m.setTesting("beta", false)
	if got := m.State().TestingServers; len(got) != 0 {
		t.Fatalf("testing servers after all probes ended = %v, want none", got)
	}
}
