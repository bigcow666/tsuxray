// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"math"
	"testing"
)

// A process told nothing of memory leaves the stream layer's own bound; one
// told a limit holds a thirty-second of it for each stream, 64 kB at least.
func TestSendBufferFollowsTheMemoryLimit(t *testing.T) {
	for _, c := range []struct {
		limit int64
		want  int
	}{{math.MaxInt64, 0}, {256 << 20, 0}, {36 << 20, 36 << 20 / 32}, {1 << 20, 64 << 10}} {
		if got := sendBufferFor(c.limit); got != c.want {
			t.Errorf("a limit of %d bytes: %d held for a stream, want %d", c.limit, got, c.want)
		}
	}
}
