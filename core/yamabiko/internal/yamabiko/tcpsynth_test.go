// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/rand"
	"net"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

// ---- fake stream connection ----

type synthFakeConn struct {
	mu         sync.Mutex
	changed    chan struct{}
	readBuf    []byte
	readErr    error
	maxRead    int
	deadline   time.Time
	written    []byte
	writeErr   error
	writeGate  chan struct{}
	closed     bool
	closeWrite bool
}

func newSynthFakeConn() *synthFakeConn {
	return &synthFakeConn{changed: make(chan struct{})}
}

func (c *synthFakeConn) notifyLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *synthFakeConn) feed(data []byte) {
	c.mu.Lock()
	c.readBuf = append(c.readBuf, data...)
	c.notifyLocked()
	c.mu.Unlock()
}

func (c *synthFakeConn) feedErr(err error) {
	c.mu.Lock()
	c.readErr = err
	c.notifyLocked()
	c.mu.Unlock()
}

func (c *synthFakeConn) Read(p []byte) (int, error) {
	for {
		c.mu.Lock()
		if len(c.readBuf) > 0 {
			n := min(len(p), len(c.readBuf))
			if c.maxRead > 0 {
				n = min(n, c.maxRead)
			}
			copy(p, c.readBuf[:n])
			c.readBuf = c.readBuf[n:]
			c.mu.Unlock()
			return n, nil
		}
		if c.readErr != nil {
			err := c.readErr
			c.mu.Unlock()
			return 0, err
		}
		if c.closed {
			c.mu.Unlock()
			return 0, net.ErrClosed
		}
		var timer *time.Timer
		var tick <-chan time.Time
		if !c.deadline.IsZero() {
			wait := time.Until(c.deadline)
			if wait <= 0 {
				c.mu.Unlock()
				return 0, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(wait)
			tick = timer.C
		}
		changed := c.changed
		c.mu.Unlock()
		select {
		case <-changed:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

func (c *synthFakeConn) Write(p []byte) (int, error) {
	if c.writeGate != nil {
		c.mu.Lock()
		changed := c.changed
		closed := c.closed
		c.mu.Unlock()
		if !closed {
			select {
			case <-c.writeGate:
			case <-changed:
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	c.written = append(c.written, p...)
	c.notifyLocked()
	return len(p), nil
}

func (c *synthFakeConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.notifyLocked()
	c.mu.Unlock()
	return nil
}

func (c *synthFakeConn) CloseWrite() error {
	c.mu.Lock()
	c.closeWrite = true
	c.notifyLocked()
	c.mu.Unlock()
	return nil
}

func (c *synthFakeConn) LocalAddr() net.Addr  { return synthTestAddr("local") }
func (c *synthFakeConn) RemoteAddr() net.Addr { return synthTestAddr("remote") }
func (c *synthFakeConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}
func (c *synthFakeConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.deadline = t
	c.notifyLocked()
	c.mu.Unlock()
	return nil
}
func (c *synthFakeConn) SetWriteDeadline(time.Time) error { return nil }

type synthTestAddr string

func (a synthTestAddr) Network() string { return "tcp" }
func (a synthTestAddr) String() string  { return string(a) }

func (c *synthFakeConn) writtenBytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.written...)
}

func (c *synthFakeConn) waitFor(t *testing.T, what string, cond func(*synthFakeConn) bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		ok := cond(c)
		c.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// ---- harness ----

const (
	synthAppISN  = 1000
	synthAppSeq  = synthAppISN + 1 // first data sequence
	synthBigWnd  = 8192            // window field: 8192<<7 = 1MiB scaled
	synthTestMSS = 8960
	synthSegLen  = 8948 // 9000 MTU - IP/TCP headers - timestamp option
)

type synthHarness struct {
	t       *testing.T
	s       *tcpSynth
	mu      sync.Mutex
	outPkts [][]byte
	conns   []*synthFakeConn
	dials   int
	dialFn  func(addr string) (net.Conn, error)
	srcPort uint16
	ts      uint32
}

func newSynthHarness(t *testing.T, tweak func(*synthConfig)) *synthHarness {
	t.Helper()
	h := &synthHarness{t: t, srcPort: 12345, ts: 111}
	out := func(pkt []byte) error {
		h.mu.Lock()
		h.outPkts = append(h.outPkts, append([]byte(nil), pkt...))
		h.mu.Unlock()
		return nil
	}
	dial := func(addr string) (net.Conn, error) {
		h.mu.Lock()
		h.dials++
		fn := h.dialFn
		h.mu.Unlock()
		if fn != nil {
			return fn(addr)
		}
		c := newSynthFakeConn()
		h.mu.Lock()
		h.conns = append(h.conns, c)
		h.mu.Unlock()
		return c, nil
	}
	h.s = newTCPSynth(out, dial)
	cfg := &h.s.cfg
	cfg.delayedAck = 30 * time.Millisecond
	cfg.nagleHold = 5 * time.Millisecond
	cfg.aggWait = 2 * time.Millisecond
	cfg.persistMin = 30 * time.Millisecond
	cfg.persistMax = 60 * time.Millisecond
	cfg.challengeMin = 5 * time.Millisecond
	cfg.timeWait = 300 * time.Millisecond
	cfg.rstTombstone = 300 * time.Millisecond
	cfg.synAckRTO = 40 * time.Millisecond
	cfg.rtoInit = 500 * time.Millisecond
	cfg.rtoMin = 200 * time.Millisecond
	cfg.idleTimeout = 10 * time.Second
	if tweak != nil {
		tweak(cfg)
	}
	t.Cleanup(h.s.closeAll)
	return h
}

func (h *synthHarness) conn() *synthFakeConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.conns) == 0 {
		h.t.Fatal("no stream connection dialed")
	}
	return h.conns[len(h.conns)-1]
}

func (h *synthHarness) dialCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dials
}

func (h *synthHarness) packets() [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([][]byte(nil), h.outPkts...)
}

func (h *synthHarness) clearPackets() {
	h.mu.Lock()
	h.outPkts = nil
	h.mu.Unlock()
}

func (h *synthHarness) waitPackets(n int) [][]byte {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if pkts := h.packets(); len(pkts) >= n {
			return pkts
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for %d packets, have %d", n, len(h.packets()))
	return nil
}

func (h *synthHarness) waitPacketWhere(what string, pred func(*synthOutPkt) bool) *synthOutPkt {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, raw := range h.packets() {
			p := parseSynthOut(h.t, raw)
			if pred(p) {
				return p
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for packet: %s (have %d)", what, len(h.packets()))
	return nil
}

func (h *synthHarness) assertNoPackets(d time.Duration) {
	h.t.Helper()
	time.Sleep(d)
	if n := len(h.packets()); n != 0 {
		h.t.Fatalf("expected no packets, have %d", n)
	}
}

// appPkt builds one application packet. Timestamps increase per packet
// unless the caller supplies its own options.
func (h *synthHarness) appPkt(seq, ack uint32, flags byte, wnd uint16, payload []byte, opts []byte) []byte {
	if opts == nil {
		h.ts++
		opts = synthTSOpt(h.ts, 0)
	}
	return buildSynthAppPkt(h.srcPort, seq, ack, flags, wnd, payload, opts)
}

func buildSynthAppPkt(srcPort uint16, seq, ack uint32, flags byte, wnd uint16, payload, opts []byte) []byte {
	for len(opts)%4 != 0 {
		opts = append(opts, 1)
	}
	tcpLen := 20 + len(opts)
	pkt := make([]byte, 20+tcpLen+len(payload))
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000)
	pkt[8] = 64
	pkt[9] = 6
	copy(pkt[12:16], []byte{10, 9, 0, 2})
	copy(pkt[16:20], []byte{93, 184, 216, 34})
	binary.BigEndian.PutUint16(pkt[10:12], synthChecksum(pkt[:20]))
	tcp := pkt[20:]
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], 443)
	binary.BigEndian.PutUint32(tcp[4:8], seq)
	binary.BigEndian.PutUint32(tcp[8:12], ack)
	tcp[12] = byte(tcpLen/4) << 4
	tcp[13] = flags
	binary.BigEndian.PutUint16(tcp[14:16], wnd)
	copy(tcp[20:], opts)
	copy(tcp[tcpLen:], payload)
	return pkt
}

func synthTSOpt(val, ecr uint32) []byte {
	opts := []byte{8, 10}
	opts = binary.BigEndian.AppendUint32(opts, val)
	opts = binary.BigEndian.AppendUint32(opts, ecr)
	return append(opts, 1, 1)
}

func synthSYNOpts(mss, ws int) []byte {
	opts := []byte{2, 4}
	opts = binary.BigEndian.AppendUint16(opts, uint16(mss))
	opts = append(opts, 4, 2) // SACK permitted
	opts = append(opts, synthTSOpt(111, 0)[:10]...)
	opts = append(opts, 1, 3, 3, byte(ws))
	return opts
}

func (h *synthHarness) synPkt() []byte {
	return buildSynthAppPkt(h.srcPort, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
}

// handshake accepts a SYN and completes it, returning our ISN. The
// capture is cleared so the test sees only what follows.
func (h *synthHarness) handshake(wndField uint16) uint32 {
	h.t.Helper()
	if !h.s.tryAccept(h.synPkt()) {
		h.t.Fatal("SYN refused")
	}
	pkts := h.waitPackets(1)
	synAck := parseSynthOut(h.t, pkts[0])
	if synAck.flags != tcpSYN|tcpACK || synAck.ack != synthAppSeq {
		h.t.Fatalf("bad SYN-ACK flags=%#x ack=%d", synAck.flags, synAck.ack)
	}
	ourISN := synAck.seq
	h.clearPackets()
	ack := h.appPkt(synthAppSeq, ourISN+1, tcpACK, wndField, nil, nil)
	if !h.s.handle(ack) {
		h.t.Fatal("handshake ACK not consumed")
	}
	h.waitState(synthStateEstablished)
	return ourISN
}

func (h *synthHarness) waitState(state int32) {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h.s.mu.Lock()
		for _, f := range h.s.flows {
			if f.state.Load() == state {
				h.s.mu.Unlock()
				return
			}
		}
		h.s.mu.Unlock()
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for flow state %d", state)
}

func (h *synthHarness) waitFlowCount(n int) {
	h.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h.s.flowCount() == n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for %d flows, have %d", n, h.s.flowCount())
}

// ---- outbound packet parsing with independent checksum verification ----

type synthOutPkt struct {
	seq, ack uint32
	flags    byte
	wnd      uint16
	payload  []byte
	mss      int
	hasMSS   bool
	ws       int
	hasWS    bool
	sackOK   bool
	hasTS    bool
	tsval    uint32
	tsecr    uint32
	sacks    [][2]uint32
	ttl      byte
	df       bool
	ipID     uint16
}

func synthTestSum(b []byte) uint32 {
	var sum uint32
	for i := 0; i+1 < len(b); i += 2 {
		sum += uint32(b[i])<<8 | uint32(b[i+1])
	}
	if len(b)%2 == 1 {
		sum += uint32(b[len(b)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return sum
}

func parseSynthOut(t *testing.T, pkt []byte) *synthOutPkt {
	t.Helper()
	if len(pkt) < 40 || pkt[0] != 0x45 || pkt[9] != 6 {
		t.Fatalf("bad outbound packet header % x", pkt[:min(len(pkt), 20)])
	}
	total := int(binary.BigEndian.Uint16(pkt[2:4]))
	if total != len(pkt) {
		t.Fatalf("outbound total length %d != packet %d", total, len(pkt))
	}
	if synthTestSum(pkt[:20]) != 0xffff {
		t.Fatalf("bad IPv4 header checksum")
	}
	tcp := pkt[20:]
	hdrLen := int(tcp[12]>>4) * 4
	if hdrLen < 20 || hdrLen > len(tcp) {
		t.Fatalf("bad outbound TCP header length %d", hdrLen)
	}
	pseudo := make([]byte, 0, 12+len(tcp))
	pseudo = append(pseudo, pkt[12:20]...)
	pseudo = append(pseudo, 0, 6, byte(len(tcp)>>8), byte(len(tcp)))
	pseudo = append(pseudo, tcp...)
	if synthTestSum(pseudo) != 0xffff {
		t.Fatalf("bad TCP checksum")
	}
	p := &synthOutPkt{
		seq:     binary.BigEndian.Uint32(tcp[4:8]),
		ack:     binary.BigEndian.Uint32(tcp[8:12]),
		flags:   tcp[13],
		wnd:     binary.BigEndian.Uint16(tcp[14:16]),
		payload: tcp[hdrLen:],
		ttl:     pkt[8],
		df:      binary.BigEndian.Uint16(pkt[6:8])&0x4000 != 0,
		ipID:    binary.BigEndian.Uint16(pkt[4:6]),
	}
	opts := tcp[20:hdrLen]
	for len(opts) > 0 {
		kind := opts[0]
		if kind == 0 {
			break
		}
		if kind == 1 {
			opts = opts[1:]
			continue
		}
		l := int(opts[1])
		body := opts[2:l]
		switch kind {
		case 2:
			p.mss, p.hasMSS = int(binary.BigEndian.Uint16(body)), true
		case 3:
			p.ws, p.hasWS = int(body[0]), true
		case 4:
			p.sackOK = true
		case 5:
			for b := body; len(b) >= 8; b = b[8:] {
				p.sacks = append(p.sacks, [2]uint32{binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])})
			}
		case 8:
			p.hasTS = true
			p.tsval = binary.BigEndian.Uint32(body)
			p.tsecr = binary.BigEndian.Uint32(body[4:])
		}
		opts = opts[l:]
	}
	return p
}

func synthPattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31 + i>>8)
	}
	return b
}

// ---- tests ----

func TestTCPSynthHandshakeOptions(t *testing.T) {
	h := newSynthHarness(t, nil)
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN refused")
	}
	if !h.s.hasFlow(h.appPkt(synthAppSeq, 0, tcpACK, 8192, nil, nil)) {
		t.Fatal("hasFlow false for accepted flow")
	}
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags != tcpSYN|tcpACK || p.ack != synthAppSeq {
		t.Fatalf("SYN-ACK flags=%#x ack=%d", p.flags, p.ack)
	}
	if !p.hasMSS || p.mss != 8960 || !p.hasWS || p.ws != synthWS || !p.sackOK {
		t.Fatalf("SYN-ACK options mss=%d/%v ws=%d/%v sack=%v", p.mss, p.hasMSS, p.ws, p.hasWS, p.sackOK)
	}
	if !p.hasTS || p.tsecr != 111 {
		t.Fatalf("SYN-ACK timestamp echo %d/%v", p.tsecr, p.hasTS)
	}
	if p.wnd != 65535 || p.ttl != 64 || !p.df {
		t.Fatalf("SYN-ACK wnd=%d ttl=%d df=%v", p.wnd, p.ttl, p.df)
	}
	if h.dialCount() != 1 {
		t.Fatalf("dials=%d", h.dialCount())
	}
}

func TestTCPSynthRefusalsAreSideEffectFree(t *testing.T) {
	mk := func(flags byte, payload, opts []byte) []byte {
		return buildSynthAppPkt(12345, synthAppISN, 0, flags, 65535, payload, opts)
	}
	good := synthSYNOpts(synthTestMSS, 7)
	cases := map[string][]byte{
		"ipv6": func() []byte {
			p := make([]byte, 60)
			p[0] = 0x60
			p[6] = 6
			return p
		}(),
		"ecn":           mk(tcpSYN|tcpECE|tcpCWR, nil, good),
		"urg":           mk(tcpSYN|tcpURG, nil, good),
		"syn-ack":       mk(tcpSYN|tcpACK, nil, good),
		"syn-payload":   mk(tcpSYN, []byte("x"), good),
		"malformed-opt": mk(tcpSYN, nil, []byte{2, 3, 1, 1}),
		"unknown-opt":   mk(tcpSYN, nil, []byte{34, 6, 1, 2, 3, 4}), // Fast Open
		"md5-opt":       mk(tcpSYN, nil, append([]byte{19, 18}, make([]byte, 16)...)),
		"ws-too-big":    mk(tcpSYN, nil, synthSYNOpts(synthTestMSS, 15)),
		"mss-too-small": mk(tcpSYN, nil, synthSYNOpts(100, 7)),
		"sack-in-syn":   mk(tcpSYN, nil, []byte{5, 10, 0, 0, 0, 1, 0, 0, 0, 2, 1, 1}),
		"duplicate-mss": mk(tcpSYN, nil, append(append([]byte{}, good...), 2, 4, 0x05, 0xb4)),
		"fragment": func() []byte {
			p := mk(tcpSYN, nil, good)
			p[6] |= 0x20 // MF
			return p
		}(),
		"ip-options": func() []byte {
			p := mk(tcpSYN, nil, good)
			p[0] = 0x46
			return p
		}(),
		"not-tcp": func() []byte {
			p := mk(tcpSYN, nil, good)
			p[9] = 17
			return p
		}(),
		"truncated": mk(tcpSYN, nil, good)[:30],
	}
	for name, pkt := range cases {
		t.Run(name, func(t *testing.T) {
			h := newSynthHarness(t, nil)
			if h.s.tryAccept(pkt) {
				t.Fatal("unsupported SYN accepted")
			}
			if h.s.hasFlow(pkt) || h.s.flowCount() != 0 || h.dialCount() != 0 {
				t.Fatalf("refusal had side effects: flows=%d dials=%d", h.s.flowCount(), h.dialCount())
			}
			h.assertNoPackets(20 * time.Millisecond)
		})
	}
}

func TestTCPSynthDialFailureResets(t *testing.T) {
	h := newSynthHarness(t, nil)
	h.dialFn = func(string) (net.Conn, error) { return nil, errors.New("refused") }
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN refused")
	}
	// 3856 (3854 timing restored): no SYN-ACK before the dial;
	// the failure reset is the RFC 793 seq-0 form.
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags != tcpRST|tcpACK || p.seq != 0 || p.ack != synthAppSeq {
		t.Fatalf("dial-failure reset flags=%#x seq=%d ack=%d", p.flags, p.seq, p.ack)
	}
	// A retransmitted SYN is answered from the tombstone, not redialed.
	time.Sleep(10 * time.Millisecond)
	h.clearPackets()
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("retransmitted SYN not consumed")
	}
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags&tcpRST == 0 {
		t.Fatalf("expected reset again, flags=%#x", p.flags)
	}
	if h.dialCount() != 1 {
		t.Fatalf("dials=%d, want 1", h.dialCount())
	}
	h.waitFlowCount(0) // tombstone expires
}

