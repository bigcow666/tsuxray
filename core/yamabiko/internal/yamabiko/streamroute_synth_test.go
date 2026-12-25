// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/binary"
	"net"
	"sync"
	"testing"
	"time"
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
