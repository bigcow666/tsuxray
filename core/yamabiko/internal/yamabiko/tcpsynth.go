// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

// tcpsynth.go is an isolated IPv4 TCP packet synthesizer endpoint: it
// terminates one application's TCP connection itself, in place of the
// gVisor netstack termination, and carries the byte stream over a stream
// connection dialed through the tunnel exit. It exists for packet-rate
// reasons: with a 9000-byte TUN MTU the application advertises an MSS of
// about 8960, and this endpoint aggregates stream bytes into segments of
// that size instead of the much smaller segments the netstack path
// produces, so a 20 Mbps video flow costs hundreds of TUN packets a
// second rather than thousands.
//
// It is deliberately narrow. Only the IPv4 TCP shape it can terminate
// correctly is accepted; anything else is refused at the SYN, before any
// side effect, so the integration layer can fall back to the netstack
// for that flow. Once a flow is accepted this endpoint owns the whole
// application-side TCP state for it: handshake, sequence/acknowledgement
// and window accounting both ways, retransmission with SACK awareness,
// zero-window persist probes, half-close both ways, and reset handling
// with RFC 5961 style challenge ACKs. It never emits packets for a flow
// it has not accepted, and the netstack must never see packets of a flow
// it has accepted.
//
// Inbound checksums are not verified: packets come from the local
// kernel through the TUN, where checksum offload can leave a partial
// checksum in the packet, and a corrupt packet cannot be produced by
// the local stack. Lengths, flags and options are validated strictly.
// Outbound IPv4 and TCP checksums are always computed in full.
//
// Concurrency: each flow has one event-loop goroutine that owns all of
// its TCP state; application packets, stream reads, stream writes and
// timers are events fed to that loop, so segments for a flow are
// emitted in order. The out callback may be called concurrently for
// different flows and must be safe for that (the integration layer's
// TUN writer is). handle/tryAccept never block on a flow: a full event
// queue drops the packet, which TCP retransmission repairs, rather
// than stalling the TUN reader for every other flow.

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	tcpPSH = 0x08
	tcpURG = 0x20
	tcpECE = 0x40
	tcpCWR = 0x80

	// synthMSS is the MSS advertised in the SYN-ACK: the 9000-byte TUN
	// MTU less IPv4 and TCP headers. Downstream segments are at most
	// min(application MSS, synthMSS).
	synthMSS = 8960
	// synthWS is our window scale shift, offered only when the
	// application offered window scaling in its SYN.
	synthWS = 7
)

// synthConfig holds every tunable of the synthesizer. The defaults are
// the production values; tests shrink the durations so timer behaviour
// is exercised in milliseconds instead of seconds. A flow copies the
// config when it is accepted, so changing it afterwards only affects
// new flows.
type synthConfig struct {
	now func() time.Time

	mtu int // TUN MTU; downstream packets never exceed it, options included

	maxFlows   int // accepted flows at once; excess SYNs are refused
	upCap      int // upstream bytes buffered (reassembly + not yet written to the stream)
	downCap    int // downstream bytes buffered (unsent + unacknowledged)
	maxUnacked int // downstream bytes in flight at most, whatever the window says

	rtoInit    time.Duration
	rtoMin     time.Duration // floor: local RTT is tiny but delayed ACK reaches 40ms
	rtoMax     time.Duration // backoff ceiling
	maxRTORetx int           // RTO retransmissions without ACK progress before reset

	persistMin      time.Duration // first zero-window probe delay
	persistMax      time.Duration // probe backoff ceiling
	persistMaxTotal time.Duration // give up on a zero window after this long

	delayedAck time.Duration // upstream delayed ACK ceiling
	nagleHold  time.Duration // longest a small downstream segment waits for company
	aggWait    time.Duration // stream-read aggregation wait for a small first chunk

	dialTimeout  time.Duration
	synAckRTO    time.Duration // first SYN-ACK retransmission delay
	synSentMax   time.Duration // give up waiting for the handshake ACK
	idleTimeout  time.Duration // no application packet and no stream activity
	finWaitIdle  time.Duration // our FIN acked, application FIN never comes, idle
	timeWait     time.Duration // tombstone answering retransmitted FINs
	rstTombstone time.Duration // tombstone answering retransmitted SYNs after a reset
	challengeMin time.Duration // minimum spacing of challenge ACKs per flow
}

func defaultSynthConfig() synthConfig {
	return synthConfig{
		now:             time.Now,
		mtu:             9000,
		maxFlows:        256,
		upCap:           1 << 20,
		downCap:         2 << 20,
		maxUnacked:      2 << 20,
		rtoInit:         time.Second,
		rtoMin:          200 * time.Millisecond,
		rtoMax:          10 * time.Second,
		maxRTORetx:      10,
		persistMin:      300 * time.Millisecond,
		persistMax:      5 * time.Second,
		persistMaxTotal: 2 * time.Minute,
		delayedAck:      40 * time.Millisecond,
		nagleHold:       10 * time.Millisecond,
		aggWait:         2 * time.Millisecond,
		dialTimeout:     30 * time.Second,
		synAckRTO:       time.Second,
		synSentMax:      60 * time.Second,
		idleTimeout:     2 * time.Hour,
		finWaitIdle:     2 * time.Minute,
		timeWait:        5 * time.Second,
		rstTombstone:    5 * time.Second,
		challengeMin:    100 * time.Millisecond,
	}
}

// tcpSynth terminates accepted IPv4 TCP flows and carries them as
// streams. out writes one complete IPv4 packet to the TUN; dial opens
// the stream for a destination "ip:port" (the stream layer's OpenStream
// shape: it may return before the exit has connected, in which case an
// unreachable target surfaces as an error on the first stream read and
// is turned into a reset then).
type tcpSynth struct {
	out func(pkt []byte) error
	// outv, when set, writes header+payload as one TUN packet
	// (writev): the payload is not copied into a fresh packet.
	outv func(hdr, payload []byte) error
	dial func(addr string) (net.Conn, error)
	// Download accounting for the monitor log line at close:
	// segments/bytes actually emitted, so CPU can be read
	// against throughput instead of guessed.
	statSegs, statBytes, statFlows atomic.Uint64
	cfg                            synthConfig

	mu     sync.Mutex
	flows  map[flowKey]*synthFlow
	closed bool
	wg     sync.WaitGroup // flow loops and their stream reader/writer goroutines
}

func newTCPSynth(out func(pkt []byte) error, dial func(addr string) (net.Conn, error)) *tcpSynth {
	return &tcpSynth{out: out, dial: dial, cfg: defaultSynthConfig(), flows: make(map[flowKey]*synthFlow)}
}

// tryAccept decides whether a SYN packet is a shape this endpoint can
// terminate. If it is, the flow is taken over, the stream is dialed
// asynchronously, and true is returned; the SYN-ACK follows a successful
// dial and a reset follows a failed one. (3856 reverts 3855's immediate
// SYN-ACK: it regressed the datapath; 3854 Dialing timing restored.)
// If it is not, false is
// returned with no side effect and no packet emitted, so the caller can
// hand the flow to the netstack instead. A SYN for a flow already owned
// here (a retransmission, or a new incarnation of a tombstoned tuple)
// is consumed and answered by that flow and also returns true: owned
// flows must never leak to the netstack.
func (s *tcpSynth) tryAccept(pkt []byte) bool {
	if s.out == nil || s.dial == nil {
		return false
	}
	key, keyOK := synthKey(pkt)
	p, ok := parseSynthPkt(pkt, true)
	if !ok || !synthSYNValid(p) {
		if keyOK && s.hasFlowKey(key) {
			// Already ours: consume and drop rather than let the
			// netstack see a mid-flow packet it knows nothing of.
			return true
		}
		return false
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	if old := s.flows[key]; old != nil {
		st := old.state.Load()
		if p.seq != old.appISN && (st == synthStateTimeWait || st == synthStateRST) {
			// A new incarnation of a finished tuple: retire the
			// tombstone and accept afresh below.
			delete(s.flows, key)
			old.signalCancel()
		} else {
			s.mu.Unlock()
			old.enqueue(p)
			return true
		}
	}
	if len(s.flows) >= s.cfg.maxFlows {
		s.mu.Unlock()
		return false
	}
	s.statFlows.Add(1)
	f := newSynthFlow(s, key, p)
	s.flows[key] = f
	s.wg.Add(1)
	s.mu.Unlock()
	go f.loop()
	return true
}

// handle feeds a later packet of an accepted flow. It returns true when
// the packet belonged to an owned flow and was consumed (including a
// malformed one, which is dropped), and false for anything else. The
// packet slice is borrowed: what is kept is copied before returning.
func (s *tcpSynth) handle(pkt []byte) bool {
	key, ok := synthKey(pkt)
	if !ok {
		return false
	}
	s.mu.Lock()
	f := s.flows[key]
	s.mu.Unlock()
	if f == nil {
		return false
	}
	if p, ok := parseSynthPkt(pkt, false); ok {
		f.enqueue(p)
	}
	return true
}

// hasFlow reports whether pkt belongs to a flow owned here, for the
// integration layer's routing decision. It only reads the tuple.
func (s *tcpSynth) hasFlow(pkt []byte) bool {
	key, ok := synthKey(pkt)
	return ok && s.hasFlowKey(key)
}

func (s *tcpSynth) hasFlowKey(key flowKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.flows[key]
	return ok
}

func (s *tcpSynth) flowCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.flows)
}

