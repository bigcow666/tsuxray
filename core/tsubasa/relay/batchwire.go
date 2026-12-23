// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net"
	"sync"
)

// The client's batch paths: several datagrams in one system call each
// way (sendmmsg/recvmmsg, mmsg_linux.go), where the server has had
// SendBatch since streams began and the client sent and read one
// datagram a call. On a phone that was most of what the tunnel cost:
// every packet crossed into the kernel twice and woke a goroutine
// chain, and at a fifth of packets lost the repairs and reports
// multiply the small packets it is worst for.
//
// What goes on the wire is unchanged: the same datagrams, wrapped the
// same, in the same order on each path, at the stream layer's own
// pacing (a batch is one turn of its loop, as on the server). A wire
// that is not a plain UDP socket (fake-TCP, a chain's channel) sends
// and reads one at a time through the same calls as before.

const (
	clientGsoMaxSegments = 8     // as the server's runs (batch_linux.go)
	clientGsoMaxBytes    = 65000 // a message's payload, under the 64 kB a datagram may be
	clientGsoMinSize     = 1000  // smaller datagrams go alone
	recvBatchMax         = 16    // datagrams one recvmmsg drain takes
)

// batchWire is a wire that can send several sealed packets at once.
// segment allows UDP segmentation offload runs; the caller turns it
// off where the path loses many packets, as the server does.
type batchWire interface {
	writeBatch(pkts [][]byte, segment bool) error
}

// batchReadWire is a wire that can read several datagrams at once: the
// first waits as Read does, the rest are what is already there, never
// waited for. bufs are the caller's buffers (cap maxDatagram+64);
// out[i] is the i-th datagram, a slice of bufs[src[i]], unwrapped in
// place. Datagrams that are not ours are passed over, as Read passes
// them. An error with a count is not returned: what arrived is handed
// over and the error surfaces on the next read.
type batchReadWire interface {
	readBatch(bufs [][]byte, out [][]byte, src []int) (int, error)
}

// batchState is one wire's batch scratch and whether its socket has
// refused segmentation.
type batchState struct {
	mu      sync.Mutex
	scratch mmsgScratch
	noGSO   bool
	noBatch bool // sendmmsg refused outright: ordinary writes from now on
	wires   [][]byte
	bps     []*[]byte
}

// wireBufPool holds wrapped datagrams between WrapInto and the send.
var wireBufPool = sync.Pool{New: func() any { b := make([]byte, 0, maxDatagram+64); return &b }}

// sendWires sends wrapped datagrams on udp in one batch, falling back
// to ordinary writes for a would-block remainder (which then wait as
// they always did) and to unsegmented messages once if segmentation
// is refused.
func (bs *batchState) sendWires(udp *net.UDPConn, wires [][]byte, segment bool) error {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.noBatch {
		for _, w := range wires {
			if _, err := udp.Write(w); err != nil {
				return err
			}
		}
		return nil
	}
	if bs.noGSO {
		segment = false
	}
	sent, err := bs.scratch.sendBatchUDP(udp, wires, segment)
	if err != nil && segment && gsoRefusedErr(err) {
		// Sent again whole unsegmented: what went before the failure
		// arrives twice, which the stream layer drops by number, as
		// the server's batch writer already relies on.
		bs.noGSO = true
		sent, err = bs.scratch.sendBatchUDP(udp, wires, false)
	}
	if err == errBatchWouldBlock {
		for _, w := range wires[sent:] {
			if _, werr := udp.Write(w); werr != nil {
				return werr
			}
		}
		return nil
	}
	if err != nil && sent == 0 {
		// Nothing went and the batch call itself was refused (a
		// kernel without sendmmsg, say): prove it with ordinary
		// writes, and if they work, never batch on this socket again.
		// If they fail too, that error is the real one.
		for _, w := range wires {
			if _, werr := udp.Write(w); werr != nil {
				return werr
			}
		}
		bs.noBatch = true
		return nil
	}
	return err
}

// wrapBatch wraps pkts into pooled buffers and sends them; the buffers
// go back to the pool either way.
func (bs *batchState) wrapBatch(udp *net.UDPConn, pkts [][]byte, segment bool, wrap func(dst, pkt []byte) []byte) error {
	bs.wires = bs.wires[:0]
	bs.bps = bs.bps[:0]
	for _, p := range pkts {
		bp := wireBufPool.Get().(*[]byte)
		*bp = wrap((*bp)[:0], p)
		bs.bps = append(bs.bps, bp)
		bs.wires = append(bs.wires, *bp)
	}
	err := bs.sendWires(udp, bs.wires, segment)
	for _, bp := range bs.bps {
		wireBufPool.Put(bp)
	}
	clear(bs.wires)
	clear(bs.bps)
	bs.wires, bs.bps = bs.wires[:0], bs.bps[:0]
	return err
}

