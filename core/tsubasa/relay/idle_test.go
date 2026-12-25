// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/link"
	"github.com/AFK-in-RL/tsubasa/sizing"
)

type recordingWire struct {
	mu     sync.Mutex
	writes int
}

func (w *recordingWire) Read(p []byte) (int, error) {
	select {} // ackLoop/fecLoops never read
}
func (w *recordingWire) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.writes++
	w.mu.Unlock()
	return len(p), nil
}
func (w *recordingWire) SetReadDeadline(t time.Time) error { return nil }
func (w *recordingWire) Close() error                      { return nil }
func (w *recordingWire) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writes
}

func idlePair(t *testing.T) (cli, srv *link.Link) {
	t.Helper()
	psk := crypto.DerivePSK("a sufficiently long idle-test pre-shared key")
	i, err := crypto.NewInitiator(psk)
	if err != nil {
		t.Fatal(err)
	}
	r := crypto.NewResponder(psk)
	i.Announce(0)
	r.Announce(0)
	hello, _ := i.Hello()
	resp, ssrv, err := r.Accept(hello)
	if err != nil {
		t.Fatal(err)
	}
	scli, err := i.Finish(resp)
	if err != nil {
		t.Fatal(err)
	}
	win := sizing.Window{Lo: 312, Hi: 532}
	if cli, err = link.New(scli, win, 1452, sizing.Auto); err != nil {
		t.Fatal(err)
	}
	if srv, err = link.New(ssrv, win, 1452, sizing.Auto); err != nil {
		t.Fatal(err)
	}
	return cli, srv
}

func idleClient(cli *link.Link, tun wireConn) *Client {
	return &Client{
		servers: []*net.UDPAddr{{IP: net.IPv4(127, 0, 0, 1), Port: 20000}},
		tun:     tun, link: cli,
		silence: make(chan *link.Link, 1),
		ackWake: make(chan struct{}, 1), fecWake: make(chan struct{}, 1),
	}
}

// Activity wakes a parked loop, and only a parked one: a loop due within
// its tick is left to its timer, so packets do not become wakeups.
func TestWakeIdleOnlyWhenParked(t *testing.T) {
	c := idleClient(nil, &recordingWire{})
	c.wakeIdle()
	select {
	case <-c.ackWake:
		t.Fatal("woke ackLoop that was not parked")
	default:
	}
	c.ackParked.Store(true)
	c.fecParked.Store(true)
	c.wakeIdle()
	select {
	case <-c.ackWake:
	default:
		t.Fatal("parked ackLoop not woken")
	}
	select {
	case <-c.fecWake:
	default:
		t.Fatal("parked fecLoops not woken")
	}
	if c.ackParked.Load() || c.fecParked.Load() {
		t.Fatal("parked flags still set after waking")
	}
}