// closeAll ends every flow without resets (the TUN is going away),
// closes the streams, and waits for all flow goroutines to exit. A dial
// still blocked inside the dial callback cannot be interrupted; its
// goroutine closes the connection if the dial ever returns, but
// closeAll does not wait for it. tryAccept refuses new flows afterwards.
func (s *tcpSynth) closeAll() {
	s.mu.Lock()
	s.closed = true
	flows := make([]*synthFlow, 0, len(s.flows))
	for _, f := range s.flows {
		flows = append(flows, f)
	}
	s.flows = make(map[flowKey]*synthFlow)
	s.mu.Unlock()
	for _, f := range flows {
		f.signalCancel()
	}
	s.wg.Wait()
}

// ---- packet parsing ----

// synthPkt is one parsed application packet. payload is a copy owned by
// the packet; the borrowed TUN buffer is never retained.
type synthPkt struct {
	key     flowKey
	seq     uint32
	ack     uint32
	flags   byte
	wnd     uint16
	payload []byte

	mss    int
	hasMSS bool
	ws     int
	hasWS  bool
	sackOK bool
	hasTS  bool
	tsval  uint32
	tsecr  uint32
	sacks  [][2]uint32
}

// synthKey reads just the IPv4 TCP tuple, for routing.
func synthKey(pkt []byte) (flowKey, bool) {
	if len(pkt) < 24 || pkt[0]>>4 != 4 || pkt[9] != 6 {
		return flowKey{}, false
	}
	ihl := int(pkt[0]&0x0f) * 4
	if ihl < 20 || len(pkt) < ihl+4 {
		return flowKey{}, false
	}
	src := netip.AddrFrom4([4]byte(pkt[12:16]))
	dst := netip.AddrFrom4([4]byte(pkt[16:20]))
	sp := binary.BigEndian.Uint16(pkt[ihl : ihl+2])
	dp := binary.BigEndian.Uint16(pkt[ihl+2 : ihl+4])
	return flowKey{src: netip.AddrPortFrom(src, sp), dst: netip.AddrPortFrom(dst, dp)}, true
}

// parseSynthPkt strictly validates an IPv4 TCP packet. syn selects the
// SYN option set; a later packet may carry only timestamp and SACK
// options. Any unknown option, malformed length, fragment, IP option,
// or reserved bit makes the packet invalid: at the SYN that means
// refuse and fall back, later it means drop.
func parseSynthPkt(pkt []byte, syn bool) (*synthPkt, bool) {
	if len(pkt) < 40 || pkt[0] != 0x45 || pkt[9] != 6 {
		return nil, false // IPv4, no IP options, TCP
	}
	total := int(binary.BigEndian.Uint16(pkt[2:4]))
	if total < 40 || total > len(pkt) {
		return nil, false
	}
	if binary.BigEndian.Uint16(pkt[6:8])&0xbfff != 0 {
		return nil, false // MF or fragment offset (DF alone is fine)
	}
	src := netip.AddrFrom4([4]byte(pkt[12:16]))
	dst := netip.AddrFrom4([4]byte(pkt[16:20]))
	if !src.IsValid() || !dst.IsValid() || src.IsUnspecified() || dst.IsUnspecified() ||
		src.IsMulticast() || dst.IsMulticast() || dst == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return nil, false
	}
	tcp := pkt[20:total]
	sp := binary.BigEndian.Uint16(tcp[0:2])
	dp := binary.BigEndian.Uint16(tcp[2:4])
	if sp == 0 || dp == 0 || (src == dst && sp == dp) {
		return nil, false
	}
	hdrLen := int(tcp[12]>>4) * 4
	if hdrLen < 20 || hdrLen > len(tcp) || tcp[12]&0x0f != 0 {
		return nil, false // header length, reserved bits and NS must be clean
	}
	p := &synthPkt{
		key:   flowKey{src: netip.AddrPortFrom(src, sp), dst: netip.AddrPortFrom(dst, dp)},
		seq:   binary.BigEndian.Uint32(tcp[4:8]),
		ack:   binary.BigEndian.Uint32(tcp[8:12]),
		flags: tcp[13],
		wnd:   binary.BigEndian.Uint16(tcp[14:16]),
	}
	if !parseSynthOptions(p, tcp[20:hdrLen], syn) {
		return nil, false
	}
	if len(tcp) > hdrLen {
		p.payload = append([]byte(nil), tcp[hdrLen:]...)
	}
	return p, true
}

func parseSynthOptions(p *synthPkt, opts []byte, syn bool) bool {
	var seen uint16 // option kinds 2..8 as bits; no map alloc per ACK
	for len(opts) > 0 {
		kind := opts[0]
		if kind == 0 { // end of list; the rest is padding
			return true
		}
		if kind == 1 { // NOP
			opts = opts[1:]
			continue
		}
		if len(opts) < 2 {
			return false
		}
		l := int(opts[1])
		if l < 2 || l > len(opts) {
			return false
		}
		body := opts[2:l]
		if kind < 16 {
			if seen&(1<<kind) != 0 {
				return false
			}
			seen |= 1 << kind
		}
		switch kind {
		case 2: // MSS, SYN only
			if !syn || l != 4 {
				return false
			}
			p.mss, p.hasMSS = int(binary.BigEndian.Uint16(body)), true
		case 3: // window scale, SYN only
			if !syn || l != 3 {
				return false
			}
			p.ws, p.hasWS = int(body[0]), true
		case 4: // SACK permitted, SYN only
			if !syn || l != 2 {
				return false
			}
			p.sackOK = true
		case 5: // SACK blocks, never in a SYN
			if syn || l < 10 || (l-2)%8 != 0 {
				return false
			}
			for b := body; len(b) >= 8; b = b[8:] {
				left := binary.BigEndian.Uint32(b[0:4])
				right := binary.BigEndian.Uint32(b[4:8])
				if !seqLT(left, right) {
					return false
				}
				p.sacks = append(p.sacks, [2]uint32{left, right})
			}
			if len(p.sacks) > 4 {
				return false
			}
		case 8: // timestamps
			if l != 10 {
				return false
			}
			p.hasTS = true
			p.tsval = binary.BigEndian.Uint32(body[0:4])
			p.tsecr = binary.BigEndian.Uint32(body[4:8])
		default:
			// Fast Open, MD5, AO, MPTCP, ECN echo, anything unknown:
			// not a shape this endpoint terminates.
			return false
		}
		opts = opts[l:]
	}
	return true
}

// synthSYNValid is the acceptance gate beyond parsing: a bare SYN with
// no payload, no ECN, no urgent, and negotiable parameters in range.
// An MSS above the TUN's is clamped to synthMSS when sending; one
// below 536 is refused rather than honoured with tiny segments.
func synthSYNValid(p *synthPkt) bool {
	if p.flags != tcpSYN || len(p.payload) != 0 {
		return false
	}
	if p.hasMSS && p.mss < 536 {
		return false
	}
	if p.hasWS && p.ws > 14 {
		return false
	}
	return true
}

// Sequence arithmetic in the RFC 793 serial sense.
func seqLT(a, b uint32) bool { return int32(a-b) < 0 }
func seqLE(a, b uint32) bool { return int32(a-b) <= 0 }
func seqGT(a, b uint32) bool { return int32(a-b) > 0 }
func seqGE(a, b uint32) bool { return int32(a-b) >= 0 }
func seqMax(a, b uint32) uint32 {
	if seqGT(a, b) {
		return a
	}
	return b
}
func seqMin(a, b uint32) uint32 {
	if seqLT(a, b) {
		return a
	}
	return b
}

// synthChecksum is the Internet checksum, summed in 64-bit words:
// a full 8960-byte segment is ~1120 iterations instead of ~4480.
func synthChecksum(parts ...[]byte) uint16 {
	var sum uint64
	for _, part := range parts {
		for len(part) >= 8 {
			// Fold each word in 32-bit halves: no overflow, and
			// ones-complement folding preserves the checksum.
			w := binary.BigEndian.Uint64(part)
			sum += (w >> 32) + (w & 0xffffffff)
			if sum>>48 != 0 {
				sum = (sum & 0xffff) + (sum >> 16)
			}
			part = part[8:]
		}
		for len(part) >= 2 {
			sum += uint64(binary.BigEndian.Uint16(part))
			part = part[2:]
		}
		if len(part) == 1 {
			sum += uint64(part[0]) << 8
		}
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func synthRandom32() uint32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return binary.BigEndian.Uint32(b[:])
	}
	return uint32(time.Now().UnixNano())
}

// ---- one flow ----

const (
	synthStateDialing int32 = iota
	synthStateSynSent
	synthStateEstablished
	synthStateTimeWait
	synthStateRST
	synthStateCancelled // application reset while dialing; loop waits out the dial
	synthStateClosed
)

// synthSeg is one unacknowledged downstream segment, retained for
// retransmission. data references the stream chunk it was cut from.
type synthSeg struct {
	seq      uint32
	data     []byte
	chunk    *synthChunk // the pooled chunk data references, if any (a ref is held)
	fin      bool
	sentAt   time.Time
	retx     int
	sacked   bool
	lastRetx time.Time
}

func (g *synthSeg) end() uint32 {
	n := uint32(len(g.data))
	if g.fin {
		n++
	}
	return g.seq + n
}

// synthOOO is one out-of-order upstream interval awaiting its gap.
type synthOOO struct {
	seq  uint32
	data []byte
	fin  bool // a FIN sits at seq+len(data)
}

