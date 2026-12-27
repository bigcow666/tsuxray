package fec

import (
	"testing"
	"time"
)

// The downlink account (3826): expected == direct + recovered + missing
// once nothing is still lacking or pending, however a packet's fate
// turns out.
func TestCameAccount(t *testing.T) {
	now := time.Now()
	var c Came
	pkt := func(n uint32) {
		c.Source(n, []byte{byte(n), 1, 2, 3}, now)
	}
	pkt(0)
	pkt(1)
	pkt(3) // 2 missing, still lacking
	if exp, direct, rec, miss := c.Account(now); exp != 4 || direct != 3 || rec != 0 || miss != 0 {
		t.Fatalf("pending: account %d/%d/%d/%d, want 4/3/0/0", exp, direct, rec, miss)
	}
	c.GiveUp(now.Add(time.Second))
	if exp, direct, rec, miss := c.Account(now); exp != 4 || direct != 3 || rec != 0 || miss != 1 {
		t.Fatalf("given up: account %d/%d/%d/%d, want 4/3/0/1", exp, direct, rec, miss)
	}
	pkt(2) // arrives itself after being given up: missing -> direct
	if exp, direct, rec, miss := c.Account(now); exp != 4 || direct != 4 || rec != 0 || miss != 0 {
		t.Fatalf("late: account %d/%d/%d/%d, want 4/4/0/0", exp, direct, rec, miss)
	}
	pkt(2) // duplicate: no double count
	if exp, direct, _, _ := c.Account(now); exp != 4 || direct != 4 {
		t.Fatalf("duplicate: account %d/%d, want 4/4", exp, direct)
	}
}

// rebuild2 sends 0..3, withholds 2, and repairs until 2 is rebuilt at
// now. It returns the rebuilt packet as sent, for late-original tests.
func rebuild2(t *testing.T, c *Came, now time.Time) []byte {
	t.Helper()
	var sent Sent
	var withheld []byte
	for i := 0; i < 4; i++ {
		p := []byte{byte(i), 9, 8, 7, 6}
		n := sent.Add(p, now)
		if i == 2 {
			withheld = p
		} else {
			c.Source(uint32(n), p, now)
		}
	}
	for tries := 0; tries < 64; tries++ {
		how, coded := sent.Repair(3, 4, 1, 32)
		if coded == nil {
			t.Fatal("no repair made")
		}
		if more := c.Repair(3, how, coded, now); len(more) > 0 {
			return withheld
		}
	}
	t.Fatal("repair never rebuilt the withheld packet")
	return nil
}

func checkCameIdentity(t *testing.T, c *Came, now time.Time) (exp, direct, rec, miss uint64) {
	t.Helper()
	exp, direct, rec, miss = c.Account(now)
	if want := direct + rec + miss + uint64(len(c.lack)) + uint64(len(c.pending)); exp != want {
		t.Fatalf("identity: expected %d != direct %d + recovered %d + missing %d + lack %d + pending %d",
			exp, direct, rec, miss, len(c.lack), len(c.pending))
	}
	return exp, direct, rec, miss
}

// A rebuilt packet is pending for lateGrace, not recovered at once:
// reading the account after the grace settles it as recovered.
func TestCameAccountRecovered(t *testing.T) {
	now := time.Now()
	var c Came
	rebuild2(t, &c, now)
	exp, direct, rec, miss := checkCameIdentity(t, &c, now)
	if exp != 4 || direct != 3 || rec != 0 || miss != 0 || len(c.pending) != 1 {
		t.Fatalf("pending: account %d/%d/%d/%d pending %d, want 4/3/0/0 pending 1",
			exp, direct, rec, miss, len(c.pending))
	}
	exp, direct, rec, miss = checkCameIdentity(t, &c, now.Add(lateGrace))
	if exp != 4 || direct != 3 || rec != 1 || miss != 0 || len(c.pending) != 0 {
		t.Fatalf("recovered: account %d/%d/%d/%d pending %d, want 4/3/1/0 pending 0",
			exp, direct, rec, miss, len(c.pending))
	}
}

// The original arriving within the grace was late, not lost: direct,
// and not delivered a second time.
func TestCameAccountPendingLateOriginalDirect(t *testing.T) {
	now := time.Now()
	var c Came
	orig := rebuild2(t, &c, now)
	first, _, more := c.Source(2, orig, now.Add(lateGrace/2))
	if first || len(more) > 0 {
		t.Fatalf("late original redelivered: first %v more %d", first, len(more))
	}
	exp, direct, rec, miss := checkCameIdentity(t, &c, now.Add(lateGrace/2))
	if exp != 4 || direct != 4 || rec != 0 || miss != 0 {
		t.Fatalf("direct: account %d/%d/%d/%d, want 4/4/0/0", exp, direct, rec, miss)
	}
	// Still direct after the grace would have run out, and a second
	// copy counts nothing.
	c.Source(2, orig, now.Add(2*lateGrace))
	exp, direct, rec, miss = checkCameIdentity(t, &c, now.Add(2*lateGrace))
	if exp != 4 || direct != 4 || rec != 0 || miss != 0 {
		t.Fatalf("settled direct: account %d/%d/%d/%d, want 4/4/0/0", exp, direct, rec, miss)
	}
}