func TestTCPSynthSynRetransmitAndCancelWhileDialing(t *testing.T) {
	h := newSynthHarness(t, nil)
	release := make(chan struct{})
	conn := newSynthFakeConn()
	h.dialFn = func(string) (net.Conn, error) {
		<-release
		return conn, nil
	}
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN refused")
	}
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN retransmission not consumed")
	}
	deadline := time.Now().Add(3 * time.Second)
	for h.dialCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if h.dialCount() != 1 {
		t.Fatalf("dials=%d, want 1", h.dialCount())
	}
	// No SYN-ACK while the dial blocks (3854 timing).
	h.assertNoPackets(30 * time.Millisecond)
	// Application resets before the SYN-ACK: cancel the dial.
	rst := h.appPkt(synthAppSeq, 0, tcpRST, 0, nil, nil)
	if !h.s.handle(rst) {
		t.Fatal("RST not consumed")
	}
	close(release)
	conn.waitFor(t, "dialed connection closed after cancel", func(c *synthFakeConn) bool { return c.closed })
	h.assertNoPackets(30 * time.Millisecond)
	h.waitFlowCount(0)
}

// 3856: a dial that never lands resets at dialTimeout in the
// seq-0 form, with no SYN-ACK before it.
func TestTCPSynthDialTimeoutResets(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) {
		c.dialTimeout = 60 * time.Millisecond
	})
	release := make(chan struct{})
	defer close(release)
	h.dialFn = func(string) (net.Conn, error) {
		<-release
		return newSynthFakeConn(), nil
	}
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN refused")
	}
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags != tcpRST|tcpACK || p.seq != 0 || p.ack != synthAppSeq {
		t.Fatalf("dial-timeout reset flags=%#x seq=%d ack=%d", p.flags, p.seq, p.ack)
	}
	h.waitFlowCount(0)
}