// synthChunk is one pooled read buffer handed from the reader to
// the loop without copying: the reader reads into it, the loop
// segments pending bytes out of it, and unacknowledged segments
// reference it for retransmission. refs counts the loop's holds
// (the pending remainder, plus one per segment cut from it); at
// zero the buffer returns to the pool. refs is touched only by
// the loop goroutine: the reader creates the chunk with the
// pending hold counted and never touches it after handing it over.
type synthChunk struct {
	buf  []byte // the pooled buffer, whole
	data []byte // the bytes read into it
	refs int
}

var synthChunkPool = sync.Pool{New: func() any { return make([]byte, 64<<10) }}

// release drops one hold. It is idempotent at zero: a repeated
// release neither drives refs negative nor returns the buffer to
// the pool twice (two flows would then share one buffer).
func (ch *synthChunk) release() {
	if ch == nil || ch.refs <= 0 {
		return
	}
	ch.refs--
	if ch.refs == 0 && ch.buf != nil {
		synthChunkPool.Put(ch.buf)
		ch.buf = nil
	}
}

type synthRead struct {
	chunk *synthChunk
	err   error // io.EOF for a clean stream end, anything else a failure
}

type synthUpDone struct {
	n   int
	err error
}

type synthDial struct {
	conn net.Conn
	err  error
}

type synthFlow struct {
	s   *tcpSynth
	key flowKey
	cfg synthConfig

	appISN   uint32 // immutable after creation
	peerMSS  int    // application MSS, clamped to synthMSS
	maxSeg   int    // largest downstream payload that fits the MTU with options
	peerWS   int    // application window shift, 0 when not negotiated
	ourWS    int
	sackOK   bool
	tsOK     bool
	synWnd   uint16
	peerTS   uint32
	dialAddr string

	state atomic.Int32
	// lastFullChunk (unix nano): when the reader last handed over
	// a chunk of at least a segment. aggWait aggregation applies
	// only while bulk data is actually flowing (recent full
	// chunk); a first/idle chunk is interactive data and goes at
	// once instead of waiting out aggWait on every exchange.
	lastFullChunk atomic.Int64
	// downBusy: the loop has downstream bytes pending or
	// unacknowledged (published in afterEvent). Aggregation
	// also applies then: bulk trickle after the first chunk.
	downBusy   atomic.Bool
	events     chan *synthPkt
	cancel     chan struct{}
	cancelOnce sync.Once
	done       chan struct{} // closed when the loop exits

	// Everything below is owned by the loop goroutine.
	conn     net.Conn
	dialCh   chan synthDial
	readCh   chan synthRead
	upJobs   chan [][]byte
	upDoneCh chan synthUpDone

	ourISN     uint32
	una        uint32 // oldest unacknowledged downstream sequence
	sndNxt     uint32
	rcvNxt     uint32 // next upstream sequence expected
	ipID       uint16
	peerWnd    uint32 // application window, scaled, as last accepted
	wndWl1     uint32 // window-update freshness (RFC 793 snd_wl1/wl2)
	wndWl2     uint32
	cwnd       uint32
	ssthresh   uint32
	dupAcks    int
	inRecovery bool
	recoverSeq uint32

	segs           []*synthSeg   // unacknowledged, in sequence order
	unacked        int           // sum of len(segs[i].data), kept incrementally
	pending        []*synthChunk // downstream bytes not yet segmented
	pendingOff     int
	pendingLen     int
	streamEOF      bool
	finSent        bool
	finAcked       bool
	finAckedAt     time.Time
	appFin         bool
	closeWriteDone bool
	rstAfterFlush  bool
	rstFlushBy     time.Time
	readFailed     bool

	ooo       []*synthOOO
	oooBytes  int
	upPending [][]byte // in-order upstream bytes awaiting the writer
	upQueued  int      // upPending plus jobs handed to the writer, not yet written

	ackNeeded     bool
	ackBy         time.Time
	bytesSinceAck int
	fullSinceAck  int
	advRightEdge  uint32 // furthest upstream sequence we have advertised room for
	lastAdv       uint32 // scaled window last advertised

	srtt, rttvar, rto time.Duration
	rtoRetxUna        int // consecutive RTO retransmissions without ACK progress

	dialStart      time.Time
	synSentAt      time.Time
	synAckAt       time.Time
	synAckRTO      time.Duration
	lastActive     time.Time
	holdBy         time.Time // shared Nagle/SWS deferral deadline: total hold <= nagleHold
	persistAt      time.Time
	probeOut       bool // a persist probe byte is outstanding, sequence not yet consumed
	persistBackoff time.Duration
	persistSince   time.Time
	tombBy         time.Time // timeWait / reset tombstone / cancelled expiry
	lastChallenge  time.Time

	tsBase   uint32
	tsStart  time.Time
	tsRecent uint32
}

func newSynthFlow(s *tcpSynth, key flowKey, syn *synthPkt) *synthFlow {
	f := &synthFlow{
		s: s, key: key, cfg: s.cfg,
		appISN: syn.seq, synWnd: syn.wnd, peerTS: syn.tsval,
		dialAddr: key.dst.String(),
		events:   make(chan *synthPkt, 16),
		cancel:   make(chan struct{}),
		done:     make(chan struct{}),
		dialCh:   make(chan synthDial), // unbuffered: see loop's dial goroutine
	}
	f.peerMSS = 536
	if syn.hasMSS {
		f.peerMSS = min(syn.mss, synthMSS)
	}
	if syn.hasWS {
		f.peerWS, f.ourWS = syn.ws, synthWS
	}
	f.sackOK = syn.sackOK
	f.tsOK = syn.hasTS
	// The MSS is a payload ceiling, but the packet must also fit the
	// TUN MTU: with a timestamp option the payload ceiling is
	// mtu-40-12, not the full MSS. Sending MSS-sized payloads with
	// options would emit packets larger than the MTU, which the TUN
	// may refuse outright, stalling the flow on retransmission of a
	// segment that can never be written.
	optBase := 0
	if f.tsOK {
		optBase = 12
	}
	f.maxSeg = min(f.peerMSS, f.cfg.mtu-40-optBase)
	if f.maxSeg < 64 {
		f.maxSeg = 64
	}
	f.tsRecent = syn.tsval
	f.state.Store(synthStateDialing)
	return f
}

func (f *synthFlow) signalCancel() { f.cancelOnce.Do(func() { close(f.cancel) }) }

// enqueue hands a packet to the loop without blocking the caller; a
// full queue drops it and TCP retransmission repairs the loss.
func (f *synthFlow) enqueue(p *synthPkt) {
	select {
	case f.events <- p:
	default:
	}
}

func (f *synthFlow) now() time.Time { return f.cfg.now() }

func (f *synthFlow) loop() {
	defer func() {
		for _, g := range f.segs {
			g.chunk.release()
		}
		for _, ch := range f.pending {
			ch.release()
		}
		f.segs, f.pending = nil, nil
		f.state.Store(synthStateClosed)
		f.s.mu.Lock()
		if f.s.flows[f.key] == f {
			delete(f.s.flows, f.key)
		}
		f.s.mu.Unlock()
		if f.conn != nil {
			f.conn.Close()
		}
		close(f.done)
		f.s.wg.Done()
	}()
	now := f.now()
	f.dialStart, f.lastActive = now, now
	f.rto = f.cfg.rtoInit
	go func() {
		conn, err := f.s.dial(f.dialAddr)
		// done has priority: if the loop already exited, close
		// the late connection here. dialCh is unbuffered, so
		// the send below can only complete into a live loop;
		// with the old buffered channel both cases were ready
		// after exit and the select could pick the send,
		// leaking the connection nobody would ever close.
		select {
		case <-f.done:
			if conn != nil {
				conn.Close()
			}
			return
		default:
		}
		select {
		case f.dialCh <- synthDial{conn, err}:
		case <-f.done:
			if conn != nil {
				conn.Close()
			}
		}
	}()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		var tick <-chan time.Time
		if d, ok := f.nextDeadline(); ok {
			wait := d.Sub(f.now())
			if wait < 0 {
				// Past deadline the last turn could not clear
				// (window shut, deferral held): retry in 10ms,
				// not at once -- a zero wait spun the flow loop.
				// Packets and reads still wake it instantly.
				wait = 10 * time.Millisecond
			}
			timer.Reset(wait)
			tick = timer.C
		}
		var readCh chan synthRead
		if f.readCh != nil && f.pendingLen+f.unackedBytes() < f.cfg.downCap {
			readCh = f.readCh // else backpressure: the reader waits, the stream pauses
		}
		var jobCh chan [][]byte
		var job [][]byte
		if f.upJobs != nil && len(f.upPending) > 0 {
			jobCh, job = f.upJobs, f.nextUpJob()
		}
		alive := true
		select {
		case <-f.cancel:
			alive = false
		case d := <-f.dialCh:
			alive = f.onDial(d)
		case p := <-f.events:
			alive = f.onPkt(p)
		case r := <-readCh:
			alive = f.onRead(r)
		case u := <-f.upDoneCh:
			alive = f.onUpDone(u)
		case jobCh <- job:
			f.upPending = f.upPending[len(job):]
		case <-tick:
			alive = f.onTimer()
		}
		// Events already queued behind the first are taken in the
		// same turn, up to a bound: a download's reader chunks and
		// the application's ACKs arrive in bursts, and a turn a
		// chunk -- timer reset, nextDeadline, afterEvent, trySend
		// over a window that the next ACK was about to open -- was
		// fixed cost per segment. Nothing waits to accumulate:
		// only what is queued at this instant is taken, in the
		// order the select finds it (the order between a read and
		// an ACK was already the select's), and afterEvent then
		// segments the whole of it once. The bound keeps a flood
		// of queued packets from holding the timer and the sends
		// off; what is left wakes the next turn at once.
	drain:
		for n := 0; alive && n < 15; n++ {
			var rCh chan synthRead
			if f.readCh != nil && f.pendingLen+f.unackedBytes() < f.cfg.downCap {
				rCh = f.readCh
			}
			var jCh chan [][]byte
			var j [][]byte
			if f.upJobs != nil && len(f.upPending) > 0 {
				jCh, j = f.upJobs, f.nextUpJob()
			}
			select {
			case <-f.cancel:
				alive = false
			case d := <-f.dialCh:
				alive = f.onDial(d)
			case p := <-f.events:
				alive = f.onPkt(p)
			case r := <-rCh:
				alive = f.onRead(r)
			case u := <-f.upDoneCh:
				alive = f.onUpDone(u)
			case jCh <- j:
				f.upPending = f.upPending[len(j):]
			default:
				break drain
			}
		}
		if tick != nil {
			timer.Stop()
			select {
			case <-timer.C:
			default:
			}
		}
		if !alive {
			return
		}
		f.afterEvent()
	}
}

