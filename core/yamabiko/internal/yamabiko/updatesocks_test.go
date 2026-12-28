// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestUpdateSocksRefcount(t *testing.T) {
	u := &updateSocks{dialer: errDialer{fmt.Errorf("nope")}}
	p1, err := u.start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p2, err := u.start(context.Background())
	if err != nil || p2 != p1 {
		t.Fatalf("second start port %d err %v, want %d", p2, err, p1)
	}
	// Listener accepts while refs held.
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p1), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	u.stop() // one ref left: still open
	c, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p1), time.Second)
	if err != nil {
		t.Fatalf("closed early: %v", err)
	}
	c.Close()
	u.stop() // last ref: closed
	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p1), 300*time.Millisecond); err == nil {
		t.Fatal("listener still open after last stop")
	}
	// Restart after close works.
	p3, err := u.start(context.Background())
	if err != nil || p3 == 0 {
		t.Fatalf("restart port %d err %v", p3, err)
	}
	u.closeAll()
}

// 3855: a lease start is idempotent, stopLease releases only
// its own reference, an unknown lease releases nothing, and
// the run context closing ends the listener.
func TestUpdateSocksLease(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	u := &updateSocks{dialer: errDialer{fmt.Errorf("nope")}, runCtx: ctx, leases: map[string]bool{}}
	p1, err := u.startLease("a")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := u.startLease("a") // retry: same lease, one ref
	if err != nil || p2 != p1 || u.refs != 1 {
		t.Fatalf("lease retry port=%d refs=%d err=%v", p2, u.refs, err)
	}
	if _, err := u.startLease("b"); err != nil || u.refs != 2 {
		t.Fatalf("second lease refs=%d err=%v", u.refs, err)
	}
	u.stopLease("never-landed") // releases nothing
	if u.refs != 2 {
		t.Fatalf("unknown lease dropped refs to %d", u.refs)
	}
	u.stopLease("a")
	if u.refs != 1 {
		t.Fatalf("stopLease(a) refs=%d, want 1", u.refs)
	}
	cancel() // run ends: listener closes despite the held ref
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p1), 100*time.Millisecond); err != nil {
			return
		} else {
			c.Close()
			time.Sleep(20 * time.Millisecond)
		}
	}
	t.Fatal("listener survived run-context cancel")
}