// 3856: the first uplink bytes are ACKed at once, PSH or not,
// instead of waiting out the 40ms delayed ACK; later small
// writes keep the delayed-ACK policy.
func TestTCPSynthFirstUplinkAckedAtOnce(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	h.clearPackets()
	// First bytes, no PSH, well under a full segment.
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK, synthBigWnd, []byte("hello"), nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags&tcpACK == 0 || p.ack != synthAppSeq+5 {
		t.Fatalf("first-uplink ACK flags=%#x ack=%d, want ack=%d", p.flags, p.ack, synthAppSeq+5)
	}
	// Second small write: delayed ACK applies again (no packet
	// well inside the 40ms ceiling).
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq+5, ourISN+1, tcpACK, synthBigWnd, []byte("world"), nil))
	h.assertNoPackets(15 * time.Millisecond)
}

func TestTCPSynthSynRetransmitAfterSynAck(t *testing.T) {
	h := newSynthHarness(t, nil)
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN refused")
	}
	first := parseSynthOut(t, h.waitPackets(1)[0])
	h.clearPackets()
	if !h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN retransmission not consumed")
	}
	again := parseSynthOut(t, h.waitPackets(1)[0])
	if again.flags != tcpSYN|tcpACK || again.seq != first.seq {
		t.Fatalf("retransmitted SYN-ACK flags=%#x seq=%d want seq=%d", again.flags, again.seq, first.seq)
	}
	if h.dialCount() != 1 {
		t.Fatalf("dials=%d", h.dialCount())
	}
}

