// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net/netip"
	"testing"
	"time"
)

// B (3887): a cold connect that keeps failing must not hammer the
// server. Every failed look flight that reaches the server spends
// its trialGate budget for strangers, so fast retries can keep the
// budget empty and the client locked out by its own retries. The
// wait between cold attempts grows to a minute; the first attempts
// stay as quick as they were, so a transient loss recovers as fast
// as before and a successful connect gains no delay at all.
func TestColdBackoffGrowsToAMinute(t *testing.T) {
	if got := coldBackoff(1); got != 200*time.Millisecond {
		t.Fatalf("first retry wait = %v, want 200ms (unchanged)", got)
	}
	prev := time.Duration(0)
	for failures := 1; failures <= 20; failures++ {
		got := coldBackoff(failures)
		if got < prev {
			t.Fatalf("coldBackoff(%d) = %v, shrank from %v", failures, got, prev)
		}
		if got > time.Minute {
			t.Fatalf("coldBackoff(%d) = %v, over the one-minute cap", failures, got)
		}
		prev = got
	}
	if got := coldBackoff(10); got != time.Minute {
		t.Fatalf("coldBackoff(10) = %v, want the one-minute cap", got)
	}
	// By the eighth failure the client sends at most a flight or two
	// a minute at the server, not one every few seconds.
	if got := coldBackoff(8); got < 25*time.Second {
		t.Fatalf("coldBackoff(8) = %v, still hammering", got)
	}
}

// B (3887): learned state that may be polluted (a port that no
// longer answers first, a thirds verdict from another network, a
// hello verdict from an older server) is forgotten for that server
// after repeated cold failures, so the next attempt is the cold
// start the official mobile client always makes. Cut names stay:
// they are evidence the path kills those names, and forgetting
// them would ask again and re-trigger the block.
func TestSitesForgetServerKeepsCut(t *testing.T) {
	var s Sites
	saved := make(chan SitesKnown, 4)
	s.Save = func(k SitesKnown) { saved <- k }
	server := netip.MustParseAddrPort("198.51.100.7:443")
	s.Know(SitesKnown{
		Cut:    map[string]time.Time{"cut.example": time.Now()},
		Ports:  map[string][]uint16{server.String(): {8443, 443}},
		Thirds: map[string]string{server.Addr().String(): "192.0.2.9"},
	})
	s.Forget(server)
	if ports := s.ports(server); len(ports) != 0 {
		t.Fatalf("ports after Forget = %v, want none", ports)
	}
	if s.thirds(server.Addr(), []byte{192, 0, 2, 9}) {
		t.Fatal("thirds verdict survived Forget")
	}
	if _, ok := s.Cut()["cut.example"]; !ok {
		t.Fatal("Forget dropped the cut-name evidence")
	}
	select {
	case k := <-saved:
		if len(k.Ports) != 0 || len(k.Thirds) != 0 {
			t.Fatalf("saved state after Forget still has ports/thirds: %+v", k)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Forget did not persist the cleaned state")
	}
}

func TestHellosForgetServer(t *testing.T) {
	var h Hellos
	saved := make(chan map[string]bool, 4)
	h.Save = func(takes map[string]bool) { saved <- takes }
	h.Know(map[string]bool{"198.51.100.7:443": false, "198.51.100.8:443": true})
	h.Forget("198.51.100.7:443")
	if !h.Take("198.51.100.7:443", true) {
		t.Fatal("forgotten hello verdict still overrides the link")
	}
	if !h.Take("198.51.100.8:443", false) {
		t.Fatal("Forget dropped another server's verdict")
	}
	select {
	case takes := <-saved:
		if _, ok := takes["198.51.100.7:443"]; ok {
			t.Fatalf("saved hellos after Forget still list the server: %v", takes)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Forget did not persist the cleaned state")
	}
}

// B (3887): expired learned state is cleaned out when it is loaded,
// not carried in the file forever. A cut older than siteCutFor was
// already ignored on read; now it also leaves the persisted state.
func TestSitesKnowPrunesExpired(t *testing.T) {
	var s Sites
	saved := make(chan SitesKnown, 4)
	s.Save = func(k SitesKnown) { saved <- k }
	s.Know(SitesKnown{
		Cut: map[string]time.Time{
			"old.example":   time.Now().Add(-2 * siteCutFor),
			"fresh.example": time.Now(),
		},
		Far: map[string]Far{
			"stale-kind": {Cuts: []int{3}, At: time.Now().Add(-2 * siteCutFor)},
		},
	})
	if _, ok := s.Cut()["old.example"]; ok {
		t.Fatal("expired cut still known after Know")
	}
	if _, ok := s.Cut()["fresh.example"]; !ok {
		t.Fatal("fresh cut pruned by mistake")
	}
	select {
	case k := <-saved:
		if _, ok := k.Cut["old.example"]; ok {
			t.Fatalf("persisted state still carries the expired cut: %+v", k.Cut)
		}
		if _, ok := k.Far["stale-kind"]; ok {
			t.Fatalf("persisted state still carries the stale far record: %+v", k.Far)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Know did not persist the pruned state")
	}
}
