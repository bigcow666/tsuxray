// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package procmatch

import (
	"errors"
	"testing"
	"time"
)

// After a re-read that took d, misses do without one for four more d, so re-reads
// take at most a fifth of the caller's time whatever a read costs on this host.
func TestRefreshGateSpendsAFifthOfTheTime(t *testing.T) {
	clock := time.Unix(1000, 0)
	g := &refreshGate{now: func() time.Time { return clock }}
	const cost = 10 * time.Millisecond
	read := func() error { clock = clock.Add(cost); return nil }

	if !g.refresh(read) {
		t.Fatal("the first miss did not re-read")
	}
	for i := 0; i < 39; i++ { // 39 ms of misses, a millisecond apart
		if g.refresh(read) {
			t.Fatalf("re-read again %d ms after one that took %v", i, cost)
		}
		clock = clock.Add(time.Millisecond)
	}
	clock = clock.Add(time.Millisecond)
	if !g.refresh(read) {
		t.Fatalf("no re-read %v after one that took %v", (refreshDuty-1)*cost, cost)
	}
	if g.count != 2 || g.spent != 2*cost {
		t.Fatalf("count %d spent %v, want 2 and %v", g.count, g.spent, 2*cost)
	}
	// A failed read still counts against the budget, and is reported as a miss.
	clock = clock.Add(time.Hour)
	if g.refresh(func() error { clock = clock.Add(cost); return errors.New("no table") }) {
		t.Fatal("a failed re-read was reported as done")
	}
	if g.refresh(read) {
		t.Fatal("re-read straight after a failed one")
	}
}
