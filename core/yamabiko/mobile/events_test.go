// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type collectHandler struct{ ch chan coreEvent }

func (c *collectHandler) OnEvent(kind, detail string) {
	c.ch <- coreEvent{kind, detail}
}

func recv(t *testing.T, c *collectHandler) coreEvent {
	t.Helper()
	select {
	case e := <-c.ch:
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
		return coreEvent{}
	}
}

// Marker lines become structured events; reworded lines do not, but
// still ride the logbatch so the application's log parsing fallback
// sees them (改文案模拟).
func TestClassifyAndFallback(t *testing.T) {
	c := &collectHandler{ch: make(chan coreEvent, 64)}
	SetEventHandler(c)
	defer SetEventHandler(nil)
	queueLogLine("yamabiko: transport=auto -> UDP established (1.2.3.4)")
	if e := recv(t, c); e.kind != "transport-udp" {
		t.Fatalf("kind=%s", e.kind)
	}
	queueLogLine("yamabiko: transport auto now on UDP (reworded)")
	// No structured event for the reworded line; both lines arrive
	// in one logbatch after the batch wait.
	e := recv(t, c)
	if e.kind != "logbatch" || !strings.Contains(e.detail, "reworded") {
		t.Fatalf("fallback batch=%+v", e)
	}
}

// A full queue drops ordinary log batches and keeps state events
// (队列满模拟).
func TestQueueFullKeepsState(t *testing.T) {
	events.Lock()
	events.queue = nil
	events.handler = nil
	events.dropped = 0
	events.Unlock()
	for i := 0; i < eventQueueCap+10; i++ {
		emitEvent("logbatch", fmt.Sprint(i))
	}
	emitEvent("smart-dns-failed", "x")
	events.Lock()
	defer events.Unlock()
	if len(events.queue) != eventQueueCap {
		t.Fatalf("queue len=%d", len(events.queue))
	}
	last := events.queue[len(events.queue)-1]
	if last.kind != "smart-dns-failed" {
		t.Fatalf("state event lost, last=%+v dropped=%d", last, events.dropped)
	}
	if events.dropped == 0 {
		t.Fatal("expected dropped log batches")
	}
	events.queue = nil
}

// 3855 P8: same state kind coalesces in enqueue (newest detail
// wins, one entry); log batches do not coalesce.
func TestEmitEventCoalescesState(t *testing.T) {
	events.Lock()
	events.queue = nil
	events.handler = nil
	events.Unlock()
	emitEvent("transport-udp", "first")
	emitEvent("transport-udp", "second")
	emitEvent("logbatch", "a")
	emitEvent("logbatch", "b")
	events.Lock()
	defer events.Unlock()
	if len(events.queue) != 3 {
		t.Fatalf("queue=%+v, want 3 entries", events.queue)
	}
	if events.queue[0].kind != "transport-udp" || events.queue[0].detail != "second" {
		t.Fatalf("coalesced entry=%+v", events.queue[0])
	}
	events.queue = nil
}
