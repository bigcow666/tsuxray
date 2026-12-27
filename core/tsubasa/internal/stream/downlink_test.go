package stream

import (
	"testing"
	"time"
)

// 3828: the stream ledger covers streams; a hole filled within the
// reorder settle is reordering (direct), filled older is recovered.
// A stripe-rebuilt packet filling an old hole is recovered at once;
// filling a young hole or none it is pending until its original
// arrives as a duplicate (direct) or the wait runs out (recovered).
// An original arriving after the recovered count landed flips it to
// direct by the tombstone. Identity expected ==
// direct+recovered+missing throughout, pending in no class yet.
func TestDownlink3828(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	s := newStream(c, 1, "x:1", false)
	c.streams[1] = s
	check := func(exp, dir, rec, miss uint64) {
		t.Helper()
		st := c.Stats()
		if st.DlExpected != st.DlDirect+st.DlRecovered+st.DlMissing {
			t.Fatalf("identity %d != %d+%d+%d", st.DlExpected,
				st.DlDirect, st.DlRecovered, st.DlMissing)
		}
		if st.DlExpected != exp || st.DlDirect != dir || st.DlRecovered != rec || st.DlMissing != miss {
			t.Fatalf("account %d/%d/%d/%d want %d/%d/%d/%d",
				st.DlExpected, st.DlDirect, st.DlRecovered, st.DlMissing, exp, dir, rec, miss)
		}
	}
	ageHole := func(d time.Duration) {
		t.Helper()
		s.mu.Lock()
		for i := range s.dlHoles {
			s.dlHoles[i].since = time.Now().Add(-d)
		}
		s.mu.Unlock()
	}
	c.onStreamData(s, 0, make([]byte, 1000), false)
	check(1, 1, 0, 0)
	c.onStreamData(s, 2000, make([]byte, 1000), false) // reveals hole
	check(2, 2, 0, 0)
	// Reorder fill: hole just revealed, well under the settle floor.
	c.onStreamData(s, 1000, make([]byte, 1000), false)
	check(3, 3, 0, 0)
	c.onStreamData(s, 1000, make([]byte, 1000), false) // repeat
	check(3, 3, 0, 0)
	// Packet-mode datagram: the link source account owns it, this
	// ledger must not count it again (3828 review, merged overlap).
	c.Datagram(1, []byte("hi"))
	check(3, 3, 0, 0)
	// In-connection datagram frame: only this ledger sees it.
	c.datagramFrame(1, []byte("hi"))
	check(4, 4, 0, 0)
	// Aged fill: hole older than the settle counts recovered.
	c.onStreamData(s, 5000, make([]byte, 1000), false) // reveals 3000..5000
	check(5, 5, 0, 0)
	ageHole(dlSettleMin + 100*time.Millisecond)
	c.onStreamData(s, 3000, make([]byte, 1000), false)
	check(6, 5, 1, 0)
	// Measured lateness raises the settle: a 500ms-old fill under an
	// 800ms snapshot is still reordering.
	c.dlSettle = 800 * time.Millisecond
	ageHole(500 * time.Millisecond)
	c.onStreamData(s, 4000, make([]byte, 1000), false)
	check(7, 6, 1, 0)
	c.dlSettle = 0
	// Stripe-rebuilt packet filling a young hole: pending, in no
	// class yet. Its original arriving as a duplicate within the
	// wait makes it direct (late, not lost); a duplicate of
	// anything else accounts nothing.
	c.onStreamData(s, 8000, make([]byte, 1000), false) // reveals 6000..8000
	check(8, 7, 1, 0)
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 6000,
		data: make([]byte, 1000)}}, 100, time.Now())
	check(8, 7, 1, 0)
	if len(c.dl.pending) != 1 {
		t.Fatalf("pending %d, want 1", len(c.dl.pending))
	}
	c.dlOnDup(999, time.Now())
	check(8, 7, 1, 0)
	c.dlOnDup(100, time.Now())
	check(9, 8, 1, 0)
	// Stripe-rebuilt packet filling an old hole: recovered at once.
	c.onStreamData(s, 11000, make([]byte, 1000), false) // reveals 9000..11000
	check(10, 9, 1, 0)
	ageHole(dlSettleMin + 100*time.Millisecond)
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 9000,
		data: make([]byte, 1000)}}, 101, time.Now())
	check(11, 9, 2, 0)
	if len(c.dl.pending) != 0 {
		t.Fatalf("old-hole rebuilt left pending %d, want 0", len(c.dl.pending))
	}
	// Stripe-rebuilt packet filling no hole: pending for a full
	// settle, then the snapshot sweep settles it recovered.
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 12000,
		data: make([]byte, 1000)}}, 102, time.Now())
	check(11, 9, 2, 0)
	c.dl.mu.Lock()
	p := c.dl.pending[102]
	p.deadline = time.Now().Add(-time.Second)
	c.dl.pending[102] = p
	c.dl.nextPending = p.deadline
	c.dl.mu.Unlock()
	check(12, 9, 3, 0) // Stats -> dlSnapshot sweeps the expired pending
	// Its original arriving after the sweep flips recovered to
	// direct by the tombstone; expected unchanged, and a second
	// duplicate counts nothing.
	c.dlOnDup(102, time.Now())
	check(12, 10, 2, 0)
	c.dlOnDup(102, time.Now())
	check(12, 10, 2, 0)
	// An original arriving only after the wait, before any sweep
	// settled it, likewise counts direct, not recovered.
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 13000,
		data: make([]byte, 1000)}}, 103, time.Now())
	check(12, 10, 2, 0)
	c.dlOnDup(103, time.Now().Add(dlSettleMax+time.Second))
	check(13, 11, 2, 0)
	// Hole past grace charges missing; identity still holds.
	c.onStreamData(s, 16000, make([]byte, 1000), false)
	check(14, 12, 2, 0)
	s.mu.Lock()
	c.dlFinalizeHoles(s, time.Now(), true)
	s.mu.Unlock()
	st := c.Stats()
	if st.DlMissing == 0 || st.DlExpected != st.DlDirect+st.DlRecovered+st.DlMissing {
		t.Fatalf("missing charge %+v", st)
	}
}

