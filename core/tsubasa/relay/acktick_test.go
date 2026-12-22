package relay

import (
	"testing"
	"time"
)

// The ack loop stretches its tick while the traffic rate is light
// (< ackSlowRate over the sampling window), returns to pathTick when the
// rate is heavy (> ackFastRate), and keeps its state between the two
// thresholds so a borderline rate cannot flap it.
func TestAckTickGateRate(t *testing.T) {
	var g ackTickGate
	t0 := time.Unix(1000, 0)
	// First window not yet sampled: busy tick.
	if d := g.tick(t0, 0, false); d != pathTick {
		t.Fatalf("first tick = %v, want %v", d, pathTick)
	}
	// Light traffic: 10KB in the 500ms window = 20KB/s < 50KB/s: stretch.
	if d := g.tick(t0.Add(500*time.Millisecond), 10*1024, false); d != ackIdleTick {
		t.Fatalf("light tick = %v, want %v", d, ackIdleTick)
	}
	// Still light (flat): stays stretched.
	if d := g.tick(t0.Add(time.Second), 10*1024, false); d != ackIdleTick {
		t.Fatalf("flat tick = %v, want %v", d, ackIdleTick)
	}
	// Borderline 75KB/s (37.5KB per window): hysteresis keeps slow.
	if d := g.tick(t0.Add(1500*time.Millisecond), 10*1024+37500, false); d != ackIdleTick {
		t.Fatalf("borderline-from-slow tick = %v, want %v", d, ackIdleTick)
	}
	// Heavy: 200KB in a window = 400KB/s > 100KB/s: busy tick.
	if d := g.tick(t0.Add(2*time.Second), 10*1024+37500+200*1024, false); d != pathTick {
		t.Fatalf("heavy tick = %v, want %v", d, pathTick)
	}
	// Borderline again from the busy side: hysteresis keeps busy.
	if d := g.tick(t0.Add(2500*time.Millisecond), 10*1024+37500+200*1024+37500, false); d != pathTick {
		t.Fatalf("borderline-from-busy tick = %v, want %v", d, pathTick)
	}
	// Light again: stretch.
	if d := g.tick(t0.Add(3*time.Second), 10*1024+37500+200*1024+37500+1024, false); d != ackIdleTick {
		t.Fatalf("light again tick = %v, want %v", d, ackIdleTick)
	}
	// A trial path on the probeNew schedule holds the busy tick even
	// while the rate is light, so its probes are not starved; once the
	// trial is judged the stretched tick resumes at once.
	if d := g.tick(t0.Add(3500*time.Millisecond), 10*1024+37500+200*1024+37500+1024, true); d != pathTick {
		t.Fatalf("fast-probing tick = %v, want %v", d, pathTick)
	}
	if d := g.tick(t0.Add(4*time.Second), 10*1024+37500+200*1024+37500+1024, false); d != ackIdleTick {
		t.Fatalf("after trial tick = %v, want %v", d, ackIdleTick)
	}
}
