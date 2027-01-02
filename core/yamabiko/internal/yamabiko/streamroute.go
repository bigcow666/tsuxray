// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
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
	engine injector                  // the gVisor netstack engine ending stream flows here
	tcp    bool                      // TCP goes as streams
	udp    bool                      // UDP goes as datagrams on streams
	http3  bool                      // HTTP/3 goes like other UDP; if not, it is turned down where TCP goes as streams (noHTTP3)
	toApps func([]byte) error
	onVN   func(netip.Addr) // VN refusal counter/log hook (Android); nil on desktop
	// onStreamResult, when set, hears every TCP stream dial's
	// outcome (Android exit-capability detector, exitcap.go);
	// nil on desktop and on a marked pure-v6 exit.
	onStreamResult func(netip.Addr, error)
	// dnsAskAddr, when valid, is the resolver tunnel DNS is
	// asked of instead of the packet's destination: a v6
	// resolver literal on a pure-v6 exit (android.pure-v6),
	// where dialling the v4 resolver cannot work. The answer
	// still arrives as if from the packet's destination.
	dnsAskAddr netip.AddrPort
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
	// heard is what is known of the addresses that programs have from somebody else (hearsay.go); nil: they go by those.
	heard *hearsay
	// asked says of a connection that it is to begin here whatever becomes of it (appsRouter.asksAbout); nil: none is.
	asked func(flowKey) bool
	// elsewhere is what opens a connection that does not go as a stream from here; nil: it does.
	elsewhere func(flowKey) netstack.Dialer

	mu        sync.Mutex
	flows     map[flowKey]*flowState
	lastSweep time.Time
	gen       uint64 // run generation new flows are tagged with (3913)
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
	verdict names.Verdict // the android router's placement; the stream router leaves it None
	closing bool
	last    time.Time
	// gen is the run generation that placed the flow (3913 old-flow
	// cleanup): a restart or node switch clears the whole previous
	// generation, a screen wake only the long-idle.
	gen uint64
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
	// (netstack udpRelayIdle, five minutes in this build):
	// forgetting the placement first lets the next packet be
	// re-placed — possibly the other way — while the old relay
	// still exists, splitting the flow. Six minutes keeps a
	// one-minute margin over the relay's five minutes, as in
	// the device-verified 3872/3876 baseline.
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
}

// placedOpener is an opener with more than one client behind it: openerTo is
// the one that k goes by, whose far end is at to and which is f in the book if it is there, openerOf the one that pkt does, which is of
// none, and openerBy the one of a lane; nil when there is none to carry it.
type placedOpener interface {
	openerTo(f *flows.Flow, k flowKey, to netip.Addr) relay.Transport
	openerOf(pkt []byte) relay.Transport
	openerBy(lane string) relay.Transport
}

