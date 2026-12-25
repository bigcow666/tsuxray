// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import "testing"

// A trial taken up at a download's end is no longer e.trial, so the
// idle trial retire never sees it and it stays open past the carrying
// few, probed by the peer into the post-download tail. An idle look
// closes the excess over the carrying count instead.
func TestIdleLookRetiresExcessPath(t *testing.T) {
	cli, _ := idlePair(t)
	cli.OpenPaths(3) // paths 0, 1, 2 open; carrying count is 2
	mw := newMultiWire(&recordingWire{}, []wireConn{&recordingWire{}, &recordingWire{}})
	c := idleClient(cli, mw)
	c.cfg.Paths = 2
	c.exp.l = cli
	c.exp.said.Store(&portsSaid{l: cli, ports: []uint16{20000, 20001}})
	if cli.Busy() {
		t.Fatal("link busy with no traffic")
	}
	c.explore(cli, mw)
	if got := len(cli.Paths()); got != 2 {
		t.Fatalf("open paths after idle look = %d, want 2 (excess retired)", got)
	}
	// A second look at the carrying count closes nothing more.
	c.explore(cli, mw)
	if got := len(cli.Paths()); got != 2 {
		t.Fatalf("open paths after second idle look = %d, want 2", got)
	}
}
