// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/internal/cc"
)

// 3910 graft guards over official 314.75: the graft's Know-time eviction
// and Flush persistence must survive the official runtime port-ring
// fields (had/begun/next/rested, never persisted), Lines must ride the
// saved clone unstripped, and the official manyCutFor rule expiry must
// compose with the graft eviction (24h) rather than fight it.
func TestSitesKnowEvictsAndPersists3910(t *testing.T) {
	now := time.Now()
	saved := make(chan SitesKnown, 4)
	s := &Sites{Save: func(k SitesKnown) { saved <- k }}
	s.Know(SitesKnown{
		Cut: map[string]time.Time{
			"stale.example": now.Add(-25 * time.Hour),
			"fresh.example": now.Add(-time.Hour),
		},
		Far: map[string]Far{
			"stale-kind": {Cuts: []int{20, 20}, At: now.Add(-25 * time.Hour)},
			"fresh-kind": {Cuts: []int{20, 20}, At: now.Add(-time.Hour)},
		},
		Lines: map[string]Line{
			"line": {Resume: cc.Resume{Bandwidth: 1e6, MinRTT: 50 * time.Millisecond}, At: now},
		},
	})
	s.Flush() // graft Flush: the eviction save must be on disk, not in a goroutine
	select {
	case k := <-saved:
		if _, ok := k.Cut["stale.example"]; ok {
			t.Error("stale cut survived Know eviction")
		}
		if _, ok := k.Cut["fresh.example"]; !ok {
			t.Error("fresh cut evicted")
		}
		if _, ok := k.Far["stale-kind"]; ok {
			t.Error("stale far record survived Know eviction")
		}
		if _, ok := k.Far["fresh-kind"]; !ok {
			t.Error("fresh far record evicted")
		}
		if got := k.Lines["line"].Bandwidth; got != 1e6 {
			t.Errorf("Lines stripped or altered in saved clone: bandwidth %v", got)
		}
		raw, err := json.Marshal(k)
		if err != nil {
			t.Fatal(err)
		}
		for _, runtimeField := range []string{`"had"`, `"begun"`, `"next"`, `"rested"`, `"pending"`} {
			if strings.Contains(string(raw), runtimeField) {
				t.Errorf("runtime field %s persisted in SitesKnown JSON: %s", runtimeField, raw)
			}
		}
		if !strings.Contains(string(raw), `"lines"`) {
			t.Errorf("lines missing from persisted JSON: %s", raw)
		}
	default:
		t.Fatal("Know eviction did not trigger a save")
	}
}

// Official 314.75: a cut rule from flows that carried much (n >=
// flowGoesOn) expires after manyCutFor; a small-cut rule does not.
func TestFarCountManyCutFor3910(t *testing.T) {
	big := Far{Cuts: []int{900, 910, 890}, At: time.Now()}
	if n, rule := big.count(); !rule || n < flowGoesOn {
		t.Errorf("fresh big cut: n=%d rule=%v, want rule", n, rule)
	}
	big.At = time.Now().Add(-manyCutFor - time.Minute)
	if _, rule := big.count(); rule {
		t.Error("big cut still a rule after manyCutFor")
	}
	small := Far{Cuts: []int{20, 21, 19}, At: time.Now().Add(-time.Hour)}
	if _, rule := small.count(); !rule {
		t.Error("small cut rule expired early; manyCutFor must only age big cuts")
	}
}

// Official 314.75 port ring: twice as many ports (32768..65535), taken
// in an order nobody on the way can tell, and portIn makes flows wait
// only once the free allowance is used up.
func TestPortRing3910(t *testing.T) {
	s := &Sites{}
	seen := map[int]bool{}
	for range 64 {
		p := s.port([]byte("psk"))
		if p < portFirst || p >= portFirst+portCount {
			t.Fatalf("port %d outside ring [%d,%d)", p, portFirst, portFirst+portCount)
		}
		seen[p] = true
	}
	if len(seen) < 60 {
		t.Errorf("port ring repeats too soon: %d distinct of 64", len(seen))
	}
	if in := s.portIn(8); in != 0 {
		t.Errorf("portIn = %v within the free allowance, want 0", in)
	}
}

// The graft batch exclusion must not be undone by the official by()
// addition: Android takes batch_other.go (empty by), never the
// sendmmsg writer. On this host the constant must match the platform.
func TestBatchingHere3910(t *testing.T) {
	want := runtime.GOOS == "linux" || runtime.GOOS == "windows"
	if batchingHere != want {
		t.Errorf("batchingHere = %v on %s, want %v (android must stay on batch_other)", batchingHere, runtime.GOOS, want)
	}
	b := &batchWriter{}
	b.by(nil) // must exist on every platform build; empty on android/other
}
