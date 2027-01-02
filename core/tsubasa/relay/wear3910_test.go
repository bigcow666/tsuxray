// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/internal/cc"
	"github.com/AFK-in-RL/tsubasa/link"
)

// li 2027-01-02: wear (314.72) is cut-network machinery like renew and
// the ring. With renew off it must not redraw a flow in use (3904
// semantics); with renew on the official behaviour stands.
func TestWearGatedByRenew3910(t *testing.T) {
	stats := []link.PathStat{
		{ID: 1, Active: true, Known: true, Judged: true, On: 1000, InKnown: true, InJudged: true, InOn: 1000, Loss: 0.9, LossIn: 0.9},
		{ID: 2, Active: true, Known: true, Judged: true, On: 1000, InKnown: true, InJudged: true, InOn: 1000, Loss: 0.8, LossIn: 0.8},
	}
	mk := func(noWear bool) *explorer {
		e := &explorer{kept: map[uint8]bool{}, noWear: noWear}
		e.wear.drawn, e.wear.holds = true, true
		e.wear.least = [2]oneWay{{loss: 0.01, on: 1000, judged: true, carries: true}, {loss: 0.01, on: 1000, judged: true, carries: true}}
		return e
	}
	tended := func(uint8) bool { return false }
	if _, ok := mk(true).again(stats, true, tended); ok {
		t.Error("renew off: wear redrew a flow in use")
	}
	if _, ok := mk(false).again(stats, true, tended); !ok {
		t.Error("renew on: wear did not redraw a worn flow")
	}
}

// Session speed memory: a remembered line older than lineFor is not
// handed out as a hint (it anchored first flights to a stale rate).
func TestLineHintFreshness3910(t *testing.T) {
	server := netip.MustParseAddr("198.51.100.1")
	from := net.ParseIP("192.0.2.1")
	s := &Sites{known: SitesKnown{Lines: map[string]Line{
		lineName(server, from, false): {Resume: cc.Resume{Bandwidth: 1e6, MinRTT: 50 * time.Millisecond}, At: time.Now().Add(-25 * time.Hour)},
	}}}
	if r := s.line(server, from, false); r != nil {
		t.Errorf("stale line hint handed out: %+v", r)
	}
	s.known.Lines[lineName(server, from, false)] = Line{Resume: cc.Resume{Bandwidth: 1e6, MinRTT: 50 * time.Millisecond}, At: time.Now()}
	if r := s.line(server, from, false); r == nil || r.Bandwidth != 1e6 {
		t.Errorf("fresh line hint withheld: %+v", r)
	}
}
