// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package link

import (
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
)

// The inbound wire loss counts stream packets: a session whose traffic
// rides streams (which bypass FEC) still reports the loss the channel
// dropped, where the FEC figure would say nothing arrived at all.
func TestRecvLossCountsStreamPackets(t *testing.T) {
	cli, srv := pair(t)
	const n = 200
	for i := 0; i < n; i++ {
		w, err := srv.EncodeStream(7, []byte("packet"), false)
		if err != nil {
			t.Fatal(err)
		}
		if i%10 == 5 {
			continue // the channel drops every tenth
		}
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	loss, known := cli.RecvLoss()
	if !known {
		t.Fatal("the wire loss is not known after 200 stream packets")
	}
	if loss < 0.08 || loss > 0.12 {
		t.Fatalf("wire loss %.3f, want about 0.10 (20 of 200 dropped)", loss)
	}
	if paths := cli.Paths(); len(paths) != 1 || !paths[0].RecvKnown ||
		paths[0].RecvLoss < 0.08 || paths[0].RecvLoss > 0.12 {
		t.Fatalf("path stats %+v, want recv_loss about 0.10 and known", paths)
	}
}

// A reordered packet arriving late heals its gap: reordering is not loss.
func TestRecvLossReorderingHeals(t *testing.T) {
	cli, srv := pair(t)
	var wires [][]byte
	for i := 0; i < 100; i++ {
		w, err := srv.EncodeStream(7, []byte("packet"), false)
		if err != nil {
			t.Fatal(err)
		}
		wires = append(wires, w)
	}
	// Packet 1 arrives last; everything else in order.
	order := []int{0}
	for i := 2; i < 100; i++ {
		order = append(order, i)
	}
	order = append(order, 1)
	for _, i := range order {
		if _, err := cli.Decode(wires[i]); err != nil {
			t.Fatal(err)
		}
	}
	loss, known := cli.RecvLoss()
	if !known || loss != 0 {
		t.Fatalf("wire loss %.3f known=%v after a healed reorder, want 0 and known", loss, known)
	}
}

// The post-quantum phase change restarts packet numbers: the baseline
// resets with it, so the new count is neither a giant gap nor all
// reordering, and loss keeps measuring across the change.
func TestRecvLossPhaseChangeResetsBaseline(t *testing.T) {
	var p pathState
	now := time.Unix(1000, 0)
	feed := func(phase bool, from, to uint64, dropEvery uint64) {
		for n := from; n < to; n++ {
			if dropEvery > 0 && n%dropEvery == 5 {
				continue
			}
			p.noteRecv(crypto.Packet{Upgraded: phase, Number: n}, now)
		}
	}
	feed(false, 0, 100, 0) // clean under the handshake keys
	if loss, known := p.recvLoss(now); !known || loss != 0 {
		t.Fatalf("before the upgrade: loss %.3f known=%v, want 0 and known", loss, known)
	}
	// The first upgraded packet is number 50 (the ones before it carried
	// the exchange, or were lost before this count began): no false gap.
	feed(true, 50, 150, 0)
	if loss, known := p.recvLoss(now); !known || loss != 0 {
		t.Fatalf("after the upgrade: loss %.3f known=%v, want 0 and known", loss, known)
	}
	// And loss under the new keys still measures.
	feed(true, 150, 350, 10)
	if loss, known := p.recvLoss(now); !known || loss < 0.03 || loss > 0.08 {
		t.Fatalf("lossy under the new keys: loss %.3f known=%v, want about 0.05 and known", loss, known)
	}
}

// 3827: cumulative per-path identity counts (expected/got), streams
// included, for window-difference display instead of decayed estimate.
func TestRecvCumulativeIdentity3827(t *testing.T) {
	cli, srv := pair(t)
	for i := 0; i < 200; i++ {
		w, err := srv.EncodeStream(7, []byte("packet"), false)
		if err != nil {
			t.Fatal(err)
		}
		if i%10 == 5 {
			continue
		}
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	paths := cli.Paths()
	if len(paths) != 1 {
		t.Fatalf("paths %+v", paths)
	}
	p := paths[0]
	// First packet is baseline: expected counts it and every number
	// after; 20 dropped of 200, last arrived, so got = expected-20.
	if p.RecvExpected < 190 || p.RecvGot != p.RecvExpected-20 {
		t.Fatalf("cum expected/got %d/%d", p.RecvExpected, p.RecvGot)
	}
}

// 3828 review: late first-keys packets interleave with upgraded ones.
// Each phase keeps its own baseline, so returning to a phase never
// recounts numbers already expected there.
func TestRecvLossPhaseInterleaveNoRecount3828(t *testing.T) {
	var p pathState
	now := time.Unix(2000, 0)
	feed := func(phase bool, from, to uint64) {
		for n := from; n < to; n++ {
			p.noteRecv(crypto.Packet{Upgraded: phase, Number: n}, now)
		}
	}
	feed(false, 0, 100)   // first keys: 0..99 all arrive
	feed(true, 0, 100)    // upgraded: 0..99 all arrive
	feed(false, 100, 110) // late first-keys packets after the upgrade
	feed(true, 100, 200)  // upgraded continues; gap must count once
	if exp, got := p.recvCum(); exp != 310 || got != 310 {
		t.Fatalf("cumulative expected/got %d/%d, want 310/310", exp, got)
	}
	if loss, known := p.recvLoss(now); !known || loss != 0 {
		t.Fatalf("loss %.3f known=%v, want 0 and known", loss, known)
	}
	// A reordered upgraded packet after a first-keys interleave heals
	// its gap exactly once: 205 reveals 200..204, then they arrive.
	feed(true, 205, 206)
	feed(false, 110, 111)
	feed(true, 200, 205)
	if exp, got := p.recvCum(); exp != 317 || got != 317 {
		t.Fatalf("after heal cumulative %d/%d, want 317/317", exp, got)
	}
}
