// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package stream

import (
	"sort"
	"sync"
	"time"
)

// The downlink ledger: one account for every application data packet that
// arrives on this connection, classified exactly once when it is accounted
// for, so that expected == direct + recovered + missing at every instant
// (expected is derived as that sum when read, and changes only when a
// classification below lands).
//
// The unit is an application data packet: a stream data frame with new
// bytes, or a datagram frame. Repairs, ACKs, control frames, probes, OPEN
// and FIN-only frames are not counted. A frame whose bytes are all already
// received is not counted again.
//
//   - direct: a new data frame that fills no known byte hole -- it arrived
//     in order, or ahead of a gap it thereby reveals, or as a datagram --
//     or one that fills a hole younger than the reorder settle
//     (dlReorderSettle): packets spread over paths of different delay
//     arrive out of order by the delay difference, and the late original
//     was never lost, so counting it recovered would inflate the loss
//     the homepage shows.
//   - recovered: a new data frame that fills a hole at least the settle
//     old (a retransmission, or an original that came after the wait a
//     merely reordered packet gets), and a packet rebuilt by stripe
//     repair that carries new data into a hole at least the settle old
//     (one per rebuilt packet; its frames are suppressed so they are
//     not counted a second time).
//
// A rebuilt packet that fills only a younger hole, or none known, is
// not classified at once: it is pending until the hole would have
// aged past the settle (a full settle from the rebuild where there is
// no hole), because its original may still be on its way behind the
// repair. If the original lands it arrives as a duplicate (its
// number is already held) and the packet counts direct -- late, not
// lost -- whenever it lands; if the wait runs out, or the connection
// closes first, it counts recovered. Pending packets are in no class
// yet, so expected (the classified sum) rises only as they settle.
//
// A packet counted recovered from a rebuild -- at once, for filling
// an old hole, or when its wait ran out -- is tombstoned by packet
// number (dlLedger.tomb): an original landing after that still
// proves it was late, not lost, so the duplicate takes the count
// back, recovered-- and direct++, expected and missing unchanged
// (any missing charge the rebuild handed back already landed with
// the recovered count and is not handed back twice), and nothing is
// delivered again. The tombstone is bounded (dlTombMost, oldest out
// first); an original later than that leaves the recovered count
// standing. Recovered alone may fall, by such a flip.
//   - missing: a byte hole that outlives dlHoleGrace, or is still open when
//     its stream is reset or the connection closes. A hole is charged an
//     estimate of the frames it held -- its bytes over the mean stream data
//     frame length seen so far, rounded, at least one -- rather than one per
//     hole, so a burst of consecutive lost frames is not read as a single
//     missing packet beside the per-frame direct count. If the bytes turn
//     up after all, the charge is handed back in proportion to what filled:
//     missing falls by the share of the estimate the filled bytes carried
//     and recovered rises by the frame that filled them, so a hole filled
//     by as many frames as it was charged for ends expected-neutral, and
//     one filled by a single recut frame corrects expected down to the one
//     frame it actually was.
//
// A hole is only known once later bytes (or a FIN) reveal the extent it
// sits in; a lost tail with nothing after it enters the account when it is
// recovered, reset, or closed over, not before. A lost datagram likewise
// has no sequence to be missed by and never enters missing.
const dlHoleGrace = 5 * time.Second

// The reorder settle: a hole filled younger than this was reordering,
// not loss. It reuses the tally's measured lateness -- how late
// out-of-order packets have actually been, the path-delay-difference
// made concrete -- snapshotted before the current packet updates it
// (conn.go), since the fill's own lateness would otherwise raise the
// bar to itself. The floor is the conservative path-RTT-difference
// scale (paths at tens vs hundreds of ms) before anything is
// measured; the cap keeps a stall-inflated lateness from swallowing
// genuine repairs, which arrive a round trip or more after the hole.
const (
	dlSettleMin = 300 * time.Millisecond
	dlSettleMax = time.Second
)

// dlReorderSettle is the settle for the packet being accounted: the
// lateness snapshot taken before it (dlSettle), floored and capped.
func (c *Conn) dlReorderSettle() time.Duration {
	return min(max(c.dlSettle, dlSettleMin), dlSettleMax)
}

