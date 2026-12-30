// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"os"
	"testing"
	"time"
)

// A wedged adapter queue must not hold writeBack (and with it wmu, every
// engine's output) for the old ten-second deadline: one 9000-byte segment
// stuck there is the single-image >10s tail. The packet is dropped and
// the stack retransmits in about a fifth of a second.
func TestWriteBackWedgedQueueDropsFast(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	// Fill the pipe so the next write blocks.
	buf := make([]byte, 65536)
	_ = w.SetWriteDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, err := w.Write(buf); err != nil {
			break
		}
	}
	a := &androidPacketIO{file: w}
	start := time.Now()
	_ = a.writeBack(make([]byte, 9000))
	if el := time.Since(start); el > 2*time.Second {
		t.Fatalf("writeBack on wedged queue took %v, want well under the old 10s deadline", el)
	}
	// Normal path unchanged: a draining queue takes the packet at once.
	go func() { _, _ = r.Read(make([]byte, 1<<20)) }()
	start = time.Now()
	if err := a.writeBack([]byte{0x45}); err != nil {
		t.Fatalf("writeBack after drain: %v", err)
	}
	if el := time.Since(start); el > time.Second {
		t.Fatalf("writeBack after drain took %v", el)
	}
}
