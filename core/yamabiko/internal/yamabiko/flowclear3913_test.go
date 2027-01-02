// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"testing"
	"time"
)

// 3913 old-flow cleanup at the router: every placed flow carries the
// run generation; a wake clear tombstones long-idle TCP flows (the
// next non-SYN packet is reset as an orphan, a fresh SYN re-places)
// and drops long-idle UDP placements, while recently active flows
// are untouched. A generation clear (restart / node switch) takes
// the whole previous generation, however fresh.
func TestRouterClearStaleAndGeneration3913(t *testing.T) {
	r, _, back := testRouter(androidGlobal, true)
	r.gen = 3
	now := time.Now()
	r.now = func() time.Time { return now }

	syn := func(sport uint16) []byte {
		return tcpPacket(tunSrc, "198.51.100.9", sport, 443, tcpSYN)
	}
	ack := func(sport uint16) []byte {
		return tcpPacket(tunSrc, "198.51.100.9", sport, 443, tcpACK)
	}
	// Two TCP flows and one UDP flow, all placed in generation 3.
	for _, sport := range []uint16{41001, 41002} {
		if !r.RouteOutbound(syn(sport)) {
			t.Fatalf("SYN %d not tunnelled", sport)
		}
	}
	r.RouteOutbound(udpPacket(tunSrc, "198.51.100.9", 41003, 443, []byte{1}))
	if len(r.flows) != 3 {
		t.Fatalf("placed flows = %d, want 3", len(r.flows))
	}
	for k, f := range r.flows {
		if f.gen != 3 {
			t.Fatalf("flow %v gen = %d, want 3", k, f.gen)
		}
	}
	// Age two flows past the idle bound; keep 41002 fresh.
	for k, f := range r.flows {
		if k.Src.Port() != 41002 {
			f.last = now.Add(-time.Hour)
		}
	}
	tcp, udp := r.clearStaleFlows(now.Add(-5 * time.Minute))
	if tcp != 1 || udp != 1 {
		t.Fatalf("stale clear = tcp %d udp %d, want 1/1", tcp, udp)
	}
	// The stale TCP flow's next data packet is reset in place
	// (orphan tombstone), not tunnelled on the stale placement.
	before := len(*back)
	if r.RouteOutbound(ack(41001)) {
		t.Fatal("stale flow data packet tunnelled after clear")
	}
	if len(*back) != before+1 {
		t.Fatal("stale flow data packet got no reset")
	}
	// The fresh flow still tunnels.
	if !r.RouteOutbound(ack(41002)) {
		t.Fatal("fresh flow stopped tunnelling after stale clear")
	}
	// A fresh SYN on the tombstoned tuple re-places and tunnels.
	if !r.RouteOutbound(syn(41001)) {
		t.Fatal("reconnect SYN on cleared tuple not tunnelled")
	}
	// Generation clear takes what is left of generation 3.
	if n := r.clearGenerationFlows(3); n != 2 {
		t.Fatalf("generation clear = %d, want 2", n)
	}
	if r.RouteOutbound(ack(41002)) {
		t.Fatal("previous-generation flow tunnelled after generation clear")
	}
}

// The stream router's placements clear the same way: idle entries
// go, fresh entries stay, generation entries all go.
func TestStreamRouterClear3913(t *testing.T) {
	s := newStreamRouter(nil, true, false)
	s.gen = 5
	now := time.Now()
	s.now = func() time.Time { return now }
	mk := func(sport uint16, last time.Time) {
		k, _, ok := tcpFlow(tcpPacket(tunSrc, "198.51.100.9", sport, 443, tcpSYN))
		if !ok {
			t.Fatal("tcpFlow")
		}
		s.flows[k] = &flowState{stream: true, gen: 5, last: last}
	}
	mk(42001, now.Add(-time.Hour))
	mk(42002, now)
	if n := s.clearStaleFlows(now.Add(-5 * time.Minute)); n != 1 {
		t.Fatalf("stream stale clear = %d, want 1", n)
	}
	if n := s.clearGenerationFlows(5); n != 1 {
		t.Fatalf("stream generation clear = %d, want 1", n)
	}
	if len(s.flows) != 0 {
		t.Fatalf("stream flows left = %d, want 0", len(s.flows))
	}
}