// dlHole is one known gap in a stream's received bytes, [start, end).
// Adjacent holes stay separate when they were revealed at different times
// or only one has been charged to missing, so each keeps its own grace
// clock and its own charge. Caller holds the stream's mu.
type dlHole struct {
	start, end uint64
	since      time.Time // when the gap was first revealed
	finalized  bool      // charged to missing
	missing    uint64    // the charge still outstanding for these bytes
}

// dlLedger is the connection's account. mu guards the counters; a
// classification and any missing charge it hands back land under one hold
// of it, so a reader never sees one without the other.
type dlLedger struct {
	mu                     sync.Mutex
	direct, recovered      uint64
	// Per-path split of direct/recovered (3836, display only): direct
	// counts on the path the frame arrived by, recovered on the path
	// whose packet rebuilt/filled it. Missing is not split: which path
	// a hole was sent on is not known here. Sum over paths of each
	// class equals the global count.
	pathDirect, pathRecovered [16]uint64
	missing                uint64
	frameBytes, frameCount uint64 // stream data frames seen, for the mean frame length
	nextSweep              time.Time
	sweeping               bool      // a dlSweep is walking the streams
	notedNext              time.Time // earliest expiry noted while sweeping
	closed                 bool
	pending                map[uint64]dlPending // rebuilt packets awaiting a possible late original, by packet number
	nextPending            time.Time            // earliest pending deadline (may be stale-early after a dup settles one)
	tomb                   map[uint64]uint8     // packet numbers counted recovered from a rebuild -> path+1 it was counted on, 0 once flipped; a late original may still flip to direct
	tombQ                  []uint64             // tomb numbers in the order they were counted recovered, for bounding
	tombHead               int                  // first live entry of tombQ
}

// dlTombMost bounds the recovered tombstone: how many rebuilt packet
// numbers are remembered for a late original to flip.
const dlTombMost = 1 << 12

// dlTombAddLocked remembers pn as counted recovered from a rebuild,
// so its original arriving late can flip it to direct (dlOnDup).
// Bounded to dlTombMost numbers, oldest evicted first. Caller holds
// dl.mu.
func (c *Conn) dlTombAddLocked(pn uint64) { c.dlTombAddPathLocked(pn, c.dlPath) }

// dlTombAddPathLocked is dlTombAddLocked for a recovery counted on path.
func (c *Conn) dlTombAddPathLocked(pn uint64, path uint8) {
	if c.dl.tomb == nil {
		c.dl.tomb = make(map[uint64]uint8)
	}
	if _, ok := c.dl.tomb[pn]; ok {
		return
	}
	for len(c.dl.tomb) >= dlTombMost && c.dl.tombHead < len(c.dl.tombQ) {
		delete(c.dl.tomb, c.dl.tombQ[c.dl.tombHead])
		c.dl.tombHead++
	}
	c.dl.tomb[pn] = path + 1
	c.dl.tombQ = append(c.dl.tombQ, pn)
	if c.dl.tombHead > 1024 && c.dl.tombHead*2 > len(c.dl.tombQ) {
		c.dl.tombQ = append(c.dl.tombQ[:0], c.dl.tombQ[c.dl.tombHead:]...)
		c.dl.tombHead = 0
	}
}

// dlPending is one rebuilt packet awaiting classification: if its
// original arrives as a duplicate before deadline it counts direct,
// else recovered; missingDelta is the missing charge its bytes handed
// back, landed with whichever classification settles it.
type dlPending struct {
	deadline     time.Time
	missingDelta int64
	path         uint8 // path whose packet rebuilt it (3836)
}

// dlRebuilt collects what one tail-repair-rebuilt packet carried while its
// frames are suppressed: whether any of it was new data, the missing
// charge its bytes handed back, and the oldest hole its new data
// filled (fillsHole/holeAge), which decides recovered-now against
// pending in dlOnRebuilt.
type dlRebuilt struct {
	newData      bool
	missingDelta int64
	fillsHole    bool
	holeAge      time.Duration
}

