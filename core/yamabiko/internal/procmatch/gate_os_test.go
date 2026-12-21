// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build windows || linux

package procmatch

import (
	"net"
	"net/netip"
	"testing"
	"time"
)

// A storm of lookups nothing can answer -- a flow per packet, each from a socket
// newer than the table -- must leave most of the caller's time for its packets.
// Each miss used to re-read the whole table.
func TestMissStormLeavesTheCallerMostOfItsTime(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	ln.Close() // nothing owns the port now
	m := New()
	if err := m.Refresh(); err != nil {
		t.Skipf("no connection table here: %v", err)
	}
	g := m.(interface{ missGate() *refreshGate }).missGate()
	local := netip.MustParseAddr("127.0.0.1")
	start := time.Now()
	lookups := 0
	for time.Since(start) < 500*time.Millisecond {
		if _, ok := m.Lookup(local, port, TCP); ok {
			t.Skip("something took the port")
		}
		lookups++
	}
	elapsed := time.Since(start)
	t.Logf("%d lookups in %v: %d re-reads taking %v (%.0f%% of the time)",
		lookups, elapsed.Round(time.Millisecond), g.count, g.spent.Round(time.Microsecond), 100*float64(g.spent)/float64(elapsed))
	if g.count < 2 {
		t.Fatalf("only %d re-reads in %v: misses no longer refresh the table", g.count, elapsed)
	}
	if g.spent > elapsed*3/10 { // a fifth, with room for a read that ran long
		t.Fatalf("re-reads took %v of %v", g.spent, elapsed)
	}
}
