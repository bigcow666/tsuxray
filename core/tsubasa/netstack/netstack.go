// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package netstack ends connections of an adapter here and opens each again by a Dialer. A
// gVisor userspace TCP/IP stack terminates the flows that a router hands it
// (via Inject), dials the real destination, and splices bytes both ways.
//
// What goes direct is dialed on a socket pinned to the physical NIC, bypassing
// the TUN (IP_UNICAST_IF on Windows, SO_BINDTODEVICE/SO_MARK on Linux): raw
// TCP cannot be sent on Windows. What goes through the tunnel is dialed as a
// stream, where the exit takes those.
package netstack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFK-in-RL/tsubasa/ferry"
	"github.com/AFK-in-RL/tsubasa/memory"

	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv6"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/udp"
	"github.com/sagernet/gvisor/pkg/waiter"
)

const nicID = 1

const maxMTU = 65535

// udpRelayIdle tears down a spliced UDP flow that has been silent this long. UDP
// never signals EOF, so without this every direct UDP flow (DNS, QUIC) would leak
// its two copy goroutines, gVisor endpoint and bound socket forever. Live flows
// (QUIC keepalives etc.) reset the timer on each packet.
//
// Five minutes, not the official sixty seconds: long-lived UDP sessions
// that speak rarely (calls on hold, games, push channels) were reaped at
// sixty seconds of silence and had to reconnect. Retained from the
// device-verified fast baseline (3872/3876). The cost is holding each
// silent flow longer, bounded by flows started inside the window.
const udpRelayIdle = 5 * time.Minute

// Dialer opens the real outbound connection for a terminated direct flow. The
// production dialer pins the socket to the physical NIC so it bypasses the TUN;
// tests inject a fake.
type Dialer interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}

type sourceKey struct{}

// Source is the application's end of the connection a Dialer is asked to open
// one for, from the context it is asked with.
func Source(ctx context.Context) netip.AddrPort {
	src, _ := ctx.Value(sourceKey{}).(netip.AddrPort)
	return src
}

type sentKey struct{}

// Sent is what the program has sent so far on the TCP connection that a Dialer is asked to open one for, once that is more
// than so many bytes; it is still to be sent on. nil: nothing more comes, or ctx is over.
func Sent(ctx context.Context, more int) []byte {
	if sent, ok := ctx.Value(sentKey{}).(func(context.Context, int) []byte); ok {
		return sent(ctx, more)
	}
	return nil
}

// Waiter is a Dialer that has some of what it opens wait first, for longer than opening it may take.
type Waiter interface {
	Wait(ctx context.Context, network, addr string) error
}

// Stats are the engine's counters for the control plane.
type Stats struct {
	TCP      uint64 `json:"tcp"`
	UDP      uint64 `json:"udp"`
	DialFail uint64 `json:"dial_fail"`
}

// Engine is a gVisor netstack that terminates and re-dials direct flows.
type Engine struct {
	stack     *stack.Stack
	ep        *line
	dialer    Dialer
	out       func([]byte) error // write a stack-produced packet to the TUN
	dialTO    time.Duration
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex // serializes relay registration with Close
	relays    sync.WaitGroup
	conns     map[*relayConn]struct{} // every live relay, for whole-engine close
	closeOnce sync.Once
	connLog   atomic.Pointer[connLogger] // nil: no per-connection logging
	gen       atomic.Uint64              // run generation new flows are tagged with (3913)

	// The connections to this machine's programs (own.go).
	ownMu  sync.RWMutex
	owns   map[ownKey]*own
	anyOwn atomic.Bool

	cTCP, cUDP, cDialFail atomic.Uint64
}

