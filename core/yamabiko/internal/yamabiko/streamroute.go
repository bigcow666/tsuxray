// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/netstack"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/yamabiko/internal/approute"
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
// the datagrams between share the stream connection's rate control and have
// repairs of their own (stream/brief.go). A question about a name is no flow: the exit
// asks it, and the answer comes as if it had been a packet's (ask).
//
// A connection is placed when its first packet (for TCP, a SYN) is seen and
// stays where it was placed: one that began in the tunnel, while the session
// carried no streams, goes on in the tunnel.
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
	// synthSuppressUntil (unix nano): after a dialSynth wait timed
	// out or OpenStream said ErrNoStreams (the exit takes no
	// streams, or never came up), new SYNs are not held on the
	// synthesizer again until this passes: one 6s reset per
	// connection for a whole session was the failure latch
	// missing. While suppressed a SYN places in the packet
	// tunnel at once (3854 placement; 3855's drop-for-
	// retransmission regressed and 3856 reverts it). The latch
	// itself and the ErrNoStreams latch stay. available()
	// seeing streams again clears it and re-arms everStreams
	// at once.
	synthSuppressUntil atomic.Int64
	engine             injector
	// synth, when set (Android TUN MTU 9000, no via chain),
	// terminates eligible IPv4 TCP stream flows itself instead
	// of the netstack engine. Nil everywhere else: desktop,
	// via, fallback MTU and ordinary shapes keep gVisor.
	synth  *tcpSynth
	tcp    bool // TCP goes as streams
	udp    bool // UDP goes as datagrams on streams
	http3  bool // HTTP/3 goes like other UDP; if not, it is turned down where TCP goes as streams (noHTTP3)
	toApps func([]byte) error
	onVN   func(netip.Addr) // VN refusal counter/log hook (Android); nil on desktop
	// before are those that see what is for the tunnel first, and so the answers to questions.
	before relay.Routers
	own    netip.Prefix // the adapter's network: what is for it goes as packets, from this end's own address
	own6   netip.Prefix // and its IPv6 one, where IPv6 is carried
	fit    fit          // what a datagram has to fit, where the adapter takes larger (within 0: it does not)
	// stray says of a source that nothing can be answered to it through the
	// tunnel: an address of this machine's other interfaces. nil: of none.
	stray   func(netip.Addr) bool
	gateway bool // other machines' traffic comes in too, and none is
	letIn   bool // connections may begin at the server's side, which go as packets

	// stand is what an address stands for that a program was given for a name (standin.go); nil: none does.
	stand standsFor
	// asked says of a connection that it is to begin here whatever becomes of it (appsRouter.asksAbout); nil: none is.
	asked func(flowKey) bool
	// elsewhere is what opens a connection that does not go as a stream from here; nil: it does.
	elsewhere func(flowKey) netstack.Dialer

	mu    sync.Mutex
	flows map[flowKey]*flowState
	// wakeCh is closed (and replaced) when an opener is set, so a
	// dialSynth waiting for the session wakes at once instead of
	// at its next poll. Guarded by wakeMu, separate from mu:
	// setOpener must not queue behind route placement.
	wakeMu sync.Mutex
	wakeCh chan struct{}
	// Single-flow synth fast path, as androidRouter's: a known
	// synthesized tuple skips the map/clock/sweep per ACK, refreshed
	// through the full path every 10s. Guarded by mu.
	fastKey   flowKey
	fastAt    time.Time
	fastValid bool
	lastSweep time.Time
	// sweepRunning bounds the background sweep to one goroutine
	// (3856: the periodic sweep no longer runs on a packet).
	sweepRunning atomic.Bool
	now          func() time.Time
}

type openerBox struct{ streamOpener }

type injector interface {
	Inject(pkt []byte)
	Has(src, dst netip.AddrPort) bool
}

// flowKey is what a packet is of.
type flowKey = approute.Flow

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

	flowIdle    = 30 * time.Minute // a connection silent this long is forgotten, unless the engine has it
	flowClosing = time.Minute      // and one whose eop went by, a FIN or RST, after this
	// A UDP flow's placement must outlive the engine's relay of it
	// (netstack udpRelayIdle, five minutes in this build): forgetting
	// the placement first lets the next packet be re-placed —
	// possibly the other way — while the old relay still exists,
	// splitting the flow. (Upstream's two minutes assumes its engine
	// lets go in one; the grafted engine holds five.)
	udpIdle   = 6 * time.Minute
	askedFor  = 10 * time.Second // an answer to a question about a name is waited for this long
	flowSweep = 30 * time.Second
)