// afterEvent runs the sends every event may have unblocked.
func (f *synthFlow) afterEvent() {
	f.downBusy.Store(f.pendingLen > 0 || len(f.segs) > 0)
	f.maybeCloseWrite()
	f.trySend()
	if f.ackNeeded && !f.now().Before(f.ackBy) {
		f.sendAck()
	}
	f.updatePersist()
	f.checkFinished()
}

func (f *synthFlow) unackedBytes() int { return f.unacked }

// nextDeadline is the earliest moment the loop must wake on its own.
func (f *synthFlow) nextDeadline() (time.Time, bool) {
	var best time.Time
	consider := func(t time.Time) {
		if !t.IsZero() && (best.IsZero() || t.Before(best)) {
			best = t
		}
	}
	switch f.state.Load() {
	case synthStateDialing:
		consider(f.dialStart.Add(f.cfg.dialTimeout))
	case synthStateCancelled:
		consider(f.tombBy)
	case synthStateTimeWait, synthStateRST:
		consider(f.tombBy)
	default:
		consider(f.lastActive.Add(f.cfg.idleTimeout))
		if f.state.Load() == synthStateSynSent {
			consider(f.synAckAt.Add(f.synAckRTO))
			consider(f.synSentAt.Add(f.cfg.synSentMax))
		}
		if len(f.segs) > 0 && f.peerWnd > 0 {
			// With a shut window the persist probe, not the RTO,
			// governs: the application is alive and answering probes,
			// it is just not reading.
			consider(f.rtoSeg().sentAt.Add(f.rto))
		}
		if f.ackNeeded {
			consider(f.ackBy)
		}
		if !f.holdBy.IsZero() && f.pendingLen > 0 {
			consider(f.holdBy)
		}
		consider(f.persistAt)
		if f.rstAfterFlush {
			consider(f.rstFlushBy)
		}
		if f.finAcked && !f.appFin {
			consider(f.lastActive.Add(f.cfg.finWaitIdle))
		}
	}
	return best, !best.IsZero()
}

func (f *synthFlow) onTimer() bool {
	now := f.now()
	switch f.state.Load() {
	case synthStateDialing:
		if !now.Before(f.dialStart.Add(f.cfg.dialTimeout)) {
			// The dial is stuck: reset the application, leave the
			// routing table, and wait out the dial as a zombie so a
			// late connection is closed, not leaked.
			f.sendRST(0, f.appISN+1)
			f.leaveTable(synthStateCancelled)
			f.tombBy = now.Add(f.cfg.dialTimeout)
		}
		return true
	case synthStateCancelled, synthStateTimeWait, synthStateRST:
		return now.Before(f.tombBy)
	}
	if f.state.Load() == synthStateSynSent {
		if !now.Before(f.synSentAt.Add(f.cfg.synSentMax)) {
			f.sendRST(f.sndNxt, f.rcvNxt)
			f.enterTombstone(synthStateRST)
			return true
		}
		if !now.Before(f.synAckAt.Add(f.synAckRTO)) {
			f.sendSynAck()
			f.synAckRTO = min(f.synAckRTO*2, 8*time.Second)
		}
	}
	if f.rstAfterFlush && !now.Before(f.rstFlushBy) {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return true
	}
	if len(f.segs) > 0 && f.peerWnd > 0 && !now.Before(f.rtoSeg().sentAt.Add(f.rto)) {
		if !f.onRTO(now) {
			return true // reset tombstone entered
		}
	}
	if !f.persistAt.IsZero() && !now.Before(f.persistAt) {
		if !f.onPersist(now) {
			return true
		}
	}
	if f.finAcked && !f.appFin && !now.Before(f.lastActive.Add(f.cfg.finWaitIdle)) {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return true
	}
	if !now.Before(f.lastActive.Add(f.cfg.idleTimeout)) {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return true
	}
	return true
}

// leaveTable removes the flow from routing while its loop lives on.
func (f *synthFlow) leaveTable(state int32) {
	f.state.Store(state)
	f.s.mu.Lock()
	if f.s.flows[f.key] == f {
		delete(f.s.flows, f.key)
	}
	f.s.mu.Unlock()
}

// enterTombstone keeps the tuple routed here briefly after a reset or
// a finished close, answering retransmissions, then the loop exits and
// the tuple is free. The stream is closed at once.
func (f *synthFlow) enterTombstone(state int32) {
	f.state.Store(state)
	if state == synthStateTimeWait {
		f.tombBy = f.now().Add(f.cfg.timeWait)
	} else {
		f.tombBy = f.now().Add(f.cfg.rstTombstone)
	}
	if f.conn != nil {
		f.conn.Close()
		f.conn = nil
	}
	f.readCh, f.upJobs, f.upDoneCh = nil, nil, nil
	for _, g := range f.segs {
		g.chunk.release()
	}
	for _, ch := range f.pending {
		ch.release()
	}
	f.segs, f.pending, f.pendingLen = nil, nil, 0
	f.ooo, f.oooBytes, f.upPending, f.upQueued = nil, 0, nil, 0
	f.ackNeeded = false
	f.persistAt = time.Time{}
	f.probeOut = false
	f.holdBy = time.Time{}
}

func (f *synthFlow) onDial(d synthDial) bool {
	now := f.now()
	if f.state.Load() == synthStateCancelled {
		if d.conn != nil {
			d.conn.Close()
		}
		return false
	}
	if st := f.state.Load(); st == synthStateRST || st == synthStateTimeWait {
		// Kept from 3855, adapted to Dialing timing (3856): if
		// the flow already tombstoned while the dial was in
		// flight, the tombstone stands and the late stream is
		// closed, never resurrected into the flow.
		if d.conn != nil {
			d.conn.Close()
		}
		return true
	}
	if d.err != nil || d.conn == nil {
		if d.conn != nil {
			d.conn.Close()
		}
		// Refused before any SYN-ACK: reset in the RFC 793 form for a
		// SYN, and tombstone so a retransmitted SYN is answered with
		// the same reset instead of a fresh dial.
		f.rcvNxt = f.appISN + 1
		f.sndNxt = 0
		f.sendRST(0, f.appISN+1)
		f.enterTombstone(synthStateRST)
		return true
	}
	f.conn = d.conn
	f.ourISN = synthRandom32()
	f.una, f.sndNxt = f.ourISN, f.ourISN+1
	f.rcvNxt = f.appISN + 1
	f.peerWnd = uint32(f.synWnd) // the SYN window is never scaled
	f.wndWl1, f.wndWl2 = f.appISN, 0
	f.cwnd = uint32(16 * f.maxSeg)
	f.ssthresh = uint32(f.cfg.maxUnacked)
	f.tsBase = synthRandom32()
	f.ipID = uint16(synthRandom32())
	f.tsStart = now
	f.lastActive = now
	f.readCh = make(chan synthRead, 4)
	f.upJobs = make(chan [][]byte, 4)
	f.upDoneCh = make(chan synthUpDone, 4)
	f.s.wg.Add(2)
	go f.reader(f.conn, f.readCh)
	go f.writer(f.conn, f.upJobs, f.upDoneCh)
	f.state.Store(synthStateSynSent)
	f.synSentAt = now
	f.synAckRTO = f.cfg.synAckRTO
	f.sendSynAck()
	return true
}