// New builds the engine. mtu is the TUN MTU; dialer opens NIC-bound outbound
// connections; out writes packets the stack produces (e.g. SYN-ACKs, data to
// the app) back to the TUN. A packet is out's until it returns.
func New(mtu uint32, dialer Dialer, out func([]byte) error) (*Engine, error) {
	if err := validateMTU(mtu); err != nil {
		return nil, err
	}
	if dialer == nil {
		return nil, fmt.Errorf("netstack: outbound dialer is required")
	}
	if out == nil {
		return nil, fmt.Errorf("netstack: packet output is required")
	}
	s := stack.New(stack.Options{
		NetworkProtocols: []stack.NetworkProtocolFactory{
			ipv4.NewProtocol, ipv6.NewProtocol,
		},
		TransportProtocols: []stack.TransportProtocolFactory{
			tcp.NewProtocol, udp.NewProtocol,
		},
	})
	ep := newLine(mtu)
	keep := false
	defer func() {
		if !keep {
			ep.Close()
			s.Close()
		}
	}()
	if err := s.CreateNIC(nicID, ep); err != nil {
		return nil, errf("create NIC", err)
	}
	// Accept packets for any address and route everything to our NIC, so the
	// stack will terminate connections to arbitrary destinations.
	if err := s.SetPromiscuousMode(nicID, true); err != nil {
		return nil, errf("promiscuous", err)
	}
	if err := s.SetSpoofing(nicID, true); err != nil {
		return nil, errf("spoofing", err)
	}
	s.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: nicID},
		{Destination: header.IPv6EmptySubnet, NIC: nicID},
	})

	// A connection that has ended is kept for what of it is still on its way, a minute
	// unless told, and until then nothing else is answered from the same port: the
	// stack looks for a listener to hand that to, and there is none here. Between a
	// program and a stack on its own machine nothing is on its way.
	waits := tcpip.TCPTimeWaitTimeoutOption(10 * time.Millisecond)
	if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, &waits); err != nil {
		return nil, errf("the wait after a connection", err)
	}

	window, err := modest(s)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{stack: s, ep: ep, dialer: dialer, out: out, dialTO: 10 * time.Second, ctx: ctx, cancel: cancel,
		conns: make(map[*relayConn]struct{})}

	tcpFwd := tcp.NewForwarder(s, window, 2048, e.onTCP)
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpFwd.HandlePacket)
	udpFwd := udp.NewForwarder(s, e.onUDP)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udpFwd.HandlePacket)
	keep = true
	return e, nil
}

// modest has the connections that programs have with s hold little, so that who sends much is under
// backpressure soon, where memory is short, and returns how much each may be sent at first (0: as the
// stack has it). A megabyte from the start
// and four once busy, as they would, is all that there is, for a dozen uploads. Between a program and
// a stack on its own machine less than a millisecond's traffic is on its way.
func modest(s *stack.Stack) (window int, err error) {
	if !memory.Short() {
		return 0, nil
	}
	in := tcpip.TCPReceiveBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: 32 << 10, Max: 64 << 10}
	out := tcpip.TCPSendBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: 16 << 10, Max: 256 << 10}
	if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, &in); err != nil {
		return 0, errf("what a connection takes in", err)
	}
	if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, &out); err != nil {
		return 0, errf("what a connection gives out", err)
	}
	return in.Default, nil
}

// Inject feeds a raw IP packet (read from the TUN) into the stack. Only direct
// flows should be injected.
func (e *Engine) Inject(pkt []byte) {
	if len(pkt) == 0 {
		return
	}
	e.comes(pkt)
	e.inject(pkt)
}

func (e *Engine) inject(pkt []byte) {
	var proto tcpip.NetworkProtocolNumber
	switch pkt[0] >> 4 {
	case 4:
		proto = header.IPv4ProtocolNumber
	case 6:
		proto = header.IPv6ProtocolNumber
	default:
		return
	}
	pkb := stack.NewPacketBuffer(stack.PacketBufferOptions{
		Payload: buffer.MakeWithData(pkt),
	})
	e.ep.InjectInbound(proto, pkb)
	pkb.DecRef()
}