func newStreamRouter(engine injector, tcp, udp bool) *streamRouter {
	return &streamRouter{engine: engine, tcp: tcp, udp: udp, flows: make(map[flowKey]*flowState), now: time.Now}
}

// goBy has the connections that begin from now on go as d says.
func (r *streamRouter) goBy(d *conf.Doc) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tcp, r.udp, r.http3 = d.Bool("streams.tcp", true), d.Bool("streams.udp", false), d.Bool("streams.http3", false)
	r.gateway, r.letIn = d.Bool("gateway.enabled", false), d.Bool("let-in", false)
	return nil
}

// takes says whether TCP, and UDP, are to go as streams.
func (r *streamRouter) takes() (tcp, udp bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tcp, r.udp
}

// setOpener gives the router the client that opens streams.
func (r *streamRouter) setOpener(o streamOpener) {
	r.opener.Store(&openerBox{o})
	r.signalWake()
}

// signalWake wakes every dialSynth waiter to re-check the opener.
func (r *streamRouter) signalWake() {
	r.wakeMu.Lock()
	if r.wakeCh != nil {
		close(r.wakeCh)
		r.wakeCh = nil
	}
	r.wakeMu.Unlock()
}

// wakeChan is the channel signalWake closes next; capture it
// before waiting so a signal in between is not missed (the
// captured channel is the one that gets closed).
func (r *streamRouter) wakeChan() <-chan struct{} {
	r.wakeMu.Lock()
	defer r.wakeMu.Unlock()
	if r.wakeCh == nil {
		r.wakeCh = make(chan struct{})
	}
	return r.wakeCh
}

// enableSynth turns on the aggressive TCP synthesizer for eligible
// IPv4 TCP stream flows. out writes synthesized packets to the TUN.
// Tombstones keep the synthesizer's own 5s default: the router's
// 60s closing placement is a separate bound, and stretching the
// tombstone to it held tuples (and their buffers) a minute.
func (r *streamRouter) enableSynth(out func(pkt []byte) error) {
	r.enableSynthV(out, nil)
}

