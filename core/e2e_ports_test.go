package core

import "testing"

// The e2e fixture's engine range and balancer port must never overlap, otherwise an
// engine can take the balancer port (the failure seen as "balancer port ... unavailable").
func TestFixturePortsAreDisjoint(t *testing.T) {
	for i := 0; i < 20; i++ {
		base, bport := fixturePorts(t)
		if bport >= base && bport < base+256 {
			t.Fatalf("balancer port %d inside engine range [%d,%d)", bport, base, base+256)
		}
		if bport == base {
			t.Fatalf("balancer port equals port_base %d", base)
		}
	}
}