// dlSnapshot reads the account, first settling any pending rebuilt
// packet whose wait has run out as recovered. Expected is the sum of
// the three classes: it is only ever moved by a classification, never
// on its own.
func (c *Conn) dlSnapshot() (expected, direct, recovered, missing uint64) {
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	c.dlSweepPendingLocked(time.Now())
	direct, recovered, missing = c.dl.direct, c.dl.recovered, c.dl.missing
	return direct + recovered + missing, direct, recovered, missing
}

// DlPaths is the per-path direct/recovered split (3836, display only).
func (c *Conn) DlPaths() (direct, recovered [16]uint64) {
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	c.dlSweepPendingLocked(time.Now())
	return c.dl.pathDirect, c.dl.pathRecovered
}

// dlSweepPendingLocked settles the pending rebuilt packets whose
// deadline has passed by now as recovered: their originals have not
// come yet (a later one flips the count back, by the tombstone).
// Caller holds dl.mu.
func (c *Conn) dlSweepPendingLocked(now time.Time) {
	if len(c.dl.pending) == 0 || now.Before(c.dl.nextPending) {
		return
	}
	var next time.Time
	for pn, p := range c.dl.pending {
		if p.deadline.After(now) {
			if next.IsZero() || p.deadline.Before(next) {
				next = p.deadline
			}
			continue
		}
		delete(c.dl.pending, pn)
		c.dlApplyPathLocked(true, p.missingDelta, 0, p.path)
		c.dlTombAddPathLocked(pn, p.path)
	}
	c.dl.nextPending = next
}

// dlFinalizePending settles every pending rebuilt packet as
// recovered: the connection is closing, so no original is coming to
// make it direct.
func (c *Conn) dlFinalizePending() {
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	for pn, p := range c.dl.pending {
		delete(c.dl.pending, pn)
		c.dlApplyPathLocked(true, p.missingDelta, 0, p.path)
		c.dlTombAddPathLocked(pn, p.path)
	}
	c.dl.nextPending = time.Time{}
}

// dlOnDup settles a rebuilt packet whose original has now arrived as
// a duplicate: it was late, not lost, whenever it lands. Still
// pending, it counts direct, with the missing charge its rebuild
// handed back; already counted recovered, the tombstone flip takes
// that count back -- recovered--, direct++, missing untouched (the
// charge already landed with the recovered count). Nothing is
// delivered again either way. A duplicate of anything else accounts
// nothing.
func (c *Conn) dlOnDup(pn uint64, now time.Time) {
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	if p, ok := c.dl.pending[pn]; ok {
		delete(c.dl.pending, pn)
		c.dlApplyLocked(false, p.missingDelta, 0)
		return
	}
	if v, ok := c.dl.tomb[pn]; ok && v != 0 {
		c.dl.tomb[pn] = 0
		if c.dl.recovered > 0 {
			c.dl.recovered--
		}
		if rp := int(v - 1); rp < len(c.dl.pathRecovered) && c.dl.pathRecovered[rp] > 0 {
			c.dl.pathRecovered[rp]--
		}
		c.dl.direct++
		if int(c.dlPath) < len(c.dl.pathDirect) {
			c.dl.pathDirect[c.dlPath]++
		}
	}
}

// dlEstimateLocked is the frames a hole of n bytes is charged: n over the
// mean stream data frame length, rounded, at least one. Before any frame
// has been seen (a FIN revealing a hole on a fresh connection) the mean is
// taken as a typical packet's payload. Caller holds dl.mu.
func (c *Conn) dlEstimateLocked(n uint64) uint64 {
	avg := uint64(1200)
	if c.dl.frameCount > 0 {
		avg = c.dl.frameBytes / c.dl.frameCount
		if avg == 0 {
			avg = 1
		}
	}
	if est := (n + avg/2) / avg; est > 0 {
		return est
	}
	return 1
}

// dlApplyLocked lands one classification: recovered or direct, the missing
// charge handed back with it (negative or zero), and the frame length as a
// sample for the mean (0: not a stream data frame). Caller holds dl.mu.
func (c *Conn) dlApplyLocked(recovered bool, missingDelta int64, frameLen int) {
	c.dlApplyPathLocked(recovered, missingDelta, frameLen, c.dlPath)
}