func TestTCPSynthAggregation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mss     int
		maxRead int
	}{
		{"bulk reads", synthTestMSS, 0},
		{"small stream chunks", synthTestMSS, 1000},
		{"mss clamped to tun", 20000, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Generous aggregation timers: this test asserts segment
			// sizes, not scheduling latency under -race load.
			h := newSynthHarness(t, func(c *synthConfig) {
				c.aggWait = 50 * time.Millisecond
				c.nagleHold = 200 * time.Millisecond
			})
			// Handshake with this MSS.
			syn := buildSynthAppPkt(h.srcPort, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(tc.mss, 7))
			if !h.s.tryAccept(syn) {
				t.Fatal("SYN refused")
			}
			synAck := parseSynthOut(t, h.waitPackets(1)[0])
			h.clearPackets()
			h.s.handle(h.appPkt(synthAppSeq, synAck.seq+1, tcpACK, synthBigWnd, nil, nil))
			h.waitState(synthStateEstablished)
			conn := h.conn()
			conn.mu.Lock()
			conn.maxRead = tc.maxRead
			conn.mu.Unlock()

			data := synthPattern(100000)
			conn.feed(data)
			conn.feedErr(io.EOF)
			wantSegs := (len(data) + synthSegLen - 1) / synthSegLen
			// The first/idle chunk is exempt from aggWait, so
			// one small leading segment is allowed; the rest
			// aggregate to full segments while unacked.
			pkts := h.waitPackets(wantSegs)
			for len(pkts) < wantSegs+1 {
				got := 0
				for _, raw := range pkts {
					got += len(parseSynthOut(t, raw).payload)
				}
				if got >= len(data) {
					break
				}
				pkts = h.waitPackets(len(pkts) + 1)
			}
			wantSegs = len(pkts)
			var got []byte
			seq := synAck.seq + 1
			for i, raw := range pkts[:wantSegs] {
				p := parseSynthOut(t, raw)
				if p.seq != seq {
					t.Fatalf("segment %d seq=%d want %d", i, p.seq, seq)
				}
				if i > 0 && i < wantSegs-1 && len(p.payload) != synthSegLen {
					t.Fatalf("segment %d payload=%d want %d", i, len(p.payload), synthSegLen)
				}
				if len(raw) > 9000 {
					t.Fatalf("segment %d packet %d bytes exceeds the 9000 MTU", i, len(raw))
				}
				if p.ack != synthAppSeq {
					t.Fatalf("segment %d ack=%d", i, p.ack)
				}
				got = append(got, p.payload...)
				seq += uint32(len(p.payload))
				if i == wantSegs-1 && p.flags&tcpFIN == 0 {
					t.Fatal("last segment lacks FIN after stream EOF")
				}
			}
			if !bytes.Equal(got, data) {
				t.Fatal("reassembled downstream data differs")
			}
		})
	}
}

func TestTCPSynthNoOptionsSyn(t *testing.T) {
	h := newSynthHarness(t, nil)
	syn := buildSynthAppPkt(h.srcPort, synthAppISN, 0, tcpSYN, 65535, nil, nil)
	if !h.s.tryAccept(syn) {
		t.Fatal("bare SYN refused")
	}
	synAck := parseSynthOut(t, h.waitPackets(1)[0])
	if synAck.hasWS || synAck.hasTS || synAck.sackOK {
		t.Fatal("SYN-ACK negotiated options the application did not offer")
	}
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq, synAck.seq+1, tcpACK, 65535, nil, []byte{}))
	h.waitState(synthStateEstablished)
	conn := h.conn()
	conn.feed(synthPattern(2000))
	conn.feedErr(io.EOF)
	// No MSS offered: the RFC default 536 applies.
	pkts := h.waitPackets(4)
	for i, raw := range pkts[:3] {
		if p := parseSynthOut(t, raw); len(p.payload) != 536 {
			t.Fatalf("segment %d payload=%d want 536", i, len(p.payload))
		}
	}
}

func TestTCPSynthWindowLimit(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(128) // 128<<7 = 16384 window
	conn := h.conn()
	conn.feed(synthPattern(65536))
	pkts := h.waitPackets(2)
	inFlight := 0
	for _, raw := range pkts {
		inFlight += len(parseSynthOut(t, raw).payload)
	}
	if inFlight != 16384 {
		t.Fatalf("in flight=%d want exactly the 16384 window", inFlight)
	}
	time.Sleep(60 * time.Millisecond)
	if n := len(h.packets()); n != 2 {
		t.Fatalf("sent past the window: %d packets", n)
	}
	// Acknowledge the first segment; the window reopens by that much.
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1+synthSegLen, tcpACK, 128, nil, nil))
	pkts = h.waitPackets(3)
	p := parseSynthOut(t, pkts[2])
	if p.seq != ourISN+1+16384 || len(p.payload) != synthSegLen {
		t.Fatalf("after window update seq=%d payload=%d", p.seq, len(p.payload))
	}
}