// Has reports whether a program's TCP connection from src to dst ends here, and is not over.
func (e *Engine) Has(src, dst netip.AddrPort) bool {
	proto := ipv4.ProtocolNumber
	if dst.Addr().Is6() {
		proto = ipv6.ProtocolNumber
	}
	return e.stack.FindTransportEndpoint(proto, tcp.ProtocolNumber, stack.TransportEndpointID{
		LocalAddress: tcpip.AddrFromSlice(dst.Addr().AsSlice()), LocalPort: dst.Port(),
		RemoteAddress: tcpip.AddrFromSlice(src.Addr().AsSlice()), RemotePort: src.Port(),
	}, nicID) != nil
}

// Run pumps packets the stack produces out to the TUN until ctx is done. Call
// it in its own goroutine.
func (e *Engine) Run(ctx context.Context) {
	var pkt []byte // one after another is put together here: a new one for each was a third of what a download had made
	e.ep.each(ctx, func(pkb *stack.PacketBuffer) {
		views, skip := pkb.AsViewList()
		pkt = pkt[:0]
		for v := views.Front(); v != nil; v = v.Next() {
			b := v.AsSlice()
			n := min(skip, len(b))
			skip -= n
			pkt = append(pkt, b[n:]...)
		}
		if e.goes(pkt) {
			_ = e.out(pkt)
		}
	})
}

// DialFrom opens a connection to a program of this machine's, over TCP or UDP, that
// comes from another machine's address: it goes in by the TUN, as that machine's own
// packets would, so that the program, and the firewall before it, see whose it is.
func (e *Engine) DialFrom(ctx context.Context, network string, from netip.Addr, to netip.AddrPort) (net.Conn, error) {
	return e.dialFrom(ctx, &own{network: network, from: netip.AddrPortFrom(from, 0), to: to})
}

func (e *Engine) dialFrom(ctx context.Context, f *own) (net.Conn, error) {
	network, to := f.network, f.to
	kind, proto := tcp.ProtocolNumber, ipv4.ProtocolNumber
	if network == "udp" {
		kind = udp.ProtocolNumber
	}
	if to.Addr().Is6() {
		proto = ipv6.ProtocolNumber
	}
	var wq waiter.Queue
	ep, err := e.stack.NewEndpoint(kind, proto, &wq)
	if err != nil {
		return nil, errf(network, err)
	}
	entry, made := waiter.NewChannelEntry(waiter.WritableEvents | waiter.EventErr | waiter.EventHUp)
	wq.EventRegister(&entry)
	defer wq.EventUnregister(&entry)
	if err = ep.Bind(tcpip.FullAddress{NIC: nicID, Addr: tcpip.AddrFromSlice(f.from.Addr().AsSlice()), Port: f.from.Port()}); err == nil {
		if at, e2 := ep.GetLocalAddress(); e2 == nil {
			f.from = netip.AddrPortFrom(f.from.Addr(), at.Port)
		}
		e.remember(f)
		err = ep.Connect(tcpip.FullAddress{NIC: nicID, Addr: tcpip.AddrFromSlice(to.Addr().AsSlice()), Port: to.Port()})
	}
	if _, waits := err.(*tcpip.ErrConnectStarted); waits {
		select {
		case <-made:
			err = ep.LastError()
		case <-ctx.Done():
			e.forget(f)
			ep.Close()
			return nil, ctx.Err()
		}
	}
	if err != nil {
		e.forget(f)
		ep.Close()
		return nil, errf(network+" to "+to.String(), err)
	}
	c := &Own{wq: &wq, ep: ep, e: e, f: f, still: make(chan struct{})}
	if network == "udp" {
		c.Conn = overUDP(&wq, ep)
	} else {
		c.Conn = overTCP(&wq, ep)
	}
	return c, nil
}

// relayConn is one live relay, registered synchronously when its flow
// is accepted (before its goroutine runs) so Close can enumerate every
// connection — established, still dialling, or not yet spliced — and
// end them all: TCP app ends are aborted (RST to the application, so a
// pooled socket dies at once instead of half-closing on FIN and being
// reused), remotes are closed.
type relayConn struct {
	network string
	dst     string
	src     netip.AddrPort // the application's end, for the dialer's context (Source)
	app     net.Conn
	abort   func() // TCP only: expedited endpoint teardown (RST)
	remote  net.Conn
	// gen is the run generation that created the flow (3913 old-flow
	// cleanup): a tunnel restart or node switch clears the whole
	// previous generation, a screen wake clears only long-idle flows.
	gen uint64
	// lastActive is when a byte last crossed either way (UnixNano),
	// stamped by the splice copies at most once a second per flow.
	lastActive atomic.Int64

	abortOnce sync.Once
}

