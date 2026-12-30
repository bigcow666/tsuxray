// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/binary"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

type synthRouteOpener struct {
	mu    sync.Mutex
	addrs []string
	conns []*synthFakeConn
}

func (o *synthRouteOpener) StreamsAvailable() bool { return true }

func (o *synthRouteOpener) OpenStream(addr string) (net.Conn, error) {
	c := newSynthFakeConn()
	o.mu.Lock()
	o.addrs = append(o.addrs, addr)
	o.conns = append(o.conns, c)
	o.mu.Unlock()
	return c, nil
}

func (o *synthRouteOpener) dialCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.addrs)
}

func synthRouteSetup(t *testing.T) (*streamRouter, *recordingInjector, *synthRouteOpener, *[][]byte, *sync.Mutex) {
	t.Helper()
	engine := &recordingInjector{}
	r := newStreamRouter(engine, true, false)
	opener := &synthRouteOpener{}
	r.setOpener(opener)
	var mu sync.Mutex
	var out [][]byte
	r.enableSynth(func(pkt []byte) error {
		mu.Lock()
		out = append(out, append([]byte(nil), pkt...))
		mu.Unlock()
		return nil
	})
	t.Cleanup(r.closeSynth)
	return r, engine, opener, &out, &mu
}

func synthRouteWaitOut(t *testing.T, out *[][]byte, mu *sync.Mutex, n int) [][]byte {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		pkts := append([][]byte(nil), (*out)...)
		mu.Unlock()
		if len(pkts) >= n {
			return pkts
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d synthesized packets", n)
	return nil
}

func TestStreamRouterSynthPlacement(t *testing.T) {
	r, engine, opener, out, mu := synthRouteSetup(t)

	syn := buildSynthAppPkt(12345, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
	if r.RouteOutbound(syn) {
		t.Fatal("eligible SYN returned to packet tunnel")
	}
	if len(engine.pkts) != 0 {
		t.Fatalf("eligible SYN leaked to gVisor engine: %d packets", len(engine.pkts))
	}
	pkts := synthRouteWaitOut(t, out, mu, 1)
	synAck := parseSynthOut(t, pkts[0])
	if synAck.flags != tcpSYN|tcpACK || synAck.ack != synthAppSeq {
		t.Fatalf("bad synthesized SYN-ACK flags=%#x ack=%d", synAck.flags, synAck.ack)
	}
	if opener.dialCount() != 1 {
		t.Fatalf("stream dials=%d, want 1", opener.dialCount())
	}

	ack := buildSynthAppPkt(12345, synthAppSeq, synAck.seq+1, tcpACK, synthBigWnd, nil, synthTSOpt(112, synAck.tsval))
	if r.RouteOutbound(ack) {
		t.Fatal("synthesized flow ACK returned to packet tunnel")
	}
	if len(engine.pkts) != 0 {
		t.Fatalf("synthesized flow continuation leaked to gVisor: %d packets", len(engine.pkts))
	}
}

func TestStreamRouterSynthFallbacks(t *testing.T) {
	r, engine, opener, out, mu := synthRouteSetup(t)

	smallMSS := buildSynthAppPkt(23456, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(1340, 7))
	if r.RouteOutbound(smallMSS) {
		t.Fatal("small-MSS SYN returned to packet tunnel")
	}
	if len(engine.pkts) != 1 {
		t.Fatalf("small-MSS SYN engine packets=%d, want 1 (gVisor fallback)", len(engine.pkts))
	}
	if opener.dialCount() != 0 {
		t.Fatalf("small-MSS SYN dialed stream directly: %d", opener.dialCount())
	}
	mu.Lock()
	nOut := len(*out)
	mu.Unlock()
	if nOut != 0 {
		t.Fatalf("small-MSS SYN produced %d synthesized packets", nOut)
	}

	dnsTCP := buildSynthAppPkt(34567, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
	binary.BigEndian.PutUint16(dnsTCP[22:24], 53)
	if r.RouteOutbound(dnsTCP) {
		t.Fatal("TCP DNS SYN returned to packet tunnel")
	}
	if len(engine.pkts) != 2 {
		t.Fatalf("TCP DNS SYN did not fall back to gVisor engine: engine=%d", len(engine.pkts))
	}
	if opener.dialCount() != 0 {
		t.Fatalf("TCP DNS SYN dialed stream: %d", opener.dialCount())
	}
}

// A SYN that races the tunnel coming up (no opener yet) is held by
// the synthesizer and dialed once the session lands, not placed in
// the packet tunnel for its whole life.
func TestStreamRouterSynthWaitsForSession(t *testing.T) {
	engine := &recordingInjector{}
	r := newStreamRouter(engine, true, false)
	var mu sync.Mutex
	var out [][]byte
	r.enableSynth(func(pkt []byte) error {
		mu.Lock()
		out = append(out, append([]byte(nil), pkt...))
		mu.Unlock()
		return nil
	})
	t.Cleanup(r.closeSynth)
	syn := buildSynthAppPkt(12346, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
	if r.RouteOutbound(syn) {
		t.Fatal("SYN before the session returned to packet tunnel")
	}
	if len(engine.pkts) != 0 {
		t.Fatalf("SYN before the session leaked to engine: %d packets", len(engine.pkts))
	}
	opener := &synthRouteOpener{}
	r.setOpener(opener)
	pkts := synthRouteWaitOut(t, &out, &mu, 1)
	if len(pkts) == 0 {
		t.Fatal("no SYN-ACK after the session landed")
	}
	if opener.dialCount() != 1 {
		t.Fatalf("dialed %d times, want 1", opener.dialCount())
	}
}

// A dialSynth waiting with no opener yet wakes when setOpener
// lands, not at the next 20ms poll: the opener is set well
// inside a poll interval and the dial must return promptly
// after it (generous bound for loaded CI, still far under
// the 6s deadline a missed wake would burn).
func TestDialSynthWakesOnSetOpener(t *testing.T) {
	r := newStreamRouter(&recordingInjector{}, true, false)
	type result struct {
		conn net.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		c, err := r.dialSynth("203.0.113.7:443")
		done <- result{c, err}
	}()
	// Let the waiter park on the wake channel/poll first.
	time.Sleep(55 * time.Millisecond)
	setAt := time.Now()
	r.setOpener(&synthRouteOpener{})
	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("dialSynth after setOpener: %v", res.err)
		}
		if res.conn != nil {
			res.conn.Close()
		}
		if waited := time.Since(setAt); waited > 500*time.Millisecond {
			t.Fatalf("dialSynth took %v after setOpener, wake missed", waited)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("dialSynth did not return after setOpener")
	}
}

type synthFlipOpener struct {
	synthRouteOpener
	avail bool
}

func (o *synthFlipOpener) StreamsAvailable() bool { return o.avail }

// Failure latch, in the state the latch actually leaves
// (everStreams cleared, suppression set): a synth-eligible SYN
// is not held on the synthesizer and places in the packet
// tunnel at once (3854 placement; 3855's drop-for-
// retransmission reverted in 3856). available() seeing streams
// re-arms at once. Tombstones keep the 5s default, not the
// router's 60s placement.
func TestStreamRouterSynthFailureLatch(t *testing.T) {
	engine := &recordingInjector{}
	r := newStreamRouter(engine, true, false)
	opener := &synthFlipOpener{}
	r.setOpener(opener)
	r.enableSynth(func([]byte) error { return nil })
	t.Cleanup(r.closeSynth)
	if r.synth.cfg.timeWait != 5*time.Second || r.synth.cfg.rstTombstone != 5*time.Second {
		t.Fatalf("tombstones %v/%v, want 5s defaults", r.synth.cfg.timeWait, r.synth.cfg.rstTombstone)
	}
	r.latchNoStreams() // real state: everStreams=false, suppressed
	if r.everStreams.Load() {
		t.Fatal("latch left everStreams set")
	}
	syn := buildSynthAppPkt(12348, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
	if !r.RouteOutbound(syn) {
		t.Fatal("suppressed SYN held on synthesizer, want packet tunnel")
	}
	if opener.dialCount() != 0 {
		t.Fatalf("suppressed SYN dialed %d times", opener.dialCount())
	}
	// Streams flip on: available re-arms and clears suppression.
	opener.avail = true
	if !r.available(flowKey{Dst: netip.AddrPortFrom(netip.MustParseAddr("93.184.216.34"), 443)}, false) {
		t.Fatal("available false with streams on")
	}
	if r.synthSuppressUntil.Load() != 0 || !r.everStreams.Load() {
		t.Fatal("available did not re-arm latch")
	}
}

type synthNoStreamsOpener struct{ synthRouteOpener }

func (o *synthNoStreamsOpener) OpenStream(string) (net.Conn, error) {
	return nil, relay.ErrNoStreams
}

// OpenStream ErrNoStreams latches suppression too (3855 P3),
// not only the dialSynth wait timeout.
func TestDialSynthErrNoStreamsLatches(t *testing.T) {
	r := newStreamRouter(&recordingInjector{}, true, false)
	r.setOpener(&synthNoStreamsOpener{})
	r.everStreams.Store(true)
	if _, err := r.dialSynth("93.184.216.34:443"); err == nil {
		t.Fatal("dialSynth succeeded against ErrNoStreams opener")
	}
	if r.everStreams.Load() || r.synthSuppressUntil.Load() <= time.Now().UnixNano() {
		t.Fatal("ErrNoStreams did not latch suppression")
	}
}

// Wake is unconditional when streams are available (3855 P1):
// everStreams already true must not skip waking a parked waiter.
func TestAvailableWakesEvenWhenEverStreams(t *testing.T) {
	r := newStreamRouter(&recordingInjector{}, true, false)
	r.setOpener(&synthRouteOpener{})
	r.everStreams.Store(true)
	wake := r.wakeChan()
	if !r.available(flowKey{Dst: netip.AddrPortFrom(netip.MustParseAddr("93.184.216.34"), 443)}, false) {
		t.Fatal("available false with streams on")
	}
	select {
	case <-wake:
	default:
		t.Fatal("available did not wake waiters when everStreams already true")
	}
}
