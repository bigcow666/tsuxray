package fec

import "testing"

// A generation whose k was never learned (no repair arrived) is not
// counted in the downlink account at all: no guessed missing at the
// mean generation size, and no direct-only side to dilute the loss
// shown (3340口径). The loss estimate still charges it at the mean
// size, since redundancy is sized from that estimate.
func TestDecoderAccountUnknownGenNotCounted(t *testing.T) {
	d := NewDecoder(0)
	d.avgK = 16 // as learned from earlier generations' repairs
	d.AddSource(0, 0, []byte{1, 2, 3})
	d.AddSource(0, 1, []byte{4, 5, 6})
	gs := d.gens[0]
	if gs == nil || gs.known {
		t.Fatalf("generation state %+v, want open and unknown-k", gs)
	}
	d.finalize(gs)
	if exp, direct, rec, miss := d.Account(); exp != 0 || direct != 0 || rec != 0 || miss != 0 {
		t.Fatalf("account %d/%d/%d/%d, want 0/0/0/0 (unknown generation not counted)", exp, direct, rec, miss)
	}
	if d.lossExp != 16 || d.lossRcv != 2 {
		t.Fatalf("loss estimate %d/%d, want charged 16/2 at mean k", d.lossExp, d.lossRcv)
	}
}