func TestTCPSynthZeroWindowPersist(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(0)
	conn := h.conn()
	data := synthPattern(100)
	conn.feed(data)
	// Persist probes: one byte, repeated with backoff.
	pkts := h.waitPackets(2)
	for i, raw := range pkts[:2] {
		p := parseSynthOut(t, raw)
		if len(p.payload) != 1 || p.seq != ourISN+1 {
			t.Fatalf("probe %d seq=%d payload=%d", i, p.seq, len(p.payload))
		}
	}
	h.clearPackets()
	// Accept the probe byte and open the window: the rest follows.
	h.s.handle(h.appPkt(synthAppSeq, ourISN+2, tcpACK, synthBigWnd, nil, nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.seq != ourISN+2 || !bytes.Equal(p.payload, data[1:]) {
		t.Fatalf("after zero window seq=%d payload=%d bytes", p.seq, len(p.payload))
	}
}

func TestTCPSynthFastRetransmitWithSack(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	data := synthPattern(5 * synthSegLen)
	conn.feed(data)
	h.waitPackets(5)
	h.clearPackets()
	base := ourISN + 1
	// Segment 0 acknowledged; 1 lost; 2-4 held (SACK). Three
	// duplicate ACKs must retransmit segment 1 only.
	h.s.handle(h.appPkt(synthAppSeq, base+synthSegLen, tcpACK, synthBigWnd, nil, nil))
	sackOpts := []byte{5, 10}
	sackOpts = binary.BigEndian.AppendUint32(sackOpts, base+2*synthSegLen)
	sackOpts = binary.BigEndian.AppendUint32(sackOpts, base+5*synthSegLen)
	for i := 0; i < 3; i++ {
		h.ts++
		opts := append(synthTSOpt(h.ts, 0)[:10], sackOpts...)
		h.s.handle(h.appPkt(synthAppSeq, base+synthSegLen, tcpACK, synthBigWnd, nil, opts))
	}
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.seq != base+synthSegLen {
		t.Fatalf("fast retransmit seq=%d want segment 1 at %d", p.seq, base+synthSegLen)
	}
	if !bytes.Equal(p.payload, data[synthSegLen:2*synthSegLen]) {
		t.Fatal("fast retransmit payload is not segment 1")
	}
	time.Sleep(60 * time.Millisecond)
	if n := len(h.packets()); n != 1 {
		t.Fatalf("SACKed segments were resent: %d packets", n)
	}
}

func TestTCPSynthRTORetransmitAndGiveUp(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) {
		c.rtoInit = 60 * time.Millisecond
		c.rtoMin = 60 * time.Millisecond
		c.rtoMax = 90 * time.Millisecond
		c.maxRTORetx = 3
	})
	ourISN := h.handshake(synthBigWnd)
	h.conn().feed([]byte("x"))
	rst := h.waitPacketWhere("reset after RTO budget", func(p *synthOutPkt) bool {
		return p.flags&tcpRST != 0
	})
	_ = rst
	dataSegs := 0
	for _, raw := range h.packets() {
		p := parseSynthOut(t, raw)
		if len(p.payload) == 1 && p.seq == ourISN+1 {
			dataSegs++
		}
	}
	if dataSegs < 3 {
		t.Fatalf("only %d transmissions before giving up", dataSegs)
	}
	h.waitFlowCount(0)
}

func TestTCPSynthUpstreamReorderDuplicateAndSack(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	a := synthPattern(synthTestMSS)
	b := synthPattern(synthTestMSS)
	for i := range b {
		b[i] ^= 0xff
	}
	// B first: out of order, ACK with a SACK block, nothing written.
	h.s.handle(h.appPkt(synthAppSeq+synthTestMSS, ourISN+1, tcpACK|tcpPSH, synthBigWnd, b, nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq {
		t.Fatalf("out-of-order ACK=%d want %d", p.ack, synthAppSeq)
	}
	if len(p.sacks) != 1 || p.sacks[0] != [2]uint32{synthAppSeq + synthTestMSS, synthAppSeq + 2*synthTestMSS} {
		t.Fatalf("SACK blocks %v", p.sacks)
	}
	if len(conn.writtenBytes()) != 0 {
		t.Fatal("out-of-order data written to stream")
	}
	h.clearPackets()
	// A fills the gap: both written in order, cumulative ACK.
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, a, nil))
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+2*synthTestMSS {
		t.Fatalf("gap-fill ACK=%d", p.ack)
	}
	conn.waitFor(t, "reassembled write", func(c *synthFakeConn) bool { return len(c.written) == 2*synthTestMSS })
	if got := conn.writtenBytes(); !bytes.Equal(got, append(append([]byte{}, a...), b...)) {
		t.Fatal("reassembled upstream data differs")
	}
	// Duplicate A: ACK again, nothing written twice.
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, a, nil))
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+2*synthTestMSS {
		t.Fatalf("duplicate ACK=%d", p.ack)
	}
	time.Sleep(30 * time.Millisecond)
	if len(conn.writtenBytes()) != 2*synthTestMSS {
		t.Fatal("duplicate data written twice")
	}
}

func TestTCPSynthUpstreamWindowCloseAndReopen(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) { c.upCap = 2 * synthTestMSS })
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	conn.mu.Lock()
	conn.writeGate = make(chan struct{})
	conn.mu.Unlock()
	a := synthPattern(synthTestMSS)
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK, synthBigWnd, a, nil))
	// First uplink segment ACKs at once (3856).
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+synthTestMSS {
		t.Fatalf("first-segment ACK ack=%d", p.ack)
	}
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq+synthTestMSS, ourISN+1, tcpACK, synthBigWnd, a, nil))
	// The buffer is full behind the blocked writer, so the
	// advertised window closes to zero.
	p = h.waitPacketWhere("full-buffer ACK", func(q *synthOutPkt) bool {
		return q.ack == synthAppSeq+2*synthTestMSS
	})
	if p.wnd != 0 {
		t.Fatalf("full-buffer ACK ack=%d wnd=%d", p.ack, p.wnd)
	}
	h.clearPackets()
	close(conn.writeGate)
	// Draining reopens the window with an update ACK.
	h.waitPacketWhere("window update", func(p *synthOutPkt) bool {
		return p.flags == tcpACK && p.wnd == uint16(2*synthTestMSS>>synthWS)
	})
}