// 3828 review: a hole noted while dlSweep is walking must not lose
// its wakeup to the sweep's re-arm of nextSweep.
func TestDlSweepNotedWakeupSurvives3828(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	s := newStream(c, 1, "x:1", false)
	c.streams[1] = s
	s.mu.Lock() // the sweep blocks on this stream
	done := make(chan struct{})
	go func() { c.dlSweep(time.Now()); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.dl.mu.Lock()
		sweeping := c.dl.sweeping
		c.dl.mu.Unlock()
		if sweeping {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sweep never started")
		}
		time.Sleep(time.Millisecond)
	}
	since := time.Now()
	c.dlNoteHoles([]dlHole{{start: 0, end: 1000, since: since}})
	s.mu.Unlock()
	<-done
	if got, want := c.dlNextDeadline(), since.Add(dlHoleGrace); !got.Equal(want) {
		t.Fatalf("next sweep %v, want noted wakeup %v", got, want)
	}
}

// Closing the connection settles pending rebuilt packets as
// recovered: no original is coming to make them direct.
func TestDlPendingFinalizeOnClose(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	s := newStream(c, 1, "x:1", false)
	c.streams[1] = s
	c.onStreamData(s, 0, make([]byte, 1000), false)
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 1000,
		data: make([]byte, 1000)}}, 7, time.Now()) // no hole: pending
	if st := c.Stats(); st.DlExpected != 1 || st.DlDirect != 1 || st.DlRecovered != 0 {
		t.Fatalf("pending account %d/%d/%d, want 1/1/0",
			st.DlExpected, st.DlDirect, st.DlRecovered)
	}
	c.Close()
	st := c.Stats()
	if st.DlExpected != 2 || st.DlDirect != 1 || st.DlRecovered != 1 || st.DlMissing != 0 {
		t.Fatalf("closed account %d/%d/%d/%d, want 2/1/1/0",
			st.DlExpected, st.DlDirect, st.DlRecovered, st.DlMissing)
	}
	if len(c.dl.pending) != 0 {
		t.Fatalf("pending %d after close, want 0", len(c.dl.pending))
	}
}

