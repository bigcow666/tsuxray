// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
)

// multiWire is several wires to one server used as one: each is a path of the
// session (link.OpenPaths), on a socket and so a flow of its own. A datagram
// is written to the wire its sealed header names; reads come from all of them.
//
// It sits above the obfuscation: what it is given to write is a sealed packet,
// whose header says the path, and each wire under it obfuscates for itself.
//
// Paths come and go while the session runs (set): a client that looks for
// better flows opens one more, and exchanges the flow of one that carries
// nothing for another. With one wire it is that wire: a read is the wire's
// own, with nothing between. It fans out, a reader for each wire feeding one
// queue, when a second is set.
type multiWire struct {
	paths [crypto.MaxPaths]atomic.Pointer[pathWire] // by path; [0] is the wire the handshake was made on

	fanned atomic.Bool // more than one wire: reads come from in
	direct sync.Mutex  // held across a read of the one wire, while there is one

	in     chan ownedPacket // datagrams read, each owning a multiReadPool buffer
	failed chan error       // the first wire's read error: without it there is no session
	closed chan struct{}    // closed by Close
	once   sync.Once

	mu       sync.Mutex
	deadline time.Time
	all      []*pathWire // every wire not yet closed, those exchanged away and still read among them
}

// pathWire is one wire of a multiWire.
type pathWire struct {
	w    wireConn
	gone atomic.Bool // closed on purpose: its reader ends without a word
}

// ownedPacket is a datagram read off a path wire and the pool buffer
// it lies in (unwrapped in place, so it may start part-way into the
// buffer). Whoever takes it from the queue releases the buffer.
type ownedPacket struct {
	pkt []byte
	bp  *[]byte
}

func (o ownedPacket) release() {
	if o.bp != nil {
		multiReadPool.Put(o.bp)
	}
}

// The buffers hold a wire datagram whole, wrapping and all: a batch
// read unwraps in place instead of copying the inner packet out.
var multiReadPool = sync.Pool{New: func() any { b := make([]byte, maxDatagram+64); return &b }}

var timerPool = sync.Pool{New: func() any { return time.NewTimer(time.Hour) }}

// armTimer is a pooled deadline timer: NewTimer per datagram was an
// allocation and a runtime timer insert/remove for every packet of a
// download. The returned func stops and recycles it.
func armTimer(d time.Duration) (<-chan time.Time, func()) {
	t := timerPool.Get().(*time.Timer)
	t.Reset(d)
	return t.C, func() {
		if !t.Stop() {
			select {
			case <-t.C:
			default:
			}
		}
		timerPool.Put(t)
	}
}

// tryReadOwned takes a datagram already queued, without waiting, a
// timer, or a deadline lookup, handing over its pooled buffer: the
// caller puts bp back in multiReadPool when the datagram is dealt
// with (a release closure per datagram was an allocation a packet
// on the download path). It reports false when none is waiting (or
// the wire never fanned out, so reads are the socket's own). The
// pump drains a burst that has already arrived with it; it never
// waits to accumulate one.
func (m *multiWire) tryReadOwned() ([]byte, *[]byte, bool) {
	if !m.fanned.Load() {
		return nil, nil, false
	}
	select {
	case o := <-m.in:
		return o.pkt, o.bp, true
	default:
		return nil, nil, false
	}
}

// retiredFor is how long a wire exchanged for another is still read: what the
// server sent to the old flow before it heard the new one is on its way.
const retiredFor = 2 * time.Second

// newMultiWire takes over the wires. first has made the handshake; the others
// have carried nothing yet.
func newMultiWire(first wireConn, more []wireConn) *multiWire {
	m := &multiWire{
		in:     make(chan ownedPacket, 256),
		failed: make(chan error, 1),
		closed: make(chan struct{}),
	}
	pw := &pathWire{w: first}
	m.paths[0].Store(pw)
	m.all = append(m.all, pw)
	for i, w := range more {
		m.set(uint8(i+1), w)
	}
	return m
}