// reader moves stream bytes to the loop. A chunk smaller than a
// segment waits up to aggWait for company, filling toward one full
// segment, when the connection honours read deadlines -- but only
// while bulk data is flowing (a recent full chunk, or downstream
// bytes already pending/unacknowledged): a first/idle chunk is
// interactive data and is handed over at once, not delayed aggWait
// on every exchange. A full chunk is handed over at once. This,
// with the loop's Nagle hold, is the whole aggregation policy.
func (f *synthFlow) reader(conn net.Conn, readCh chan<- synthRead) {
	defer f.s.wg.Done()
	for {
		// A pooled buffer per chunk, handed to the loop as it
		// stands: copying each chunk out of a reused buffer was
		// the download path's largest allocation. The loop
		// returns it to the pool when the last segment cut
		// from it is acknowledged (synthChunk.refs).
		buf := synthChunkPool.Get().([]byte)
		n, err := conn.Read(buf)
		// Take what is already queued first: during bulk download
		// that fills the segment with no deadline timer at all.
		// Fill the whole pooled buffer with what is already queued,
		// not just one segment: TryRead never waits, so this adds no
		// delay, and a download hands the loop a chunk a buffer
		// instead of a chunk a segment -- fewer reader turns, fewer
		// channel sends, and the 64KiB buffer held for retransmission
		// carries its worth of segments (3250: a chunk a ~9KiB
		// segment, alloc still ~0.9-1.4 bytes a byte delivered).
		if n > 0 && err == nil && n < len(buf) {
			if tr, ok := conn.(interface{ TryRead([]byte) (int, bool) }); ok {
				for n < len(buf) {
					m, got := tr.TryRead(buf[n:])
					n += m
					if !got || m == 0 {
						break
					}
				}
			}
		}
		if n >= f.maxSeg {
			f.lastFullChunk.Store(f.now().UnixNano())
		}
		recentFull := f.now().UnixNano()-f.lastFullChunk.Load() < int64(100*time.Millisecond)
		if n > 0 && err == nil && n < f.maxSeg && f.cfg.aggWait > 0 && (recentFull || f.downBusy.Load()) {
			if derr := conn.SetReadDeadline(f.now().Add(f.cfg.aggWait)); derr == nil {
				for n < f.maxSeg && err == nil {
					var m int
					m, err = conn.Read(buf[n:])
					n += m
					if isSynthTimeout(err) {
						err = nil
						break
					}
				}
				_ = conn.SetReadDeadline(time.Time{})
			}
		}
		if n > 0 || err != nil {
			// Data and the error that followed it travel together, so
			// the loop can piggyback the FIN on the last segment and
			// flush read bytes before a reset.
			ev := synthRead{err: err}
			if n > 0 {
				ev.chunk = &synthChunk{buf: buf, data: buf[:n], refs: 1}
			}
			select {
			case readCh <- ev:
				if n == 0 {
					synthChunkPool.Put(buf)
				}
			case <-f.done:
				synthChunkPool.Put(buf)
				return
			}
		} else {
			synthChunkPool.Put(buf)
		}
		if err != nil {
			return
		}
	}
}

func isSynthTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// writer writes in-order upstream bytes to the stream, one job at a
// time, reporting each job's outcome. A blocked write is what shrinks
// the advertised window to zero.
// nextUpJob is the upstream pieces handed to the writer at once:
// what is already queued, up to a chunk's worth. A job a segment
// was a channel round trip and a stream Write a segment on the
// sending path; nothing waits to accumulate a batch.
func (f *synthFlow) nextUpJob() [][]byte {
	n, k := 0, 0
	for k < len(f.upPending) && n < 64<<10 {
		n += len(f.upPending[k])
		k++
	}
	return f.upPending[:k]
}

func (f *synthFlow) writer(conn net.Conn, jobs <-chan [][]byte, doneCh chan<- synthUpDone) {
	defer f.s.wg.Done()
	for {
		select {
		case <-f.done:
			return
		case job := <-jobs:
			n, err := 0, error(nil)
			for _, piece := range job {
				m, werr := writeAllSynth(conn, piece)
				n += m
				if werr != nil {
					err = werr
					break
				}
			}
			select {
			case doneCh <- synthUpDone{n: n, err: err}:
			case <-f.done:
				return
			}
			if err != nil {
				return
			}
		}
	}
}