// dlApplyPathLocked is dlApplyLocked counted on path (3836).
func (c *Conn) dlApplyPathLocked(recovered bool, missingDelta int64, frameLen int, path uint8) {
	if recovered {
		c.dl.recovered++
		if int(path) < len(c.dl.pathRecovered) {
			c.dl.pathRecovered[path]++
		}
	} else {
		c.dl.direct++
		if int(path) < len(c.dl.pathDirect) {
			c.dl.pathDirect[path]++
		}
	}
	c.dlAddMissingLocked(missingDelta)
	if frameLen > 0 {
		c.dl.frameBytes += uint64(frameLen)
		c.dl.frameCount++
	}
}

// dlAddMissingLocked moves the missing charge by delta, never below zero.
// Caller holds dl.mu.
func (c *Conn) dlAddMissingLocked(delta int64) {
	if delta >= 0 {
		c.dl.missing += uint64(delta)
	} else if uint64(-delta) >= c.dl.missing {
		c.dl.missing = 0
	} else {
		c.dl.missing -= uint64(-delta)
	}
}

// dlClassify says what a stream data frame [off, end) landing at now
// is, against the bytes received before it: whether it carries any new
// bytes at all, whether any of those fill a known hole, and the age of
// the oldest hole it fills (zero when it fills none). The caller
// splits direct/recovered on that age against dlReorderSettle.
// Caller holds s.mu.
func (s *Stream) dlClassify(off, end uint64, now time.Time) (newBytes, fillsHole bool, oldestAge time.Duration) {
	if end <= s.recvNext {
		return false, false, 0 // all delivered already
	}
	extent := s.recvHigh
	if s.finRecv && s.recvFinOff > extent {
		extent = s.recvFinOff
	}
	if off >= extent {
		return true, false, 0 // beyond everything known: new, fills nothing
	}
	// The new intervals are [off, end) less what is already held:
	// [0, recvNext) and the kept segments.
	type span struct{ lo, hi uint64 }
	news := []span{{max(off, s.recvNext), end}}
	for _, sg := range s.segs {
		if sg.off >= end {
			break // segments are by offset; none later overlaps the frame
		}
		lo, hi := sg.off, sg.off+uint64(len(sg.b))
		var kept []span
		for _, n := range news {
			if hi <= n.lo || lo >= n.hi {
				kept = append(kept, n)
				continue
			}
			if lo > n.lo {
				kept = append(kept, span{n.lo, lo})
			}
			if hi < n.hi {
				kept = append(kept, span{hi, n.hi})
			}
		}
		if news = kept; len(news) == 0 {
			return false, false, 0
		}
	}
	for _, n := range news {
		if n.hi <= n.lo {
			continue
		}
		newBytes = true
		for _, h := range s.dlHoles {
			if h.start >= n.hi {
				break // holes are by offset; none later overlaps
			}
			if n.lo < h.end {
				fillsHole = true
				if age := now.Sub(h.since); age > oldestAge {
					oldestAge = age
				}
			}
		}
	}
	return newBytes, fillsHole, oldestAge
}