// drainInto recvmmsg-drains what is waiting on udp into bufs[at:],
// unwrapping each in place and compacting the ones that are ours into
// out[from:] with their buffer indices in src[from:]. It returns how
// many were added. Nothing waiting, or only strays, adds none and is
// not an error.
func drainInto(udp *net.UDPConn, bufs [][]byte, at int, out [][]byte, src []int, from int, unwrap func([]byte) ([]byte, error)) int {
	if at >= len(bufs) {
		return 0
	}
	lens := make([]int, len(bufs)-at)
	n, err := recvBatchUDP(udp, bufs[at:], lens)
	if err != nil || n == 0 {
		return 0 // the next ordinary read surfaces a real error
	}
	added := 0
	for i := 0; i < n; i++ {
		inner, derr := unwrap(bufs[at+i][:lens[i]])
		if derr != nil {
			continue // a stray, passed over as Read passes it
		}
		out[from+added] = inner
		src[from+added] = at + i
		added++
	}
	return added
}

// readBatchUDP is the shared shape of a shaped wire's batch read: one
// ordinary read (strays passed over, deadline honoured), then a drain.
func readBatchUDP(c wireConn, bufs [][]byte, out [][]byte, src []int, unwrap func([]byte) ([]byte, error)) (int, error) {
	udp, ok := c.(*net.UDPConn)
	if !ok {
		return 0, errNoBatchWire
	}
	for {
		n, err := udp.Read(bufs[0])
		if err != nil {
			return 0, err
		}
		inner, derr := unwrap(bufs[0][:n])
		if derr != nil {
			continue
		}
		out[0], src[0] = inner, 0
		return 1 + drainInto(udp, bufs, 1, out, src, 1, unwrap), nil
	}
}

var errNoBatchWire = &batchWireError{"relay: not a batch wire"}

type batchWireError struct{ s string }

func (e *batchWireError) Error() string { return e.s }

// ---- plainWire ----

func (w plainWire) writeBatch(pkts [][]byte, segment bool) error {
	udp, ok := w.c.(*net.UDPConn)
	if !ok || w.bs == nil {
		for _, p := range pkts {
			if _, err := w.Write(p); err != nil {
				return err
			}
		}
		return nil
	}
	return w.bs.sendWires(udp, pkts, segment)
}

func (w plainWire) readBatch(bufs [][]byte, out [][]byte, src []int) (int, error) {
	udp, ok := w.c.(*net.UDPConn)
	if !ok {
		n, err := w.Read(bufs[0])
		if err != nil {
			return 0, err
		}
		out[0], src[0] = bufs[0][:n], 0
		return 1, nil
	}
	identity := func(b []byte) ([]byte, error) { return b, nil }
	return readBatchUDP(udp, bufs, out, src, identity)
}

// ---- shapedWire (QUIC look / record segments) ----

func (w *shapedWire) writeBatch(pkts [][]byte, segment bool) error {
	udp, ok := w.c.(*net.UDPConn)
	if !ok || w.bs == nil {
		for _, p := range pkts {
			if _, err := w.Write(p); err != nil {
				return err
			}
		}
		return nil
	}
	return w.bs.wrapBatch(udp, pkts, segment, w.s.WrapInto)
}

func (w *shapedWire) readBatch(bufs [][]byte, out [][]byte, src []int) (int, error) {
	n, err := readBatchUDP(w.c, bufs, out, src, w.s.UnwrapInPlace)
	if err == errNoBatchWire {
		m, rerr := w.Read(bufs[0])
		if rerr != nil {
			return 0, rerr
		}
		out[0], src[0] = bufs[0][:m], 0
		return 1, nil
	}
	return n, err
}

// ---- obfsWire ----

func (w *obfsWire) writeBatch(pkts [][]byte, segment bool) error {
	udp, ok := w.c.(*net.UDPConn)
	if !ok || w.bs == nil {
		for _, p := range pkts {
			if _, err := w.Write(p); err != nil {
				return err
			}
		}
		return nil
	}
	return w.bs.wrapBatch(udp, pkts, segment, w.o.WrapInto)
}

func (w *obfsWire) readBatch(bufs [][]byte, out [][]byte, src []int) (int, error) {
	n, err := readBatchUDP(w.c, bufs, out, src, w.o.UnwrapInPlace)
	if err == errNoBatchWire {
		m, rerr := w.Read(bufs[0])
		if rerr != nil {
			return 0, rerr
		}
		out[0], src[0] = bufs[0][:m], 0
		return 1, nil
	}
	return n, err
}

// ---- multiWire ----

// writeBatch sends sealed packets grouped by the path each header
// names (the rule Write applies one at a time), order within a path
// kept. Paths are parallel flows and reorder against each other
// already; grouping adds nothing the stream layer does not absorb.
func (m *multiWire) writeBatch(pkts [][]byte, segment bool) error {
	byPath := make(map[uint8][][]byte)
	for _, p := range pkts {
		q := uint8(0)
		if len(p) >= 12 && p[0]|p[1]|p[2]|p[3] != 0 {
			if x := p[4] & 0x7f; int(x) < len(m.paths) && m.paths[x].Load() != nil {
				q = x
			}
		}
		byPath[q] = append(byPath[q], p)
	}
	// Path order, not first-seen: deterministic, and path 0's reports
	// and probes are not held behind a bulk path's group.
	for q := uint8(0); int(q) < len(m.paths); q++ {
		g, ok := byPath[q]
		if !ok {
			continue
		}
		pw := m.paths[q].Load()
		if pw == nil {
			pw = m.paths[0].Load()
		}
		if bw, ok := pw.w.(batchWire); ok {
			if err := bw.writeBatch(g, segment); err != nil {
				return err
			}
		} else {
			for _, p := range g {
				if _, err := pw.w.Write(p); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
