package core

import (
	"net"
	"testing"
)

// The balancer port must never be handed to an engine, even when it is the first free port.
func TestFindFreeLocalPortExceptSkipsReservedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // now free, and it is the first candidate

	got, err := findFreeLocalPortExcept(port, 16)
	if err != nil || got != port {
		t.Fatalf("without a skip list expected %d, got %d (%v)", port, got, err)
	}
	got, err = findFreeLocalPortExcept(port, 16, port)
	if err != nil {
		t.Fatalf("expected a port after skipping %d: %v", port, err)
	}
	if got == port {
		t.Fatalf("returned the reserved port %d", port)
	}
}

// When the only candidates are reserved, allocation must fail instead of returning them.
func TestFindFreeLocalPortExceptFailsWhenAllReserved(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if _, err := findFreeLocalPortExcept(port, 1, port); err == nil {
		t.Fatal("expected an error when the only candidate is reserved")
	}
}
