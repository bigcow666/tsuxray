// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package metrics

import (
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
)

// The snapshot key set is exactly the official 313.43 set: no graft
// counters (dl_*, peer_sent, stream_*) between core and panel.
func TestSnapshotOfficialKeySet(t *testing.T) {
	s := relay.Stats{MinRTT: 100 * time.Millisecond, LastRTT: 120 * time.Millisecond,
		BtlBw: 1e6, Loss: 0.1234, Window: sizing.Window{Lo: 1, Hi: 2}, MaxWire: 1200,
		Delivered: 1000, Recovered: 37, BytesUp: 10, BytesDown: 20, Secured: true}
	b, err := json.Marshal(Snapshot(s, nil))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"btlbw_mbps", "bytes_down", "bytes_up", "delivered", "loss_pct",
		"max_wire", "min_rtt_ms", "recovered", "rtt_ms", "secured", "window_hi", "window_lo"}
	if len(keys) != len(want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys %v, want %v", keys, want)
		}
	}
	if m["loss_pct"] != 12.34 || m["delivered"] != float64(1000) || m["recovered"] != float64(37) {
		t.Fatalf("pass-through values wrong: %v", m)
	}
	// Present zero stays zero, not absent.
	b, _ = json.Marshal(Snapshot(relay.Stats{}, nil))
	m = nil
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["loss_pct"]; !ok || v != float64(0) {
		t.Fatalf("zero loss_pct must be present as 0: %v", m)
	}
}