// touch stamps activity, at most once a second: the idle bound it
// feeds is minutes, and a stamp per chunk would be hot-path work.
func (rc *relayConn) touch() {
	now := time.Now().UnixNano()
	if now-rc.lastActive.Load() >= int64(time.Second) {
		rc.lastActive.Store(now)
	}
}

// SetGeneration tags flows created from now on with gen, the run
// generation (3913). The Android shell sets it once per tunnel run;
// desktop runs leave it zero and clear nothing by generation.
func (e *Engine) SetGeneration(gen uint64) { e.gen.Store(gen) }

// ClearFlows resets every live flow of generation gen (zero: any
// generation) that has been idle since before idleBefore (zero: however
// fresh), and reports how many TCP and UDP flows it took. TCP app ends
// are aborted, so the application's pooled socket dies at once and it
// reconnects instead of reusing a stale connection; remotes are
// closed. It does not stop the engine: flows created afterwards, and
// flows it did not take, carry on. No timer drives it — the shell
// calls it on tunnel stop (previous generation) and on screen wake
// (long-idle only), so it costs nothing while traffic flows.
func (e *Engine) ClearFlows(gen uint64, idleBefore time.Time) (tcp, udp int) {
	e.mu.Lock()
	var take []*relayConn
	for rc := range e.conns {
		if gen != 0 && rc.gen != gen {
			continue
		}
		if !idleBefore.IsZero() && rc.lastActive.Load() >= idleBefore.UnixNano() {
			continue
		}
		take = append(take, rc)
	}
	e.mu.Unlock()
	for _, rc := range take {
		if rc.network == "udp" {
			udp++
		} else {
			tcp++
		}
		rc.abortApp()
		e.mu.Lock()
		remote := rc.remote
		e.mu.Unlock()
		if remote != nil {
			_ = remote.Close()
		}
	}
	if len(take) > 0 {
		log.Printf("[conn] 旧流清理 %d 条 (tcp %d 已 RST, udp %d)", len(take), tcp, udp)
	}
	return tcp, udp
}

// PendingOut is how many stack-produced packets still wait to be
// written to the TUN: a caller resetting flows on the way out waits
// for it to drain (bounded) so the resets reach the applications
// before the adapter closes.
func (e *Engine) PendingOut() int { return e.ep.NumQueued() }

// abortOnceDo sends the reset at most once, however many teardown
// paths (engine close, splice error, dial failure) race to it.
func (rc *relayConn) abortOnceDo() {
	if rc.abort != nil {
		rc.abortOnce.Do(rc.abort)
	}
}

// abortApp ends the app side with a reset when it can, else closes it.
func (rc *relayConn) abortApp() {
	rc.abortOnceDo()
	_ = rc.app.Close()
}

// Close releases the stack, ending every registered connection first
// and logging how many there were.
func (e *Engine) Close() {
	e.closeOnce.Do(func() {
		e.ep.Attach(nil) // of a stack that is closed the first fragment takes a lock for good, and the next waits for that
		e.mu.Lock()
		e.cancel()
		conns := make([]*relayConn, 0, len(e.conns))
		for rc := range e.conns {
			conns = append(conns, rc)
		}
		e.mu.Unlock()
		var nTCP, nUDP int
		for _, rc := range conns {
			if rc.network == "udp" {
				nUDP++
			} else {
				nTCP++
			}
			rc.abortApp()
			if rc.remote != nil {
				_ = rc.remote.Close()
			}
		}
		if len(conns) > 0 {
			log.Printf("[conn] netstack 关闭全部连接 %d 条 (tcp %d 已 RST, udp %d)", len(conns), nTCP, nUDP)
		}
		e.ep.Close()
		e.stack.Close()
		e.relays.Wait()
	})
}