func TestTCPSynthDelayedAck(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	// First bytes ACK at once (3856); the delayed ACK governs
	// later small writes.
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK, synthBigWnd, []byte("hi"), nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+2 {
		t.Fatalf("first-uplink ACK=%d", p.ack)
	}
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq+2, ourISN+1, tcpACK, synthBigWnd, []byte("yo"), nil))
	time.Sleep(10 * time.Millisecond)
	if n := len(h.packets()); n != 0 {
		t.Fatalf("ACK sent before the delayed-ACK timer (%d packets)", n)
	}
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+4 {
		t.Fatalf("delayed ACK=%d", p.ack)
	}
}

func TestTCPSynthHalfCloseAppFirst(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("request"), nil))
	h.s.handle(h.appPkt(synthAppSeq+7, ourISN+1, tcpACK|tcpFIN, synthBigWnd, nil, nil))
	p := h.waitPacketWhere("FIN ACK", func(p *synthOutPkt) bool { return p.ack == synthAppSeq+8 })
	_ = p
	conn.waitFor(t, "CloseWrite after application FIN", func(c *synthFakeConn) bool { return c.closeWrite })
	if got := string(conn.writtenBytes()); got != "request" {
		t.Fatalf("written %q", got)
	}
	// The response still flows after the half-close, then our FIN.
	h.clearPackets()
	conn.feed([]byte("response"))
	conn.feedErr(io.EOF)
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if string(p.payload) != "response" || p.flags&tcpFIN == 0 || p.ack != synthAppSeq+8 {
		t.Fatalf("response segment payload=%q flags=%#x ack=%d", p.payload, p.flags, p.ack)
	}
	finSeq := p.seq + uint32(len(p.payload))
	h.s.handle(h.appPkt(synthAppSeq+8, finSeq+1, tcpACK, synthBigWnd, nil, nil))
	h.waitState(synthStateTimeWait)
	// A retransmitted FIN in TIME_WAIT is acknowledged again.
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq+7, finSeq+1, tcpACK|tcpFIN, synthBigWnd, nil, nil))
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+8 || p.flags&tcpRST != 0 {
		t.Fatalf("TIME_WAIT FIN answer ack=%d flags=%#x", p.ack, p.flags)
	}
	h.waitFlowCount(0)
}

func TestTCPSynthStreamEOFAndFinRetransmit(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) {
		c.rtoInit = 60 * time.Millisecond
		c.rtoMin = 60 * time.Millisecond
	})
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	conn.feedErr(io.EOF)
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags&tcpFIN == 0 || p.seq != ourISN+1 || len(p.payload) != 0 {
		t.Fatalf("EOF FIN flags=%#x seq=%d payload=%d", p.flags, p.seq, len(p.payload))
	}
	// Unacknowledged FIN retransmits on the RTO.
	h.clearPackets()
	p2 := parseSynthOut(t, h.waitPackets(1)[0])
	if p2.flags&tcpFIN == 0 || p2.seq != p.seq {
		t.Fatalf("FIN retransmit flags=%#x seq=%d", p2.flags, p2.seq)
	}
	// Application FIN plus ACK of ours finishes the close.
	h.s.handle(h.appPkt(synthAppSeq, p.seq+1, tcpACK|tcpFIN, synthBigWnd, nil, nil))
	h.waitState(synthStateTimeWait)
	h.waitFlowCount(0)
}

func TestTCPSynthResetHandling(t *testing.T) {
	t.Run("inexact reset challenges, exact resets", func(t *testing.T) {
		h := newSynthHarness(t, nil)
		ourISN := h.handshake(synthBigWnd)
		conn := h.conn()
		h.s.handle(h.appPkt(synthAppSeq+100, ourISN+1, tcpRST, 0, nil, nil))
		p := parseSynthOut(t, h.waitPackets(1)[0])
		if p.flags&tcpRST != 0 || p.ack != synthAppSeq {
			t.Fatalf("challenge ACK flags=%#x ack=%d", p.flags, p.ack)
		}
		// Flow still alive.
		h.clearPackets()
		conn.feed([]byte("alive"))
		p = parseSynthOut(t, h.waitPackets(1)[0])
		if string(p.payload) != "alive" {
			t.Fatalf("payload %q after challenge", p.payload)
		}
		// Exact reset: stream closed, no reset in reply.
		h.clearPackets()
		h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpRST, 0, nil, nil))
		conn.waitFor(t, "stream closed on exact RST", func(c *synthFakeConn) bool { return c.closed })
		h.assertNoPackets(40 * time.Millisecond)
		h.waitFlowCount(0)
	})
	t.Run("stream error resets", func(t *testing.T) {
		h := newSynthHarness(t, nil)
		h.handshake(synthBigWnd)
		h.conn().feedErr(errors.New("reset by exit"))
		p := parseSynthOut(t, h.waitPackets(1)[0])
		if p.flags&tcpRST == 0 {
			t.Fatalf("stream error flags=%#x, want RST", p.flags)
		}
	})
	t.Run("stream error flushes read bytes first", func(t *testing.T) {
		h := newSynthHarness(t, nil)
		h.handshake(synthBigWnd)
		conn := h.conn()
		conn.feed([]byte("last bytes"))
		conn.feedErr(errors.New("reset by exit"))
		pkts := h.waitPackets(2)
		first := parseSynthOut(t, pkts[0])
		second := parseSynthOut(t, pkts[1])
		if string(first.payload) != "last bytes" || second.flags&tcpRST == 0 {
			t.Fatalf("flush-then-reset: %q flags=%#x then flags=%#x", first.payload, first.flags, second.flags)
		}
	})
	t.Run("upstream write error resets", func(t *testing.T) {
		h := newSynthHarness(t, nil)
		ourISN := h.handshake(synthBigWnd)
		conn := h.conn()
		conn.mu.Lock()
		conn.writeErr = errors.New("stream dead")
		conn.mu.Unlock()
		h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("data"), nil))
		h.waitPacketWhere("reset on write error", func(p *synthOutPkt) bool {
			return p.flags&tcpRST != 0
		})
	})
}

func TestTCPSynthPAWSAndFutureAck(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	// Old timestamp: dropped with a challenge ACK, nothing written.
	old := h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("old!"), synthTSOpt(50, 0))
	h.s.handle(old)
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq {
		t.Fatalf("PAWS challenge ack=%d", p.ack)
	}
	time.Sleep(30 * time.Millisecond)
	if len(conn.writtenBytes()) != 0 {
		t.Fatal("stale-timestamp data written")
	}
	// Fresh timestamp: accepted.
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("new!"), synthTSOpt(500, 0)))
	h.ts = 500
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+4 {
		t.Fatalf("fresh data ACK=%d", p.ack)
	}
	// ACK of unsent data: challenge, flow survives.
	h.clearPackets()
	time.Sleep(10 * time.Millisecond)
	h.s.handle(h.appPkt(synthAppSeq+4, ourISN+1000, tcpACK, synthBigWnd, nil, nil))
	p = parseSynthOut(t, h.waitPackets(1)[0])
	if p.flags&tcpRST != 0 || p.ack != synthAppSeq+4 {
		t.Fatalf("future-ACK challenge flags=%#x ack=%d", p.flags, p.ack)
	}
}