// ackLoop parks between idle probes and wakes for a report that falls
// owed, sending it within about a tick of the activity.
func TestAckLoopParksAndWakesForReport(t *testing.T) {
	cli, srv := idlePair(t)
	cli.OpenPaths(2)
	// Settle the session as a live one is settled: declarations named,
	// probes and a datagram reported, so no question falls due while the
	// loop is meant to be parked.
	exchange := func(from, to *link.Link, wires [][]byte) {
		for _, w := range wires {
			if _, err := to.Decode(w); err != nil {
				t.Fatal(err)
			}
		}
	}
	exchange(cli, srv, cli.Tell())
	exchange(cli, srv, cli.PathProbes())
	exchange(srv, cli, srv.Tell())
	wires, err := cli.Encode([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	exchange(cli, srv, wires)
	exchange(srv, cli, srv.Tell())
	time.Sleep(2200 * time.Millisecond) // past busyFor: idle probing from here
	exchange(cli, srv, cli.PathProbes())
	exchange(srv, cli, srv.Tell())
	tun := &recordingWire{}
	c := idleClient(cli, tun)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { c.ackLoop(ctx); close(done) }()

	// Settled and idle: it parks at once (next probe ~5s out).
	deadline := time.Now().Add(2 * time.Second)
	for !c.ackParked.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !c.ackParked.Load() {
		t.Fatal("ackLoop did not park on an idle settled link")
	}
	parked := tun.count()
	time.Sleep(150 * time.Millisecond)
	if tun.count() != parked {
		t.Fatalf("ackLoop wrote while parked: %d -> %d", parked, tun.count())
	}
	if !c.ackParked.Load() {
		t.Fatal("ackLoop not parked between idle probes")
	}

	// A packet arrives that a report is owed on; activity wakes the loop.
	srv.WantReports(link.ReportEvery)
	for _, w := range srv.Tell() {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	wires, err = srv.Encode([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wires {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	c.wakeIdle()
	deadline = time.Now().Add(500 * time.Millisecond)
	for tun.count() == parked && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if tun.count() == parked {
		t.Fatal("owed report not sent after activity woke ackLoop")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ackLoop did not stop on cancel")
	}
}

// fecLoops parks with nothing pending; the first packet arms the flush
// one interval out -- not at once, not stretched -- and then it parks
// again.
func TestFecLoopsParkAndArmOnFirstPacket(t *testing.T) {
	cli, _ := idlePair(t)
	cli.EnableFEC(16, 1)
	cli.EnableHARQ(link.HARQConfig{})
	tun := &recordingWire{}
	c := idleClient(cli, tun)
	c.cfg.FEC = FECConfig{Enabled: true, MaxGen: 16, ResidualTarget: 0.001, HARQ: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { c.fecLoops(ctx); close(done) }()

	time.Sleep(100 * time.Millisecond)
	if !c.fecParked.Load() {
		t.Fatal("fecLoops not parked with nothing pending")
	}
	base := tun.count() // the greeting, if any
	if _, err := cli.Encode([]byte("first packet")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	c.wakeIdle()
	time.Sleep(10 * time.Millisecond)
	if tun.count() != base {
		t.Fatal("generation flushed at once, not one interval after the first packet")
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for tun.count() == base && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if tun.count() == base {
		t.Fatal("armed flush never fired")
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("flush took %v, want about one flush interval", took)
	}
	after := tun.count()
	time.Sleep(150 * time.Millisecond)
	if tun.count() != after {
		t.Fatalf("fecLoops wrote while parked again: %d -> %d", after, tun.count())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("fecLoops did not stop on cancel")
	}
}

// Parked loops stay parked: wake counts over an idle window are single
// digits, not the old tick rates (ack 100/s, fec 40/s).
func TestIdleWakeCountsStayLow(t *testing.T) {
	cli, srv := idlePair(t)
	cli.OpenPaths(2)
	cli.EnableFEC(16, 1)
	// Settle as a live session is settled, else unanswered questions
	// legitimately re-ask every probe tick.
	exchange := func(from, to *link.Link, wires [][]byte) {
		for _, w := range wires {
			if _, err := to.Decode(w); err != nil {
				t.Fatal(err)
			}
		}
	}
	exchange(cli, srv, cli.Tell())
	exchange(cli, srv, cli.PathProbes())
	exchange(srv, cli, srv.Tell())
	time.Sleep(2200 * time.Millisecond)
	exchange(cli, srv, cli.PathProbes())
	exchange(srv, cli, srv.Tell())
	tun := &recordingWire{}
	c := idleClient(cli, tun)
	c.cfg.FEC = FECConfig{Enabled: true, MaxGen: 16, ResidualTarget: 0.001, HARQ: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.ackLoop(ctx)
	go c.fecLoops(ctx)
	time.Sleep(200 * time.Millisecond) // settle/greet
	ack0 := idleCounters.AckWakes.Load()
	fec0 := idleCounters.FecWakes.Load()
	time.Sleep(300 * time.Millisecond)
	if d := idleCounters.AckWakes.Load() - ack0; d > 10 {
		t.Fatalf("ackLoop woke %d times in 300ms idle, want parked", d)
	}
	if d := idleCounters.FecWakes.Load() - fec0; d > 10 {
		t.Fatalf("fecLoops woke %d times in 300ms idle, want parked", d)
	}
}