// register records rc as live, or reports the engine already closed
// (the caller then aborts the app end itself). Registration happens in
// the forwarder callback, before the relay goroutine starts, so a flow
// accepted just before Close is still enumerated by it.
func (e *Engine) register(rc *relayConn) bool {
	rc.gen = e.gen.Load()
	rc.lastActive.Store(time.Now().UnixNano())
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx.Err() != nil {
		return false
	}
	e.conns[rc] = struct{}{}
	e.relays.Add(1)
	return true
}

func (e *Engine) unregister(rc *relayConn) {
	e.mu.Lock()
	delete(e.conns, rc)
	e.mu.Unlock()
	e.relays.Done()
}

// Snapshot returns the engine counters.
func (e *Engine) Snapshot() Stats {
	return Stats{TCP: e.cTCP.Load(), UDP: e.cUDP.Load(), DialFail: e.cDialFail.Load()}
}

func (e *Engine) onTCP(r *tcp.ForwarderRequest) {
	if memory.Full() || !memory.Take(connectionCost) {
		r.Complete(false) // without a word: the program asks again in a second
		return
	}
	id := r.ID()
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		r.Complete(true) // send RST
		return
	}
	r.Complete(false)
	// Keep the endpoint: Abort is the RST the app gets when the remote
	// side dies (token rotation, core rebuild, dial failure) — a plain
	// Close is a FIN, and pooled sockets survive FIN half-closed.
	rc := &relayConn{network: "tcp", dst: dstOf(id), src: srcOf(id),
		app: overTCP(&wq, ep), abort: ep.Abort}
	if !e.register(rc) {
		rc.abortApp()
		return
	}
	go e.relay(rc)
}

const connectionCost = 64 << 10 // what a program's connection takes, with nothing on its way yet

func (e *Engine) onUDP(r *udp.ForwarderRequest) bool {
	if memory.Full() || !memory.Take(connectionCost) {
		return true // as lost
	}
	id := r.ID()
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		return false
	}
	ep.SocketOptions().SetReceiveBufferSize(ferry.Room/4, true) // of this program's own memory, on a phone too
	rc := &relayConn{network: "udp", dst: dstOf(id), src: srcOf(id), app: overUDP(&wq, ep)}
	if !e.register(rc) {
		_ = rc.app.Close()
		return true
	}
	go e.relay(rc)
	return true
}

// relay dials the destination (bound to the physical NIC) and splices it with
// the terminated app connection. rc is already registered (which also
// counted it among the relays and refused a closed engine, before its
// goroutine ran); relay owns unregistering it.
func (e *Engine) relay(rc *relayConn) {
	network, app, dst := rc.network, rc.app, rc.dst
	defer e.unregister(rc)
	defer app.Close()
	// A panic in one flow's relay must not take the whole core (and, on
	// Android, the :tun process) down with it: log it and drop the flow.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[conn] relay panic 已兜底 %s %s: %v", network, dst, r)
			rc.abortApp()
		}
	}()
	stopApp := context.AfterFunc(e.ctx, rc.abortApp)
	defer stopApp()
	cl := e.connLog.Load()
	started := time.Now()
	of := context.WithValue(e.ctx, sourceKey{}, rc.src)
	if c, ok := app.(stackTCP); ok {
		of = context.WithValue(of, sentKey{}, c.sent)
	}
	if w, ok := e.dialer.(Waiter); ok && w.Wait(of, network, dst) != nil {
		e.cDialFail.Add(1)
		return
	}
	ctx, cancel := context.WithTimeout(of, e.dialTO)
	remote, err := e.dialer.DialContext(ctx, network, dst)
	cancel()
	if err != nil {
		e.cDialFail.Add(1)
		cl.dialFailed(network, dst, err)
		// The handshake already completed toward the app; a FIN here
		// reads as an established-then-closed pool entry. RST it, as a
		// refused connection would.
		rc.abortApp()
		return
	}
	e.mu.Lock()
	rc.remote = remote
	closed := e.ctx.Err() != nil
	e.mu.Unlock()
	defer remote.Close()
	if closed {
		rc.abortApp()
		return
	}
	stopRemote := context.AfterFunc(e.ctx, func() { _ = remote.Close() })
	defer stopRemote()
	if network == "udp" {
		e.cUDP.Add(1)
	} else {
		e.cTCP.Add(1)
	}
	if network == "udp" {
		ferry.MakeRoom(remote)
	}
	cl.established(network, dst)
	idle := time.Duration(0)
	if network == "udp" {
		idle = udpRelayIdle
	}
	var on256 func(time.Time)
	if cl != nil && network == "tcp" {
		on256 = func(at time.Time) { cl.downMark256(network, dst, started, at) }
	}
	r := spliceStats(app, remote, idle, rc.abortOnceDo, on256, rc.touch)
	cl.closed(network, dst, started, r, e.ctx.Err() != nil)
}