// dlUpdateHoles maintains s.dlHoles for a frame [off, end) landing when
// the known extent was extent0: the frame's bytes leave whatever holes
// they fill (splitting or shrinking them, their missing charge following
// the surviving bytes in proportion), and a frame or FIN beyond the
// extent reveals the gap between the extent and itself as a new hole.
// Nothing else about the received state can move a hole -- bytes are
// never un-received, and the extent only grows to a frame's end -- so
// this is the whole maintenance, and it touches only the holes the frame
// overlaps. It returns the change to the outstanding missing charge
// (zero or negative), which the caller lands with the frame's
// classification. Caller holds s.mu.
func (c *Conn) dlUpdateHoles(s *Stream, off, end, extent0 uint64, now time.Time) int64 {
	if end > off {
		first := sort.Search(len(s.dlHoles), func(i int) bool { return s.dlHoles[i].end > off })
		last := first
		var pieces []dlHole
		var delta int64
		for last < len(s.dlHoles) && s.dlHoles[last].start < end {
			h := s.dlHoles[last]
			var charge uint64
			for _, piece := range [][2]uint64{
				{h.start, min(off, h.end)},
				{max(end, h.start), h.end},
			} {
				if piece[1] <= piece[0] {
					continue
				}
				nh := dlHole{start: piece[0], end: piece[1], since: h.since, finalized: h.finalized}
				if h.finalized {
					nh.missing = (h.missing*(piece[1]-piece[0]) + (h.end-h.start)/2) / (h.end - h.start)
					if nh.missing == 0 && h.missing > 0 {
						nh.missing = 1
					}
					charge += nh.missing
				}
				pieces = append(pieces, nh)
			}
			delta += int64(charge) - int64(h.missing)
			last++
		}
		if last > first {
			s.dlHoles = append(s.dlHoles[:first], append(pieces, s.dlHoles[last:]...)...)
		}
		if off <= extent0 {
			return delta
		}
	} else if end <= extent0 {
		return 0 // a FIN inside the known extent reveals nothing
	}
	// A gap beyond everything known before: [extent0, off) for a data
	// frame, [extent0, end) for a FIN-only frame (off == end there).
	gapEnd := off
	if end <= off {
		gapEnd = end
	}
	if gapEnd > extent0 {
		gap := dlHole{start: extent0, end: gapEnd, since: now}
		s.dlHoles = append(s.dlHoles, gap)
		c.dlNoteHoles([]dlHole{gap})
	}
	return 0
}

// dlNoteHoles brings the next sweep forward to the earliest uncharged
// hole's grace expiry among holes, if that is sooner than already set.
func (c *Conn) dlNoteHoles(holes []dlHole) {
	var earliest time.Time
	for _, h := range holes {
		if h.finalized {
			continue
		}
		if at := h.since.Add(dlHoleGrace); earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
	}
	if earliest.IsZero() {
		return
	}
	c.dl.mu.Lock()
	if c.dl.nextSweep.IsZero() || earliest.Before(c.dl.nextSweep) {
		c.dl.nextSweep = earliest
	}
	if c.dl.sweeping && (c.dl.notedNext.IsZero() || earliest.Before(c.dl.notedNext)) {
		// The sweep re-arms nextSweep from the streams it walked; a
		// hole revealed meanwhile (on a stream already walked, or
		// one created after the snapshot) must survive that re-arm
		// or its wakeup is lost until some later hole (3828 review).
		c.dl.notedNext = earliest
	}
	c.dl.mu.Unlock()
}

// dlFinalizeStream charges every uncharged hole of s to missing, whatever
// its age: the stream is being reset, reaped, or the connection closed, so
// nothing more is coming to fill them in order. Caller holds s.mu.
func (c *Conn) dlFinalizeStream(s *Stream) {
	c.dlFinalizeHoles(s, time.Time{}, true)
}

// dlFinalizeHoles charges s's holes that are due: all of them when all is
// set, else those revealed at or before due. Caller holds s.mu.
func (c *Conn) dlFinalizeHoles(s *Stream, due time.Time, all bool) {
	var add uint64
	c.dl.mu.Lock()
	for i := range s.dlHoles {
		h := &s.dlHoles[i]
		if h.finalized || (!all && h.since.After(due)) {
			continue
		}
		h.finalized = true
		h.missing = c.dlEstimateLocked(h.end - h.start)
		add += h.missing
	}
	c.dlAddMissingLocked(int64(add))
	c.dl.mu.Unlock()
}

// dlSweepDue charges the holes whose grace has run out, when the earliest
// expiry has come; the connection's timer calls it.
func (c *Conn) dlSweepDue(now time.Time) {
	c.dl.mu.Lock()
	due := !c.dl.nextSweep.IsZero() && !now.Before(c.dl.nextSweep)
	c.dl.mu.Unlock()
	if due {
		c.dlSweep(now)
	}
}