func (r *streamRouter) enableSynthV(out func(pkt []byte) error, outv func(hdr, payload []byte) error) {
	s := newTCPSynth(out, r.dialSynth)
	s.outv = outv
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
		// Capture the wake channel before the check: an opener
		// set between the check and the wait closes this very
		// channel, so the wait below returns at once.
		wake := r.wakeChan()
		if b := r.opener.Load(); b != nil && b.StreamsAvailable() {
			conn, err := b.OpenStream(addr)
			if errors.Is(err, relay.ErrNoStreams) {
				// StreamsAvailable said yes but the open
				// says the session takes none (3855 P3):
				// latch like the wait timeout, or every
				// following SYN repeats this dial+reset.
				r.latchNoStreams()
			}
			return conn, err
		}
		if time.Now().After(deadline) {
			// Failure latch: this exit/session does not take
			// streams (yet). Clear everStreams and suppress
			// further holds for 45s so following SYNs place
			// in the packet tunnel at once instead of each
			// eating a 6s reset; available() re-arms the
			// moment streams are seen again. The first
			// handshake hold itself stays: it is this one
			// wait, not a per-connection tax.
			r.latchNoStreams()
			return nil, errors.New("yamabiko: no streams for tcp")
		}
		// Wake at once when an opener is set, and when
		// available() sees streams flip on (it signalWakes).
		// StreamsAvailable flipping inside the client with no
		// new SYN to notice it has no hook reaching this
		// router, so a 20ms poll stays as that flip's fallback
		// only (3856: 50ms notice was first-packet waste): the
		// wake is the primary path, the poll just bounds the
		// notice to 20ms.
		select {
		case <-wake:
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// latchNoStreams records that this exit/session takes no streams:
// everStreams clears and synth holds suppress for 45s (see
// synthSuppressUntil). available() re-arms on seeing streams.
func (r *streamRouter) latchNoStreams() {
	r.everStreams.Store(false)
	r.synthSuppressUntil.Store(time.Now().Add(45 * time.Second).UnixNano())
}

// synthEligible is the integration gate on top of the synthesizer's
// own SYN validation: only large-MSS IPv4 TCP (the MTU 9000 shape
// worth bypassing gVisor for), never DNS. Everything else keeps the
// netstack placement it had.
func (r *streamRouter) synthEligible(pkt []byte, k flowKey) bool {
	if r.synth == nil || k.UDP || k.Dst.Port() == 53 {
		return false
	}
	p, ok := parseSynthPkt(pkt, true)
	return ok && synthSYNValid(p) && p.hasMSS && p.mss >= 4096
}

// placedOpener is an opener with more than one client behind it: openerTo is
// the one that k goes by, whose far end is at to, openerOf the one that pkt does, which is of
// none, and openerBy the one of a lane; nil when there is none to carry it.
type placedOpener interface {
	openerTo(k flowKey, to netip.Addr) relay.Transport
	openerOf(pkt []byte) relay.Transport
	openerBy(lane string) relay.Transport
}

// openerAt is the client that k goes by, nil where nobody carries it.
func (r *streamRouter) openerAt(k flowKey, to netip.Addr) any {
	return r.openerFor(func(p placedOpener) relay.Transport { return p.openerTo(k, to) })
}

func (r *streamRouter) openerFor(which func(placedOpener) relay.Transport) any {
	b := r.opener.Load()
	if b == nil {
		return nil
	}
	if p, ok := b.streamOpener.(placedOpener); ok {
		if t := which(p); t != nil {
			return t
		}
		return nil
	}
	return b.streamOpener
}

// takesNames says whether a connection by a lane can begin by a name.
func (r *streamRouter) takesNames(lane string) bool {
	tcp, _ := r.takes()
	o, ok := r.openerFor(func(p placedOpener) relay.Transport { return p.openerBy(lane) }).(namedOpener)
	return tcp && ok && o.NamesAvailable()
}

// wayTo is where a connection goes (bookedDialer).
func (r *streamRouter) wayTo(k flowKey) flows.Way {
	if b := r.opener.Load(); b != nil {
		if w, ok := b.streamOpener.(interface{ wayTo(flowKey) flows.Way }); ok {
			return w.wayTo(k)
		}
	}
	return flows.Way{}
}

// available says whether the client that has k carries what is of TCP, or of
// UDP, as streams.
func (r *streamRouter) available(k flowKey, udp bool) bool {
	if r.within(k.Dst.Addr()) {
		return false
	}
	if !udp && r.asked != nil && r.asked(k) {
		return r.tcp // by whom, is known after that
	}
	o := r.openerAt(k, k.Dst.Addr()) // nobody: it goes on as a packet, to be refused
	if udp {
		d, ok := o.(datagramOpener)
		return r.udp && ok && d.DatagramsAvailable()
	}
	so, ok := o.(streamOpener)
	if r.tcp && ok && so.StreamsAvailable() {
		// Wake dialSynth waiters unconditionally (3855 P1):
		// everStreams already true does not prove no waiter is
		// parked (opener replaced, streams flipped off and on
		// with no available() call between). signalWake is a
		// no-op when nobody captured the channel.
		r.everStreams.Store(true)
		r.synthSuppressUntil.Store(0)
		r.signalWake()
		return true
	}
	return false
}

// within says whether dst is in the adapter's own networks.
func (r *streamRouter) within(dst netip.Addr) bool {
	return r.own.IsValid() && r.own.Contains(dst) || r.own6.IsValid() && r.own6.Contains(dst)
}

// ask has the exit that a question about a name goes by ask it itself, and says whether it does.
func (r *streamRouter) ask(k flowKey, pkt []byte) bool {
	if _, udp := r.takes(); !udp || r.within(k.Dst.Addr()) {
		return false
	}
	return r.asks(k, pkt)
}

// askFor has a question of the names desk's own asked so, whatever goes as streams.
func (r *streamRouter) askFor(pkt []byte) {
	if k, b, ok := flowIn(pkt); ok && k.UDP && len(b) >= 8 {
		r.asks(k, pkt)
	}
}

// askOpener is ask's guard, shared with the android router's DNS
// retry (3856): a question is only tracked for retransmission
// when this path would actually carry the retransmit. It asks
// openerFor the same way asks does, so the two cannot disagree
// about which exit (if any) would carry it.
func (r *streamRouter) askOpener(k flowKey, pkt []byte) (datagramOpener, bool) {
	if _, udp := r.takes(); !udp || r.within(k.Dst.Addr()) {
		return nil, false
	}
	d, ok := r.openerFor(func(p placedOpener) relay.Transport { return p.openerOf(pkt) }).(datagramOpener)
	if !ok || !d.DatagramsAvailable() {
		return nil, false
	}
	return d, true
}

func (r *streamRouter) asks(k flowKey, pkt []byte) bool {
	d, ok := r.openerFor(func(p placedOpener) relay.Transport { return p.openerOf(pkt) }).(datagramOpener)
	if !ok || !d.DatagramsAvailable() {
		return false
	}
	_, q, _ := behindIP(pkt)
	q = bytes.Clone(q[8:])
	go func() {
		f, err := d.OpenUDP(k.Dst.String())
		if err != nil {
			return // it is asked again, as one that was lost is
		}
		defer f.Close()
		_ = f.SetReadDeadline(time.Now().Add(askedFor))
		if f.SendDatagram(q) != nil {
			return
		}
		if a, err := f.ReadDatagram(); err == nil {
			if pkt, ok := names.Packet(k.Dst, k.Src, a); ok && r.before.RouteInbound(pkt) {
				_ = r.toApps(pkt)
			}
		}
	}()
	return true
}

// unreached says whether the exit that k goes by has had no session yet.
func (r *streamRouter) unreached(k flowKey) bool {
	b := r.opener.Load()
	if b == nil {
		return false
	}
	u, ok := b.streamOpener.(interface{ unreached(flowKey) bool })
	return ok && u.unreached(k)
}

// DialContext opens a stream for a connection the engine terminated, or for
// datagrams for a UDP flow it did.
func (r *streamRouter) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	at, err := netip.ParseAddrPort(addr)
	if err != nil {
		return nil, err
	}
	k := flowKey{UDP: strings.HasPrefix(network, "udp"), Src: netstack.Source(ctx), Dst: at}
	if r.stand != nil {
		if s, ok := r.stand(at.Addr()); ok {
			return r.toItsName(ctx, network, s, k)
		}
	}
	return r.opens(k, at)
}

// opens opens what k is, to to, by the client that has it.
func (r *streamRouter) opens(k flowKey, to netip.AddrPort) (net.Conn, error) {
	switch o := r.openerAt(k, to.Addr()).(type) {
	case nil:
		return nil, errLaneClosed
	case streamOpener:
		if !k.UDP {
			return o.OpenStream(to.String())
		}
		if d, ok := o.(datagramOpener); ok {
			f, err := d.OpenUDP(to.String())
			if err != nil {
				return nil, err
			}
			return &datagramConn{f: f, remote: to.String()}, nil
		}
	}
	return nil, relay.ErrNoStreams
}

func (r *streamRouter) RouteOutbound(pkt []byte) bool {
	k, b, ok := flowIn(pkt)
	if !ok || len(b) < 8 || !k.UDP && len(b) < 14 {
		return true
	}
	flags := byte(tcpSYN) // a UDP flow is placed at its first packet, which is its sop whatever it is
	if !k.UDP {
		flags = b[13]
		if flags&(tcpSYN|tcpFIN|tcpRST) == 0 && r.synth != nil {
			r.mu.Lock()
			hit := r.fastValid && r.fastKey == k && time.Since(r.fastAt) < 10*time.Second
			r.mu.Unlock()
			if hit && r.synth.handle(pkt) {
				return false
			}
		}
	} else if k.Dst.Port() == 53 {
		return !r.ask(k, pkt)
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
			over := !r.gateway && r.stray != nil && r.stray(k.Src.Addr()) ||
				flags&tcpSYN == 0 && !r.letIn && r.available(k, false)
			r.mu.Unlock()
			if over {
				// It went out beside the tunnel until its address was routed
				// into it, or was a stream of the run before this one. The engine
				// resets what it does not know, and the program opens another
				// connection now and not at a timeout.
				if flags&tcpRST == 0 {
					r.engine.Inject(pkt)
				}
				return false
			}
			return true // a connection that goes as packets: it stays in the tunnel
		}
		if k.UDP && !r.http3 && r.toApps != nil && r.available(k, false) {
			if no := noHTTP3(pkt); no != nil {
				onVN := r.onVN
				r.mu.Unlock()
				_ = r.toApps(no)
				if onVN != nil {
					onVN(k.Dst.Addr())
				}
				return false
			}
		}
		stream := r.available(k, k.UDP)
		if !stream && r.unreached(k) &&
			!(r.tcp && r.synthEligible(pkt, k)) {
			r.mu.Unlock()
			return true // lost, there being nobody to carry it: it is placed when it is sent again
		}
		f = &flowState{stream: stream}
		// tryAccept under r.mu: the decision and the placement
		// are one step, so a following packet of this tuple
		// cannot race into the engine while acceptance is in
		// flight. tryAccept never blocks (dial is async, the
		// event queue drops rather than stalls).
		if f.stream && r.synthEligible(pkt, k) && r.synth.tryAccept(pkt) {
			f.synth = true
		}
		if !f.stream && r.tcp && r.synthEligible(pkt, k) &&
			!(r.own.IsValid() && r.own.Contains(k.Dst.Addr())) &&
			!(r.own6.IsValid() && r.own6.Contains(k.Dst.Addr())) &&
			(r.opener.Load() == nil || r.everStreams.Load()) &&
			time.Now().UnixNano() >= r.synthSuppressUntil.Load() &&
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
			r.maybeSweepLocked(now, flags&tcpSYN != 0)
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
	r.maybeSweepLocked(now, flags&tcpSYN != 0)
	r.mu.Unlock()
	if synth {
		return false // consumed by tryAccept above
	}
	if !stream || k.UDP && r.fit.within > 0 && r.fit.refuse(pkt) {
		return !stream
	}
	r.engine.Inject(pkt)
	return false
}

func (r *streamRouter) RouteInbound([]byte) bool { return true }

// maybeSweepLocked starts the periodic sweep in the background
// when it is due (3856): the first packet after an idle spell no
// longer pays a full flow-table scan, and at most one sweep
// goroutine runs. The sweep judges idleness at the captured now,
// so a delayed sweep only ever keeps entries a little longer --
// placements and expiry bounds are otherwise unchanged. Called
// with r.mu held; the goroutine re-takes it. A SYN never
// triggers it (3856 Part A): the sweep defers to the next
// non-SYN packet.
func (r *streamRouter) maybeSweepLocked(now time.Time, syn bool) {
	if syn || now.Sub(r.lastSweep) < flowSweep {
		return
	}
	r.lastSweep = now
	if !r.sweepRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer r.sweepRunning.Store(false)
		r.mu.Lock()
		r.sweepLocked(now)
		r.mu.Unlock()
	}()
}