// The original arriving only after the grace still proves the packet
// was late, not lost: it flips the count to direct -- recovered--,
// direct++, expected unchanged, nothing redelivered -- whether the
// account was read in between (swept to recovered, tombstone flip)
// or the arrival itself settles the pending entry. A further copy
// counts and delivers nothing.
func TestCameAccountPendingExpiredOriginalDirect(t *testing.T) {
	now := time.Now()
	for _, readFirst := range []bool{false, true} {
		var c Came
		orig := rebuild2(t, &c, now)
		if readFirst {
			exp, direct, rec, miss := checkCameIdentity(t, &c, now.Add(lateGrace)) // sweeps to recovered
			if exp != 4 || direct != 3 || rec != 1 || miss != 0 {
				t.Fatalf("readFirst: pre-flip account %d/%d/%d/%d, want 4/3/1/0", exp, direct, rec, miss)
			}
		}
		first, _, more := c.Source(2, orig, now.Add(lateGrace))
		if first || len(more) > 0 {
			t.Fatalf("readFirst %v: expired original redelivered: first %v more %d", readFirst, first, len(more))
		}
		exp, direct, rec, miss := checkCameIdentity(t, &c, now.Add(lateGrace))
		if exp != 4 || direct != 4 || rec != 0 || miss != 0 {
			t.Fatalf("readFirst %v: account %d/%d/%d/%d, want 4/4/0/0", readFirst, exp, direct, rec, miss)
		}
		first, _, more = c.Source(2, orig, now.Add(2*lateGrace))
		if first || len(more) > 0 {
			t.Fatalf("readFirst %v: second copy redelivered: first %v more %d", readFirst, first, len(more))
		}
		exp, direct, rec, miss = checkCameIdentity(t, &c, now.Add(2*lateGrace))
		if exp != 4 || direct != 4 || rec != 0 || miss != 0 {
			t.Fatalf("readFirst %v: after second copy %d/%d/%d/%d, want 4/4/0/0", readFirst, exp, direct, rec, miss)
		}
	}
}

// The tombstone flip survives the ring forgetting the packet: the
// original lands after thousands of newer packets, is not
// redelivered, and does not take a missing count back in its place.
func TestCameAccountTombstoneAfterRingEvict(t *testing.T) {
	now := time.Now()
	var c Came
	orig := rebuild2(t, &c, now)
	checkCameIdentity(t, &c, now.Add(lateGrace)) // recovered 1, tombstoned
	const last = 6000
	for n := uint32(4); n <= last; n++ {
		c.Source(n, []byte{byte(n), 1, 2, 3}, now)
	}
	exp, direct, rec, miss := checkCameIdentity(t, &c, now.Add(lateGrace))
	if exp != last+1 || direct != last || rec != 1 || miss != 0 {
		t.Fatalf("before late original: account %d/%d/%d/%d, want %d/%d/1/0", exp, direct, rec, miss, last+1, last)
	}
	first, _, more := c.Source(2, orig, now.Add(2*lateGrace))
	if first || len(more) > 0 {
		t.Fatalf("late original redelivered: first %v more %d", first, len(more))
	}
	exp, direct, rec, miss = checkCameIdentity(t, &c, now.Add(2*lateGrace))
	if exp != last+1 || direct != last+1 || rec != 0 || miss != 0 {
		t.Fatalf("after flip: account %d/%d/%d/%d, want %d/%d/0/0", exp, direct, rec, miss, last+1, last+1)
	}
	// A further copy, ring long past it, still counts/delivers nothing.
	first, _, more = c.Source(2, orig, now.Add(3*lateGrace))
	if first || len(more) > 0 {
		t.Fatalf("second copy redelivered: first %v more %d", first, len(more))
	}
	exp, direct, rec, miss = checkCameIdentity(t, &c, now.Add(3*lateGrace))
	if exp != last+1 || direct != last+1 || rec != 0 || miss != 0 {
		t.Fatalf("after second copy: account %d/%d/%d/%d, want %d/%d/0/0", exp, direct, rec, miss, last+1, last+1)
	}
}

// The tombstone is bounded: oldest numbers are evicted first, so it
// cannot grow without limit however many packets are recovered.
func TestCameTombstoneBounded(t *testing.T) {
	var c Came
	for n := uint64(0); n < tombMost+100; n++ {
		c.tombAdd(n)
	}
	if len(c.tomb) != tombMost {
		t.Fatalf("tomb size %d, want bound %d", len(c.tomb), tombMost)
	}
	if _, ok := c.tomb[0]; ok {
		t.Fatal("oldest tombstone not evicted")
	}
	if _, ok := c.tomb[tombMost+99]; !ok {
		t.Fatal("newest tombstone missing")
	}
	c.tombAdd(tombMost + 99) // already there: no growth, no eviction
	if len(c.tomb) != tombMost {
		t.Fatalf("tomb size after re-add %d, want %d", len(c.tomb), tombMost)
	}
}
