// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net"
	"syscall"
	"testing"
	"time"
)

// With renew on, a look flow asks for a ring port and carries the
// EPERM fallback; a refused ring is remembered so dialWire stops
// asking for ring ports until the memory expires. With renew off
// (NoRenew, the cut-connection switch off) no ring port is asked
// for at all, as in 3904. No socket is bound to a network.
func TestRingFallbackAndRefusedMemory(t *testing.T) {
	srv, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	addr := srv.LocalAddr().(*net.UDPAddr)
	var plain int
	cfg := Config{
		Look:  "quic",
		Sites: &Sites{},
		PSK:   []byte("ring-test"),
		Control: func(string, string, syscall.RawConn) error {
			plain++
			return nil
		},
	}
	wc, err := cfg.dialWire(addr)
	if err != nil {
		t.Fatal(err)
	}
	if plain != 1 {
		t.Fatalf("ring dial: Control=%d, want 1 (protect only, no bind hook)", plain)
	}
	s, ok := wc.(sock)
	if !ok || s.fall == nil {
		t.Fatalf("ring dial returned %T fall=%v, want sock with fallback", wc, s.fall)
	}
	if port := s.LocalAddr().(*net.UDPAddr).Port; port < portFirst {
		t.Fatalf("ring port %d below ring range", port)
	}
	// Fallback swap: system port, datagram still delivered.
	if !s.fall.fall() {
		t.Fatal("fallback swap refused")
	}
	if s.fall.fall() {
		t.Fatal("fallback swapped twice")
	}
	if _, err := s.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 8)
	_ = srv.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, _, err := srv.ReadFromUDP(buf); err != nil || string(buf[:n]) != "hi" {
		t.Fatalf("echo after fallback: n=%d err=%v", n, err)
	}
	_ = wc.Close()

	cfg.Sites.noteRingRefused()
	if !cfg.Sites.ringRefused() {
		t.Fatal("refusal not remembered")
	}
	plain = 0
	wc, err = cfg.dialWire(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer wc.Close()
	if plain != 1 {
		t.Fatalf("refused dial: Control=%d, want 1", plain)
	}
	if s, ok := wc.(sock); !ok || s.fall != nil {
		t.Fatal("refused dial still carries ring fallback")
	}
	cfg.Sites.mu.Lock()
	cfg.Sites.ringRefusedUntil = time.Now().Add(-time.Second)
	cfg.Sites.mu.Unlock()
	if cfg.Sites.ringRefused() {
		t.Fatal("refusal memory never expires")
	}
}

// Renew off: no ring, no fallback, system port straight away.
func TestRingOffWhenNoRenew(t *testing.T) {
	srv, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	cfg := Config{Look: "quic", Sites: &Sites{}, PSK: []byte("ring-test"), NoRenew: true}
	wc, err := cfg.dialWire(srv.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer wc.Close()
	if s, ok := wc.(sock); !ok || s.fall != nil {
		t.Fatalf("NoRenew dial returned %T fall=%v, want sock without ring fallback", wc, s.fall)
	}
}

// Identity segments are disjoint: main/clone/coexist on one phone
// must never renew onto each other's ring ports.
func TestRingSegmentsDisjoint3910(t *testing.T) {
	seen := map[int]int{}
	for seg := 0; seg < ringSegments; seg++ {
		s := &Sites{}
		s.SetRingSegment(seg)
		if s.ringSpan() != ringSegmentCount {
			t.Fatalf("segment %d span %d", seg, s.ringSpan())
		}
		for i := 0; i < 256; i++ {
			p := s.port([]byte("psk"))
			lo := portFirst + seg*ringSegmentCount
			if p < lo || p >= lo+ringSegmentCount {
				t.Fatalf("segment %d port %d outside [%d,%d)", seg, p, lo, lo+ringSegmentCount)
			}
			if other, dup := seen[p]; dup && other != seg {
				t.Fatalf("port %d in segments %d and %d", p, other, seg)
			}
			seen[p] = seg
		}
	}
	whole := &Sites{}
	if whole.ringSpan() != portCount {
		t.Fatalf("unset segment span %d, want whole ring", whole.ringSpan())
	}
	whole.SetRingSegment(9)
	if whole.ringSpan() != portCount {
		t.Fatalf("out-of-range segment must keep whole ring")
	}
}
