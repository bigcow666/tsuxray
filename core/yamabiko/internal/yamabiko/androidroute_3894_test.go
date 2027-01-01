// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

// 3894: single-variable discrimination for the dual-instance
// tail left after 3893. Only the 3887A parallel sibling
// prefetch is closed: asking one type (A/AAAA/SVCB) for a
// manual proxy name no longer asks the other two in parallel
// over the tunnel. The 3893 AAAA/SVCB retention closure under
// block, pure-v6 semantics, the HE gate, and the cache of
// answers to questions actually asked are unchanged; a serial
// follower now asks for itself (or hits an actually-asked
// cached answer). Red first against the 3893 tree, then green.

import (
	"testing"
	"time"
)

// prefetchRouter3894 wires the counting datagram opener: every
// tunnel DNS ask (the application's own and any prefetch)
// lands in opener.asks by qtype.
func prefetchRouter3894(t *testing.T) (*androidRouter, *qtypeOpener, *lockedPkts) {
	t.Helper()
	r, _, back := proxyRouter3887(t)
	opener := &qtypeOpener{ttl: 300}
	r.streams.setOpener(opener)
	r.streams.toApps = func(pkt []byte) error {
		if r.RouteInbound(pkt) {
			back.add(pkt)
		}
		return nil
	}
	return r, opener, back
}

// settleAsks waits long enough for parallel prefetch
// goroutines to land their datagram asks.
func settleAsks() { time.Sleep(400 * time.Millisecond) }

func wantAsks(t *testing.T, opener *qtypeOpener, qtype uint16, want int) {
	t.Helper()
	if n := opener.count(qtype); n != want {
		t.Fatalf("qtype %d tunnel asks=%d, want %d", qtype, n, want)
	}
}

func TestAndroid3894NoSiblingPrefetchUnderBlock(t *testing.T) {
	r, opener, _ := prefetchRouter3894(t) // route.ipv6=block
	q := udpPacket(tunSrc, "8.8.8.8", 53400, 53,
		androidDNSQuestion(1, "www.proxy.example", 1))
	r.RouteOutbound(q)
	settleAsks()
	wantAsks(t, opener, 1, 1) // the application's own A ask
	wantAsks(t, opener, 28, 0)
	wantAsks(t, opener, 65, 0)
}

func TestAndroid3894NoSiblingPrefetchTunnelMode(t *testing.T) {
	r, opener, _ := prefetchRouter3894(t)
	r.ipv6 = routeIPv6Tunnel
	q := func(id, qtype, sport uint16) []byte {
		return udpPacket(tunSrc, "8.8.8.8", sport, 53,
			androidDNSQuestion(id, "www.proxy.example", qtype))
	}
	r.RouteOutbound(q(1, 1, 53410))
	settleAsks()
	wantAsks(t, opener, 1, 1)
	wantAsks(t, opener, 28, 0)
	wantAsks(t, opener, 65, 0)
	// The serial follower asks for itself now: exactly one
	// AAAA ask (its own), and it prefetches nothing either.
	r.RouteOutbound(q(2, 28, 53411))
	settleAsks()
	wantAsks(t, opener, 28, 1)
	wantAsks(t, opener, 1, 1)
	wantAsks(t, opener, 65, 0)
}

func TestAndroid3894CacheHitDoesNotRefreshSiblings(t *testing.T) {
	r, opener, back := prefetchRouter3894(t)
	r.ipv6 = routeIPv6Tunnel
	// An answer to a question actually asked earlier stands in
	// the cache (3893 behaviour, kept): serving it must not
	// refresh the sibling types in parallel.
	r.storeDNSCache("www.proxy.example", 1,
		dnsAnswer(9, "www.proxy.example", 300, "198.51.100.7"))
	q := udpPacket(tunSrc, "8.8.8.8", 53420, 53,
		androidDNSQuestion(3, "www.proxy.example", 1))
	if r.RouteOutbound(q) {
		t.Fatal("cached A answer not served in place")
	}
	if back.len() != 1 {
		t.Fatalf("cached A answer writebacks=%d, want 1", back.len())
	}
	settleAsks()
	wantAsks(t, opener, 1, 0)
	wantAsks(t, opener, 28, 0)
	wantAsks(t, opener, 65, 0)
}

func TestAndroid3894PureV6AskPrefetchesNothing(t *testing.T) {
	r, opener, _ := prefetchRouter3894(t) // block in config
	r.pureV6 = true
	q := udpPacket(tunSrc, "8.8.8.8", 53430, 53,
		androidDNSQuestion(4, "www.proxy.example", 28))
	r.RouteOutbound(q)
	settleAsks()
	wantAsks(t, opener, 28, 1) // retained and asked, as 3893
	wantAsks(t, opener, 1, 0)
	wantAsks(t, opener, 65, 0)
}
