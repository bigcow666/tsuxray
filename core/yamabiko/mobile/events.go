// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"strings"
	"sync"
	"time"
)

// EventHandler receives structured state events from the core, the
// way v2rayNG's CoreCallbackHandler does: the application registers
// one and the core pushes, instead of the application polling Logs.
// Kinds: "tunnel-up", "core-ended" (detail: the error, empty for a
// clean stop), "transport-udp", "transport-tcp", "smart-dns-failed",
// "stream-zombie-restart", and "logbatch" (detail: ordinary log
// lines joined by \n, batched — never one callback per line).
// OnEvent is called from the dispatch goroutine; it should only
// enqueue and return.
type EventHandler interface {
	OnEvent(kind string, detail string)
}

type coreEvent struct {
	kind   string
	detail string
}

const eventQueueCap = 64

var events struct {
	sync.Mutex
	handler EventHandler
	queue   []coreEvent
	wake    chan struct{}
	dropped int // ordinary log batches dropped to protect state
}

// SetEventHandler registers the handler (nil unregisters). Events
// queued before a handler is set are delivered once one is.
func SetEventHandler(h EventHandler) {
	events.Lock()
	events.handler = h
	if events.wake == nil {
		events.wake = make(chan struct{}, 1)
		go dispatchEvents()
	}
	events.Unlock()
	signalEvents()
}

func signalEvents() {
	events.Lock()
	w := events.wake
	events.Unlock()
	if w == nil {
		return
	}
	select {
	case w <- struct{}{}:
	default:
	}
}

// emitEvent enqueues and returns immediately; it never blocks the
// core. A full queue drops ordinary log batches first; a state
// event evicts the oldest log batch rather than being dropped.
func emitEvent(kind, detail string) {
	events.Lock()
	// Coalesce in enqueue (3855 P8): a state kind already queued
	// is updated in place, not queued again -- a burst of the
	// same state (transport/zombie/smart-dns repeats) is one
	// delivery with the newest detail, and cannot evict other
	// state from a full queue. Log batches never coalesce here
	// (their lines are the payload).
	if kind != "logbatch" {
		for i := range events.queue {
			if events.queue[i].kind == kind {
				events.queue[i].detail = detail
				events.Unlock()
				signalEvents()
				return
			}
		}
	}
	if len(events.queue) >= eventQueueCap {
		if kind == "logbatch" {
			events.dropped++
			events.Unlock()
			return
		}
		evicted := false
		for i, e := range events.queue {
			if e.kind == "logbatch" {
				events.queue = append(events.queue[:i], events.queue[i+1:]...)
				events.dropped++
				evicted = true
				break
			}
		}
		if !evicted {
			// All state: drop the oldest, keep the newest truth.
			events.queue = events.queue[1:]
		}
	}
	events.queue = append(events.queue, coreEvent{kind, detail})
	events.Unlock()
	signalEvents()
}

func dispatchEvents() {
	for {
		events.Lock()
		w := events.wake
		h := events.handler
		var batch []coreEvent
		if h != nil && len(events.queue) > 0 {
			batch = events.queue
			events.queue = nil
		}
		events.Unlock()
		if len(batch) == 0 {
			<-w
			continue
		}
		for _, e := range batch {
			func() {
				defer func() { _ = recover() }() // a bad handler must not kill dispatch
				h.OnEvent(e.kind, e.detail)
			}()
		}
	}
}

// classifyLogLine maps the marker lines the application used to
// parse out of the log stream to structured kinds. It is a
// convenience, not the only channel: the lines still ride the
// logbatch, and the application keeps its log parsing as fallback,
// so a wording change degrades to the old behaviour, not silence.
func classifyLogLine(line string) string {
	switch {
	case strings.Contains(line, "smart-dns-failed"):
		return "smart-dns-failed"
	case strings.Contains(line, "stream-zombie-restart"):
		return "stream-zombie-restart"
	case strings.Contains(line, "transport=auto -> UDP established"):
		return "transport-udp"
	case strings.Contains(line, "transport=auto -> UDP timed out, using TCP"):
		return "transport-tcp"
	}
	return ""
}

// Ordinary logs batch: flush at batchLines lines or batchWait after
// the first pending line, whichever first. Idle means no timer and
// no callback; a flood means one callback per batch, not per line.
const (
	batchLines = 32
	batchWait  = 2 * time.Second
)

var logBatch struct {
	sync.Mutex
	pending []string
	timer   *time.Timer
}

func queueLogLine(line string) {
	if kind := classifyLogLine(line); kind != "" {
		emitEvent(kind, line)
	}
	logBatch.Lock()
	logBatch.pending = append(logBatch.pending, line)
	if len(logBatch.pending) > keepLines {
		logBatch.pending = append(logBatch.pending[:0],
			logBatch.pending[len(logBatch.pending)-keepLines:]...)
	}
	if len(logBatch.pending) >= batchLines {
		flushLogBatchLocked()
	} else if logBatch.timer == nil {
		logBatch.timer = time.AfterFunc(batchWait, func() {
			logBatch.Lock()
			flushLogBatchLocked()
			logBatch.Unlock()
		})
	}
	logBatch.Unlock()
}

func flushLogBatchLocked() {
	if logBatch.timer != nil {
		logBatch.timer.Stop()
		logBatch.timer = nil
	}
	if len(logBatch.pending) == 0 {
		return
	}
	detail := strings.Join(logBatch.pending, "\n")
	logBatch.pending = logBatch.pending[:0]
	emitEvent("logbatch", detail)
}

// drainLogBatch is the Logs() fallback path: take pending lines
// directly (used at stop and by the low-frequency heartbeat check).
func drainLogBatch() string {
	logBatch.Lock()
	defer logBatch.Unlock()
	if logBatch.timer != nil {
		logBatch.timer.Stop()
		logBatch.timer = nil
	}
	out := strings.Join(logBatch.pending, "\n")
	logBatch.pending = logBatch.pending[:0]
	return out
}