// spliceResult is one spliced flow's outcome, for the connection log:
// bytes each way, which side finished first and with what, and when the
// last byte crossed (a UDP flow reaped after five silent minutes lived
// only until its last packet).
type spliceResult struct {
	up, down        int64 // app->remote, remote->app, as accepted by the write side
	firstFromRemote bool
	firstErr        error
	// firstEndpoint is whose read or write failed first:
	// "app-read", "app-write", "remote-read" or "remote-write".
	// The copy direction alone mislabels a write failure: writing
	// to a reset remote happens in the app->remote copy, and
	// writing to a reset app in the remote->app copy (3886).
	firstEndpoint string
	lastActive    time.Time
	// firstDownAt is when the first remote->app byte was read
	// (3890 diagnostic): close time minus start hides where a
	// small flow waited; first-byte time names the wait segment.
	// Zero when no downlink byte ever arrived.
	firstDownAt time.Time
	// downMarks is when cumulative downlink crossed 64KB, 256KB
	// and 1MB (3891 diagnostic): first byte says when the wait
	// ended, milestones say how the first batch ramped. Zero
	// entries never crossed. stallN/stallMax count downlink read
	// gaps over 500ms after the first byte.
	downMarks [3]time.Time
	stallN    int
	stallMax  time.Duration
}

// downDiag tracks downlink milestones and stall gaps for one
// flow (3891). observe is called per downlink read chunk with
// the cumulative write-accepted total; it reports whether this
// chunk crossed 256KB so the caller can emit the instant line.
type downDiag struct {
	marks    [3]time.Time
	lastRead time.Time
	stallN   int
	stallMax time.Duration
}

var downMarkBytes = [3]int64{64 << 10, 256 << 10, 1 << 20}

func (d *downDiag) observe(now time.Time, total int64) (crossed256 bool) {
	if !d.lastRead.IsZero() {
		if gap := now.Sub(d.lastRead); gap > 500*time.Millisecond {
			d.stallN++
			if gap > d.stallMax {
				d.stallMax = gap
			}
		}
	}
	d.lastRead = now
	for i, th := range downMarkBytes {
		if d.marks[i].IsZero() && total >= th {
			d.marks[i] = now
			if i == 1 {
				crossed256 = true
			}
		}
	}
	return crossed256
}

// splice copies bytes in both directions until either side closes. When idle > 0
// (UDP) each direction uses an idle read deadline so a quiet flow is reaped, since
// UDP never signals EOF on its own; TCP (idle == 0) relies on EOF/CloseWrite.
// TCP has no idle timeout here: a silent long-lived connection stays up until
// a side closes it or the engine stops.
func splice(a, b net.Conn, idle time.Duration) { spliceStats(a, b, idle, nil, nil, nil) }

