// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/binary"
	"errors"
	"log"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/yamabiko/internal/flows"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// streamRouter carries the TUN's new TCP connections as streams when the exit
// takes them: the connection ends here, in a userspace TCP stack (a
// netstack.Engine whose dialer opens streams), and the exit opens its own to
// the destination. The long way between is the stream layer's, repaired by
// retransmission at the stream layer's rate, not the application's TCP end to
// end across a lossy path.
//
// UDP flows go the same way when the exit takes datagrams (relay.OpenUDP): the
// engine ends each flow here and the exit keeps a socket to its destination;
// the datagrams between share the stream connection's congestion control and
// repairs, and are not sent again. DNS (port 53) stays in the tunnel, where
// the names desk reads the answers.
//
// A connection is placed when its first packet (for TCP, a SYN) is seen and
// stays where it was placed: one that began in the tunnel -- before this
// router, or while the session carried no streams -- goes on in the tunnel.
// ICMP and IPv6 with extension headers are the tunnel's as before; so are
// TCP and UDP when the config says (streams.tcp, streams.udp). It is the last
// router in the chain, so it only sees what the others leave for the tunnel.
type streamRouter struct {
	opener atomic.Pointer[openerBox] // set once the client exists
	// everStreams: this router has seen the exit take streams.
	// A SYN in a later gap (reconnect) is then placed on the
	// synthesizer to wait for the session, not in the packet
	// tunnel for its whole life.
	everStreams atomic.Bool
	engine      injector
	// synth, when set (aggressive prototype: Android TUN MTU 9000,
	// no via chain), terminates eligible IPv4 TCP stream flows
	// itself instead of the netstack engine. Nil everywhere else:
	// desktop, via, fallback MTU and ordinary shapes keep gVisor.
	synth *tcpSynth
	tcp   bool         // TCP goes as streams
	udp   bool         // UDP goes as datagrams on streams
	own   netip.Prefix // the adapter's network: what is for it goes as packets, from this end's own address
	own6  netip.Prefix // and its IPv6 one, where IPv6 is carried
	// stray says of a source that nothing can be answered to it through the
	// tunnel: an address of this machine's other interfaces. nil where other
	// machines' traffic comes in too.
	stray func(netip.Addr) bool

	mu    sync.Mutex
	flows map[flowKey]*flowState
	// Single-flow synth fast path, as androidRouter's: a known
	// synthesized tuple skips the map/clock/sweep per ACK, refreshed
	// through the full path every 10s. Guarded by mu.
	fastKey   flowKey
	fastAt    time.Time
	fastValid bool
	lastSweep time.Time
	now       func() time.Time
}

type openerBox struct{ streamOpener }

type injector interface{ Inject(pkt []byte) }

type flowKey struct {
	src, dst netip.AddrPort
	udp      bool
}

type flowState struct {
	stream  bool
	synth   bool          // placed on the TCP synthesizer, not the engine
	verdict names.Verdict // the android router's placement; the stream router leaves it None
	closing bool
	last    time.Time
}

// datagramOpener is a transport that carries UDP as datagrams on streams.
type datagramOpener interface {
	DatagramsAvailable() bool
	OpenUDP(addr string) (relay.DatagramFlow, error)
}

const (
	tcpFIN = 0x01
	tcpSYN = 0x02
	tcpRST = 0x04
	tcpACK = 0x10

	flowIdle    = 30 * time.Minute // a connection silent this long is forgotten
	flowClosing = time.Minute      // and one that has sent FIN or RST, after this
	// A UDP flow's placement must outlive the engine's relay of it
	// (netstack udpRelayIdle, five minutes): forgetting the placement
	// first lets the next packet be re-placed — possibly the other way
	// — while the old relay still exists, splitting the flow.
	udpIdle   = 6 * time.Minute
	flowSweep = 30 * time.Second
)

func newStreamRouter(engine injector, tcp, udp bool) *streamRouter {
	return &streamRouter{engine: engine, tcp: tcp, udp: udp, flows: make(map[flowKey]*flowState), now: time.Now}
}

// setOpener gives the router the client that opens streams.
func (r *streamRouter) setOpener(o streamOpener) { r.opener.Store(&openerBox{o}) }