// dlSweep charges every hole revealed at least dlHoleGrace before now and
// re-arms the next sweep at the earliest remaining expiry.
func (c *Conn) dlSweep(now time.Time) {
	c.dl.mu.Lock()
	c.dl.sweeping, c.dl.notedNext = true, time.Time{}
	c.dl.mu.Unlock()
	c.mu.Lock()
	ss := make([]*Stream, 0, len(c.streams))
	for _, s := range c.streams {
		ss = append(ss, s)
	}
	c.mu.Unlock()
	var next time.Time
	for _, s := range ss {
		s.mu.Lock()
		c.dlFinalizeHoles(s, now.Add(-dlHoleGrace), false)
		for _, h := range s.dlHoles {
			if h.finalized {
				continue
			}
			if at := h.since.Add(dlHoleGrace); next.IsZero() || at.Before(next) {
				next = at
			}
		}
		s.mu.Unlock()
	}
	c.dl.mu.Lock()
	if !c.dl.notedNext.IsZero() && (next.IsZero() || c.dl.notedNext.Before(next)) {
		next = c.dl.notedNext
	}
	c.dl.nextSweep = next
	c.dl.sweeping, c.dl.notedNext = false, time.Time{}
	c.dl.mu.Unlock()
}

// dlNextDeadline is when the loop must wake to sweep, or zero.
func (c *Conn) dlNextDeadline() time.Time {
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	return c.dl.nextSweep
}

// dlOnDatagram accounts one datagram frame that was accepted. Inside a
// rebuilt packet it only marks the packet as carrying new data.
func (c *Conn) dlOnDatagram() {
	if c.dlSuppress > 0 {
		if c.dlRebuilt != nil {
			c.dlRebuilt.newData = true
		}
		return
	}
	c.dl.mu.Lock()
	c.dlApplyLocked(false, 0, 0)
	c.dl.mu.Unlock()
}

// dlOnRebuilt feeds the frames of a packet rebuilt from stripe repairs
// (onRebuilt) through the receiver with its frames suppressed, then
// accounts the packet itself, if it carried new data: recovered at
// once (and tombstoned) where it filled a hole at least the reorder
// settle old, else pending under its packet number until that hole
// would have aged past the settle (a full settle where it filled
// none) -- either way for its original to arrive as a duplicate and
// make it direct instead (dlOnDup). Any missing charge its bytes
// handed back lands with the classification. A rebuilt packet of
// pure ACK/control, or of bytes already received another way,
// accounts nothing.
func (c *Conn) dlOnRebuilt(frames []frame, pn uint64, now time.Time) {
	rb := &dlRebuilt{}
	prev := c.dlRebuilt
	c.dlRebuilt = rb
	c.dlSuppress++
	c.onFrames(frames, now)
	c.dlSuppress--
	c.dlRebuilt = prev
	c.dl.mu.Lock()
	defer c.dl.mu.Unlock()
	c.dlSweepPendingLocked(now) // bound pending even if never read
	switch {
	case !rb.newData:
		c.dlAddMissingLocked(rb.missingDelta)
	case rb.fillsHole && rb.holeAge >= c.dlReorderSettle():
		if _, dup := c.dl.tomb[pn]; dup {
			// Already counted recovered under this number
			// (onRebuilt's store check keeps a packet from
			// being rebuilt twice); do not count it again.
			c.dlAddMissingLocked(rb.missingDelta)
			return
		}
		c.dlApplyLocked(true, rb.missingDelta, 0)
		c.dlTombAddLocked(pn)
	default:
		if _, dup := c.dl.pending[pn]; dup {
			// Already pending under this number (onRebuilt's
			// store check keeps a packet from being rebuilt
			// twice); do not count it again.
			c.dlAddMissingLocked(rb.missingDelta)
			return
		}
		if _, dup := c.dl.tomb[pn]; dup {
			c.dlAddMissingLocked(rb.missingDelta)
			return
		}
		wait := c.dlReorderSettle()
		if rb.fillsHole {
			wait -= rb.holeAge
		}
		deadline := now.Add(max(wait, 0))
		if c.dl.pending == nil {
			c.dl.pending = make(map[uint64]dlPending)
		}
		c.dl.pending[pn] = dlPending{deadline: deadline, missingDelta: rb.missingDelta, path: c.dlPath}
		if c.dl.nextPending.IsZero() || deadline.Before(c.dl.nextPending) {
			c.dl.nextPending = deadline
		}
	}
}