// spliceStats splices a (app side) with b (remote). abortA, when set,
// ends the app side with a reset on any copy error — the remote dying
// (stream token rotated, target reset) must kill the pooled app socket
// at once, not half-close it with FIN for the pool to reuse. A clean
// remote EOF still half-closes gracefully.
func spliceStats(a, b net.Conn, idle time.Duration, abortA func(), on256 func(time.Time), touch func()) spliceResult {
	type dirResult struct {
		fromRemote bool
		bytes      int64
		err        error
		endpoint   string
		lastActive time.Time
		firstAt    time.Time
		diag       downDiag
	}
	done := make(chan dirResult, 2)
	// Shared last-activity for the UDP idle reap: a flow is silent only
	// when BOTH directions are. Per-direction deadlines alone reaped a
	// flow whose application side said nothing for udpRelayIdle while
	// the far end was still streaming down.
	var sharedActive atomic.Int64
	sharedActive.Store(time.Now().UnixNano())
	cp := func(dst, src net.Conn, fromRemote bool) {
		dstName, srcName := "app", "remote"
		if !fromRemote {
			dstName, srcName = "remote", "app"
		}
		var n int64
		var err error
		var endpoint string
		var last time.Time
		var firstAt time.Time
		var diag downDiag
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[conn] splice panic 已兜底: %v", r)
				if abortA != nil {
					abortA()
				}
				_ = a.Close()
				_ = b.Close()
				done <- dirResult{fromRemote: fromRemote, bytes: n, err: fmt.Errorf("panic: %v", r), endpoint: endpoint, lastActive: last, firstAt: firstAt, diag: diag}
			}
		}()
		if idle > 0 {
			n, err, endpoint, last, firstAt = copyIdleStats(dst, src, dstName, srcName, idle, &sharedActive, touch)
		} else {
			var cb func(time.Time)
			var dg *downDiag
			if fromRemote {
				cb = on256
				dg = &diag
			}
			n, err, endpoint, firstAt = copyEndpoint(dst, src, dstName, srcName, dg, cb, touch)
			if n > 0 {
				last = time.Now()
			}
			if err != nil {
				if abortA != nil {
					abortA() // RST the app: remote died, pool must not reuse
				}
				_ = a.Close()
				_ = b.Close()
				done <- dirResult{fromRemote: fromRemote, bytes: n, err: err, endpoint: endpoint, lastActive: last, firstAt: firstAt, diag: diag}
				return
			}
		}
		// Unblock the other direction.
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
		done <- dirResult{fromRemote: fromRemote, bytes: n, err: err, endpoint: endpoint, lastActive: last, firstAt: firstAt, diag: diag}
	}
	go cp(a, b, true)  // remote -> app
	go cp(b, a, false) // app -> remote
	first := <-done
	second := <-done
	r := spliceResult{firstFromRemote: first.fromRemote, firstErr: first.err, firstEndpoint: first.endpoint}
	for _, d := range []dirResult{first, second} {
		if d.fromRemote {
			r.down = d.bytes
			r.firstDownAt = d.firstAt
			r.downMarks = d.diag.marks
			r.stallN = d.diag.stallN
			r.stallMax = d.diag.stallMax
		} else {
			r.up = d.bytes
		}
		if d.lastActive.After(r.lastActive) {
			r.lastActive = d.lastActive
		}
	}
	return r
}

// spliceBufPool recycles the splice copy buffers: io.Copy
// allocated 32 KiB per direction per flow, churn the short-flow
// storm paid in GC. Neither end of a splice offers WriterTo or
// ReaderFrom (the app end is gonet, the remote a stream or a
// protected TCP socket read through gonet), so the manual loop
// is the generic io.Copy path with the failing endpoint named.
var spliceBufPool = sync.Pool{New: func() any {
	b := make([]byte, 32*1024)
	return &b
}}

