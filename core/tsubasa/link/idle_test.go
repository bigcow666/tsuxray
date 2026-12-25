// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package link

import (
	"testing"
	"time"
)

// An idle single-path link has no timed work: a caller may park on it.
func TestNextProbeIdleSinglePath(t *testing.T) {
	cli, _ := pair(t)
	if at, ok := cli.NextProbe(); ok {
		t.Fatalf("NextProbe = %v, want no timed work", at)
	}
	if at, ok := cli.NextTell(); ok {
		t.Fatalf("NextTell = %v, want nothing to tell", at)
	}
}

// With several paths the next probe is the idle keepalive, five seconds
// out -- not a tick away -- once the due ones have gone.
func TestNextProbeMultipathIdle(t *testing.T) {
	cli, srv := pair(t)
	cli.OpenPaths(2)
	at, ok := cli.NextProbe()
	if !ok || at.After(time.Now()) {
		t.Fatalf("NextProbe = %v, %v; want due now (never probed)", at, ok)
	}
	probes := cli.PathProbes()
	if len(probes) == 0 {
		t.Fatal("PathProbes sent nothing when due")
	}
	// The peer answers with its reports, as a live session's does; only
	// then is the next work the idle keepalive.
	for _, w := range cli.Tell() { // the declaration that reports are wanted
		if _, err := srv.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range probes {
		if _, err := srv.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range srv.Tell() {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	// And a datagram on the carrying path, reported in turn.
	wires, err := cli.Encode([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wires {
		if _, err := srv.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range srv.Tell() {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	// Traffic just crossed, so the other path is probed at the busy rate;
	// once the link is idle again its keepalive is the idle one.
	cli.ps.lastData.Store(time.Now().Add(-busyFor - time.Second).UnixNano())
	for _, w := range cli.PathProbes() {
		if _, err := srv.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range srv.Tell() {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	at, ok = cli.NextProbe()
	if !ok {
		t.Fatal("NextProbe: no timed work on a multipath link")
	}
	if d := time.Until(at); d < probeIdle-time.Second || d > probeIdle {
		t.Fatalf("next probe in %v, want about %v", d, probeIdle)
	}
}

// A report owed is due now; told, nothing is.
func TestNextTellOwed(t *testing.T) {
	cli, srv := pair(t)
	srv.WantReports(ReportEvery)
	for _, w := range srv.Tell() {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	wires, err := srv.Encode([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wires {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	if at, ok := cli.NextTell(); !ok || at.After(time.Now()) {
		t.Fatalf("NextTell = %v, %v; want a report owed now", at, ok)
	}
	if got := cli.Tell(); len(got) == 0 {
		t.Fatal("Tell sent nothing when a report was owed")
	}
	if at, ok := cli.NextTell(); ok && !at.After(time.Now()) {
		t.Fatalf("NextTell = %v after Tell, want nothing due now", at)
	}
}

func TestFECPendingAndNextNack(t *testing.T) {
	cli, srv := pair(t)
	cli.EnableFEC(4, 1)
	srv.EnableFEC(4, 1)
	cli.EnableHARQ(HARQConfig{})
	srv.EnableHARQ(HARQConfig{})
	if cli.FECPending() {
		t.Fatal("FECPending before any packet")
	}
	var wires [][]byte
	for _, m := range []string{"alpha", "bravo"} {
		w, err := cli.Encode([]byte(m))
		if err != nil {
			t.Fatal(err)
		}
		wires = append(wires, w...)
	}
	if !cli.FECPending() {
		t.Fatal("no FECPending with an open generation")
	}
	repairs := cli.Flush()
	if cli.FECPending() {
		t.Fatal("FECPending after Flush closed the generation")
	}
	if len(repairs) == 0 {
		t.Fatal("Flush emitted no repairs")
	}
	// Only the repair reaches the server: the generation is short, and
	// becomes askable once it has been quiet for the settle time.
	srv.peerHARQ.Store(true)
	for _, w := range repairs {
		if _, err := srv.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	at, ok := srv.NextNack()
	if !ok {
		t.Fatal("NextNack: nothing short")
	}
	if at.Before(time.Now()) {
		t.Fatalf("NextNack = %v, want the settle time still ahead", at)
	}
	time.Sleep(time.Until(at) + 5*time.Millisecond)
	if at, ok = srv.NextNack(); !ok || at.After(time.Now()) {
		t.Fatalf("NextNack = %v, %v; want due now", at, ok)
	}
	if got := srv.NackScan(); len(got) == 0 {
		t.Fatal("NackScan asked for nothing when due")
	}
	if at, ok = srv.NextNack(); !ok || !at.After(time.Now()) {
		t.Fatalf("NextNack = %v, %v; want the second copy still ahead", at, ok)
	}
	_ = wires
}

// The peerHARQ gate on NACKs, end to end through the announcement
// itself (the test above stores peerHARQ by hand): a short generation
// is not asked for until the peer has said it answers, the greet
// EncodeFecKeep of a HARQ peer says so and NACKs then flow, and the
// same greet from a peer without HARQ does not open the gate. So
// NACK sent=0 with dl_missing standing means the announcement never
// carried the flag -- FEC/HARQ off at the far end (or an old peer) --
// not a gate stuck shut on a peer that did announce.
func TestPeerHARQAnnouncementGatesNack(t *testing.T) {
	cli, srv := pair(t)
	cli.EnableFEC(4, 1)
	srv.EnableFEC(4, 1)
	cli.EnableHARQ(HARQConfig{})
	srv.EnableHARQ(HARQConfig{})
	for _, m := range []string{"alpha", "bravo"} {
		if _, err := srv.Encode([]byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	repairs := srv.Flush()
	if len(repairs) == 0 {
		t.Fatal("Flush emitted no repairs")
	}
	for _, w := range repairs { // only the repair reaches the client
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(60 * time.Millisecond) // past the settle time
	if cli.peerHARQ.Load() {
		t.Fatal("peerHARQ set before any announcement")
	}
	if got := cli.NackScan(); len(got) != 0 {
		t.Fatal("NACK sent to a peer that never said it answers")
	}
	if _, ok := cli.NextNack(); ok {
		t.Fatal("NextNack due before the peer announced HARQ")
	}
	// The server's greet announcement opens the gate.
	w := srv.EncodeFecKeep(1, false)
	if w == nil {
		t.Fatal("EncodeFecKeep greet produced no datagram")
	}
	if _, err := cli.Decode(w); err != nil {
		t.Fatal(err)
	}
	if !cli.peerHARQ.Load() {
		t.Fatal("peerHARQ still false after the HARQ greet announcement")
	}
	if got := cli.NackScan(); len(got) == 0 {
		t.Fatal("NackScan asked for nothing after the announcement")
	}

	// A peer with FEC but no HARQ greets without the flag: gate shut.
	cli2, srv2 := pair(t)
	cli2.EnableFEC(4, 1)
	srv2.EnableFEC(4, 1)
	cli2.EnableHARQ(HARQConfig{})
	w = srv2.EncodeFecKeep(1, false)
	if w == nil {
		t.Fatal("EncodeFecKeep greet produced no datagram (no-HARQ peer)")
	}
	if _, err := cli2.Decode(w); err != nil {
		t.Fatal(err)
	}
	if cli2.peerHARQ.Load() {
		t.Fatal("peerHARQ set by a peer without HARQ")
	}
	if !cli2.peerHARQSeen.Load() {
		t.Fatal("peerHARQSeen not set by a FECCFG without the HARQ flag")
	}
}

// An unseen generation beside the newest -- a whole generation lost
// at a burst's tail, the next generation's first symbol the last
// thing to arrive -- becomes askable once the gap has been known for
// the settle time. It used to be skipped unconditionally beside the
// newest, so with nothing after it the NACK never went and the tail
// waited for whatever else might prompt the peer.
func TestUnseenTailGenerationIsNacked(t *testing.T) {
	cli, srv := pair(t)
	cli.EnableFEC(4, 1)
	srv.EnableFEC(4, 1)
	cli.EnableHARQ(HARQConfig{})
	srv.EnableHARQ(HARQConfig{})
	if _, err := cli.Decode(srv.EncodeFecKeep(1, false)); err != nil {
		t.Fatal(err)
	}
	var calls [][][]byte
	for i := 0; i < 12; i++ {
		w, err := srv.Encode([]byte{byte(i), byte(i), byte(i)})
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, w)
	}
	// Generation 0 whole, generation 1 unseen, generation 2 begun.
	for i := 0; i < 4; i++ {
		for _, w := range calls[i] {
			if _, err := cli.Decode(w); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, w := range calls[8] {
		if _, err := cli.Decode(w); err != nil {
			t.Fatal(err)
		}
	}
	if got := cli.NackScan(); len(got) != 0 {
		t.Fatal("NACK sent before the unseen gap had settled")
	}
	if at, ok := cli.NextNack(); !ok || at.Before(time.Now()) {
		t.Fatalf("NextNack = %v, %v; want the settle time ahead", at, ok)
	}
	time.Sleep(60 * time.Millisecond) // past the settle time
	if got := cli.NackScan(); len(got) == 0 {
		t.Fatal("unseen tail generation never NACKed after settling")
	}
}