func TestTCPSynthIdleTimeout(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) { c.idleTimeout = 80 * time.Millisecond })
	h.handshake(synthBigWnd)
	h.waitPacketWhere("idle reset", func(p *synthOutPkt) bool { return p.flags&tcpRST != 0 })
	h.waitFlowCount(0)
}

func TestTCPSynthMaxFlowsRefuse(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) { c.maxFlows = 2 })
	for _, port := range []uint16{20001, 20002} {
		h.srcPort = port
		if !h.s.tryAccept(h.synPkt()) {
			t.Fatalf("SYN from %d refused", port)
		}
	}
	h.waitPackets(2)
	time.Sleep(300 * time.Millisecond)
	before := len(h.packets())
	h.srcPort = 20003
	if h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN beyond the flow cap accepted")
	}
	if h.dialCount() != 2 {
		t.Fatalf("dials=%d", h.dialCount())
	}
	time.Sleep(30 * time.Millisecond)
	if n := len(h.packets()); n != before {
		t.Fatalf("refused SYN produced packets: %d total, before %d", n, before)
	}
}

func TestTCPSynthCloseAllNoLeak(t *testing.T) {
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	baseline := runtime.NumGoroutine()
	h := newSynthHarness(t, nil)
	var conns []*synthFakeConn
	for i := 0; i < 5; i++ {
		h.srcPort = uint16(21000 + i)
		h.handshake(synthBigWnd)
		conns = append(conns, h.conn())
	}
	for _, c := range conns {
		c.feed(synthPattern(50000))
	}
	h.waitPackets(5)
	h.s.closeAll()
	if h.s.flowCount() != 0 {
		t.Fatalf("flows=%d after closeAll", h.s.flowCount())
	}
	h.srcPort = 22000
	if h.s.tryAccept(h.synPkt()) {
		t.Fatal("SYN accepted after closeAll")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baseline+2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("goroutines leaked: baseline %d, now %d", baseline, runtime.NumGoroutine())
}

func TestTCPSynthConcurrentFlows(t *testing.T) {
	h := newSynthHarness(t, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		port := uint16(23000 + i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			syn := buildSynthAppPkt(port, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
			if !h.s.tryAccept(syn) {
				t.Errorf("port %d SYN refused", port)
				return
			}
			// Find this flow's SYN-ACK by destination port in raw bytes.
			var ourISN uint32
			deadline := time.Now().Add(3 * time.Second)
			for ourISN == 0 && time.Now().Before(deadline) {
				for _, raw := range h.packets() {
					if binary.BigEndian.Uint16(raw[22:24]) == port {
						ourISN = binary.BigEndian.Uint32(raw[24:28])
					}
				}
				time.Sleep(time.Millisecond)
			}
			if ourISN == 0 {
				t.Errorf("port %d no SYN-ACK", port)
				return
			}
			for j := 0; j < 20; j++ {
				ack := buildSynthAppPkt(port, synthAppSeq, ourISN+1, tcpACK, synthBigWnd, nil, synthTSOpt(uint32(200+j), 0))
				h.s.handle(ack)
				h.s.hasFlow(ack)
			}
		}()
	}
	wg.Wait()
	h.waitFlowCount(8)
	// Every stream pushes data at once.
	h.mu.Lock()
	conns := append([]*synthFakeConn(nil), h.conns...)
	h.mu.Unlock()
	for _, c := range conns {
		c.feed(synthPattern(30000))
	}
	h.waitPackets(8 + 8*4)
}

func TestTCPSynthZeroWindowPersistOutlivesRTO(t *testing.T) {
	h := newSynthHarness(t, func(c *synthConfig) {
		c.rtoInit = 50 * time.Millisecond
		c.rtoMin = 50 * time.Millisecond
		c.rtoMax = 60 * time.Millisecond
		c.maxRTORetx = 2
		c.persistMaxTotal = 5 * time.Second
	})
	ourISN := h.handshake(0)
	h.conn().feed(synthPattern(100))
	// The application answers probes with a still-shut window and does
	// not accept the probe byte. Persist, not the RTO budget, governs:
	// no reset may arrive while probes are answered.
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK, 0, nil, nil))
		time.Sleep(40 * time.Millisecond)
	}
	for _, raw := range h.packets() {
		if p := parseSynthOut(t, raw); p.flags&tcpRST != 0 {
			t.Fatal("reset while zero-window persist was being answered")
		}
	}
	if len(h.packets()) < 3 {
		t.Fatalf("only %d persist probes", len(h.packets()))
	}
	// Opening the window lets the data through.
	h.clearPackets()
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK, synthBigWnd, nil, nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if len(p.payload) != 100 {
		t.Fatalf("payload=%d after window opened", len(p.payload))
	}
}

func TestTCPSynthDataAfterAppFinChallenged(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpFIN, synthBigWnd, nil, nil))
	h.waitPackets(1)
	h.clearPackets()
	time.Sleep(10 * time.Millisecond)
	h.s.handle(h.appPkt(synthAppSeq+1, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("late"), nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+1 {
		t.Fatalf("challenge ack=%d", p.ack)
	}
	time.Sleep(30 * time.Millisecond)
	if len(conn.writtenBytes()) != 0 {
		t.Fatal("data after FIN written to stream")
	}
}

func TestTCPSynthUploadTailSurvivesBothFins(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	conn := h.conn()
	conn.mu.Lock()
	conn.writeGate = make(chan struct{})
	conn.mu.Unlock()
	upload := synthPattern(5000)
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, upload, nil))
	h.s.handle(h.appPkt(synthAppSeq+5000, ourISN+1, tcpACK|tcpFIN, synthBigWnd, nil, nil))
	// Server ends its side at once; our FIN is acknowledged while the
	// upload is still queued behind the blocked writer.
	conn.feedErr(io.EOF)
	fin := h.waitPacketWhere("our FIN", func(p *synthOutPkt) bool { return p.flags&tcpFIN != 0 })
	h.s.handle(h.appPkt(synthAppSeq+5001, fin.seq+1, tcpACK, synthBigWnd, nil, nil))
	time.Sleep(60 * time.Millisecond)
	conn.mu.Lock()
	closed := conn.closed
	conn.mu.Unlock()
	if closed {
		t.Fatal("stream closed with upload still queued")
	}
	close(conn.writeGate)
	conn.waitFor(t, "upload written", func(c *synthFakeConn) bool { return len(c.written) == len(upload) })
	h.waitState(synthStateTimeWait)
}

