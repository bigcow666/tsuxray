// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"bytes"
	"testing"
	"time"
)

// Virtual-clock multi-day simulation: evaluateLocked/scanDryLocked/
// scanLongLocked all take `now`, so days of idle, network-loss
// evidence decay, single-app stalls and cooldowns run in
// milliseconds of real time. Steps are one virtual minute over
// seven virtual days; events are injected at virtual instants.
func TestStreamWatchdogVirtualDays(t *testing.T) {
	start := time.Now()
	var logs bytes.Buffer
	c := watchClient(&logs)
	defer c.closeStreams()
	cs := c.streamConn()
	c.health.downCS.Store(cs)
	h := &c.health
	t0 := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	fires := 0
	singleFires := 0
	step := func(now time.Time) {
		h.mu.Lock()
		h.scanDryLocked(now)
		h.scanLongLocked(now)
		fire, _, _, single := h.evaluateLocked(now)
		h.mu.Unlock()
		if fire {
			fires++
			if single {
				singleFires++
			}
			// Rotation consumed the evidence; the successor
			// connection is the same cs in this simulation.
			c.health.downCS.Store(cs)
		}
	}
	// A healthy idle push stream for the whole week: writes a
	// ping every virtual hour, hears a reply a minute later.
	push := &watchEntry{cs: cs, target: "142.251.153.7:443", opened: t0}
	push.up.Store(1024)
	push.down.Store(1024)
	h.mu.Lock()
	h.longQ = append(h.longQ, push)
	h.mu.Unlock()
	// A TG-shaped stream that sticks on day 2 and stays stuck:
	// writes every virtual minute, never hears anything again.
	tg := &watchEntry{cs: cs, target: "149.154.175.52:443", opened: t0}
	tg.up.Store(4096)
	tg.down.Store(8192)
	h.mu.Lock()
	h.longQ = append(h.longQ, tg)
	h.mu.Unlock()
	tgStuckAt := t0.Add(48 * time.Hour)
	deadTarget := "203.0.113.9:443" // hammered dead site, day 4
	for m := 0; m < 7*24*60; m++ {
		now := t0.Add(time.Duration(m) * time.Minute)
		// Push ping hourly, reply one minute later.
		if m%60 == 0 {
			push.lastUp.Store(now.UnixNano())
			push.upWrites.Add(1)
		}
		if m%60 == 1 {
			push.lastDown.Store(now.UnixNano())
			push.upWritesAtDown.Store(push.upWrites.Load())
		}
		// TG writes every minute once stuck, silence since stuck.
		if !now.Before(tgStuckAt) {
			if tg.lastDown.Load() == 0 {
				tg.lastDown.Store(tgStuckAt.UnixNano())
				tg.upWritesAtDown.Store(tg.upWrites.Load())
			}
			tg.lastUp.Store(now.UnixNano())
			tg.upWrites.Add(1)
		} else {
			tg.lastDown.Store(now.UnixNano())
			tg.upWritesAtDown.Store(tg.upWrites.Load())
		}
		// Day 4: an app hammers a dead target, 8 zero-downlink
		// endings inside 90s every virtual hour, all day.
		if m >= 4*24*60 && m < 5*24*60 && m%60 == 0 {
			h.mu.Lock()
			for i := 0; i < streamWatchTargetDry; i++ {
				h.targetDryEvents = appendWatch(h.targetDryEvents,
					watchEvent{now, deadTarget, cs})
			}
			h.mu.Unlock()
		}
		// Other applications flow all week.
		h.downWinBytes.Store(streamWatchDownBytes)
		step(now)
	}
	elapsed := time.Since(start)
	t.Logf("virtual 7 days (%d minute steps) in %s real; fires=%d single=%d",
		7*24*60, elapsed, fires, singleFires)
	// TG stuck must fire exactly once (evidence consumed, entry
	// counted); dead-target instant bursts never fire (evidence
	// span requirement), and nothing escalates (downlink blocks
	// the global evidence all week).
	if singleFires != fires {
		t.Fatalf("global firing despite downlink: fires=%d single=%d", fires, singleFires)
	}
	if fires != 1 {
		t.Fatalf("unexpected fire count over virtual week: %d", fires)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("virtual week took too long: %s", elapsed)
	}
}