// openerAt is the client that k goes by, nil where nobody carries it.
func (r *streamRouter) openerAt(f *flows.Flow, k flowKey, to netip.Addr) any {
	return r.openerFor(func(p placedOpener) relay.Transport { return p.openerTo(f, k, to) })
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

// openerBy is the client of a lane.
func (r *streamRouter) openerBy(lane string) any {
	return r.openerFor(func(p placedOpener) relay.Transport { return p.openerBy(lane) })
}

// takesNames says whether a connection by a lane can begin by a name.
func (r *streamRouter) takesNames(lane string) bool {
	tcp, _ := r.takes()
	o, ok := r.openerBy(lane).(namedOpener)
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

// dealt is w, by which k goes, which is for name, by the exit that it is dealt to.
func (r *streamRouter) dealt(w approute.Way, k flowKey, name string) approute.Way {
	if b := r.opener.Load(); b != nil {
		if o, ok := b.streamOpener.(interface {
			dealt(approute.Way, flowKey, string) approute.Way
		}); ok {
			return o.dealt(w, k, name)
		}
	}
	return w
}

// seenBy is w as somebody is to see it.
func (r *streamRouter) seenBy(w approute.Way) flows.Way {
	if b := r.opener.Load(); b != nil && w.To != approute.Direct && w.To != approute.Block {
		if o, ok := b.streamOpener.(interface{ goesBy(approute.Way) flows.Way }); ok {
			return o.goesBy(w)
		}
	}
	return flows.Way{By: w.By, Line: w.Line}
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
	o := r.openerAt(nil, k, k.Dst.Addr()) // nobody: it goes on as a packet, to be refused
	if udp {
		d, ok := o.(datagramOpener)
		return r.udp && ok && d.DatagramsAvailable()
	}
	so, ok := o.(streamOpener)
	return r.tcp && ok && so.StreamsAvailable()
}

// within says whether dst is in the adapter's own networks.
func (r *streamRouter) within(dst netip.Addr) bool {
	return r.own.IsValid() && r.own.Contains(dst) || r.own6.IsValid() && r.own6.Contains(dst)
}

// ask has the exit that a question about a name goes by ask it itself, and says whether it does.
// DNS rides the datagram ask whether or not streams.udp carries
// general UDP flows (3886): packet-form tunnel DNS depends on
// the server NAT/peer binding for its return path, and when
// that does not match the inner source the answer never returns
// while stream TCP works. streams.udp still governs non-DNS UDP.
func (r *streamRouter) ask(k flowKey, pkt []byte) bool {
	if r.within(k.Dst.Addr()) {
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
	if r.within(k.Dst.Addr()) {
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
	askAddr := k.Dst
	if r.dnsAskAddr.IsValid() {
		askAddr = r.dnsAskAddr
	}
	go func() {
		f, err := d.OpenUDP(askAddr.String())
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
	if at.Port() == 53 && r.dnsAskAddr.IsValid() {
		at = r.dnsAskAddr // TCP DNS on a pure-v6 exit dials the v6 resolver
	}
	k := flowKey{UDP: strings.HasPrefix(network, "udp"), Src: netstack.Source(ctx), Dst: at}
	if r.stand != nil {
		if s, ok := r.stand(at.Addr()); ok {
			return r.toItsName(ctx, network, s, k)
		}
	}
	if !k.UDP && r.heard.strange(at.Addr()) {
		return r.toASite(ctx, network, k)
	}
	f, _ := ctx.Value(booked{}).(*flows.Flow)
	return r.opens(f, k, at)
}

// opens opens what k is, and f in the book, to to, by the client that has it.
func (r *streamRouter) opens(f *flows.Flow, k flowKey, to netip.AddrPort) (net.Conn, error) {
	switch o := r.openerAt(f, k, to.Addr()).(type) {
	case nil:
		return nil, errLaneClosed
	case streamOpener:
		if !k.UDP {
			conn, err := o.OpenStream(to.String())
			if r.onStreamResult != nil {
				r.onStreamResult(to.Addr(), err)
			}
			return conn, err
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
	} else if k.Dst.Port() == 53 {
		return !r.ask(k, pkt)
	}
	now := r.now()
	r.mu.Lock()
	f := r.flows[k]
	if f == nil {
		if flags&tcpSYN == 0 || flags&tcpACK != 0 {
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
		if !stream && r.unreached(k) {
			r.mu.Unlock()
			return true // lost, there being nobody to carry it: it is placed when it is sent again
		}
		f = &flowState{stream: stream, gen: r.gen}
		r.flows[k] = f
	}
	f.last = now
	if flags&(tcpFIN|tcpRST) != 0 {
		f.closing = true
	}
	stream := f.stream
	r.maybeSweepLocked(now, flags&tcpSYN != 0)
	r.mu.Unlock()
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
		if now.Sub(f.last) > limit && (r.engine == nil || !r.engine.Has(k.Src, k.Dst)) {
			delete(r.flows, k)
		}
	}
}

// clearStaleFlows drops placements idle since before idleBefore
// (3913 screen-wake cleanup): the engine resets the same flows, and
// a placement kept here would send the application's next packet
// down the stale path instead of placing it afresh. Fresh placements
// stay. Event-driven only; no timer.
func (r *streamRouter) clearStaleFlows(idleBefore time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for k, f := range r.flows {
		if f.last.Before(idleBefore) {
			delete(r.flows, k)
			n++
		}
	}
	return n
}

// clearGenerationFlows drops every placement of generation gen
// (3913 restart / node switch), however fresh.
func (r *streamRouter) clearGenerationFlows(gen uint64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for k, f := range r.flows {
		if f.gen == gen {
			delete(r.flows, k)
			n++
		}
	}
	return n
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
// the Android router graft; ok is false for anything else,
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
