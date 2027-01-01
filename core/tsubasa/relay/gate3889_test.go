package relay

import (
	"net/netip"
	"testing"
	"time"
)

// 3889 graft gate: the 313.91/314.03 feared tier must not hard-limit the
// carrying flow's credit (3887 convergence: trial, unlimited, clears cuts).
func TestGate3889FearedTierOff(t *testing.T) {
	k := known{fresh: []string{"a.example"}, cut: 20}
	if k.feared() {
		t.Fatal("feared tier still on")
	}
	ch := k.by("a.example", carries)
	if ch.credit != 0 || ch.limps {
		t.Fatalf("carrying flow credit-limited: %+v", ch)
	}
	if ch.trial == 0 {
		t.Fatalf("trial not set: %+v", ch)
	}
	if got := k.open(); len(got) != 1 {
		t.Fatalf("fresh sites not open: %v", got)
	}
}

// 3889 graft gate: Far records persisted by 3887 under the bare name key
// must still be read after the official name:port key change.
func TestGate3889LegacyFarKey(t *testing.T) {
	var s Sites
	s.Know(SitesKnown{Far: map[string]Far{
		"kind": {At: time.Now(), On: map[string]time.Time{"a.example": time.Now()},
			Off: map[string]time.Time{"b.example": time.Now()}},
	}})
	c := Config{Sites: &s, kind: "kind", LookName: "a.example,b.example",
		to: netip.MustParseAddrPort("192.0.2.1:20000")}
	k := c.knows(0)
	found := false
	for _, n := range k.on {
		found = found || n == "a.example"
	}
	if !found {
		t.Fatalf("legacy On record lost: %+v", k)
	}
	for _, n := range k.fresh {
		if n == "b.example" {
			t.Fatalf("legacy Off record lost: %+v", k)
		}
	}
}
