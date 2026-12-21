// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

type closingWire struct {
	relay.Transport
	closed chan struct{}
}

func (w closingWire) WireClosed() <-chan struct{} { return w.closed }

// yamabiko, told to stop, ends once its clients' wires have closed, and no
// later than wireWait however long one takes.
func TestStoppingWaitsForTheWiresToClose(t *testing.T) {
	soon, never := closingWire{closed: make(chan struct{})}, closingWire{closed: make(chan struct{})}
	time.AfterFunc(150*time.Millisecond, func() { close(soon.closed) })
	start := time.Now()
	waitWires(soon)
	if d := time.Since(start); d < 100*time.Millisecond || d > time.Second {
		t.Fatalf("a wire that closed in 150 ms was waited for %v", d)
	}
	start = time.Now()
	waitWires(never)
	if d := time.Since(start); d < wireWait-100*time.Millisecond || d > wireWait+time.Second {
		t.Fatalf("a wire that never closed was waited for %v, not %v", d, wireWait)
	}
}
