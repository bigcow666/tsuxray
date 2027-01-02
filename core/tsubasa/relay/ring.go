// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"errors"
	"net"
	"sync"
	"syscall"
	"time"
)

// TsuXray graft (3910, li 2027-01-02): on Android with a second VPN layer
// (clone dual-open), a socket explicitly bound to a ring port can have
// every write refused with EPERM by netd, while a system-assigned port
// sends fine. Segmenting the ring by identity cannot cure that: a port
// collision fails at bind with EADDRINUSE (dialWire already falls back
// then), whereas the device log shows write-time EPERM on 13 distinct
// ring ports with the main space refusing none. No socket is bound to
// a network to cure it (li: no pinning, ever); the cure is this
// fallback alone: the first EPERM redials the same flow on a system port,
// resends the datagram at once, and the Sites scoreboard remembers the
// refusal for ringRefusedFor so later flows go straight to a system
// port instead of churning one refused write each. Renew/knock keep
// working; only the rested ring port is given up, and only while the
// refusal lasts.
const ringRefusedFor = 10 * time.Minute

// Identity segments (TsuXray graft, li 2027-01-02): two instances on
// one phone (main + clone) share one NAT identity and one server, so
// one ring between them is not separated: each renews flows onto
// ports the other just had, and a port the network or server counts
// as cut then refuses the other instance's flow. The ring is
// therefore halved by space (userId only: main segment 0, clone
// segment 1, 16384 ports each; formal and coexist share the same
// two segments, so all four identities open at once can still tread
// on each other -- li chose the longer rest cycle over that case):
// segment n owns [portFirst+n*ringSegmentCount, +ringSegmentCount).
// Unset (desktop, server, tests) keeps the whole ring. This does
// not cure the write-time EPERM above; the fallback below does.
const ringSegments = 2
const ringSegmentCount = portCount / ringSegments

// SetRingSegment confines this scoreboard's ring ports to identity
// segment n (0..ringSegments-1); out of range keeps the whole ring.
func (s *Sites) SetRingSegment(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n < 0 || n >= ringSegments {
		s.ringSegmentSet = false
		return
	}
	s.ringSegment, s.ringSegmentSet = n, true
}

// ringSpan is how many ring ports this scoreboard may take.
func (s *Sites) ringSpan() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ringSegmentSet {
		return ringSegmentCount
	}
	return portCount
}

// ringRefused says whether ring ports are currently known refused here.
func (s *Sites) ringRefused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.ringRefusedUntil)
}

func (s *Sites) noteRingRefused() {
	s.mu.Lock()
	s.ringRefusedUntil = time.Now().Add(ringRefusedFor)
	s.mu.Unlock()
}

// ringFall is the shared state behind a ring-bound sock: the current
// socket, swapped once for a system-port socket if writes are refused.
type ringFall struct {
	mu       sync.Mutex
	conn     *net.UDPConn
	deadline time.Time
	closed   bool
	fallen   bool
	redial   func() (*net.UDPConn, error)
	onFall   func()
}

func (f *ringFall) current() *net.UDPConn {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.conn
}

// fall swaps to a system-port socket once. It reports whether the swap
// happened; the old socket is closed so a reader blocked on it wakes
// and retries on the new one.
func (f *ringFall) fall() bool {
	f.mu.Lock()
	if f.fallen || f.closed || f.redial == nil {
		f.mu.Unlock()
		return false
	}
	conn, err := f.redial()
	if err != nil {
		f.mu.Unlock()
		return false
	}
	old := f.conn
	f.conn = conn
	f.fallen = true
	deadline := f.deadline
	f.mu.Unlock()
	if !deadline.IsZero() {
		_ = conn.SetReadDeadline(deadline)
	}
	_ = old.Close()
	if f.onFall != nil {
		f.onFall()
	}
	return true
}

func (f *ringFall) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func isRefused(err error) bool { return errors.Is(err, syscall.EPERM) }
