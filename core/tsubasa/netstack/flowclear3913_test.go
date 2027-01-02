// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package netstack

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// 3913 old-flow cleanup: flows carry the run generation that created
// them and a last-activity stamp. Clearing a generation (tunnel
// restart / node switch) resets exactly that generation's flows;
// clearing by idleness (screen wake) resets only long-idle flows and
// leaves recently active ones alone.
func TestClearFlowsGenerationAndIdle3913(t *testing.T) {
	e, err := New(1380, dialerFunc(func(network, addr string) (net.Conn, error) {
		return nil, errTestDial
	}), func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.SetGeneration(7)

	now := time.Now()
	mk := func(network string, gen uint64, last time.Time) (*relayConn, *int) {
		aborts := new(int)
		app, peer := net.Pipe()
		t.Cleanup(func() { app.Close(); peer.Close() })
		rc := &relayConn{network: network, app: app,
			abort: func() { *aborts++ }}
		rc.gen = gen
		rc.lastActive.Store(last.UnixNano())
		e.mu.Lock()
		e.conns[rc] = struct{}{}
		e.mu.Unlock()
		return rc, aborts
	}
	_, oldTCP := mk("tcp", 7, now.Add(-time.Hour))
	_, oldUDP := mk("udp", 7, now.Add(-time.Hour))
	_, newTCP := mk("tcp", 8, now.Add(-time.Hour))
	_, freshTCP := mk("tcp", 7, now)

	// Wake cleanup: idle since before now-5m, any generation.
	tcp, udp := e.ClearFlows(0, now.Add(-5*time.Minute))
	if tcp != 2 || udp != 1 {
		t.Fatalf("idle clear = tcp %d udp %d, want 2/1", tcp, udp)
	}
	if *oldTCP != 1 || *oldUDP != 1 || *newTCP != 1 {
		t.Fatalf("aborts old/udp/new = %d/%d/%d, want 1/1/1", *oldTCP, *oldUDP, *newTCP)
	}
	if *freshTCP != 0 {
		t.Fatal("recently active flow was reset by idle clear")
	}

	// Generation clear: only generation 7, however fresh.
	tcp, udp = e.ClearFlows(7, time.Time{})
	if tcp != 2 || udp != 1 {
		t.Fatalf("generation clear = tcp %d udp %d, want 2/1", tcp, udp)
	}
	if *freshTCP != 1 {
		t.Fatal("fresh flow of cleared generation was not reset")
	}
	if *newTCP != 1 {
		t.Fatal("other generation's flow was reset again")
	}
	// Abort is once-only across both clears.
	if *oldTCP != 1 {
		t.Fatalf("old flow aborted %d times, want 1", *oldTCP)
	}
}

type dialerFunc func(network, addr string) (net.Conn, error)

func (f dialerFunc) DialContext(_ context.Context, network, addr string) (net.Conn, error) {
	return f(network, addr)
}

var errTestDial = errors.New("test dial")
