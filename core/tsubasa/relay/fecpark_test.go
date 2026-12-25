// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/link"
)

// A burst's tail shortfall: fecLoops parked with no timer armed must
// be woken for a NACK whose settle is still ahead, or it sleeps
// until the adapt report and the tail never buffers. Parked on a
// deadline at or before the NACK, it needs no wake.
func TestFecWorkDueTailShortfall(t *testing.T) {
	cli, srv := idlePair(t)
	cli.EnableFEC(4, 1)
	srv.EnableFEC(4, 1)
	cli.EnableHARQ(link.HARQConfig{})
	srv.EnableHARQ(link.HARQConfig{})
	for _, m := range []string{"alpha", "bravo"} {
		if _, err := srv.Encode([]byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	repairs := srv.Flush()
	// Only the repair reaches the client: the generation is short,
	// askable after the settle -- the sent-sticker tail shape.
	cli.Decode(repairs[0]) //nolint:errcheck // peerHARQ gate is set below via greet
	if w := srv.EncodeFecKeep(1, false); w != nil {
		_, _ = cli.Decode(w)
	}
	for _, w := range repairs[1:] {
		_, _ = cli.Decode(w)
	}
	at, ok := cli.NextNack()
	if !ok {
		t.Fatal("NextNack: nothing short")
	}
	c := idleClient(cli, &recordingWire{})
	now := time.Now()
	c.fecParkUntil.Store(0)
	if !fecWorkDue(c, cli, now) {
		t.Fatal("parked with no timer: tail shortfall did not wake fecLoops")
	}
	c.fecParkUntil.Store(at.Add(-time.Millisecond).UnixNano())
	if fecWorkDue(c, cli, now) {
		t.Fatal("parked before the NACK: woke needlessly")
	}
	c.fecParkUntil.Store(at.Add(time.Second).UnixNano())
	if !fecWorkDue(c, cli, now) {
		t.Fatal("parked past the NACK: did not wake")
	}
}
