// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"sync/atomic"

	rstream "github.com/AFK-in-RL/tsubasa/internal/stream"
)

// Idle wakeup counters: how often each client loop came round. They exist
// so a phone monitor can say which loop is burning idle CPU instead of
// guessing; they are only read on demand and wake nothing themselves.
var idleCounters struct {
	AckWakes       atomic.Uint64
	AckParks       atomic.Uint64
	AckRechecks    atomic.Uint64
	FecWakes       atomic.Uint64
	FecParks       atomic.Uint64
	FecRechecks    atomic.Uint64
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

// IdleCounters is a snapshot of the loop wakeup counters.
func IdleCounters() map[string]uint64 {
	return map[string]uint64{
		"ack_wakes":          idleCounters.AckWakes.Load(),
		"ack_parks":          idleCounters.AckParks.Load(),
		"ack_rechecks":       idleCounters.AckRechecks.Load(),
		"fec_wakes":          idleCounters.FecWakes.Load(),
		"fec_parks":          idleCounters.FecParks.Load(),
		"fec_rechecks":       idleCounters.FecRechecks.Load(),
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