// copyEndpoint copies src->dst until EOF or error, naming the
// endpoint whose read or write failed ("app-read" and kin).
// Bytes count as the write side accepted them.
// diag, when non-nil (downlink only), observes each chunk for
// the 3891 milestones/stalls; on256 fires once at the 256KB
// crossing. Both nil on the uplink: zero behaviour change.
func copyEndpoint(dst, src net.Conn, dstName, srcName string, diag *downDiag, on256 func(time.Time), touch func()) (total int64, err error, endpoint string, firstAt time.Time) {
	bufp := spliceBufPool.Get().(*[]byte)
	defer spliceBufPool.Put(bufp)
	buf := *bufp
	for {
		nr, rerr := src.Read(buf)
		if nr > 0 && touch != nil {
			touch()
		}
		if nr > 0 && firstAt.IsZero() {
			firstAt = time.Now()
		}
		if nr > 0 {
			for off := 0; off < nr; {
				nw, werr := dst.Write(buf[off:nr])
				if nw > 0 {
					off += nw
					total += int64(nw)
				}
				if werr != nil {
					return total, werr, dstName + "-write", firstAt
				}
				if nw == 0 {
					return total, io.ErrShortWrite, dstName + "-write", firstAt
				}
			}
			if diag != nil {
				now := time.Now()
				if diag.observe(now, total) && on256 != nil {
					on256(now)
				}
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, nil, srcName + "-read", firstAt
			}
			return total, rerr, srcName + "-read", firstAt
		}
	}
}

// copyIdle copies src->dst, resetting an idle read deadline before each read so a
// flow that goes silent for idle is torn down (the caller then closes dst, which
// unblocks the opposite direction). One datagram per Read preserves UDP boundaries.
func copyIdle(dst, src net.Conn, idle time.Duration) {
	var shared atomic.Int64
	shared.Store(time.Now().UnixNano())
	copyIdleStats(dst, src, "dst", "src", idle, &shared, nil)
}

// sharedActive is the flow's last-activity instant across both
// directions: this direction's read deadline firing is a reap only when
// the other direction has also been silent for idle; otherwise the
// deadline extends to sharedActive+idle and the flow lives.
func copyIdleStats(dst, src net.Conn, dstName, srcName string, idle time.Duration, sharedActive *atomic.Int64, touch func()) (total int64, err error, endpoint string, lastActive time.Time, firstAt time.Time) {
	// 16 KiB, not 64: silent flows are held for udpRelayIdle (five
	// minutes), and two of these buffers ride every held flow. A datagram
	// larger than the buffer is truncated by the read; through a 1380-MTU
	// TUN and ordinary path MTUs that does not occur in practice.
	buf := make([]byte, 16*1024)
	for {
		_ = src.SetReadDeadline(time.Now().Add(idle))
		n, rerr := src.Read(buf)
		if n > 0 && firstAt.IsZero() {
			firstAt = time.Now()
		}
		if (n > 0 || rerr == nil) && touch != nil {
			touch()
		}
		if n > 0 || rerr == nil { // zero-length UDP datagrams are still messages
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return total, werr, dstName + "-write", lastActive, firstAt
			}
			total += int64(n)
			lastActive = time.Now()
			sharedActive.Store(lastActive.UnixNano())
		}
		if rerr != nil {
			if isTimeout(rerr) {
				if quiet := time.Since(time.Unix(0, sharedActive.Load())); quiet < idle {
					continue // the other direction is still alive
				}
			}
			return total, rerr, srcName + "-read", lastActive, firstAt // EOF, idle timeout, or closed
		}
	}
}

// dstOf renders the destination a flow was opened to: in gVisor's forwarder the
// connection's LocalAddress/LocalPort is the address the app dialed.
func dstOf(id stack.TransportEndpointID) string {
	ip := net.IP(id.LocalAddress.AsSlice())
	return net.JoinHostPort(ip.String(), strconv.Itoa(int(id.LocalPort)))
}

// srcOf is where the application's end is: the stack's remote one.
func srcOf(id stack.TransportEndpointID) netip.AddrPort {
	a, _ := netip.AddrFromSlice(id.RemoteAddress.AsSlice())
	return netip.AddrPortFrom(a, id.RemotePort)
}

func errf(what string, e tcpip.Error) error {
	return &stackError{what: what, msg: e.String()}
}

type stackError struct{ what, msg string }

func (e *stackError) Error() string { return "netstack: " + e.what + ": " + e.msg }