// A rebuilt packet filling an old, already-charged hole counts
// recovered at once and hands the missing charge back with it; its
// original arriving late flips recovered to direct by the tombstone
// without handing the charge back a second time or moving expected.
func TestDlTombstoneLateOriginal(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	s := newStream(c, 1, "x:1", false)
	c.streams[1] = s
	check := func(exp, dir, rec, miss uint64) {
		t.Helper()
		st := c.Stats()
		if st.DlExpected != exp || st.DlDirect != dir || st.DlRecovered != rec || st.DlMissing != miss {
			t.Fatalf("account %d/%d/%d/%d want %d/%d/%d/%d",
				st.DlExpected, st.DlDirect, st.DlRecovered, st.DlMissing, exp, dir, rec, miss)
		}
	}
	c.onStreamData(s, 0, make([]byte, 1000), false)
	c.onStreamData(s, 2000, make([]byte, 1000), false) // reveals hole 1000..2000
	s.mu.Lock()
	c.dlFinalizeHoles(s, time.Now(), true) // charge it to missing
	for i := range s.dlHoles {
		s.dlHoles[i].since = time.Now().Add(-dlSettleMin - 100*time.Millisecond)
	}
	s.mu.Unlock()
	check(3, 2, 0, 1)
	c.dlOnRebuilt([]frame{{typ: fStream, id: 1, off: 1000,
		data: make([]byte, 1000)}}, 50, time.Now()) // old hole: recovered, missing handed back
	check(3, 2, 1, 0)
	c.dlOnDup(50, time.Now()) // the original, late: flip, missing untouched
	check(3, 3, 0, 0)
	c.dlOnDup(50, time.Now()) // a further copy counts nothing
	check(3, 3, 0, 0)
}

// The tombstone is bounded: oldest numbers are evicted first.
func TestDlTombstoneBounded(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	c.dl.mu.Lock()
	for pn := uint64(0); pn < dlTombMost+100; pn++ {
		c.dlTombAddLocked(pn)
	}
	c.dl.mu.Unlock()
	if len(c.dl.tomb) != dlTombMost {
		t.Fatalf("tomb size %d, want bound %d", len(c.dl.tomb), dlTombMost)
	}
	if _, ok := c.dl.tomb[0]; ok {
		t.Fatal("oldest tombstone not evicted")
	}
	if _, ok := c.dl.tomb[dlTombMost+99]; !ok {
		t.Fatal("newest tombstone missing")
	}
}

// 3836: per-path split sums to the global direct/recovered; a
// pending rebuild settles recovered on its own path, and a late
// original flips it to direct on the original's path.
func TestDownlinkPathSplit3836(t *testing.T) {
	c := newConn(Config{Send: func(uint8, []byte, bool) error { return nil }})
	c.dlPath = 2
	c.dl.mu.Lock()
	c.dlApplyLocked(false, 0, 100) // direct on path 2
	c.dlApplyLocked(true, 0, 0)    // recovered on path 2
	c.dl.mu.Unlock()
	c.dlPath = 3
	c.dl.mu.Lock()
	c.dlApplyLocked(false, 0, 100) // direct on path 3
	if c.dl.pending == nil {
		c.dl.pending = make(map[uint64]dlPending)
	}
	c.dl.pending[77] = dlPending{deadline: time.Now().Add(-time.Second), path: 3}
	c.dl.mu.Unlock()
	d, r := c.DlPaths() // sweep settles pending recovered on path 3
	if d[2] != 1 || r[2] != 1 || d[3] != 1 || r[3] != 1 {
		t.Fatalf("split direct=%v recovered=%v", d, r)
	}
	// Late original on path 1 flips the path-3 recovery to direct.
	c.dlPath = 1
	c.dlOnDup(77, time.Now())
	d, r = c.DlPaths()
	if d[1] != 1 || r[3] != 0 {
		t.Fatalf("flip direct=%v recovered=%v", d, r)
	}
	st := c.Stats()
	var sd, sr uint64
	for i := range d {
		sd += d[i]
		sr += r[i]
	}
	if sd != st.DlDirect || sr != st.DlRecovered {
		t.Fatalf("split sums %d/%d != global %d/%d", sd, sr, st.DlDirect, st.DlRecovered)
	}
}
