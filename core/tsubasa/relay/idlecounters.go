// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"sync/atomic"

	rstream "github.com/AFK-in-RL/tsubasa/internal/stream"
)

// True loop counters for the phone monitor: every key is incremented
// in the loop it names (312 merged the old ack/fec loops into tend).
// No key is exposed without a real increment site.
var idleCounters struct {
	TendWakes      atomic.Uint64
	PumpWireReads  atomic.Uint64
	PumpWireTout   atomic.Uint64
	PumpLocalReads atomic.Uint64
	PumpLocalTout  atomic.Uint64
	ExploreLooks   atomic.Uint64
	WatchLooks     atomic.Uint64
	FailoverLooks  atomic.Uint64
	WayOutLooks    atomic.Uint64
	Keepalives     atomic.Uint64
}

func IdleCounters() map[string]uint64 {
	return map[string]uint64{
		"tend_wakes":         idleCounters.TendWakes.Load(),
		"pumpwire_reads":     idleCounters.PumpWireReads.Load(),
		"pumpwire_timeouts":  idleCounters.PumpWireTout.Load(),
		"pumplocal_reads":    idleCounters.PumpLocalReads.Load(),
		"pumplocal_timeouts": idleCounters.PumpLocalTout.Load(),
		"explore_looks":      idleCounters.ExploreLooks.Load(),
		"watch_looks":        idleCounters.WatchLooks.Load(),
		"failover_looks":     idleCounters.FailoverLooks.Load(),
		"wayout_looks":       idleCounters.WayOutLooks.Load(),
		"keepalives":         idleCounters.Keepalives.Load(),
		"stream_turns":       rstream.LoopTurns.Load(),
		"stream_timer_turns": rstream.TimerTurns.Load(),
		"stream_pkt_turns":   rstream.PacketTurns.Load(),
		"stream_wake_turns":  rstream.WakeTurns.Load(),
	}
}