func writeAllSynth(conn net.Conn, b []byte) (int, error) {
	total := 0
	for total < len(b) {
		n, err := conn.Write(b[total:])
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func (f *synthFlow) onRead(r synthRead) bool {
	now := f.now()
	if r.chunk != nil && len(r.chunk.data) > 0 {
		f.lastActive = now
		f.pending = append(f.pending, r.chunk)
		f.pendingLen += len(r.chunk.data)
	} else if r.chunk != nil {
		r.chunk.release()
	}
	if r.err != nil {
		if errors.Is(r.err, io.EOF) {
			f.streamEOF = true
			f.lastActive = now
		} else if !f.readFailed {
			f.readFailed = true
			// A stream failure is a reset, but bytes already read
			// are flushed first where the window allows, bounded by
			// a deadline so a shut window cannot hang the reset.
			f.rstAfterFlush = true
			f.rstFlushBy = now.Add(5 * time.Second)
		}
		f.readCh = nil
	}
	return true
}

func (f *synthFlow) onUpDone(u synthUpDone) bool {
	f.upQueued -= u.n
	if f.upQueued < 0 {
		f.upQueued = 0
	}
	if u.err != nil {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return true
	}
	f.lastActive = f.now()
	// Window reopening: tell the application promptly when the window
	// was shut or has grown by a segment, rather than wait for its
	// persist probe.
	if adv := f.advertisedWindow(); adv > f.lastAdv && (f.lastAdv == 0 || adv-f.lastAdv >= uint32(f.maxSeg)) {
		if f.state.Load() == synthStateEstablished {
			f.sendAck()
		}
	}
	return true
}

// maybeCloseWrite propagates the application's FIN to the stream once
// every upstream byte before it has been written. The stream
// connection has CloseWrite; without it the half-close cannot be
// signalled and the stream is simply read to its end, which the idle
// timeout eventually bounds.
func (f *synthFlow) maybeCloseWrite() {
	if !f.appFin || f.closeWriteDone || f.conn == nil {
		return
	}
	if f.upQueued > 0 || len(f.upPending) > 0 {
		return
	}
	f.closeWriteDone = true
	if cw, ok := f.conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

// ---- application packets ----

func (f *synthFlow) onPkt(p *synthPkt) bool {
	now := f.now()
	switch f.state.Load() {
	case synthStateDialing:
		// Only a reset matters before the SYN-ACK: the application
		// gave up. Its sequence is the next it would send.
		if p.flags&tcpRST != 0 && p.seq == f.appISN+1 {
			f.leaveTable(synthStateCancelled)
			f.tombBy = now.Add(f.cfg.dialTimeout)
		}
		return true
	case synthStateCancelled:
		return true
	case synthStateTimeWait:
		if p.flags&tcpRST != 0 && p.seq == f.rcvNxt {
			return false
		}
		if p.flags&(tcpFIN|tcpSYN) != 0 || len(p.payload) > 0 {
			f.sendAck() // retransmitted FIN or data: acknowledge again
		}
		return true
	case synthStateRST:
		if now.Sub(f.lastChallenge) >= f.cfg.challengeMin {
			f.lastChallenge = now
			f.sendRST(f.sndNxt, f.rcvNxt)
		}
		return true
	}

	// synSent or established.
	if p.flags&tcpRST != 0 {
		// RFC 5961: only an exact sequence resets; in-window but
		// inexact earns a challenge ACK, out-of-window silence.
		if p.seq == f.rcvNxt {
			f.enterTombstone(synthStateRST)
			// The application reset us; do not answer, and do not
			// keep answering its retransmissions with resets of our
			// own for long. The tombstone still absorbs the tuple.
			f.tombBy = now.Add(f.cfg.challengeMin)
			return true
		}
		if seqGE(p.seq, f.rcvNxt) && seqLT(p.seq, f.advRightEdge) {
			f.challengeAck(now)
		}
		return true
	}
	if p.flags&tcpSYN != 0 {
		if p.seq == f.appISN {
			if f.state.Load() == synthStateSynSent {
				f.sendSynAck()
				f.synAckRTO = f.cfg.synAckRTO
			} else {
				f.sendAck()
			}
		} else {
			f.challengeAck(now)
		}
		return true
	}
	if f.tsOK {
		// PAWS, simplified: timestamps were negotiated, so a segment
		// without one, or with one older than the newest accepted, is
		// an old duplicate. Challenge and drop it. The boundary: an
		// ACK-only segment retransmitted by the application carries a
		// fresh timestamp from its kernel, so this does not stall
		// window updates.
		if !p.hasTS || int32(p.tsval-f.tsRecent) < 0 {
			f.challengeAck(now)
			return true
		}
	}
	f.lastActive = now
	if p.hasTS && int32(p.tsval-f.tsRecent) > 0 && seqLE(p.seq, f.rcvNxt) {
		f.tsRecent = p.tsval
		f.peerTS = p.tsval
	}

	advanced := false
	if p.flags&tcpACK != 0 {
		if seqGT(p.ack, f.sndNxt) {
			if f.probeOut && p.ack == f.sndNxt+1 && f.pendingLen > 0 {
				// The application accepted the persist probe byte.
				_, probeChunk := f.takePending(1)
				probeChunk.release()
				f.sndNxt = p.ack
				f.probeOut = false
			} else {
				f.challengeAck(now) // acknowledges what was never sent
				return true
			}
		}
		if seqGT(p.ack, f.una) {
			advanced = true
			f.onAckAdvance(p, now)
		}
		// Window update, with RFC 793 freshness so an old duplicate
		// cannot shrink the window.
		prevWnd := f.peerWnd
		wnd := uint32(p.wnd) << f.peerWS
		if seqGT(p.seq, f.wndWl1) ||
			(p.seq == f.wndWl1 && seqGT(p.ack, f.wndWl2)) ||
			(p.seq == f.wndWl1 && p.ack == f.wndWl2 && wnd > f.peerWnd) {
			wasShut := f.peerWnd == 0
			f.peerWnd, f.wndWl1, f.wndWl2 = wnd, p.seq, p.ack
			if wnd > 0 && wasShut && len(f.segs) > 0 {
				f.rtoSeg().sentAt = now // RTO clock restarts as the window opens
			}
			if wnd > 0 {
				f.persistAt, f.persistSince = time.Time{}, time.Time{}
				f.persistBackoff = 0
				f.probeOut = false
			}
		}
		if f.sackOK && len(p.sacks) > 0 {
			f.onSack(p)
		}
		if !advanced && p.ack == f.una && len(p.payload) == 0 && p.flags&tcpFIN == 0 &&
			f.peerWnd == prevWnd && f.peerWnd > 0 && len(f.segs) > 0 && f.state.Load() == synthStateEstablished {
			f.onDupAck(p, now)
		}
	}
	if f.state.Load() != synthStateEstablished {
		return true // data before the handshake ACK is dropped; it is retransmitted
	}
	if len(p.payload) > 0 || p.flags&tcpFIN != 0 {
		f.onData(p, now)
	}
	f.checkFinished()
	return true
}

func (f *synthFlow) challengeAck(now time.Time) {
	if now.Sub(f.lastChallenge) < f.cfg.challengeMin {
		return
	}
	f.lastChallenge = now
	if f.state.Load() == synthStateSynSent {
		f.sendSynAck()
	} else {
		f.sendAck()
	}
}

// onAckAdvance retires acknowledged segments, samples the RTT from a
// segment acknowledged on its first transmission (Karn), and grows the
// congestion window. The window that matters on a local TUN is the
// application's; cwnd only keeps a burst from overrunning the TUN
// queue and turning into drops.
func (f *synthFlow) onAckAdvance(p *synthPkt, now time.Time) {
	acked := uint32(0)
	var sample time.Duration
	for len(f.segs) > 0 && seqLE(f.segs[0].end(), p.ack) {
		g := f.segs[0]
		f.segs[0] = nil
		f.segs = f.segs[1:]
		g.chunk.release()
		f.unacked -= len(g.data)
		acked += uint32(len(g.data))
		if g.fin && !f.finAcked {
			f.finAcked, f.finAckedAt = true, now
		}
		if g.retx == 0 {
			sample = now.Sub(g.sentAt)
		}
	}
	if f.una == f.ourISN && seqGE(p.ack, f.ourISN+1) && f.state.Load() == synthStateSynSent {
		f.state.Store(synthStateEstablished)
		if sample == 0 {
			sample = now.Sub(f.synAckAt)
		}
	}
	if len(f.segs) == 0 && cap(f.segs) > 64 {
		f.segs = nil // release the grown array, not just its length
	}
	f.una = p.ack
	f.dupAcks = 0
	f.rtoRetxUna = 0
	if f.inRecovery && seqGE(p.ack, f.recoverSeq) {
		f.inRecovery = false
	}
	if sample > 0 {
		f.sampleRTT(sample)
	}
	if acked > 0 {
		if f.cwnd < f.ssthresh {
			f.cwnd += acked // slow start
		} else if f.cwnd > 0 {
			f.cwnd += uint32(f.maxSeg) * acked / f.cwnd // congestion avoidance
		}
		if max := uint32(f.cfg.maxUnacked); f.cwnd > max {
			f.cwnd = max
		}
	}
}

func (f *synthFlow) sampleRTT(sample time.Duration) {
	if f.srtt == 0 {
		f.srtt, f.rttvar = sample, sample/2
	} else {
		diff := f.srtt - sample
		if diff < 0 {
			diff = -diff
		}
		f.rttvar = (3*f.rttvar + diff) / 4
		f.srtt = (7*f.srtt + sample) / 8
	}
	f.rto = f.srtt + 4*f.rttvar
	if f.rto < f.cfg.rtoMin {
		f.rto = f.cfg.rtoMin
	}
	if f.rto > f.cfg.rtoMax {
		f.rto = f.cfg.rtoMax
	}
}

func (f *synthFlow) onSack(p *synthPkt) {
	for _, blk := range p.sacks {
		left, right := blk[0], blk[1]
		if seqLT(left, f.una) {
			left = f.una
		}
		if seqGT(right, f.sndNxt) {
			right = f.sndNxt
		}
		if !seqLT(left, right) {
			continue
		}
		for _, g := range f.segs {
			if seqGE(g.seq, left) && seqLE(g.end(), right) {
				g.sacked = true
			}
		}
	}
}

// onDupAck counts duplicate ACKs and fast-retransmits on the third,
// choosing the earliest segment not known SACKed, so bytes the
// application already holds are not sent again. Further duplicate ACKs
// carrying SACK repair one more hole each, throttled per segment.
func (f *synthFlow) onDupAck(p *synthPkt, now time.Time) {
	f.dupAcks++
	if f.dupAcks < 3 {
		return
	}
	var hole *synthSeg
	for _, g := range f.segs {
		if !g.sacked {
			hole = g
			break
		}
	}
	if hole == nil {
		return
	}
	if f.dupAcks == 3 {
		f.ssthresh = max(f.cwnd/2, uint32(2*f.maxSeg))
		f.cwnd = f.ssthresh
		f.inRecovery = true
		f.recoverSeq = f.sndNxt
	} else if now.Sub(hole.lastRetx) < max(50*time.Millisecond, f.rto/4) && hole.retx > 0 {
		return
	}
	f.retransmit(hole, now)
}

func (f *synthFlow) retransmit(g *synthSeg, now time.Time) {
	flags := byte(tcpACK)
	if len(g.data) > 0 && g.end() == f.sndNxt {
		flags |= tcpPSH
	}
	if g.fin {
		flags |= tcpFIN
	}
	f.emit(flags, g.seq, g.data)
	g.sentAt, g.lastRetx = now, now
	g.retx++
}

// onRTO retransmits the oldest unacknowledged segment with backoff.
// It returns false when the retransmission budget is spent and the
// flow has been reset instead of hanging forever.
// rtoSeg is the segment the RTO clock runs on: the oldest one SACK
// does not already cover.
func (f *synthFlow) rtoSeg() *synthSeg {
	for _, seg := range f.segs {
		if !seg.sacked {
			return seg
		}
	}
	return f.segs[0]
}

func (f *synthFlow) onRTO(now time.Time) bool {
	g := f.rtoSeg() // never resend what SACK says the application holds
	f.rtoRetxUna++
	if f.rtoRetxUna > f.cfg.maxRTORetx || g.retx > 20 {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return false
	}
	f.ssthresh = max(f.cwnd/2, uint32(2*f.maxSeg))
	f.cwnd = uint32(f.maxSeg)
	f.dupAcks = 0
	f.retransmit(g, now)
	f.rto = min(f.rto*2, f.cfg.rtoMax)
	return true
}

// updatePersist arms the zero-window probe timer when the application
// window is shut and there is anything to send or confirm.
func (f *synthFlow) updatePersist() {
	if f.state.Load() != synthStateEstablished || f.peerWnd > 0 ||
		(f.pendingLen == 0 && !f.finPending() && len(f.segs) == 0) {
		return
	}
	now := f.now()
	if f.persistSince.IsZero() {
		f.persistSince = now
		f.persistBackoff = f.cfg.persistMin
		f.persistAt = now.Add(f.persistBackoff)
	}
}

func (f *synthFlow) finPending() bool { return f.streamEOF && !f.finSent }

func (f *synthFlow) onPersist(now time.Time) bool {
	if f.peerWnd > 0 {
		f.persistAt, f.persistSince, f.persistBackoff = time.Time{}, time.Time{}, 0
		return true
	}
	if now.Sub(f.persistSince) > f.cfg.persistMaxTotal {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
		return false
	}
	switch {
	case len(f.segs) > 0:
		// Re-send one already-sent byte: the application discards it
		// and answers with its current window.
		g := f.segs[0]
		if len(g.data) > 0 {
			f.emit(tcpACK, g.seq, g.data[:1])
		} else {
			f.emit(tcpACK|tcpFIN, g.seq, nil)
		}
		g.sentAt = now // the probe also restarts the RTO clock for it
	case f.pendingLen > 0:
		// Nothing in flight: peek one new byte as a probe without
		// consuming its sequence. If the application drops it, the
		// byte is still first in line when the window opens; if it
		// accepts it, its ACK consumes the byte (onPkt).
		f.probeOut = true
		f.emit(tcpACK|tcpPSH, f.sndNxt, f.pending[0].data[f.pendingOff:f.pendingOff+1])
	case f.finPending():
		g := &synthSeg{seq: f.sndNxt, fin: true, sentAt: now}
		f.segs = append(f.segs, g)
		f.sndNxt++
		f.finSent = true
		f.emit(tcpACK|tcpFIN, g.seq, nil)
	default:
		f.persistAt = time.Time{}
		return true
	}
	f.persistBackoff = min(f.persistBackoff*2, f.cfg.persistMax)
	f.persistAt = now.Add(f.persistBackoff)
	return true
}

// onData accepts upstream data and FIN within the advertised window,
// reassembles out-of-order intervals, queues in-order bytes for the
// stream writer, and applies the ACK policy: immediate for FIN,
// out-of-order, duplicate, gap-filling, and every two full segments;
// otherwise delayed at most cfg.delayedAck. ACKs also ride downstream
// data segments whenever one is sent.
func (f *synthFlow) onData(p *synthPkt, now time.Time) {
	if p.flags&tcpURG != 0 {
		// Urgent data is not terminated here; drop the segment and
		// acknowledge what we hold rather than guess at its meaning.
		f.sendAck()
		return
	}
	seq, data := p.seq, p.payload
	fin := p.flags&tcpFIN != 0
	if f.appFin && len(data) > 0 && seqGE(seq+uint32(len(data)), f.rcvNxt) {
		f.challengeAck(now) // data beyond the application's own FIN
		return
	}
	end := seq + uint32(len(data))
	if fin {
		end++
	}
	if seqLE(end, f.rcvNxt) {
		f.sendAck() // wholly duplicate, including a retransmitted FIN
		return
	}
	if seqLT(seq, f.rcvNxt) { // trim the already-held head
		trim := int(f.rcvNxt - seq)
		if trim >= len(data) {
			data, seq = nil, f.rcvNxt
		} else {
			data, seq = data[trim:], f.rcvNxt
		}
	}
	if seqGT(seq+uint32(len(data)), f.advRightEdge) {
		if seqGE(seq, f.advRightEdge) {
			f.sendAck() // wholly beyond the advertised window
			return
		}
		data = data[:int(f.advRightEdge-seq)]
		fin = false // a FIN beyond the window is not accepted yet
	}
	if fin && seq+uint32(len(data)) > f.advRightEdge {
		fin = false
	}
	if len(data) == 0 && !fin {
		f.sendAck()
		return
	}
	outOfOrder := seqGT(seq, f.rcvNxt)
	hadOOO := len(f.ooo) > 0
	firstUp := f.rcvNxt == f.appISN+1 // no upstream byte accepted yet
	if !f.insertOOO(seq, data, fin) {
		f.sendAck() // reassembly table full; the application retransmits
		return
	}
	delivered := f.drainOOO()
	switch {
	case firstUp && delivered > 0:
		// First uplink bytes (3856): ACK at once, PSH or not.
		// The delayed-ACK wait here held the application's
		// Nagle/second write (and its request pipeline) for up
		// to 40ms on every new connection's first exchange.
		f.sendAck()
	case p.flags&tcpPSH != 0 && delivered > 0:
		f.sendAck() // PSH: the application is waiting on this data's ACK
	case f.appFin && fin:
		f.sendAck()
	case outOfOrder || (hadOOO && delivered > 0):
		f.sendAck()
	case delivered > 0:
		f.bytesSinceAck += delivered
		// A full segment is the application's MSS, not the TUN's
		// 8960: counted against synthMSS, an ordinary 1460-byte
		// sender never made two full segments, so every ACK waited
		// the 40ms delayed-ACK ceiling and the application's Nagle
		// held each small write behind it -- sending crawled a
		// chunk a delayed ACK (li: sending slow, 2026-12-24).
		if len(p.payload) >= f.peerMSS-12 {
			f.fullSinceAck++
		}
		if f.fullSinceAck >= 2 || f.bytesSinceAck >= 2*(f.peerMSS-12) {
			f.sendAck()
		} else if !f.ackNeeded {
			f.ackNeeded = true
			f.ackBy = now.Add(f.cfg.delayedAck)
		}
	default:
		f.sendAck()
	}
}

// insertOOO adds one interval, trimming overlaps with intervals already
// held so duplicates never double-count against the buffer cap. It
// reports false when the interval table is full.
func (f *synthFlow) insertOOO(seq uint32, data []byte, fin bool) bool {
	type piece struct {
		seq  uint32
		data []byte
		fin  bool
	}
	pieces := []piece{{seq, data, fin}}
	for _, held := range f.ooo {
		heldEnd := held.seq + uint32(len(held.data))
		var next []piece
		for _, pc := range pieces {
			pcEnd := pc.seq + uint32(len(pc.data))
			if seqLE(pcEnd, held.seq) || seqGE(pc.seq, heldEnd) {
				next = append(next, pc)
				continue
			}
			if seqLT(pc.seq, held.seq) {
				next = append(next, piece{pc.seq, pc.data[:int(held.seq-pc.seq)], false})
			}
			if seqGT(pcEnd, heldEnd) {
				next = append(next, piece{heldEnd, pc.data[int(heldEnd-pc.seq):], pc.fin})
			} else if pc.fin && pcEnd == heldEnd && !held.fin {
				// The FIN is new even though its data is held.
				next = append(next, piece{pcEnd, nil, true})
			}
		}
		pieces = next
		if len(pieces) == 0 {
			return true // wholly duplicate of held intervals
		}
	}
	if len(f.ooo)+len(pieces) > 1024 {
		return false
	}
	for _, pc := range pieces {
		f.ooo = append(f.ooo, &synthOOO{seq: pc.seq, data: pc.data, fin: pc.fin})
		f.oooBytes += len(pc.data)
	}
	// Keep intervals in sequence order; counts are small.
	for i := 1; i < len(f.ooo); i++ {
		for j := i; j > 0 && seqLT(f.ooo[j].seq, f.ooo[j-1].seq); j-- {
			f.ooo[j], f.ooo[j-1] = f.ooo[j-1], f.ooo[j]
		}
	}
	return true
}

// drainOOO moves every contiguous interval into the writer queue and
// consumes a contiguous FIN, returning bytes delivered.
func (f *synthFlow) drainOOO() int {
	delivered := 0
	for len(f.ooo) > 0 && f.ooo[0].seq == f.rcvNxt {
		head := f.ooo[0]
		f.ooo = f.ooo[1:]
		f.oooBytes -= len(head.data)
		if len(head.data) > 0 {
			f.upPending = append(f.upPending, head.data)
			f.upQueued += len(head.data)
			f.rcvNxt += uint32(len(head.data))
			delivered += len(head.data)
		}
		if head.fin {
			f.rcvNxt++
			f.appFin = true
		}
	}
	return delivered
}

// checkFinished enters TIME_WAIT once both FINs are settled: the
// application's consumed and acknowledged, ours acknowledged.
func (f *synthFlow) checkFinished() {
	// Both FINs settled and every upstream byte written: only then
	// may the stream close, or an upload tail still queued behind a
	// slow writer would be lost.
	if f.state.Load() == synthStateEstablished && f.appFin && f.finAcked &&
		f.upQueued == 0 && len(f.upPending) == 0 {
		f.enterTombstone(synthStateTimeWait)
	}
}

// ---- sending ----

func (f *synthFlow) bufferedUp() int { return f.oooBytes + f.upQueued }

// advertisedWindow is the upstream window in scaled bytes, bound to
// free buffer: full buffer advertises zero, draining reopens it. It
// never shrinks the advertised right edge.
func (f *synthFlow) advertisedWindow() uint32 {
	avail := f.cfg.upCap - f.bufferedUp()
	if avail < 0 {
		avail = 0
	}
	adv := uint32(avail)
	if maxAdv := uint32(65535) << f.ourWS; adv > maxAdv {
		adv = maxAdv
	}
	if seqLT(f.rcvNxt+adv, f.advRightEdge) {
		adv = f.advRightEdge - f.rcvNxt
	}
	return adv
}

func (f *synthFlow) windowField() uint16 {
	field := f.advertisedWindow() >> f.ourWS
	if field > 65535 {
		field = 65535
	}
	return uint16(field)
}

// trySend segments pending stream bytes into the application window
// and congestion window, whichever is smaller, in maxSeg pieces. Two
// deferrals keep segment counts down without stalling interactive
// traffic: Nagle holds a small tail while earlier data is
// unacknowledged, for at most nagleHold; silly-window avoidance holds
// a window-limited sliver hoping the window opens by a segment; both
// share one holdBy deadline (total <= nagleHold, not serial 40+10ms),
// hoping the window opens by
// a segment. A pending FIN or reset flushes immediately.
func (f *synthFlow) trySend() {
	if f.state.Load() != synthStateEstablished {
		return
	}
	if f.pendingLen == 0 {
		f.holdBy = time.Time{}
		if !f.finPending() && !f.rstAfterFlush {
			return // nothing to segment, no FIN/reset owed: skip the clock
		}
	}
	now := f.now()
	for f.pendingLen > 0 {
		allow := int64(f.una) + int64(min(f.peerWnd, f.cwnd, uint32(f.cfg.maxUnacked))) - int64(f.sndNxt)
		if allow <= 0 {
			f.holdBy = time.Time{}
			break
		}
		segCap := min(f.maxSeg, f.cfg.mtu-40-f.ackOptionsLen())
		segLen := min(segCap, f.pendingLen, int(allow))
		flush := f.finPending() || f.rstAfterFlush
		// Silly-window sliver and Nagle small tail share ONE
		// hold deadline of nagleHold (10ms): the old serial
		// 40ms SWS then 10ms Nagle held interactive tails
		// 50ms. Whichever deferral starts first sets the
		// deadline; the other does not extend it.
		sws := segLen < segCap && segLen < f.pendingLen && segLen < 4096
		nagle := f.pendingLen < segCap && f.cfg.nagleHold > 0
		if !flush && len(f.segs) > 0 && (sws || nagle) {
			if f.holdBy.IsZero() {
				f.holdBy = now.Add(f.cfg.nagleHold)
			}
			if now.Before(f.holdBy) {
				break
			}
		}
		f.holdBy = time.Time{}
		last := segLen == f.pendingLen
		data, chunk := f.takePending(segLen)
		g := &synthSeg{seq: f.sndNxt, data: data, chunk: chunk, sentAt: now}
		flags := byte(tcpACK)
		if last {
			flags |= tcpPSH
			if f.finPending() && allow > int64(segLen) {
				flags |= tcpFIN
				g.fin = true
				f.finSent = true
			}
		}
		f.segs = append(f.segs, g)
		f.unacked += segLen
		f.sndNxt += uint32(segLen)
		if g.fin {
			f.sndNxt++
		}
		f.emit(flags, g.seq, data)
		if f.pendingLen == 0 || f.pendingLen >= f.maxSeg {
			f.holdBy = time.Time{}
		}
	}
	if f.pendingLen == 0 && f.finPending() {
		allow := int64(f.una) + int64(min(f.peerWnd, f.cwnd, uint32(f.cfg.maxUnacked))) - int64(f.sndNxt)
		if allow > 0 {
			g := &synthSeg{seq: f.sndNxt, fin: true, sentAt: now}
			f.segs = append(f.segs, g)
			f.sndNxt++
			f.finSent = true
			f.emit(tcpACK|tcpFIN, g.seq, nil)
		}
		// A shut window leaves the FIN to the persist probe.
	}
	if f.rstAfterFlush && f.pendingLen == 0 {
		f.sendRST(f.sndNxt, f.rcvNxt)
		f.enterTombstone(synthStateRST)
	}
}

// takePending cuts n bytes from the pending chunks, referencing a
// chunk directly when it covers the cut and copying only across a
// chunk boundary. The returned chunk, when non-nil, is the pooled
// chunk the bytes reference, with a hold counted for the caller
// (a segment, released when it is acknowledged); a copy across a
// boundary references no chunk.
func (f *synthFlow) takePending(n int) ([]byte, *synthChunk) {
	head := f.pending[0].data[f.pendingOff:]
	if len(head) >= n {
		ch := f.pending[0]
		data := head[:n]
		ch.refs++ // the caller's hold, taken before the pending one drops
		f.pendingOff += n
		if f.pendingOff == len(ch.data) {
			f.pending, f.pendingOff = f.pending[1:], 0
			ch.release() // the pending hold
		}
		f.pendingLen -= n
		return data, ch
	}
	data := make([]byte, 0, n)
	for len(data) < n {
		ch := f.pending[0]
		head = ch.data[f.pendingOff:]
		take := min(len(head), n-len(data))
		data = append(data, head[:take]...)
		f.pendingOff += take
		if f.pendingOff == len(ch.data) {
			f.pending, f.pendingOff = f.pending[1:], 0
			ch.release() // copied out: the pending hold was the last
		}
	}
	f.pendingLen -= n
	return data, nil
}

func (f *synthFlow) sendAck() {
	if f.state.Load() == synthStateSynSent {
		// sendSynAck goes by emitRaw, which does not clear the
		// delayed-ACK debt emit clears; left set, ackBy stays in
		// the past and the loop timer fires at once, for ever.
		f.ackNeeded = false
		f.bytesSinceAck, f.fullSinceAck = 0, 0
		f.sendSynAck()
		return
	}
	f.emit(tcpACK, f.sndNxt, nil)
}

func (f *synthFlow) sendRST(seq, ack uint32) {
	// A reset is built directly: it must not advertise a window or
	// options, and in the dial-refused form its sequence is zero.
	f.emitRaw(tcpRST|tcpACK, seq, ack, 0, nil, nil)
}

func (f *synthFlow) sendSynAck() {
	var opts []byte
	opts = append(opts, 2, 4)
	opts = binary.BigEndian.AppendUint16(opts, synthMSS)
	if f.sackOK {
		opts = append(opts, 4, 2)
	}
	if f.tsOK {
		opts = append(opts, 8, 10)
		opts = binary.BigEndian.AppendUint32(opts, f.tsVal())
		opts = binary.BigEndian.AppendUint32(opts, f.peerTS)
	}
	if f.ourWS > 0 {
		opts = append(opts, 1, 3, 3, byte(f.ourWS))
	}
	for len(opts)%4 != 0 {
		opts = append(opts, 1)
	}
	// The SYN-ACK window is unscaled even when scaling is negotiated.
	wnd := f.advertisedWindow()
	if wnd > 65535 {
		wnd = 65535
	}
	f.synAckAt = f.now()
	f.emitRaw(tcpSYN|tcpACK, f.ourISN, f.rcvNxt, uint16(wnd), opts, nil)
	// Window-update comparisons are in scaled bytes; the SYN-ACK field
	// above was unscaled, so record what the next ACK will advertise.
	f.lastAdv = f.advertisedWindow()
}

// tsVal is our timestamp clock: a random base plus monotonic
// milliseconds, so it never goes backwards within a flow.
func (f *synthFlow) tsVal() uint32 {
	return f.tsBase + uint32(f.now().Sub(f.tsStart)/time.Millisecond)
}

func (f *synthFlow) ackOptionsLen() int {
	n := 0
	if f.tsOK {
		n += 12
	}
	if f.sackOK && len(f.ooo) > 0 {
		blocks := min(len(f.ooo), 4)
		if f.tsOK {
			blocks = min(blocks, 3)
		}
		n += 2 + 8*blocks
		for n%4 != 0 {
			n++
		}
	}
	return n
}

// ackOptions builds timestamp and SACK options for an ACK-bearing
// segment. SACK blocks describe held out-of-order intervals.
func (f *synthFlow) ackOptions(buf []byte, payloadLen int) []byte {
	opts := buf[:0]
	if f.tsOK {
		opts = append(opts, 8, 10)
		opts = binary.BigEndian.AppendUint32(opts, f.tsVal())
		opts = binary.BigEndian.AppendUint32(opts, f.peerTS)
		opts = append(opts, 1, 1)
	}
	// SACK blocks are dropped rather than let options push a full
	// retransmitted segment past the MTU.
	if f.sackOK && len(f.ooo) > 0 && 40+payloadLen+f.ackOptionsLen() <= f.cfg.mtu {
		blocks := f.ooo
		maxBlocks := 4
		if f.tsOK {
			maxBlocks = 3
		}
		if len(blocks) > maxBlocks {
			blocks = blocks[:maxBlocks]
		}
		opts = append(opts, 5, byte(2+8*len(blocks)))
		for _, held := range blocks {
			opts = binary.BigEndian.AppendUint32(opts, held.seq)
			opts = binary.BigEndian.AppendUint32(opts, held.seq+uint32(len(held.data)))
		}
		for len(opts)%4 != 0 {
			opts = append(opts, 1)
		}
	}
	return opts
}

// emit sends one segment acknowledging rcvNxt with the current window.
// A write error is a dropped packet: retransmission, persist and the
// application's own timers repair each kind.
func (f *synthFlow) emit(flags byte, seq uint32, payload []byte) {
	var optBuf [40]byte
	f.emitRaw(flags, seq, f.rcvNxt, f.windowField(), f.ackOptions(optBuf[:], len(payload)), payload)
	f.ackNeeded = false
	f.bytesSinceAck, f.fullSinceAck = 0, 0
}

// emitRaw builds the IPv4 packet: DF set, TTL 64, incrementing ID,
// full checksums. It also records the advertised right edge so the
// window never shrinks.
var synthHdrPool = sync.Pool{New: func() any { b := make([]byte, 0, 80); return &b }}

func (f *synthFlow) emitRaw(flags byte, seq, ack uint32, wnd uint16, opts, payload []byte) {
	tcpLen := 20 + len(opts)
	total := 20 + tcpLen + len(payload)
	hdrLen := 20 + tcpLen
	var pkt []byte
	var bp *[]byte
	if f.s.outv != nil {
		bp = synthHdrPool.Get().(*[]byte)
		pkt = (*bp)[:hdrLen]
	} else {
		pkt = make([]byte, total)
	}
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
	f.ipID++
	binary.BigEndian.PutUint16(pkt[4:6], f.ipID)
	binary.BigEndian.PutUint16(pkt[6:8], 0x4000) // DF
	pkt[8] = 64
	pkt[9] = 6
	dst := f.key.dst.Addr().As4()
	src := f.key.src.Addr().As4()
	copy(pkt[12:16], dst[:])
	copy(pkt[16:20], src[:])
	pkt[10], pkt[11] = 0, 0
	binary.BigEndian.PutUint16(pkt[10:12], synthChecksum(pkt[:20]))

	tcp := pkt[20:hdrLen]
	binary.BigEndian.PutUint16(tcp[0:2], f.key.dst.Port())
	binary.BigEndian.PutUint16(tcp[2:4], f.key.src.Port())
	binary.BigEndian.PutUint32(tcp[4:8], seq)
	binary.BigEndian.PutUint32(tcp[8:12], ack)
	tcp[12] = byte(tcpLen/4) << 4
	tcp[13] = flags
	binary.BigEndian.PutUint16(tcp[14:16], wnd)
	tcp[16], tcp[17] = 0, 0
	tcp[18], tcp[19] = 0, 0
	copy(tcp[20:], opts)
	var pseudo [12]byte
	copy(pseudo[0:4], dst[:])
	copy(pseudo[4:8], src[:])
	pseudo[9] = 6
	binary.BigEndian.PutUint16(pseudo[10:12], uint16(tcpLen+len(payload)))
	binary.BigEndian.PutUint16(tcp[16:18], synthChecksum(pseudo[:], tcp, payload))

	if flags&tcpRST == 0 && flags&tcpSYN == 0 {
		adv := uint32(wnd) << f.ourWS
		f.lastAdv = adv
		if edge := f.rcvNxt + adv; seqGT(edge, f.advRightEdge) {
			f.advRightEdge = edge
		}
	} else if flags&tcpSYN != 0 {
		if edge := f.rcvNxt + uint32(wnd); seqGT(edge, f.advRightEdge) {
			f.advRightEdge = edge
		}
		f.lastAdv = uint32(wnd)
	}
	if len(payload) > 0 {
		f.s.statSegs.Add(1)
		f.s.statBytes.Add(uint64(len(payload)))
	}
	if bp != nil {
		_ = f.s.outv(pkt, payload)
		*bp = pkt[:0]
		synthHdrPool.Put(bp)
		return
	}
	copy(pkt[hdrLen:], payload)
	_ = f.s.out(pkt)
}