// enableSynth turns on the aggressive TCP synthesizer for eligible
// IPv4 TCP stream flows. out writes synthesized packets to the TUN.
// Tombstones are stretched to the router's closing bound so a late
// retransmitted FIN/SYN still meets the synthesizer, not gVisor.
func (r *streamRouter) enableSynth(out func(pkt []byte) error) {
	r.enableSynthV(out, nil)
}

func (r *streamRouter) enableSynthV(out func(pkt []byte) error, outv func(hdr, payload []byte) error) {
	s := newTCPSynth(out, r.dialSynth)
	s.outv = outv
	s.cfg.timeWait = flowClosing
	s.cfg.rstTombstone = flowClosing
	r.synth = s
}

// closeSynth ends every synthesized flow; safe when never enabled.
func (r *streamRouter) closeSynth() {
	if r.synth != nil {
		r.synth.closeAll()
		if n := r.synth.statSegs.Load(); n > 0 {
			log.Printf("yamabiko: synthesizer 合计 flows=%d segs=%d bytes=%d avgSeg=%d",
				r.synth.statFlows.Load(), n, r.synth.statBytes.Load(), r.synth.statBytes.Load()/n)
		}
	}
}

func (r *streamRouter) dialSynth(addr string) (net.Conn, error) {
	// A SYN placed before the session was up (startup, reconnect)
	// waits here for the handshake to finish and streams to be
	// negotiated, in parallel with the application's own connect
	// timeout, instead of the flow being placed in the packet
	// tunnel at its first packet and staying there. The wait is
	// bounded: an exit that turns out to take no streams resets
	// this one connection, and later ones are placed by
	// available() as before.
	deadline := time.Now().Add(6 * time.Second)
	for {
		if b := r.opener.Load(); b != nil && b.StreamsAvailable() {
			return b.OpenStream(addr)
		}
		if time.Now().After(deadline) {
			return nil, errors.New("yamabiko: no streams for tcp")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// synthEligible is the integration gate on top of the synthesizer's
// own SYN validation: only large-MSS IPv4 TCP (the MTU 9000 shape
// worth bypassing gVisor for), never DNS. Everything else keeps the
// netstack placement it had.
func (r *streamRouter) synthEligible(pkt []byte, k flowKey) bool {
	if r.synth == nil || k.udp || k.dst.Port() == 53 {
		return false
	}
	p, ok := parseSynthPkt(pkt, true)
	return ok && synthSYNValid(p) && p.hasMSS && p.mss >= 4096
}

// placedOpener is an opener with more than one client behind it: openerTo is
// the one a connection to addr goes by, nil when there is none to carry it.
type placedOpener interface {
	openerTo(addr netip.Addr) relay.Transport
}

// wayTo is where a connection to addr goes (bookedDialer).
func (r *streamRouter) wayTo(addr string) flows.Way {
	if b := r.opener.Load(); b != nil {
		if w, ok := b.streamOpener.(interface{ wayTo(string) flows.Way }); ok {
			return w.wayTo(addr)
		}
	}
	return flows.Way{}
}

// available says whether a new connection to dst goes as a stream: whether
// the client that has it carries them.
func (r *streamRouter) available(udp bool, dst netip.Addr) bool {
	b := r.opener.Load()
	if b == nil || (r.own.IsValid() && r.own.Contains(dst)) || (r.own6.IsValid() && r.own6.Contains(dst)) {
		return false
	}
	var o any = b.streamOpener
	if p, ok := o.(placedOpener); ok {
		if o = p.openerTo(dst); o == nil {
			return false // nobody carries it: it goes on as a packet, to be refused
		}
	}
	if udp {
		d, ok := o.(datagramOpener)
		return r.udp && ok && d.DatagramsAvailable()
	}
	so, ok := o.(streamOpener)
	if r.tcp && ok && so.StreamsAvailable() {
		r.everStreams.Store(true)
		return true
	}
	return false
}

// DialContext opens a stream for a connection the engine terminated, or for
// datagrams for a UDP flow it did.
func (r *streamRouter) DialContext(_ context.Context, network, addr string) (net.Conn, error) {
	b := r.opener.Load()
	if b == nil {
		return nil, errors.New("yamabiko: no streams for " + network)
	}
	switch network {
	case "tcp", "tcp4", "tcp6":
		return b.OpenStream(addr)
	case "udp", "udp4", "udp6":
		if d, ok := b.streamOpener.(datagramOpener); ok {
			f, err := d.OpenUDP(addr)
			if err != nil {
				return nil, err
			}
			return &datagramConn{f: f, remote: addr}, nil
		}
	}
	return nil, errors.New("yamabiko: no streams for " + network)
}

func (r *streamRouter) RouteOutbound(pkt []byte) bool {
	k, flags, ok := tcpFlow(pkt)
	if ok && flags&(tcpSYN|tcpFIN|tcpRST) == 0 && r.synth != nil {
		r.mu.Lock()
		hit := r.fastValid && r.fastKey == k && time.Since(r.fastAt) < 10*time.Second
		r.mu.Unlock()
		if hit && r.synth.handle(pkt) {
			return false
		}
	}
	if !ok {
		var udp bool
		if k, udp = udpFlow(pkt); !udp || k.dst.Port() == 53 {
			return true // DNS stays in the tunnel, where the names desk reads its answers
		}
		flags = tcpSYN // a UDP flow is placed at its first packet, whatever it is
	}
	now := r.now()
	r.mu.Lock()
	f := r.flows[k]
	if f == nil {
		if flags&tcpSYN == 0 || flags&tcpACK != 0 {
			// A synthesized flow whose placement was swept is
			// still owned by the synthesizer: never leak its
			// packets to the engine or the packet tunnel.
			if r.synth != nil && r.synth.handle(pkt) {
				r.mu.Unlock()
				return false
			}
			r.mu.Unlock()
			if !k.udp && r.stray != nil && r.stray(k.src.Addr()) {
				// It went out beside the tunnel until its address was routed
				// into it. The engine resets what it does not know, and the
				// program opens another connection now and not at a timeout.
				if flags&tcpRST == 0 {
					r.engine.Inject(pkt)
				}
				return false
			}
			return true // a connection from before: it stays in the tunnel
		}
		f = &flowState{stream: r.available(k.udp, k.dst.Addr())}
		// 激进节能 TUN MTU 9000: 首包就超包模式安全界的 UDP
		// 不走 datagram stream (SendDatagram 超 MaxPacket 会
		// 静默丢), 整流改包模式由 sizing FRAG 切分重组, 不
		// 黑洞。后续小包同流一致走包模式, NAT 不分裂。
		if f.stream && k.udp && len(pkt) > packetModeMTU {
			f.stream = false
		}
		// tryAccept under r.mu: the decision and the placement
		// are one step, so a following packet of this tuple
		// cannot race into the engine while acceptance is in
		// flight. tryAccept never blocks (dial is async, the
		// event queue drops rather than stalls).
		if f.stream && r.synthEligible(pkt, k) && r.synth.tryAccept(pkt) {
			f.synth = true
		}
		if !f.stream && r.tcp && r.synthEligible(pkt, k) &&
			!(r.own.IsValid() && r.own.Contains(k.dst.Addr())) &&
			!(r.own6.IsValid() && r.own6.Contains(k.dst.Addr())) &&
			(r.opener.Load() == nil || r.everStreams.Load()) &&
			r.synth.tryAccept(pkt) {
			// Placed before the session is up: the synthesizer
			// holds the SYN and dialSynth waits for the
			// handshake/streams negotiation to land, rather
			// than this connection spending its life in the
			// packet tunnel because its first packet raced
			// the tunnel coming up.
			f.stream, f.synth = true, true
		}
		r.flows[k] = f
	} else if f.synth {
		if r.synth.handle(pkt) {
			r.fastKey, r.fastAt, r.fastValid = k, now, true
			f.last = now
			if flags&(tcpFIN|tcpRST) != 0 {
				f.closing = true
			}
			if now.Sub(r.lastSweep) >= flowSweep {
				r.sweepLocked(now)
			}
			r.mu.Unlock()
			return false
		}
		// The synthesizer no longer owns the tuple (tombstone
		// expired): a fresh SYN may be accepted again; anything
		// else falls to the engine, which resets what it does
		// not know instead of black-holing the application.
		f.synth = false
		if flags&tcpSYN != 0 && flags&tcpACK == 0 && f.stream &&
			r.synthEligible(pkt, k) && r.synth.tryAccept(pkt) {
			f.synth = true
			f.closing = false
		}
	}
	f.last = now
	if flags&(tcpFIN|tcpRST) != 0 {
		f.closing = true
	}
	stream, synth := f.stream, f.synth
	if now.Sub(r.lastSweep) >= flowSweep {
		r.sweepLocked(now)
	}
	r.mu.Unlock()
	if synth {
		return false // consumed by tryAccept above
	}
	if !stream {
		// 包模式 TCP: SYN MSS 钳到旧 MTU 界 (见 clampMSS),
		// 防对端按 8960 发段、服务端 TUN 1380 靠 ICMP PMTUD。
		clampMSS(pkt)
		return true
	}
	r.engine.Inject(pkt)
	return false
}

func (r *streamRouter) RouteInbound([]byte) bool { return true }

// packetModeMTU is the old adapter MTU: what one packet-mode datagram
// crosses the tunnel and the far TUN in without fragmentation or an
// ICMP PMTU dance. The aggressive adapter MTU is 9000 (phone-internal
// aggregation for stream/direct TCP); packet-mode traffic is clamped
// back to this bound where a clamp exists (TCP MSS, UDP placement).
const packetModeMTU = 1380

// clampMSS lowers the MSS option of a packet-mode TCP SYN or SYN-ACK
// to fit packetModeMTU, in place, fixing the TCP checksum. Stream and
// direct flows never see it: their stack ends here and the 9000 MSS
// is the point. A SYN without an MSS option already defaults to 536
// (RFC 9293) and needs nothing. Malformed options are left alone:
// the far end drops the packet as it would have anyway.
func clampMSS(pkt []byte) {
	if len(pkt) < 1 {
		return
	}
	var off, limit int
	switch pkt[0] >> 4 {
	case 4:
		if len(pkt) < 20 || pkt[9] != 6 {
			return
		}
		ihl := int(pkt[0]&0x0f) * 4
		if ihl < 20 || binary.BigEndian.Uint16(pkt[6:8])&0x1fff != 0 {
			return
		}
		off, limit = ihl, packetModeMTU-40
	case 6:
		if len(pkt) < 40 || pkt[6] != 6 {
			return
		}
		off, limit = 40, packetModeMTU-60
	default:
		return
	}
	if len(pkt) < off+20 {
		return
	}
	tcp := pkt[off:]
	if tcp[13]&tcpSYN == 0 {
		return
	}
	hlen := int(tcp[12]>>4) * 4
	if hlen < 20 || len(tcp) < hlen {
		return
	}
	opts := tcp[20:hlen]
	for i := 0; i < len(opts); {
		switch opts[i] {
		case 0: // end of options
			return
		case 1: // nop
			i++
		default:
			if i+1 >= len(opts) || int(opts[i+1]) < 2 ||
				i+int(opts[i+1]) > len(opts) {
				return
			}
			if opts[i] == 2 && opts[i+1] == 4 {
				mss := int(binary.BigEndian.Uint16(opts[i+2:]))
				if mss > limit {
					binary.BigEndian.PutUint16(opts[i+2:],
						uint16(limit))
					// Incremental checksum (RFC 1624):
					// HC' = ~(~HC + ~old + new).
					old := uint32(mss)
					sum := uint32(^binary.BigEndian.Uint16(tcp[16:])) +
						^old&0xffff + uint32(limit)
					for sum>>16 != 0 {
						sum = (sum & 0xffff) + (sum >> 16)
					}
					binary.BigEndian.PutUint16(tcp[16:],
						^uint16(sum))
				}
				return
			}
			i += int(opts[i+1])
		}
	}
}

func (r *streamRouter) sweepLocked(now time.Time) {
	r.lastSweep = now
	for k, f := range r.flows {
		idle := now.Sub(f.last)
		if idle > flowIdle || (f.closing && idle > flowClosing) || (k.udp && idle > udpIdle) {
			delete(r.flows, k)
		}
	}
}

// udpFlow reads a UDP packet's addresses and ports; ok is false for anything
// else, as tcpFlow.
func udpFlow(pkt []byte) (k flowKey, ok bool) {
	if len(pkt) < 1 {
		return k, false
	}
	var src, dst netip.Addr
	var off int
	switch pkt[0] >> 4 {
	case 4:
		if len(pkt) < 20 || pkt[9] != 17 {
			return k, false
		}
		ihl := int(pkt[0]&0x0f) * 4
		if ihl < 20 || binary.BigEndian.Uint16(pkt[6:8])&0x1fff != 0 {
			return k, false
		}
		src, dst = netip.AddrFrom4([4]byte(pkt[12:16])), netip.AddrFrom4([4]byte(pkt[16:20]))
		off = ihl
	case 6:
		if len(pkt) < 40 || pkt[6] != 17 {
			return k, false
		}
		src, dst = netip.AddrFrom16([16]byte(pkt[8:24])), netip.AddrFrom16([16]byte(pkt[24:40]))
		off = 40
	default:
		return k, false
	}
	if len(pkt) < off+8 {
		return k, false
	}
	sp := binary.BigEndian.Uint16(pkt[off : off+2])
	dp := binary.BigEndian.Uint16(pkt[off+2 : off+4])
	return flowKey{netip.AddrPortFrom(src, sp), netip.AddrPortFrom(dst, dp), true}, true
}

// datagramConn is a UDP flow's datagrams as the engine's connection to its
// destination: one datagram to a Read or a Write.
type datagramConn struct {
	f      relay.DatagramFlow
	remote string
}

func (c *datagramConn) Read(p []byte) (int, error) {
	b, err := c.f.ReadDatagram()
	if err != nil {
		return 0, err
	}
	return copy(p, b), nil
}

// Write sends p as one datagram. One too large for a packet is lost, as a
// datagram past a path's MTU would be, without ending the flow.
func (c *datagramConn) Write(p []byte) (int, error) {
	if err := c.f.SendDatagram(p); err != nil && !errors.Is(err, relay.ErrDatagramTooLarge) {
		return 0, err
	}
	return len(p), nil
}

func (c *datagramConn) Close() error                       { return c.f.Close() }
func (c *datagramConn) LocalAddr() net.Addr                { return dgAddr("local") }
func (c *datagramConn) RemoteAddr() net.Addr               { return dgAddr(c.remote) }
func (c *datagramConn) SetDeadline(t time.Time) error      { return c.f.SetReadDeadline(t) }
func (c *datagramConn) SetReadDeadline(t time.Time) error  { return c.f.SetReadDeadline(t) }
func (c *datagramConn) SetWriteDeadline(t time.Time) error { return nil }

type dgAddr string

func (a dgAddr) Network() string { return "udp" }
func (a dgAddr) String() string  { return string(a) }

// tcpFlow reads a TCP packet's addresses, ports and flags; ok is false for
// anything else, or for a packet it cannot read whole (IPv4 fragments past
// the first, IPv6 with extension headers).
func tcpFlow(pkt []byte) (k flowKey, flags byte, ok bool) {
	if len(pkt) < 1 {
		return k, 0, false
	}
	var src, dst netip.Addr
	var off int
	switch pkt[0] >> 4 {
	case 4:
		if len(pkt) < 20 || pkt[9] != 6 {
			return k, 0, false
		}
		ihl := int(pkt[0]&0x0f) * 4
		if ihl < 20 || binary.BigEndian.Uint16(pkt[6:8])&0x1fff != 0 {
			return k, 0, false
		}
		src, dst = netip.AddrFrom4([4]byte(pkt[12:16])), netip.AddrFrom4([4]byte(pkt[16:20]))
		off = ihl
	case 6:
		if len(pkt) < 40 || pkt[6] != 6 {
			return k, 0, false
		}
		src, dst = netip.AddrFrom16([16]byte(pkt[8:24])), netip.AddrFrom16([16]byte(pkt[24:40]))
		off = 40
	default:
		return k, 0, false
	}
	if len(pkt) < off+14 {
		return k, 0, false
	}
	sp := binary.BigEndian.Uint16(pkt[off : off+2])
	dp := binary.BigEndian.Uint16(pkt[off+2 : off+4])
	return flowKey{src: netip.AddrPortFrom(src, sp), dst: netip.AddrPortFrom(dst, dp)}, pkt[off+13], true
}

var _ relay.PacketRouter = (*streamRouter)(nil)
