// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

// 3908: AAAA retention is per-node. On the 3904 (3894)
// baseline with prefetch closed, only a node marked pure-v6
// (android.pure-v6, the node switch / x-pure-v6=1) keeps
// AAAA/SVCB under route.ipv6=block; an unmarked node answers
// them NODATA locally so no v6 leg churns into the tunnel.
// Neither arm prefetches sibling types. This locks the
// 3893/3894 behaviour as the stated per-node rule; against
// the 3906 tree (retention on every node) the unmarked arm
// is red.

import (
	"encoding/binary"
	"testing"
)

func TestAndroid3908AAAAPerNodePureV6Only(t *testing.T) {
	// Unmarked node, block: AAAA/SVCB local NODATA, A tunnels,
	// and asking A prefetches no sibling.
	r, opener, back := prefetchRouter3894(t)
	for _, tc := range []struct{ qtype, sport uint16 }{{28, 53501}, {65, 53502}} {
		before := back.len()
		q := udpPacket(tunSrc, "8.8.8.8", tc.sport, 53,
			androidDNSQuestion(tc.sport, "www.proxy.example", tc.qtype))
		if r.RouteOutbound(q) {
			t.Fatalf("unmarked qtype %d tunnelled (AAAA retention on for every node)", tc.qtype)
		}
		if back.len() != before+1 {
			t.Fatalf("unmarked qtype %d: no local NODATA (back=%d)", tc.qtype, back.len())
		}
		msg := back.at(back.len() - 1)[28:]
		if an := binary.BigEndian.Uint16(msg[6:]); an != 0 {
			t.Fatalf("unmarked qtype %d: NODATA answer count=%d, want 0", tc.qtype, an)
		}
	}
	q := udpPacket(tunSrc, "8.8.8.8", 53503, 53,
		androidDNSQuestion(3, "www.proxy.example", 1))
	r.RouteOutbound(q)
	settleAsks()
	wantAsks(t, opener, 1, 1)
	wantAsks(t, opener, 28, 0)
	wantAsks(t, opener, 65, 0)

	// Marked pure-v6 node, block in config: AAAA retained and
	// asked once, still no sibling prefetch.
	r2, opener2, back2 := prefetchRouter3894(t)
	r2.pureV6 = true
	q2 := udpPacket(tunSrc, "8.8.8.8", 53511, 53,
		androidDNSQuestion(11, "www.proxy.example", 28))
	r2.RouteOutbound(q2) // tunnel DNS ask; counted below
	if back2.len() != 0 {
		t.Fatal("pure-v6: AAAA answered locally")
	}
	settleAsks()
	wantAsks(t, opener2, 28, 1)
	wantAsks(t, opener2, 1, 0)
	wantAsks(t, opener2, 65, 0)
	// Learned-v6 tunnel on pure-v6 is covered by
	// TestAndroid3893PureV6KeepsAAAAAndV6Tunnel.
}