func TestSynthChecksumFast(t *testing.T) {
	ref := func(parts ...[]byte) uint16 {
		var sum uint32
		for _, part := range parts {
			for len(part) >= 2 {
				sum += uint32(binary.BigEndian.Uint16(part))
				part = part[2:]
			}
			if len(part) == 1 {
				sum += uint32(part[0]) << 8
			}
		}
		for sum>>16 != 0 {
			sum = (sum & 0xffff) + (sum >> 16)
		}
		return ^uint16(sum)
	}
	rng := rand.New(rand.NewSource(1))
	for _, n := range []int{0, 1, 2, 3, 7, 8, 9, 20, 40, 100, 8960, 65535} {
		for trial := 0; trial < 20; trial++ {
			a := make([]byte, n)
			rng.Read(a)
			b := make([]byte, trial%13)
			rng.Read(b)
			if got, want := synthChecksum(b, a), ref(b, a); got != want {
				t.Fatalf("n=%d m=%d got %04x want %04x", n, len(b), got, want)
			}
		}
	}
}

// The pooled read chunk is segmented without copying: a cut inside
// one chunk references it and holds a ref for the segment, the
// pending hold drops when the chunk is exhausted, and a cut across
// a boundary copies and holds nothing. The buffer returns to the
// pool only at the last release.
func TestSynthChunkRefs(t *testing.T) {
	mk := func(s string) *synthChunk {
		buf := synthChunkPool.Get().([]byte)
		copy(buf, s)
		return &synthChunk{buf: buf, data: buf[:len(s)], refs: 1}
	}
	a, b := mk("abcdef"), mk("ghij")
	f := &synthFlow{pending: []*synthChunk{a, b}, pendingLen: 10}
	data, ch := f.takePending(4)
	if string(data) != "abcd" || ch != a || a.refs != 2 {
		t.Fatalf("cut in chunk: %q chunk=%v refs=%d", data, ch == a, a.refs)
	}
	// Across the boundary: copies ef+gh, a's pending hold drops
	// (the segment hold remains), b keeps its pending hold.
	data, ch = f.takePending(4)
	if string(data) != "efgh" || ch != nil || a.refs != 1 || b.refs != 1 {
		t.Fatalf("cut across: %q chunk=%v a.refs=%d b.refs=%d", data, ch, a.refs, b.refs)
	}
	data, ch = f.takePending(2)
	if string(data) != "ij" || ch != b || b.refs != 1 {
		t.Fatalf("last cut: %q chunk=%v b.refs=%d", data, ch == b, b.refs)
	}
	if f.pendingLen != 0 || len(f.pending) != 0 {
		t.Fatalf("pending left: len=%d chunks=%d", f.pendingLen, len(f.pending))
	}
	a.release()
	b.release()
	if a.refs != 0 || b.refs != 0 {
		t.Fatalf("refs after release: a=%d b=%d", a.refs, b.refs)
	}
}

// A repeated release is a no-op, not a second pool return.
func TestSynthChunkReleaseIdempotent(t *testing.T) {
	buf := synthChunkPool.Get().([]byte)
	ch := &synthChunk{buf: buf, data: buf[:1], refs: 1}
	ch.release()
	ch.release()
	ch.release()
	if ch.refs != 0 || ch.buf != nil {
		t.Fatalf("after repeated release: refs=%d buf nil=%v", ch.refs, ch.buf == nil)
	}
	var nilChunk *synthChunk
	nilChunk.release()
}

// PSH data is ACKed at once, not at the delayed-ACK ceiling.
func TestTCPSynthPSHImmediateAck(t *testing.T) {
	h := newSynthHarness(t, nil)
	ourISN := h.handshake(synthBigWnd)
	h.s.handle(h.appPkt(synthAppSeq, ourISN+1, tcpACK|tcpPSH, synthBigWnd, []byte("hi"), nil))
	p := parseSynthOut(t, h.waitPackets(1)[0])
	if p.ack != synthAppSeq+2 {
		t.Fatalf("PSH ACK=%d", p.ack)
	}
}

// SWS sliver + Nagle tail share one hold deadline (<= nagleHold),
// not the old serial 40ms + 10ms.
func TestTCPSynthSharedHoldDeadline(t *testing.T) {
	var out [][]byte
	s := newTCPSynth(func(pkt []byte) error {
		out = append(out, append([]byte(nil), pkt...))
		return nil
	}, func(string) (net.Conn, error) { return newSynthFakeConn(), nil })
	syn, ok := parseSynthPkt(buildSynthAppPkt(12345, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7)), true)
	if !ok {
		t.Fatal("syn parse")
	}
	key, _ := synthKey(buildSynthAppPkt(12345, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7)))
	f := newSynthFlow(s, key, syn)
	now := time.Now()
	f.cfg.now = func() time.Time { return now }
	f.cfg.nagleHold = 10 * time.Millisecond
	f.state.Store(synthStateEstablished)
	f.una, f.sndNxt, f.rcvNxt = 1000, 2000, synthAppSeq
	f.peerWnd = 1500 // allow = una+wnd-sndNxt = 500: a sliver
	f.cwnd = 1 << 20
	f.segs = []*synthSeg{{seq: 1000, data: make([]byte, 1000), sentAt: now}}
	f.pending = []*synthChunk{{data: make([]byte, 900), refs: 1}}
	f.pendingLen = 900
	f.trySend()
	if len(out) != 0 {
		t.Fatalf("held segment sent at once: %d packets", len(out))
	}
	now = now.Add(11 * time.Millisecond) // past nagleHold, well under old 40ms SWS
	f.trySend()
	if len(out) != 1 {
		t.Fatalf("segment still held after shared deadline: %d packets", len(out))
	}
}

// A dial that returns after the flow loop exited has its
// connection closed by the dial goroutine, not leaked.
func TestTCPSynthDialAfterCloseNotLeaked(t *testing.T) {
	release := make(chan net.Conn, 1)
	s := newTCPSynth(func([]byte) error { return nil },
		func(string) (net.Conn, error) { return <-release, nil })
	syn := buildSynthAppPkt(12347, synthAppISN, 0, tcpSYN, 65535, nil, synthSYNOpts(synthTestMSS, 7))
	if !s.tryAccept(syn) {
		t.Fatal("SYN refused")
	}
	s.closeAll()
	conn := newSynthFakeConn()
	release <- conn
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn.mu.Lock()
		closed := conn.closed
		conn.mu.Unlock()
		if closed {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("late dial connection leaked (never closed)")
}
