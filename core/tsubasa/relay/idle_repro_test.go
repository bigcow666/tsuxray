// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/link"
)

// pipeWire delivers everything written to the peer link, as the wire
// would, and wakes the client's idle loops as pumpWire does.
type pipeWire struct {
	mu     sync.Mutex
	to     *link.Link
	wake   func()
	writes int
}

func (w *pipeWire) Read(p []byte) (int, error) { select {} }
func (w *pipeWire) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.writes++
	to, wake := w.to, w.wake
	w.mu.Unlock()
	if to != nil {
		_, _ = to.Decode(append([]byte(nil), p...))
	}
	if wake != nil {
		wake()
	}
	return len(p), nil
}
func (w *pipeWire) SetReadDeadline(t time.Time) error { return nil }
func (w *pipeWire) Close() error                      { return nil }
func (w *pipeWire) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writes
}

// The phone shape the settled test missed: a trial path still being
// judged, the peer answering, and a trickle of application data (a
// phone is never quite silent) keeping the link "busy". Count the
// wakeups and wire writes over three seconds of that.
func TestIdleTrickleTrialWakeCounts(t *testing.T) {
	cli, srv := idlePair(t)
	cli.OpenPaths(2)
	srv.OpenPaths(2)
	cli.Carry(1)
	srv.Carry(1)
	cli.EnableFEC(16, 1)
	srv.EnableFEC(16, 1)

	c := idleClient(cli, nil)
	c.cfg.FEC = FECConfig{Enabled: true, MaxGen: 16, ResidualTarget: 0.001, HARQ: true}
	cliWire := &pipeWire{to: srv}
	srvWire := &pipeWire{to: cli, wake: c.wakeIdle}
	c.tun = cliWire

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.ackLoop(ctx)
	go c.fecLoops(ctx)
	// The server's ackLoop, in shape: every pathTick, probes and tell.
	go func() {
		tk := time.NewTicker(pathTick)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
			for _, w := range srv.PathProbes() {
				_, _ = srvWire.Write(w)
			}
			for _, w := range srv.Tell() {
				_, _ = srvWire.Write(w)
			}
		}
	}()
	// Trickle: one small datagram each way twice a second, as a
	// phone's background traffic does.
	go func() {
		tk := time.NewTicker(500 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
			if wires, err := cli.Encode([]byte("trickle")); err == nil {
				for _, w := range wires {
					_, _ = cliWire.Write(w)
				}
			}
			if wires, err := srv.Encode([]byte("trickle")); err == nil {
				for _, w := range wires {
					_, _ = srvWire.Write(w)
				}
			}
			c.wakeIdle()
		}
	}()

	time.Sleep(500 * time.Millisecond) // greet/settle
	ack0 := idleCounters.AckWakes.Load()
	fec0 := idleCounters.FecWakes.Load()
	cw0, sw0 := cliWire.count(), srvWire.count()
	time.Sleep(3 * time.Second)
	ack := idleCounters.AckWakes.Load() - ack0
	fec := idleCounters.FecWakes.Load() - fec0
	cw, sw := cliWire.count()-cw0, srvWire.count()-sw0
	t.Logf("3s trickle+trial: ack_wakes=%d fec_wakes=%d cli_writes=%d srv_writes=%d busy=%v",
		ack, fec, cw, sw, cli.Busy())
	for _, st := range cli.Paths() {
		t.Logf("path %d active=%v judged=%v inJudged=%v known=%v loss=%.3f", st.ID, st.Active, st.Judged, st.InJudged, st.Known, st.Loss)
	}
	// Idle target shape: single digits per second, not ~100/s.
	if ack > 90 {
		t.Fatalf("ackLoop woke %d times in 3s trickle idle, want parked (<=90)", ack)
	}
	if fec > 90 {
		t.Fatalf("fecLoops woke %d times in 3s trickle idle, want parked (<=90)", fec)
	}
}

// Real traffic still counts as busy at once: a burst of application
// datagrams crosses the threshold, so a trial is measured at the
// busy rate while a download runs, as before.
func TestBusyNeedsRealTraffic(t *testing.T) {
	cli, _ := idlePair(t)
	cli.OpenPaths(2)
	cli.Carry(1)
	if cli.Busy() {
		t.Fatal("busy with nothing crossing")
	}
	for i := 0; i < 10; i++ { // a trickle
		if _, err := cli.Encode([]byte("trickle")); err != nil {
			t.Fatal(err)
		}
	}
	if cli.Busy() {
		t.Fatal("busy on a trickle of ten datagrams")
	}
	for i := 0; i < 200; i++ { // a download's worth
		if _, err := cli.Encode(make([]byte, 1200)); err != nil {
			t.Fatal(err)
		}
	}
	if !cli.Busy() {
		t.Fatal("not busy under a burst of application datagrams")
	}
}