func (r *streamRouter) sweepLocked(now time.Time) {
	r.lastSweep = now
	for k, f := range r.flows {
		limit := flowIdle
		if k.UDP {
			limit = udpIdle
		} else if f.closing {
			limit = flowClosing
		}
		if now.Sub(f.last) > limit && !r.engine.Has(k.Src, k.Dst) {
			delete(r.flows, k)
		}
	}
}

// datagramConn is a UDP flow's datagrams as the engine's connection to its
// destination. A datagram is its flit: one to a Read or a Write.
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

// flowIn reads what a packet is of, TCP or UDP, and what there is of it behind the IP header; ok is
// false for anything else, and where its ports cannot be read (IPv4 fragments past the first, IPv6 with
// extension headers).
func flowIn(pkt []byte) (k flowKey, b []byte, ok bool) {
	var src, dst netip.Addr
	var proto byte
	switch {
	case len(pkt) >= 20 && pkt[0]>>4 == 4:
		head := int(pkt[0]&0x0f) * 4
		if head < 20 || head > len(pkt) || binary.BigEndian.Uint16(pkt[6:])&0x1fff != 0 {
			return k, nil, false
		}
		proto, b = pkt[9], pkt[head:]
		src, dst = netip.AddrFrom4([4]byte(pkt[12:])), netip.AddrFrom4([4]byte(pkt[16:]))
	case len(pkt) >= 40 && pkt[0]>>4 == 6:
		proto, b = pkt[6], pkt[40:]
		src, dst = netip.AddrFrom16([16]byte(pkt[8:])), netip.AddrFrom16([16]byte(pkt[24:]))
	}
	if proto != protoTCP && proto != protoUDP || len(b) < 4 {
		return k, nil, false
	}
	k = flowKey{UDP: proto == protoUDP, Src: netip.AddrPortFrom(src, binary.BigEndian.Uint16(b)), Dst: netip.AddrPortFrom(dst, binary.BigEndian.Uint16(b[2:]))}
	return k, b, true
}

// tcpFlow reads a TCP packet's addresses, ports and flags, for the
// Android router and synthesizer grafts; ok is false for anything else,
// or for a packet it cannot read whole (as flowIn).
// udpFlow reads a UDP packet's addresses and ports, as tcpFlow.
func udpFlow(pkt []byte) (k flowKey, ok bool) {
	k, b, ok := flowIn(pkt)
	if !ok || !k.UDP || len(b) < 8 {
		return flowKey{}, false
	}
	return k, true
}

func tcpFlow(pkt []byte) (k flowKey, flags byte, ok bool) {
	k, b, ok := flowIn(pkt)
	if !ok || k.UDP || len(b) < 14 {
		return flowKey{}, 0, false
	}
	return k, b[13], true
}

var _ relay.PacketRouter = (*streamRouter)(nil)
