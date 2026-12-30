// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"sort"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/link"
)

// pathsJSON emits exactly the official 313.43 key set; loss/loss_in are
// absent until known, present (even 0) once known. No graft counters.
func TestPathsJSONOfficialKeySet(t *testing.T) {
	known := link.PathStat{ID: 1, MinRTT: 123 * time.Millisecond, Sent: 10, Recv: 9,
		Loss: 0.1, Known: true, LossIn: 0, InKnown: true, DataIn: 0, DataOut: 0}
	unknown := link.PathStat{ID: 2, DataIn: -1, DataOut: -1}
	out := pathsJSON([]link.PathStat{known, unknown})
	keys := func(m map[string]any) []string {
		ks := make([]string, 0, len(m))
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return ks
	}
	wantKnown := []string{"active", "active_in", "dead", "id", "loss", "loss_in", "received", "rtt_ms", "sent"}
	got := keys(out[0])
	if len(got) != len(wantKnown) {
		t.Fatalf("known keys %v, want %v", got, wantKnown)
	}
	for i := range wantKnown {
		if got[i] != wantKnown[i] {
			t.Fatalf("known keys %v, want %v", got, wantKnown)
		}
	}
	if out[0]["loss"] != 0.1 || out[0]["loss_in"] != float64(0) || out[0]["rtt_ms"] != int64(123) {
		t.Fatalf("pass-through values wrong: %v", out[0])
	}
	if _, ok := out[1]["loss"]; ok {
		t.Fatalf("unknown loss must be absent: %v", out[1])
	}
	if _, ok := out[1]["loss_in"]; ok {
		t.Fatalf("unknown loss_in must be absent: %v", out[1])
	}
	if _, ok := out[1]["active_in"]; ok {
		t.Fatalf("active_in must be absent when not carrying in: %v", out[1])
	}
}