// set makes w the wire of a path: of one more path, or in place of the wire
// the path had, which is read for retiredFor more and then closed. It reports
// false, and closes w, when the multiWire is closed.
func (m *multiWire) set(path uint8, w wireConn) bool {
	pw := &pathWire{w: w}
	m.mu.Lock()
	select {
	case <-m.closed:
		m.mu.Unlock()
		_ = w.Close()
		return false
	default:
	}
	m.all = append(m.all, pw)
	m.mu.Unlock()
	old := m.paths[path].Swap(pw)
	m.fan()
	go m.read(path, pw)
	if old != nil {
		time.AfterFunc(retiredFor, func() { m.drop(old) })
	}
	return true
}

// drop closes one wire and forgets it.
func (m *multiWire) drop(pw *pathWire) {
	pw.gone.Store(true)
	_ = pw.w.Close()
	m.mu.Lock()
	for i, x := range m.all {
		if x == pw {
			m.all = append(m.all[:i], m.all[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
}

// dropPath closes a path's wire and forgets it: writes naming the path
// go on the first wire, as for a path that has no wire, and what the
// peer still sends to the old flow is dropped by the kernel.
func (m *multiWire) dropPath(path uint8) {
	if int(path) >= len(m.paths) || path == 0 {
		return
	}
	if pw := m.paths[path].Swap(nil); pw != nil {
		m.drop(pw)
	}
}

// fan turns reads over from the one wire to the queue, once. A read of the
// wire that is under way is ended (its caller sees a deadline pass, and reads
// again), so that the wire has one reader at a time.
func (m *multiWire) fan() {
	if m.fanned.Swap(true) {
		return
	}
	first := m.paths[0].Load()
	_ = first.w.SetReadDeadline(time.Now())
	m.direct.Lock()
	_ = first.w.SetReadDeadline(time.Time{})
	m.direct.Unlock()
	go m.read(0, first)
}

func (m *multiWire) read(path uint8, pw *pathWire) {
	var bps [recvBatchMax]*[]byte
	var bufs [recvBatchMax][]byte
	var out [recvBatchMax][]byte
	var src [recvBatchMax]int
	for {
		// Buffers a batch did not use stay with this reader for
		// the next: taking sixteen from the pool and putting
		// most straight back was some fifteen pool round trips
		// a packet at a download's batch sizes. Only a slot
		// whose datagram was handed over is refilled.
		for i := range bps {
			if bps[i] == nil {
				bps[i] = multiReadPool.Get().(*[]byte)
			}
			bufs[i] = *bps[i]
		}
		n, err := readBatchOf(pw.w, bufs[:], out[:], src[:])
		if err != nil {
			if pw.gone.Load() {
				for _, bp := range bps {
					multiReadPool.Put(bp)
				}
				return
			}
			select {
			case <-m.closed:
				for _, bp := range bps {
					multiReadPool.Put(bp)
				}
				return
			default:
			}
			if isTimeout(err) {
				// A deadline left on the wire from when it was read as itself:
				// the queue has its own.
				_ = pw.w.SetReadDeadline(time.Time{})
				continue
			}
			if path == 0 {
				// The session's first path is where it was made, and where a client
				// learns that its server has gone: its error is the wire's.
				select {
				case m.failed <- err:
				default:
				}
				for _, bp := range bps {
					multiReadPool.Put(bp)
				}
				return
			}
			// Another path's socket refusing is that path failing, which the link
			// sees for itself as reports stop. Not a busy loop on a dead socket.
			select {
			case <-m.closed:
				for _, bp := range bps {
					multiReadPool.Put(bp)
				}
				return
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}
		for i := 0; i < n; i++ {
			select {
			case m.in <- ownedPacket{pkt: out[i], bp: bps[src[i]]}:
				bps[src[i]] = nil // handed over; the consumer releases it
			case <-m.closed:
				for _, bp := range bps {
					if bp != nil {
						multiReadPool.Put(bp)
					}
				}
				return
			}
		}
	}
}

// readBatchOf reads a batch off w if it can, one datagram if it cannot.
func readBatchOf(w wireConn, bufs [][]byte, out [][]byte, src []int) (int, error) {
	if bw, ok := w.(batchReadWire); ok {
		return bw.readBatch(bufs, out, src)
	}
	n, err := w.Read(bufs[0])
	if err != nil {
		return 0, err
	}
	out[0], src[0] = bufs[0][:n], 0
	return 1, nil
}

func (m *multiWire) Read(p []byte) (int, error) {
	if !m.fanned.Load() {
		m.direct.Lock()
		if !m.fanned.Load() {
			defer m.direct.Unlock()
			return m.paths[0].Load().w.Read(p)
		}
		m.direct.Unlock()
	}
	m.mu.Lock()
	deadline := m.deadline
	m.mu.Unlock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		d := time.Until(deadline)
		if d <= 0 {
			// Still take a datagram that is already waiting, as a socket would.
			select {
			case o := <-m.in:
				n := copy(p, o.pkt)
				o.release()
				return n, nil
			default:
				return 0, os.ErrDeadlineExceeded
			}
		}
		var disarm func()
		timeout, disarm = armTimer(d)
		defer disarm()
	}
	select {
	case o := <-m.in:
		n := copy(p, o.pkt)
		o.release()
		return n, nil
	case err := <-m.failed:
		return 0, err
	case <-timeout:
		return 0, os.ErrDeadlineExceeded
	case <-m.closed:
		return 0, net.ErrClosed
	}
}

// readOwned is Read handing over the datagram's own buffer instead of
// copying it out: the caller releases it when decoded. The deadline
// SetReadDeadline armed applies as it does to Read. With one wire not
// yet fanned out there is no queue to own a buffer from, so the
// datagram is read into a pool buffer directly.
func (m *multiWire) readOwned() ([]byte, *[]byte, error) {
	if !m.fanned.Load() {
		m.direct.Lock()
		if !m.fanned.Load() {
			defer m.direct.Unlock()
			bp := multiReadPool.Get().(*[]byte)
			n, err := m.paths[0].Load().w.Read(*bp)
			if err != nil {
				multiReadPool.Put(bp)
				return nil, nil, err
			}
			return (*bp)[:n], bp, nil
		}
		m.direct.Unlock()
	}
	// A datagram already queued needs no deadline timer armed
	// and disarmed around it: under a download that was a timer
	// pool round trip per packet for a wait that never happens.
	select {
	case o := <-m.in:
		return o.pkt, o.bp, nil
	default:
	}
	m.mu.Lock()
	deadline := m.deadline
	m.mu.Unlock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		d := time.Until(deadline)
		if d <= 0 {
			select {
			case o := <-m.in:
				return o.pkt, o.bp, nil
			default:
				return nil, nil, os.ErrDeadlineExceeded
			}
		}
		var disarm func()
		timeout, disarm = armTimer(d)
		defer disarm()
	}
	select {
	case o := <-m.in:
		return o.pkt, o.bp, nil
	case err := <-m.failed:
		return nil, nil, err
	case <-timeout:
		return nil, nil, os.ErrDeadlineExceeded
	case <-m.closed:
		return nil, nil, net.ErrClosed
	}
}

// Write sends a sealed packet on the wire of the path in its header. Anything
// that is not one -- a handshake -- goes on the first, as does a packet for a
// path that has no wire.
func (m *multiWire) Write(p []byte) (int, error) {
	pw := m.paths[0].Load()
	if len(p) >= 12 && p[0]|p[1]|p[2]|p[3] != 0 {
		if q := int(p[4] & 0x7f); q < len(m.paths) {
			if x := m.paths[q].Load(); x != nil {
				pw = x
			}
		}
	}
	return pw.w.Write(p)
}

func (m *multiWire) SetReadDeadline(t time.Time) error {
	m.mu.Lock()
	m.deadline = t
	m.mu.Unlock()
	if !m.fanned.Load() {
		// One wire, read as itself: the deadline is its own. (If it has just
		// fanned out, fan clears what this sets a moment later or has done.)
		return m.paths[0].Load().w.SetReadDeadline(t)
	}
	return nil
}

func (m *multiWire) Close() error {
	var err error
	m.once.Do(func() {
		m.mu.Lock()
		close(m.closed)
		all := m.all
		m.all = nil
		m.mu.Unlock()
		for _, pw := range all {
			pw.gone.Store(true)
			if cerr := pw.w.Close(); cerr != nil && err == nil {
				err = cerr
			}
		}
	})
	return err
}
