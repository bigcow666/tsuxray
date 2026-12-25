// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

// Reliable streams over a session (crypto.CapStream). The client takes an
// application's TCP connection where it starts and opens a stream for it; the
// server opens the TCP connection to where it was going and splices the two.
// The long way between them is the stream layer's: loss there is repaired by
// retransmission and the rate set by its own congestion control, so it is not
// the application's TCP, end to end across a lossy path, that sets the speed.
//
// A client's streams belong to a stream connection named by a token the client
// draws, not to a session: a re-handshake to the same server keeps them, and
// the server answers on whichever session the client last used.

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/internal/obfs"
	rstream "github.com/AFK-in-RL/tsubasa/internal/stream"
	"github.com/AFK-in-RL/tsubasa/link"

	"github.com/AFK-in-RL/tsubasa/internal/cc"
)

const (
	streamDialTimeout = 10 * time.Second
	streamIdle        = 2 * time.Minute  // a stream connection nothing has arrived on for this long is closed
	streamKeepalive   = 20 * time.Second // and its client pings it this often while streams are open

	resetDialFailed byte = 1
	resetTarget     byte = 3 // the target's connection failed or was reset
)

// ErrNoStreams says the session cannot carry streams: the server does not take
// them, or there is no session yet.
var ErrNoStreams = errors.New("relay: the server does not take streams")

// ErrOldStreams is the ErrNoStreams of a server of 1.0.0-rc.2: it takes that
// release's streams, whose packets are not the ones this build reads.
var ErrOldStreams = fmt.Errorf("%w this build reads: it is 1.0.0-rc.2 to rc.2.5, and both ends need 1.0.0-rc.3 or later", ErrNoStreams)

// capOldStream is how 1.0.0-rc.2 and its patch releases announced their
// streams: bits 1 and 2, which 310 leaves unused (crypto). Kept so a peer
// announcing them without CapStream is still recognised (PeerOldStreams).
const capOldStream = crypto.Caps(1<<1 | 1<<2)

// noStreams is why the current session carries no streams.
func (c *Client) noStreams() error {
	if c.PeerOldStreams() {
		return ErrOldStreams
	}
	return ErrNoStreams
}

// PeerOldStreams says whether the current session's peer announced the
// streams of 1.0.0-rc.2 (bits 1 and 2) and not this build's
// (crypto.CapStream): such a peer takes streams this build cannot speak,
// so the session carries packets only. False with no session, and for a
// peer that announced neither -- one that simply does not take streams.
func (c *Client) PeerOldStreams() bool {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	return l != nil && l.PeerAnnounced(capOldStream) && !l.Has(crypto.CapStream)
}

// ---- server ----

type streamKey struct {
	key   *serverKey
	token uint32
}

const (
	segmentMaxLoss = 0.05 // packet loss above which batches go unsegmented
)

// serverStreams is one client's stream connection on a server.
type serverStreams struct {
	conn *rstream.Conn
	cur  atomic.Pointer[serverSession] // the session the client last sent a stream packet on
	path streamPath

	// Used by the connection's goroutine alone, for SendBatch.
	batch *batchWriter
	wires [][]byte
	addrs []*net.UDPAddr
}

// onStream hands a stream packet to its client's stream connection, starting
// one for a token not seen before.
func (s *Server) onStream(ctx context.Context, ss *serverSession, ev link.Event) {
	if !s.cfg.Streams {
		if up, ok := ss.upstream().(bareUpstream); ok {
			up.bareUp(ev.Token, ev.Data) // not a stream of this server's: payload it carries, sent bare
		}
		return
	}
	k := streamKey{ss.key, ev.Token}
	s.streamMu.Lock()
	st := s.streamConns[k]
	s.streamMu.Unlock()
	if st == nil {
		if ctx.Err() != nil {
			// The server is stopping: one started now would end at once, and
			// the client's next report would reach one that never sent what
			// it names.
			return
		}
		st = s.newServerStreams(ctx, k, ss, ev.Token)
	}
	st.cur.Store(ss)
	st.conn.Receive(ev.Data)
}

// newServerStreams starts the stream connection for a token not seen before
// (or returns the one another packet just started).
func (s *Server) newServerStreams(ctx context.Context, k streamKey, ss *serverSession, token uint32) *serverStreams {
	var addr netip.Addr
	if peer, _ := ss.snapshot(); peer != nil {
		addr = peer.AddrPort().Addr().Unmap()
	}
	resume, level := s.recallPath(ss.key, addr, token>>28, time.Now())
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	st := s.streamConns[k]
	if st == nil {
		if s.streamConns == nil {
			s.streamConns = make(map[streamKey]*serverStreams)
		}
		st = &serverStreams{batch: newBatchWriter(s.conn)}
		st.cur.Store(ss)
		var sendBatch func([][]byte, []bool) error
		if st.batch != nil {
			sendBatch = func(pkts [][]byte, filler []bool) error { return s.sendStreamBatch(st, token, pkts, filler) }
		}
		st.conn = rstream.New(rstream.Config{
			Client:       false,
			Send:         func(p []byte, filler bool) error { return s.sendStream(st, token, p, filler) },
			SendBatch:    sendBatch,
			MaxPacket:    func() int { return st.cur.Load().link.MaxStreamPayload() },
			Overhead:     ss.link.StreamOverhead(),
			Path:         func() *cc.Estimator { return st.path.of(st.cur.Load().link) },
			Reporting:    func(again bool) { st.cur.Load().link.ReportNow(again) },
			Reserve:      s.streamReserve(st),
			IdleTimeout:  streamIdle,
			TailRepair:   !s.cfg.NoTailRepair,
			StreamWindow: s.cfg.StreamWindow,
			ConnWindow:   s.cfg.ConnWindow,
			SendBuffer:   s.cfg.StreamSendBuffer,
			Resume:       resume,
			Logf:         s.cfg.logf,
		})
		st.path.conn.Store(st.conn)
		s.streamConns[k] = st
		go s.acceptStreams(ctx, k, st)
		go s.watchPath(ss.key, addr, token>>28, level, st.conn)
		traceStream(s.cfg.logf, fmt.Sprintf("to %v", addr), st.conn)
	}
	return st
}

func (s *Server) sendStream(st *serverStreams, token uint32, p []byte, filler bool) error {
	ss := st.cur.Load()
	w, err := ss.link.EncodeStream(token, p, filler)
	if err != nil {
		return err
	}
	ss.sent.Add(1)
	peer, _ := ss.snapshot()
	w, peer = s.outbound(ss, w, peer)
	if bw, ok := s.conn.(bareWriter); ok {
		_, err = bw.writeBareToUDP(w, peer) // the wire is a chain's: its hops repair no stream packet
		return err
	}
	_, err = s.conn.WriteToUDP(w, peer)
	return err
}

// batchRoom is where a batch's datagrams are built, each in its place from
// the first byte on the wire to the last: sent, it is another batch's.
var batchRoom = sync.Pool{New: func() any { return new([64][2048]byte) }}

// sendStreamBatch seals stream packets and sends them in one system call.
func (s *Server) sendStreamBatch(st *serverStreams, token uint32, pkts [][]byte, filler []bool) error {
	ss := st.cur.Load()
	ss.sent.Add(1)
	peer, _ := ss.snapshot()
	st.wires, st.addrs = st.wires[:0], st.addrs[:0]
	room := batchRoom.Get().(*[64][2048]byte)
	defer batchRoom.Put(room)
	var shape wireShaper
	if ss.key != nil {
		shape = ss.key.obf
	}
	front := 0 // what goes ahead of the sealed packet, in its place
	in, inPlace := shape.(*obfs.Obfuscator)
	if inPlace {
		front = in.Overhead()
	}
	var firstErr error
	now := time.Now()
	for i, p := range pkts {
		var b []byte
		if i < len(room) {
			b = room[i][:front]
		} else {
			b = make([]byte, front)
		}
		w, err := ss.link.AppendStream(b, token, p, filler[i], now)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		st.addrs = append(st.addrs, ss.leaving(w[front:], peer))
		if inPlace {
			in.WrapIn(w)
		} else if shape != nil {
			w = shape.Wrap(w)
		}
		st.wires = append(st.wires, w)
	}
	// Segmented runs go only while the connection loses few packets: a run
	// is lost whole where a queueing discipline drops it or a burst takes
	// it, and on a path losing many, repairs and recovery count on packets
	// lost one by one (on a netem path losing a fifth, runs of 8 cost a tenth
	// of the rate and 64 kB responses' p90 went from 510 to 800 ms; at 1 %
	// they cost nothing measurable).
	if err := st.batch.write(st.wires, st.addrs, st.conn.PacketLoss() < segmentMaxLoss); err != nil {
		return err
	}
	if err := st.batch.takeRefusal(); err != nil {
		s.cfg.logf("UDP segmentation offload refused (%v): sending stream packets one message each", err)
	}
	clear(st.wires)
	clear(st.addrs)
	return firstErr
}

// acceptStreams opens the connection each new stream asks for, until the
// stream connection closes (idle, or the server stopping).
func (s *Server) acceptStreams(ctx context.Context, k streamKey, st *serverStreams) {
	stop := context.AfterFunc(ctx, func() { st.conn.Close() })
	defer stop()
	for {
		str, err := st.conn.Accept(ctx)
		if err != nil {
			break
		}
		go s.serveStream(ctx, str, k.key.name)
	}
	st.conn.Close()
	s.streamMu.Lock()
	if s.streamConns[k] == st {
		delete(s.streamConns, k)
	}
	s.streamMu.Unlock()
}

func (s *Server) serveStream(ctx context.Context, str *rstream.Stream, user string) {
	ctx = context.WithValue(ctx, userOf{}, user)
	if target, ok := strings.CutPrefix(str.Addr(), udpPrefix); ok {
		s.serveUDP(ctx, str, target, user)
		return
	}
	dctx, cancel := context.WithTimeout(ctx, streamDialTimeout)
	dial := s.streamDial
	if dial == nil {
		dial = s.dialTarget("tcp")
	}
	conn, err := dial(dctx, str.Addr())
	cancel()
	if err != nil {
		if n, due := s.streamFails.count(time.Now()); due {
			s.cfg.logf("%d stream connection(s) failed, the latest to %q: %v", n, str.Addr(), err)
		}
		str.Reset(resetDialFailed)
		return
	}
	f := s.openFlow(user, "tcp", str.Addr())
	defer s.closeFlow(f)
	spliceStream(str, conn, f)
}

// userOf is the key under which a connection's context carries the name of
// the client it was opened for.
type userOf struct{}

// DialUser is the name of the client a connection is opened for, for a
// Config.Dial: "" for the shared password's.
func DialUser(ctx context.Context) (name string, ok bool) {
	name, ok = ctx.Value(userOf{}).(string)
	return name, ok
}

// udpPrefix opens a stream for datagrams to the address after it
// (crypto.CapDatagram).
const udpPrefix = "udp:"

// udpFlowIdle closes a UDP flow nothing has crossed for this long, either way:
// UDP never says it is done.
const udpFlowIdle = 2 * time.Minute

// serveUDP keeps a UDP socket to target for a stream opened to it, and
// carries datagrams between the two until the stream closes or the flow has
// been idle for udpFlowIdle.
func (s *Server) serveUDP(ctx context.Context, str *rstream.Stream, target, user string) {
	dctx, cancel := context.WithTimeout(ctx, streamDialTimeout)
	dial := s.udpDial
	if dial == nil {
		dial = s.dialTarget("udp")
	}
	conn, err := dial(dctx, target)
	cancel()
	if err != nil {
		if n, due := s.streamFails.count(time.Now()); due {
			s.cfg.logf("%d stream connection(s) failed, the latest to %q: %v", n, str.Addr(), err)
		}
		str.Reset(resetDialFailed)
		return
	}
	f := s.openFlow(user, "udp", target)
	defer s.closeFlow(f)
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	idleFor := s.udpIdle
	if idleFor == 0 {
		idleFor = udpFlowIdle
	}
	idle := func() bool { return time.Since(time.Unix(0, last.Load())) >= idleFor }
	tick := min(idleFor/4, 10*time.Second)
	done := make(chan struct{})
	go func() { // target -> stream
		defer close(done)
		buf := make([]byte, 65535)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(tick))
			n, err := conn.Read(buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() && !idle() {
					continue
				}
				_ = str.Close() // the far end of the stream reads the end of the flow
				return
			}
			last.Store(time.Now().UnixNano())
			f.down.Add(uint64(n))
			if err := str.SendDatagram(buf[:n]); err != nil && !errors.Is(err, rstream.ErrDatagramTooLarge) {
				return
			}
		}
	}()
	for { // stream -> target
		_ = str.SetReadDeadline(time.Now().Add(tick))
		p, err := str.ReadDatagram()
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) && !idle() {
				continue
			}
			break
		}
		last.Store(time.Now().UnixNano())
		f.up.Add(uint64(len(p)))
		_, _ = conn.Write(p) // a datagram the target's host refuses is lost, as UDP's are
	}
	_ = conn.Close()
	_ = str.Close()
	<-done
}

// dialTarget connects where a stream asks to go, resolving names here at the
// server. It will not connect to the server's own loopback, link-local or
// unspecified addresses: a stream is someone else's request, and those are the
// server's private business. Nor, unless clients are to reach each other, to
// an inner address a client holds.
func (s *Server) dialTarget(network string) func(context.Context, string) (net.Conn, error) {
	if dial := s.cfg.Dial; dial != nil {
		return func(ctx context.Context, addr string) (net.Conn, error) { return dial(ctx, network, addr) }
	}
	d := net.Dialer{Timeout: streamDialTimeout, Control: func(n, address string, c syscall.RawConn) error {
		if err := refuseLocalTarget(n, address, c); err != nil {
			return err
		}
		if ap, err := netip.ParseAddrPort(address); err == nil && s.hub != nil && !s.cfg.ClientToClient && s.hub.holds(ap.Addr().Unmap()) {
			return fmt.Errorf("refusing a stream to %v, a client's address: -client-to-client lets it through", ap.Addr())
		}
		return nil
	}}
	return func(ctx context.Context, addr string) (net.Conn, error) { return d.DialContext(ctx, network, addr) }
}

func refuseLocalTarget(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	a := ap.Addr().Unmap()
	if a.IsLoopback() || a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsMulticast() {
		return fmt.Errorf("refusing a stream to %v", a)
	}
	return nil
}

// spliceStream copies both ways between a stream and a TCP connection,
// passing a half-close on as one and an error as a reset.
func spliceStream(str *rstream.Stream, conn net.Conn, f *flow) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // stream -> target
		defer wg.Done()
		if _, err := io.Copy(counted{conn, &f.up}, str); err != nil {
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetLinger(0) // the target sees a reset, as the stream was
			}
			_ = conn.Close()
			return
		}
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = conn.Close()
		}
	}()
	go func() { // target -> stream
		defer wg.Done()
		if _, err := io.Copy(counted{str, &f.down}, conn); err != nil {
			str.Reset(resetTarget)
			return
		}
		_ = str.CloseWrite()
	}()
	wg.Wait()
	_ = str.Close()
	_ = conn.Close()
}

// closeStreams ends every stream connection (the server stopping).
func (s *Server) closeStreams() {
	s.streamMu.Lock()
	conns := make([]*serverStreams, 0, len(s.streamConns))
	for _, st := range s.streamConns {
		conns = append(conns, st)
	}
	s.streamMu.Unlock()
	for _, st := range conns {
		st.conn.Close()
	}
}

// ---- client ----

// clientStreams is a client's stream connection, bound to the server it was
// made with.
type clientStreams struct {
	conn   *rstream.Conn
	token  uint32
	server string
	path   streamPath
	wires  [][]byte // SendBatch scratch, the connection's goroutine alone
	room   []byte   // sendStream's
	// lastRecv is when a stream packet last arrived on this connection
	// (Unix nanoseconds), set at creation and refreshed by onStream. The
	// server closes its end after streamIdle with nothing arriving; if this
	// process was frozen (Doze) past that, the server has forgotten the
	// token, and reusing it would start a fresh server connection whose
	// packet numbers this end has already seen and drops as duplicates —
	// a zombie that never delivers and never idles out. So a connection
	// nothing has arrived on for streamIdle is replaced, token and all,
	// before it is used again.
	lastRecv atomic.Int64
}

// stale says nothing has arrived on the connection for longer than
// streamIdle, so the server has closed (or is about to close) its end.
func (cs *clientStreams) stale(now time.Time) bool {
	return now.Sub(time.Unix(0, cs.lastRecv.Load())) > streamIdle
}

// streamPath is the account of the path a stream connection's packets go
// on, as the connection reads it each turn. A link it has not gone by
// before is made to keep one: asked for reports of what this end sends, and
// to wake the connection when one has come. The connection's goroutine
// alone uses it.
type streamPath struct {
	link *link.Link
	none *cc.Estimator // for when there is no link: an account that hears nothing
	conn atomic.Pointer[rstream.Conn]
}

// wake has the connection take a turn, once there is one: the account is
// first read while the connection is being made.
func (p *streamPath) wake() {
	if c := p.conn.Load(); c != nil {
		c.Wake()
	}
}

func (p *streamPath) of(l *link.Link) *cc.Estimator {
	if l == nil {
		if p.none == nil {
			p.none = cc.New()
		}
		return p.none
	}
	if l != p.link {
		p.link = l
		l.WantReports(link.ReportEvery) // and between those, one with each of the connection's own (ReportNow)
		l.OnReport(p.wake)
	}
	return l.Steady()
}

// StreamsAvailable says whether the current session carries streams.
func (c *Client) StreamsAvailable() bool {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	return l != nil && l.Has(crypto.CapStream)
}

// DatagramsAvailable says whether the session carries UDP as datagrams on
// streams (crypto.CapDatagram).
func (c *Client) DatagramsAvailable() bool {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	return l != nil && l.Has(crypto.CapStream) && l.Has(crypto.CapDatagram)
}

// ErrDatagramTooLarge is what SendDatagram returns for a datagram that does
// not fit in one of the connection's packets: lost, as one past a path's MTU
// would be, and the flow goes on.
var ErrDatagramTooLarge = rstream.ErrDatagramTooLarge

// DatagramFlow is a stream opened to carry UDP (OpenUDP).
type DatagramFlow interface {
	SendDatagram(p []byte) error
	ReadDatagram() ([]byte, error)
	SetReadDeadline(t time.Time) error
	Close() error
}

// OpenUDP opens a stream for datagrams to addr (host:port), to which the
// server keeps a UDP socket.
func (c *Client) OpenUDP(addr string) (DatagramFlow, error) {
	if !c.DatagramsAvailable() {
		return nil, c.noStreams()
	}
	cs := c.streamConn()
	if cs == nil {
		return nil, c.noStreams()
	}
	f, err := cs.conn.Open(udpPrefix + addr)
	if err != nil {
		return nil, err
	}
	e := c.noteStreamOpened(cs, addr)
	e.datagram.Store(true)
	return &watchedFlow{DatagramFlow: f, c: c, cs: cs, e: e}, nil
}

// OpenStream opens a stream to addr (host:port), which the server connects to.
// It returns at once: what is written goes out with the request, and a target
// the server cannot reach shows as a reset on the first Read.
func (c *Client) OpenStream(addr string) (net.Conn, error) {
	if !c.StreamsAvailable() {
		return nil, c.noStreams()
	}
	cs := c.streamConn()
	if cs == nil {
		return nil, c.noStreams()
	}
	conn, err := cs.conn.Open(addr)
	if err != nil {
		return nil, err
	}
	return &watchedStream{Conn: conn, c: c, cs: cs, e: c.noteStreamOpened(cs, addr)}, nil
}

// StreamsOpen counts the streams open on the client's stream connection.
func (c *Client) StreamsOpen() int {
	c.streamMu.Lock()
	cs := c.streams
	c.streamMu.Unlock()
	if cs == nil {
		return 0
	}
	select {
	case <-cs.conn.Done():
		return 0
	default:
	}
	return cs.conn.Stats().Streams
}

// streamCounters is the client stream connection's sent, lost,
// stripe-rebuilt and lately-lost-share figures, and its downlink account,
// for Stats. It peeks at the connection that is there and starts none.
func (c *Client) streamCounters() (sent, lost, rebuilt uint64, loss float64, dlDirect, dlRecovered, dlMissing uint64) {
	c.streamMu.Lock()
	cs := c.streams
	c.streamMu.Unlock()
	if cs == nil {
		return 0, 0, 0, 0, 0, 0, 0
	}
	st := cs.conn.Stats()
	return st.SentPackets, st.Lost, st.Rebuilt, st.PacketLoss, st.DlDirect, st.DlRecovered, st.DlMissing
}

// ---- stream watchdog and wake probe ----
//
// Two safety nets under the idle rotation in streamConn, for the zombie
// state where control traffic (probes, FEC, ACKs, resets) keeps lastRX and
// lastRecv fresh while no application byte ever comes down:
//
//   - Passive watchdog: two kinds of evidence that the data plane is
//     dead even though packets flow, either of which rotates the token.
//     Resets: streamWatchResets resets within streamWatchWindow spanning
//     at least streamWatchTargets distinct targets. Dry opens:
//     streamWatchDry new streams within streamWatchDryWindow, same target
//     spread, that wrote a request and got no downlink byte back (still
//     open past streamWatchDryAge, or closed/reset after
//     streamWatchDryCloseAge). Both require the window's total downlink
//     under streamWatchDownBytes: a trickle (a few hundred bytes off one
//     half-dead stream) must not clear the evidence — only downlink at
//     kilobyte scale proves the plane lives and clears the counts. The
//     distinct-target spread keeps one unreachable target (whose dial
//     failures also arrive as resets) from rotating the token, and a
//     cooldown keeps a genuinely unreachable set of targets from
//     rotating in a loop.
//   - Wake recovery: nothing runs while the process is frozen (no wake
//     lock, no scheduled wakeup). failoverLoop's 1s ticker notices the
//     freeze as a wall-clock tick gap on resume. A long gap (past
//     streamIdle) means the server has idle-closed the stream connection
//     and the old token is certainly stale, so it is rotated at once —
//     probing it first would only waste the probe timeout — and the fresh
//     token is then verified with a real stream dial carrying real
//     downlink bytes, not path RTT. A short gap may leave the token alive,
//     so it is probed first and rotated only on failure. Either way the
//     first app after unlock does not discover the zombie itself.
//   - Ultimate fallback: if the rotated token still cannot carry a byte,
//     token rotation alone is not self-healing, so the core logs
//     stream-zombie-restart and the app kills and rebuilds the whole TUN
//     core process (its existing fast rebuild path) — the same state a
//     manual proxy restart recreates. The passive watchdog escalates to
//     the same fallback on its second consecutive firing with zero
//     downlink. A cooldown on both sides bounds it to one rebuild per
//     streamRestartCooldown while the network or server is genuinely
//     unreachable; any successful downlink clears the core-side cooldown,
//     so a recovered-then-dead-again plane escalates at once. The probe
//     and restart cooldowns are measured on the monotonic clock, which
//     stands still while the device sleeps, so each also records its
//     wall-clock start: a wall gap past the cooldown bypasses it, or a
//     probe just before a long sleep would swallow the wake recovery.
const (
	streamWatchWindow   = 60 * time.Second
	streamWatchResets   = 6
	streamWatchCooldown = 60 * time.Second
	// streamWatchDryWindow bounds the dry-open evidence, and
	// streamWatchDownBytes is the downlink a window must carry before
	// it counts as proof of life: kilobyte scale, so a trickle off a
	// half-dead stream cannot clear the watchdog (the 2026-12-18 stall:
	// one Google stream delivered 1.5KB in 20 minutes while every new
	// stream got nothing, and each trickle byte reset the old count).
	streamWatchDryWindow   = 90 * time.Second
	streamWatchDry         = 5
	streamWatchTargets     = 2
	streamWatchDownBytes   = 4096
	streamWatchDryAge      = 20 * time.Second // open this long, wrote, no byte down: dry
	streamWatchDryCloseAge = 5 * time.Second  // closed/reset this old with no byte down: dry
	// Single-app evidence (2026-12-22 TG stall): other apps' downlink
	// clearing the global evidence must not blind the watchdog to one
	// application stuck on a half-dead connection. Repeated zero-
	// downlink endings against one target (the app RSTs its own
	// socket after its ping timeout, reconnects, gets nothing again)
	// and one long-lived stream that keeps writing but has heard
	// nothing down for minutes each fire on their own, whatever the
	// rest of the plane is doing. The target threshold is higher
	// than the global dry one: one dead site retrying is that site's
	// problem until it has retried this often inside the window.
	streamWatchTargetDry   = 8
	streamWatchLongAge     = 3 * time.Minute  // writing, no downlink this long: stuck
	streamWatchLongUpFresh = 60 * time.Second // ...and still writing within this
	// Single-app firings rotate the token (RSTing every stream),
	// so they are rate-limited harder than global ones and never
	// escalate to a whole-core restart: a dead target an app
	// hammers forever must not flap the whole plane.
	streamWatchSingleCooldown = 5 * time.Minute
	streamWatchLongWrites     = 3 // writes since last downlink, not one ping
	// Target evidence must also span this long: an app RSTing on
	// ping timeout cycles over minutes, a dead site being
	// hammered bursts in seconds and must not rotate the token.
	streamWatchTargetSpan = 60 * time.Second
	// Trickle-stall evidence (2026-12-23 TG stall): a long connection
	// that got a trickle down (178B) then nothing, while the app kept
	// writing until its own ping timeout RST it at 1.5-3 minutes.
	// Zero-downlink evidence misses it (down > 0, and the first byte
	// clears targetDry), long evidence misses it (RST before 3
	// minutes), global evidence is cleared by other apps. So: one
	// target ending streamWatchTrickle times inside the window, each
	// with downlink > 0 but under streamWatchDownBytes, repeated
	// writes since the last downlink, no downlink for the last
	// streamWatchTrickleQuiet, and age at least
	// streamWatchTrickleAge, fires as single-app evidence. An idle
	// push connection never writes, so it never counts; a target
	// that later delivers kilobyte-scale downlink clears its count.
	streamWatchTrickle       = 3
	streamWatchTrickleWindow = 10 * time.Minute
	streamWatchTrickleAge    = 60 * time.Second
	streamWatchTrickleQuiet  = 30 * time.Second
	// streamProbeTimeout bounds one probe target; targets are probed in
	// parallel, so a dead plane is declared within this, not per target.
	streamProbeTimeout  = 2 * time.Second
	streamProbeCooldown = 60 * time.Second
	// streamProbeGap is the shortest freeze worth a wake probe; a gap
	// past streamIdle rotates the token before probing (see above).
	streamProbeGap = 30 * time.Second
	// streamRestartCooldown bounds ultimate-fallback core rebuilds: long
	// enough that a genuinely unreachable server/target set cannot make
	// the app rebuild in a loop, short enough that a wake probe or
	// watchdog firing a couple of minutes later retries the full
	// recovery instead of only rotating tokens forever.
	streamRestartCooldown = 2 * time.Minute
)

// streamProbeTargets are dialled through a stream for the wake probe: DNS
// over TCP, a tiny deterministic request/response. Either answering proves
// the data plane; both failing is what rotates the token, so one target
// being down does not.
var streamProbeTargets = []string{"1.1.1.1:53", "8.8.8.8:53"}

// watchEvent is one piece of watchdog evidence against a target.
type watchEvent struct {
	at     time.Time
	target string
	cs     *clientStreams // connection the evidence belongs to
}

// watchEntry tracks one open stream for dry-open evidence.
type watchEntry struct {
	cs     *clientStreams
	target string
	opened time.Time
	up     atomic.Uint64
	down   atomic.Uint64
	// Last write/read instants (Unix nano, 0 = never), touched at
	// most once a second per direction off the read/write path:
	// the long-connection evidence needs "still writing, heard
	// nothing down for minutes", which byte totals alone cannot
	// say for a connection that was healthy before it stuck.
	lastUp   atomic.Int64
	lastDown atomic.Int64
	upWrites atomic.Uint64
	// upWritesAtDown snapshots upWrites at the last downlink, so
	// the long evidence can require repeated writing since the
	// silence began, not a single unanswered ping.
	upWritesAtDown atomic.Uint64
	datagram       atomic.Bool // UDP flow: no single-app evidence
	counted        atomic.Bool // dry evidence already taken from this entry
	longCounted    atomic.Bool // long-connection evidence already taken
	ended          atomic.Bool // noteStreamEnded already ran for this entry
}

// touchWatch stamps a direction's last-activity instant, throttled
// to one clock read a second: the watchdog's ages are tens of
// seconds to minutes, so second granularity loses nothing.
func touchWatch(slot *atomic.Int64) {
	now := time.Now().UnixNano()
	if prev := slot.Load(); now-prev < int64(time.Second) {
		return
	}
	slot.Store(now)
}

type streamHealth struct {
	mu          sync.Mutex
	resetEvents []watchEvent
	dryEvents   []watchEvent
	// Single-app evidence, deliberately not cleared by other
	// streams' downlink (noteStreamDown's claim): targetDryEvents
	// is zero-downlink endings per target, longDryEvents is
	// long-lived streams still writing with no downlink for
	// streamWatchLongAge. A target's own first downlink clears
	// its targetDryEvents; a probe answer clears both.
	targetDryEvents []watchEvent
	longDryEvents   []watchEvent
	trickleEvents   []watchEvent
	// longQ holds streams still open past the dry age that wrote
	// a request, for the long-connection scan. Entries leave when
	// ended or counted; a healthy long-lived stream stays, so the
	// scan is O(open long streams) once a second off the failover
	// tick, never on the read path.
	longQ []*watchEntry
	// openQ is the dry-candidate registry in open order. Entries leave
	// it only from the head, once past streamWatchDryAge, so a scan
	// costs O(expired) amortised instead of O(open) per new stream or
	// reset, and idle/stale entries cannot accumulate without bound:
	// every entry is dropped by the first scan after its dry age,
	// whatever state it ended in. Guarded by mu.
	openQ    []*watchEntry
	openHead int
	// Downlink proof-of-life accounting is lock-free: noteStreamDown
	// runs on every stream Read and every datagram, so it must not
	// take mu (or streamMu), append to a slice, or rescan a window —
	// under a connection burst that serialised every downlink read in
	// the process behind one mutex and rescanned up to
	// streamWatchDownBytes of trickle events per read. It only adds to
	// downWinBytes; the goroutine that crosses streamWatchDownBytes
	// claims the total and clears the evidence under mu, once per
	// kilobyte-scale window. downWinStart (Unix nano, 0 = no window)
	// bounds the accumulation to streamWatchDryWindow; expiry is
	// applied in evaluateLocked, off the read path.
	downCS       atomic.Pointer[clientStreams]
	downWinStart atomic.Int64
	downWinBytes atomic.Uint64
	// lastProofAt is when kilobyte-scale downlink last crossed on
	// downCS (Unix nano): proof by real bytes, which a trickle
	// never makes. A session change moments after it needs no
	// probe -- the plane was just carrying -- and a probe verdict
	// against a plane that just carried is likelier the probe
	// targets being filtered than the token being dead.
	lastProofAt atomic.Int64
	lastFired   time.Time
	lastProbe   time.Time
	lastRestart time.Time
	// Wall-clock twins of lastProbe/lastRestart (monotonic reading
	// stripped). The monotonic clock does not advance while the device
	// sleeps, so a probe just before a long sleep would still be "in
	// cooldown" on wake and swallow the wake probe that exists to
	// recover from exactly that sleep. When the wall gap since the
	// last probe/restart exceeds the cooldown while the monotonic gap
	// does not, the difference was sleep (or a clock step) and the
	// cooldown is bypassed; awake, the two gaps agree and the cooldown
	// means what it always meant.
	lastProbeWall   time.Time
	lastRestartWall time.Time
	lastSingleFired time.Time
	watchFires      int // consecutive watchdog rotations with zero downlink since
	probing         atomic.Bool
	restarting      atomic.Bool
	// Test hooks; nil in production. restartRequest replaces emitting the
	// stream-zombie-restart marker, runAsync replaces `go` for watchdog
	// escalation (which must not block the app Read that counted the
	// reset).
	restartRequest func(reason string)
	runAsync       func(func())
}

// watchedStream reports a stream's downlink bytes and its reset (once) to
// the watchdog, and carries its watchEntry for dry-open evidence. Errors
// pass through unwrapped, so "stream: reset" stays recognisable upstream
// (connlog classifies it as stream重置).
type watchedStream struct {
	net.Conn
	c       *Client
	cs      *clientStreams
	e       *watchEntry
	counted atomic.Bool
}

func (w *watchedStream) Read(b []byte) (int, error) {
	n, err := w.Conn.Read(b)
	if n > 0 {
		prev := w.e.down.Load()
		if w.e.down.Add(uint64(n)) == uint64(n) {
			// First byte down this stream: the target answers,
			// its zero-downlink evidence is stale.
			w.c.clearTargetDry(w.e.target)
		} else if prev < streamWatchDownBytes && prev+uint64(n) >= streamWatchDownBytes {
			w.c.clearTargetTrickle(w.e.target)
		}
		touchWatch(&w.e.lastDown)
		w.e.upWritesAtDown.Store(w.e.upWrites.Load())
		w.c.noteStreamDown(w.cs, n)
	}
	if err != nil {
		if errors.Is(err, rstream.ErrReset) && w.counted.CompareAndSwap(false, true) {
			w.c.noteStreamReset(w.cs, w.e.target)
		}
		w.c.noteStreamEnded(w.e)
	}
	return n, err
}

// TryRead passes the stream's non-blocking read through, with the
// same downlink accounting as Read.
func (w *watchedStream) TryRead(b []byte) (int, bool) {
	tr, ok := w.Conn.(interface{ TryRead([]byte) (int, bool) })
	if !ok {
		return 0, false
	}
	n, ok := tr.TryRead(b)
	if n > 0 {
		prev := w.e.down.Load()
		if w.e.down.Add(uint64(n)) == uint64(n) {
			w.c.clearTargetDry(w.e.target)
		} else if prev < streamWatchDownBytes && prev+uint64(n) >= streamWatchDownBytes {
			w.c.clearTargetTrickle(w.e.target)
		}
		touchWatch(&w.e.lastDown)
		w.e.upWritesAtDown.Store(w.e.upWrites.Load())
		w.c.noteStreamDown(w.cs, n)
	}
	return n, ok
}

func (w *watchedStream) Write(b []byte) (int, error) {
	n, err := w.Conn.Write(b)
	if n > 0 {
		w.e.up.Add(uint64(n))
		w.e.upWrites.Add(1)
		touchWatch(&w.e.lastUp)
	}
	return n, err
}

func (w *watchedStream) Close() error {
	w.c.noteStreamEnded(w.e)
	return w.Conn.Close()
}

func (w *watchedStream) CloseWrite() error {
	if cw, ok := w.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return w.Conn.Close()
}

type watchedFlow struct {
	DatagramFlow
	c       *Client
	cs      *clientStreams
	e       *watchEntry
	counted atomic.Bool
}

func (w *watchedFlow) ReadDatagram() ([]byte, error) {
	p, err := w.DatagramFlow.ReadDatagram()
	if len(p) > 0 {
		prev := w.e.down.Load()
		if w.e.down.Add(uint64(len(p))) == uint64(len(p)) {
			w.c.clearTargetDry(w.e.target)
		} else if prev < streamWatchDownBytes && prev+uint64(len(p)) >= streamWatchDownBytes {
			w.c.clearTargetTrickle(w.e.target)
		}
		touchWatch(&w.e.lastDown)
		w.e.upWritesAtDown.Store(w.e.upWrites.Load())
		w.c.noteStreamDown(w.cs, len(p))
	}
	if err != nil {
		if errors.Is(err, rstream.ErrReset) && w.counted.CompareAndSwap(false, true) {
			w.c.noteStreamReset(w.cs, w.e.target)
		}
		w.c.noteStreamEnded(w.e)
	}
	return p, err
}

func (w *watchedFlow) SendDatagram(p []byte) error {
	err := w.DatagramFlow.SendDatagram(p)
	if err == nil {
		w.e.up.Add(uint64(len(p)))
		w.e.upWrites.Add(1)
		touchWatch(&w.e.lastUp)
	}
	return err
}

func (w *watchedFlow) Close() error {
	w.c.noteStreamEnded(w.e)
	return w.DatagramFlow.Close()
}

func (c *Client) currentStreams() *clientStreams {
	c.streamMu.Lock()
	defer c.streamMu.Unlock()
	return c.streams
}

// rotateStreams ends the current stream connection so the next stream opened
// starts a new token. With expect set it only rotates that connection, so a
// late signal from an already-replaced connection cannot kill its successor.
func (c *Client) rotateStreams(expect *clientStreams) bool {
	c.streamMu.Lock()
	cs := c.streams
	if cs == nil || (expect != nil && cs != expect) {
		c.streamMu.Unlock()
		return false
	}
	c.streams = nil
	c.streamMu.Unlock()
	// Do not wait on the old connection's teardown: the successor starts
	// now, the zombie's streams fail in the background (their resets are
	// ignored, the current connection is no longer theirs). The count
	// logs how many old streams were ended, so a partial close is
	// visible instead of assumed.
	go func() {
		n := cs.conn.Close()
		c.cfg.logf("换 token 关闭旧 stream 连接 %d 条 (全部失败, 应用收到 RST 后重连走新 token)", n)
	}()
	return true
}

// noteStreamOpened registers a new stream for dry-open evidence and
// scans the registry: streams opened earlier that wrote a request and
// still have no downlink past streamWatchDryAge become dry evidence
// here, since a hung stream itself generates no event to notice it by.
func (c *Client) noteStreamOpened(cs *clientStreams, target string) *watchEntry {
	e := &watchEntry{cs: cs, target: target, opened: time.Now()}
	if c.currentStreams() != cs {
		return e
	}
	now := e.opened
	h := &c.health
	h.downCS.Store(cs)
	h.mu.Lock()
	h.openQ = append(h.openQ, e)
	h.scanDryLocked(now)
	fire, evidence, fires, single := h.evaluateLocked(now)
	h.mu.Unlock()
	if fire {
		c.fireWatchdog(cs, evidence, fires, single)
	}
	return e
}

// noteStreamEnded takes dry evidence from a stream that ended (closed,
// reset, EOF) having written a request and received nothing, and drops
// it from the registry. Idempotent per entry.
func (c *Client) noteStreamEnded(e *watchEntry) {
	// Read-error then Close (and repeated Close) all land here; only
	// the first may count evidence or evaluate. The ended mark is set
	// even for a replaced connection's streams, so the registry scan
	// can drop them instead of leaking them past every rotation.
	if e == nil || !e.ended.CompareAndSwap(false, true) {
		return
	}
	if c.currentStreams() != e.cs {
		return
	}
	now := time.Now()
	h := &c.health
	h.mu.Lock()
	if e.down.Load() == 0 && e.up.Load() > 0 &&
		now.Sub(e.opened) >= streamWatchDryCloseAge &&
		e.counted.CompareAndSwap(false, true) {
		// Includes the application RSTing its own socket after a
		// ping timeout (the splice closes the stream side, which
		// lands here): zero downlink is the evidence, whoever
		// ended it. The per-target copy survives other apps'
		// downlink clearing the global evidence.
		h.dryEvents = appendWatch(h.dryEvents, watchEvent{now, e.target, e.cs})
		if !e.datagram.Load() {
			h.targetDryEvents = appendWatch(h.targetDryEvents, watchEvent{now, e.target, e.cs})
		}
	}
	if !e.datagram.Load() {
		down := e.down.Load()
		lastDown := e.lastDown.Load()
		if down > 0 && down < streamWatchDownBytes &&
			now.Sub(e.opened) >= streamWatchTrickleAge &&
			lastDown != 0 && now.Sub(time.Unix(0, lastDown)) >= streamWatchTrickleQuiet &&
			e.upWrites.Load()-e.upWritesAtDown.Load() >= streamWatchLongWrites {
			h.trickleEvents = appendWatch(h.trickleEvents, watchEvent{now, e.target, e.cs})
		}
	}
	fire, evidence, fires, single := h.evaluateLocked(now)
	h.mu.Unlock()
	if fire {
		c.fireWatchdog(e.cs, evidence, fires, single)
	}
}

// streamWatchEvidenceCap bounds each evidence slice. The thresholds
// are 6 resets / 5 dry opens across 2 targets, so keeping the newest
// 32 loses nothing the decision can use, and a reset storm inside the
// cooldown cannot grow the slices (or the per-evaluate scans) without
// bound.
const streamWatchEvidenceCap = 32

func appendWatch(events []watchEvent, e watchEvent) []watchEvent {
	if len(events) >= streamWatchEvidenceCap {
		copy(events, events[len(events)-streamWatchEvidenceCap+1:])
		events = events[:streamWatchEvidenceCap-1]
	}
	return append(events, e)
}

// scanDryLocked converts long-open zero-downlink streams that wrote a
// request into dry evidence, once each. The registry is in open
// order, so only the expired head is walked; entries still inside
// their dry age stop the scan. Every expired entry leaves the queue
// whatever its state — answered, idle-never-wrote, ended, or from a
// replaced connection — so the registry is bounded by the streams
// opened within one dry age plus one burst, never by session length.
func (h *streamHealth) scanDryLocked(now time.Time) {
	for h.openHead < len(h.openQ) {
		e := h.openQ[h.openHead]
		if now.Sub(e.opened) < streamWatchDryAge {
			break
		}
		h.openQ[h.openHead] = nil
		h.openHead++
		if e.ended.Load() || e.up.Load() == 0 {
			continue // ended or idle-never-wrote: no evidence
		}
		if e.down.Load() == 0 && e.counted.CompareAndSwap(false, true) {
			h.dryEvents = appendWatch(h.dryEvents, watchEvent{now, e.target, e.cs})
			if !e.datagram.Load() {
				h.targetDryEvents = appendWatch(h.targetDryEvents, watchEvent{now, e.target, e.cs})
			}
		}
		// Still open and writing past the dry age: candidate for
		// the long-connection evidence whether or not it has
		// heard anything yet (a connection healthy at 20s can
		// stick at 20 minutes). Bounded: past the cap the oldest
		// candidates drop rather than grow without limit.
		if !e.datagram.Load() && len(h.longQ) < 1024 {
			h.longQ = append(h.longQ, e)
		}
	}
	if h.openHead == len(h.openQ) {
		h.openQ, h.openHead = h.openQ[:0], 0
	} else if h.openHead >= 1024 {
		copy(h.openQ, h.openQ[h.openHead:])
		h.openQ, h.openHead = h.openQ[:len(h.openQ)-h.openHead], 0
	}
}

func pruneWatch(events []watchEvent, now time.Time, window time.Duration) []watchEvent {
	cut := now.Add(-window)
	i := 0
	for i < len(events) && events[i].at.Before(cut) {
		i++
	}
	return events[i:]
}

// distinctTargets counts distinct targets up to limit, allocation
// free: the fire decision only needs to know whether the spread
// reached streamWatchTargets, and it runs on every evaluate.
func distinctTargets(events []watchEvent, limit int) int {
	if len(events) == 0 {
		return 0
	}
	first := events[0].target
	for _, e := range events[1:] {
		if e.target != first {
			if limit <= 2 {
				return 2
			}
			break
		}
	}
	if limit <= 2 {
		return 1
	}
	seen := make(map[string]struct{}, len(events))
	for _, e := range events {
		seen[e.target] = struct{}{}
		if len(seen) >= limit {
			return len(seen)
		}
	}
	return len(seen)
}

// scanLongLocked takes long-connection evidence: a stream still
// writing within streamWatchLongUpFresh but with no downlink for
// streamWatchLongAge (since open if it never heard anything) is
// stuck on a half-dead connection even while other applications
// flow — the 2026-12-22 TG stall, invisible to the global evidence
// because graph/hatch downlink kept clearing it. Idle streams (no
// recent write) never count: a quiet push connection hearing
// nothing is normal until it writes and still hears nothing.
func (h *streamHealth) scanLongLocked(now time.Time) {
	if len(h.longQ) == 0 {
		return
	}
	cur := h.downCS.Load()
	keep := h.longQ[:0]
	for _, e := range h.longQ {
		if e.ended.Load() || e.longCounted.Load() ||
			(cur != nil && e.cs != cur) {
			continue // ended, counted, or a replaced connection's
		}
		lastDown := e.opened
		if ld := e.lastDown.Load(); ld != 0 {
			lastDown = time.Unix(0, ld)
		}
		lastUp := e.lastUp.Load()
		if now.Sub(lastDown) >= streamWatchLongAge && lastUp != 0 &&
			now.Sub(time.Unix(0, lastUp)) <= streamWatchLongUpFresh &&
			e.upWrites.Load()-e.upWritesAtDown.Load() >= streamWatchLongWrites &&
			e.longCounted.CompareAndSwap(false, true) {
			h.longDryEvents = appendWatch(h.longDryEvents, watchEvent{now, e.target, e.cs})
			continue
		}
		keep = append(keep, e)
	}
	// Nil the dropped tail so ended entries are not retained.
	for i := len(keep); i < len(h.longQ); i++ {
		h.longQ[i] = nil
	}
	h.longQ = keep
}

func filterWatchCS(events []watchEvent, cs *clientStreams) []watchEvent {
	keep := events[:0]
	for _, e := range events {
		if e.cs == cs {
			keep = append(keep, e)
		}
	}
	return keep
}

// maxSameTarget counts the most events sharing one target.
func maxSameTarget(events []watchEvent) int {
	n, _ := maxSameTargetSpan(events)
	return n
}

// maxSameTargetSpan also returns that target's evidence span.
func maxSameTargetSpan(events []watchEvent) (int, time.Duration) {
	best := 0
	var bestSpan time.Duration
	for i := range events {
		n := 0
		var first, last time.Time
		for j := range events {
			if events[j].target == events[i].target {
				n++
				if first.IsZero() || events[j].at.Before(first) {
					first = events[j].at
				}
				if events[j].at.After(last) {
					last = events[j].at
				}
			}
		}
		if n > best {
			best, bestSpan = n, last.Sub(first)
		}
	}
	return best, bestSpan
}

// clearTargetDry drops one target's zero-downlink evidence: the
// target just answered on a fresh stream, so its earlier dry
// endings are stale and must not fire after recovery.
func (c *Client) clearTargetDry(target string) {
	h := &c.health
	h.mu.Lock()
	keep := h.targetDryEvents[:0]
	for _, e := range h.targetDryEvents {
		if e.target != target {
			keep = append(keep, e)
		}
	}
	h.targetDryEvents = keep
	h.mu.Unlock()
}

// clearTargetTrickle drops one target's trickle-stall evidence: it
// just delivered kilobyte-scale downlink, so it is not stalled.
func (c *Client) clearTargetTrickle(target string) {
	h := &c.health
	h.mu.Lock()
	keep := h.trickleEvents[:0]
	for _, e := range h.trickleEvents {
		if e.target != target {
			keep = append(keep, e)
		}
	}
	h.trickleEvents = keep
	h.mu.Unlock()
}

// scanStreamWatch is the periodic watchdog scan off the failover
// tick: a stuck long connection generates no stream event of its
// own, so without a tick its evidence would wait for some other
// stream to open, end or reset.
func (c *Client) scanStreamWatch() {
	cs := c.currentStreams()
	if cs == nil {
		return
	}
	now := time.Now()
	h := &c.health
	h.mu.Lock()
	h.scanDryLocked(now)
	h.scanLongLocked(now)
	fire, evidence, fires, single := h.evaluateLocked(now)
	h.mu.Unlock()
	if fire {
		c.fireWatchdog(cs, evidence, fires, single)
	}
}

// evaluateLocked prunes the evidence windows and decides whether the
// watchdog fires. It does not fire on meaningful downlink in the dry
// window (that clears the evidence instead), inside the cooldown, or
// on evidence from a single target. On firing it consumes the
// evidence and returns a log-ready summary of it.
func (h *streamHealth) evaluateLocked(now time.Time) (fire bool, evidence string, fires int, single bool) {
	h.resetEvents = pruneWatch(h.resetEvents, now, streamWatchWindow)
	h.dryEvents = pruneWatch(h.dryEvents, now, streamWatchDryWindow)
	h.targetDryEvents = pruneWatch(h.targetDryEvents, now, streamWatchDryWindow)
	h.longDryEvents = pruneWatch(h.longDryEvents, now, streamWatchDryWindow)
	h.trickleEvents = pruneWatch(h.trickleEvents, now, streamWatchTrickleWindow)
	if cur := h.downCS.Load(); cur != nil {
		// Single-app evidence from a replaced connection must
		// not rotate its successor.
		h.targetDryEvents = filterWatchCS(h.targetDryEvents, cur)
		h.longDryEvents = filterWatchCS(h.longDryEvents, cur)
		h.trickleEvents = filterWatchCS(h.trickleEvents, cur)
	}
	h.scanLongLocked(now)
	// Downlink window expiry lives here, off the read path: a trickle
	// accumulated past the window is discarded, so only kilobyte
	// scale inside one window ever clears evidence (in
	// noteStreamDown's claim path). A total at/over the threshold
	// here means the claim is in flight on another goroutine; either
	// way the plane just proved itself, so do not fire.
	if start := h.downWinStart.Load(); start != 0 &&
		now.UnixNano()-start > int64(streamWatchDryWindow) {
		h.downWinBytes.Store(0)
		h.downWinStart.Store(0)
	}
	down := h.downWinBytes.Load()
	// Meaningful downlink blocks only the global evidence: the
	// plane lives, but one application can still be stuck on it.
	globalFire := down < streamWatchDownBytes &&
		((len(h.resetEvents) >= streamWatchResets &&
			distinctTargets(h.resetEvents, streamWatchTargets) >= streamWatchTargets) ||
			(len(h.dryEvents) >= streamWatchDry &&
				distinctTargets(h.dryEvents, streamWatchTargets) >= streamWatchTargets))
	targetCount, targetSpan := maxSameTargetSpan(h.targetDryEvents)
	targetFire := targetCount >= streamWatchTargetDry &&
		targetSpan >= streamWatchTargetSpan
	longFire := len(h.longDryEvents) >= 1
	trickleCount, _ := maxSameTargetSpan(h.trickleEvents)
	trickleFire := trickleCount >= streamWatchTrickle
	if !globalFire && !targetFire && !longFire && !trickleFire {
		return false, "", 0, false
	}
	single = !globalFire
	if single {
		if now.Sub(h.lastSingleFired) < streamWatchSingleCooldown {
			return false, "", 0, false
		}
	} else if now.Sub(h.lastFired) < streamWatchCooldown {
		return false, "", 0, false
	}
	evidence = fmt.Sprintf("重置%d次/%s(%d个目标) 无下行新连接%d条/%s(%d个目标) 窗口下行%dB(<%dB) 单目标零下行%d次 单长连接无下行%d条 单目标涓流停滞%d次",
		len(h.resetEvents), streamWatchWindow, distinctTargets(h.resetEvents, streamWatchEvidenceCap),
		len(h.dryEvents), streamWatchDryWindow, distinctTargets(h.dryEvents, streamWatchEvidenceCap),
		down, streamWatchDownBytes,
		maxSameTarget(h.targetDryEvents), len(h.longDryEvents), trickleCount)
	h.resetEvents, h.dryEvents = nil, nil
	h.targetDryEvents, h.longDryEvents, h.trickleEvents = nil, nil, nil
	if single {
		h.lastSingleFired = now
		return true, evidence, 0, true
	}
	h.lastFired = now
	h.watchFires++
	return true, evidence, h.watchFires, false
}

// fireWatchdog rotates the token on watchdog evidence and escalates to
// the ultimate fallback on a consecutive recurrence, exactly as a
// manual node switch rebuilds the session.
func (c *Client) fireWatchdog(cs *clientStreams, evidence string, fires int, single bool) {
	if !c.rotateStreams(cs) {
		return
	}
	c.cfg.logf("stream 看门狗触发: %s, 换新 token 重建 stream 连接", evidence)
	if !single && fires >= 2 {
		// Rotating the token already failed to revive the plane
		// once; do not rotate forever. Escalate to a full session
		// re-handshake, off the caller's goroutine.
		c.cfg.logf("stream 看门狗连续第%d次触发且无有意义下行, 升级终极保底整重启", fires)
		run := c.health.runAsync
		if run == nil {
			run = func(f func()) { go f() }
		}
		run(func() { c.requestCoreRestart("看门狗连续触发且无有意义下行") })
	}
}

// noteStreamDown accounts downlink bytes toward proof of life. It is
// on every stream Read and every datagram, so the common path is
// three atomic operations: no mutex, no slice append, no window
// rescan, no clock read. Only the goroutine whose addition crosses
// streamWatchDownBytes claims the window total (Swap) and clears the
// evidence under mu — once per kilobyte-scale window, however many
// reads it took. A trickle below the threshold just accumulates and
// clears nothing, exactly as the windowed slice did.
func (c *Client) noteStreamDown(cs *clientStreams, n int) {
	h := &c.health
	if cur := h.downCS.Load(); cur != cs {
		// Reads only happen on streams noteStreamOpened registered,
		// which stores cs; a nil slot is the direct-call/test path.
		// Bytes off a replaced connection never count for its
		// successor.
		if cur != nil || !h.downCS.CompareAndSwap(nil, cs) {
			return
		}
	}
	if h.downWinStart.Load() == 0 {
		h.downWinStart.CompareAndSwap(0, time.Now().UnixNano())
	}
	if h.downWinBytes.Add(uint64(n)) < streamWatchDownBytes {
		return
	}
	if h.downWinBytes.Swap(0) < streamWatchDownBytes {
		return // another goroutine claimed this window
	}
	h.downWinStart.Store(0)
	h.lastProofAt.Store(time.Now().UnixNano())
	// Kilobyte-scale downlink in the window: the plane lives.
	// Only the global evidence clears — single-app evidence
	// (targetDry/longDry) survives other applications flowing.
	h.mu.Lock()
	h.resetEvents, h.dryEvents = nil, nil
	h.watchFires = 0
	h.lastRestart = time.Time{}
	h.lastRestartWall = time.Time{}
	h.mu.Unlock()
}

// noteStreamAlive records proof the data plane carries bytes (a probe
// answer): watchdog counting restarts, and the escalation cooldown
// clears so a plane that recovered and died again escalates without
// waiting it out. Ordinary stream reads go through noteStreamDown,
// where a trickle does not clear anything.
func (c *Client) noteStreamAlive() {
	h := &c.health
	h.lastProofAt.Store(time.Now().UnixNano())
	h.downWinBytes.Store(0)
	h.downWinStart.Store(0)
	h.mu.Lock()
	h.resetEvents, h.dryEvents = nil, nil
	h.targetDryEvents, h.longDryEvents = nil, nil
	h.watchFires = 0
	h.lastRestart = time.Time{}
	h.lastRestartWall = time.Time{}
	h.mu.Unlock()
}

func (c *Client) noteStreamReset(cs *clientStreams, target string) {
	if c.currentStreams() != cs {
		return
	}
	now := time.Now()
	h := &c.health
	h.mu.Lock()
	h.resetEvents = appendWatch(h.resetEvents, watchEvent{now, target, cs})
	h.scanDryLocked(now)
	fire, evidence, fires, single := h.evaluateLocked(now)
	h.mu.Unlock()
	if fire {
		c.fireWatchdog(cs, evidence, fires, single)
	}
}

// shouldProbeAfterGap says a tick gap means the process was frozen long
// enough for the stream connection to have gone zombie unnoticed, so the
// data plane gets checked on wake.
func shouldProbeAfterGap(lastTick, now time.Time) bool {
	return !lastTick.IsZero() && now.Sub(lastTick) > streamProbeGap
}

// rotateFirstAfterGap says the freeze outlasted streamIdle, so the server
// has idle-closed the stream connection and the old token is certainly
// stale: rotate before probing instead of spending a probe timeout
// proving the old token dead. A shorter gap probes first, preserving a
// possibly-live token and its streams.
func rotateFirstAfterGap(lastTick, now time.Time) bool {
	return !lastTick.IsZero() && now.Sub(lastTick) > streamIdle
}

// cooldownWallBypass reports whether a cooldown that the monotonic
// clock still counts as running has in wall time already run out:
// last is the monotonic-stamped moment the cooldown started, lastWall
// the same moment with the monotonic reading stripped. Awake the two
// gaps agree and this is false; after a sleep longer than the cooldown
// the wall gap alone exceeds it, and the recovery the cooldown would
// swallow is the one the sleep made necessary. A wall clock stepped
// forward has the same effect, bounded to one early probe or restart.
func cooldownWallBypass(last, lastWall, now time.Time, cooldown time.Duration) (wallGap time.Duration, bypass bool) {
	if lastWall.IsZero() {
		return 0, false
	}
	wallGap = now.Round(0).Sub(lastWall) // Round(0) strips the monotonic reading
	return wallGap, wallGap > cooldown && now.Sub(last) < cooldown
}

// probeStreams is the wake recovery with the real stream opener. Probe
// traffic bypasses the watchdog counters: its own verdict decides, and a
// probe reset must not feed the passive watchdog.
func (c *Client) probeStreams(reason string, rotateFirst bool) {
	if !c.StreamsAvailable() {
		return
	}
	c.probeStreamsWith(reason, rotateFirst, func(cs *clientStreams, addr string) (net.Conn, error) {
		return cs.conn.Open(addr)
	})
}

// probeStreamsWith is probeStreams with the opener injected for tests;
// the caller has checked streams are available. Timing: a long freeze
// rotates the token immediately and probes only the fresh one; a short
// freeze probes the existing token first. A failed fresh-token probe
// escalates to the ultimate fallback (core rebuild) at once. Cooldowns
// apply so a flapping network cannot loop probes or rebuilds.
func (c *Client) probeStreamsWith(reason string, rotateFirst bool, open func(*clientStreams, string) (net.Conn, error)) {
	cs := c.currentStreams()
	if cs == nil {
		return // no stream connection yet; the first open starts fresh anyway
	}
	h := &c.health
	if !h.probing.CompareAndSwap(false, true) {
		c.cfg.logf("stream 探活已在进行, 跳过重复触发 (%s)", reason)
		return
	}
	defer h.probing.Store(false)
	now := time.Now()
	h.mu.Lock()
	left := streamProbeCooldown - now.Sub(h.lastProbe)
	wallGap, bypass := cooldownWallBypass(h.lastProbe, h.lastProbeWall, now, streamProbeCooldown)
	if left <= 0 || bypass {
		h.lastProbe = now
		h.lastProbeWall = now.Round(0)
	}
	h.mu.Unlock()
	if left > 0 && !bypass {
		c.cfg.logf("stream 探活冷却中 (还剩%s), 跳过本次探活 (%s)", left.Round(time.Second), reason)
		return
	}
	if bypass {
		// Slept through the cooldown: the monotonic clock stood still
		// while the wall clock ran past it. This probe is the wake
		// recovery; do not let the pre-sleep probe swallow it.
		c.cfg.logf("stream 探活冷却被墙钟gap绕过 (墙钟已过%s, 单调钟冷却还剩%s, 疑长休眠), 继续探活 (%s)",
			wallGap.Round(time.Second), left.Round(time.Second), reason)
	}

	if rotateFirst {
		c.cfg.logf("stream 长休眠唤醒 (%s), 不探旧 token 直接换新 token 后探活验证", reason)
		if !c.rotateStreams(cs) {
			// Already replaced; probe the successor as the fresh token.
			cs = c.currentStreams()
			if cs == nil {
				c.requestCoreRestart(reason + ": 长休眠换 token 后无 stream 连接")
				return
			}
			c.probeFreshToken(reason, cs, open)
			return
		}
		cs2 := c.streamConn()
		if cs2 == nil {
			c.requestCoreRestart(reason + ": 长休眠换 token 后无 stream 连接")
			return
		}
		c.probeFreshToken(reason, cs2, open)
		return
	}

	start := time.Now()
	target, err := probeStreamData(func(addr string) (net.Conn, error) { return open(cs, addr) })
	if err == nil {
		c.noteStreamAlive()
		c.cfg.logf("stream 探活成功 target=%s 耗时=%s (%s)", target, time.Since(start).Round(time.Millisecond), reason)
		return
	}
	c.cfg.logf("stream 探活失败 (%s, %v), 换新 token 重探", reason, err)
	if !c.rotateStreams(cs) {
		return // already replaced; its successor gets judged by use/watchdog
	}
	cs2 := c.streamConn()
	if cs2 == nil {
		c.requestCoreRestart(reason + ": 换 token 后无 stream 连接")
		return
	}
	c.probeFreshToken(reason, cs2, open)
}

// probeFreshToken verifies a just-rotated token with real downlink; on
// failure the ultimate fallback fires immediately, no further probing.
func (c *Client) probeFreshToken(reason string, cs *clientStreams, open func(*clientStreams, string) (net.Conn, error)) {
	start := time.Now()
	target, err := probeStreamData(func(addr string) (net.Conn, error) { return open(cs, addr) })
	if err == nil {
		c.noteStreamAlive()
		c.cfg.logf("stream 换 token 后探活成功 target=%s 耗时=%s (%s)", target, time.Since(start).Round(time.Millisecond), reason)
		return
	}
	c.cfg.logf("stream 换 token 后探活仍失败 (%v), 升级终极保底整重启", err)
	c.requestCoreRestart(reason + ": 换 token 后探活仍失败")
}

// requestCoreRestart is the ultimate fallback: token rotation proved
// insufficient, so ask the app to kill and rebuild the whole TUN core
// process via the stream-zombie-restart log marker (the same channel as
// smart-dns-failed; the app's rebuildTunNow fast path). One request per
// streamRestartCooldown on this side, and the app enforces its own
// cooldown across rebuilds, so a genuinely unreachable network cannot
// loop rebuilds; a later wake probe or watchdog firing retries.
func (c *Client) requestCoreRestart(reason string) {
	h := &c.health
	if !h.restarting.CompareAndSwap(false, true) {
		c.cfg.logf("stream 终极保底已在进行, 跳过重复整重启请求 (%s)", reason)
		return
	}
	defer h.restarting.Store(false)
	now := time.Now()
	h.mu.Lock()
	left := streamRestartCooldown - now.Sub(h.lastRestart)
	wallGap, bypass := cooldownWallBypass(h.lastRestart, h.lastRestartWall, now, streamRestartCooldown)
	if left > 0 && !bypass {
		h.mu.Unlock()
		c.cfg.logf("stream 终极保底冷却中 (还剩%s), 跳过整重启 (%s); 冷却后探活/看门狗会再试", left.Round(time.Second), reason)
		return
	}
	h.lastRestart = now
	h.lastRestartWall = now.Round(0)
	hook := h.restartRequest
	h.mu.Unlock()
	if bypass {
		// Same sleep as the probe bypass above: a restart requested
		// before a long sleep must not swallow the post-wake one.
		c.cfg.logf("stream 终极保底冷却被墙钟gap绕过 (墙钟已过%s, 单调钟冷却还剩%s, 疑长休眠), 继续整重启 (%s)",
			wallGap.Round(time.Second), left.Round(time.Second), reason)
	}

	c.cfg.logf("stream 终极保底: %s, 请求 App 杀 TUN 子进程整重启重建", reason)
	if hook != nil {
		hook(reason)
		return
	}
	c.cfg.logf("stream-zombie-restart: %s", reason)
}

// probeStreamData dials every probe target through open in parallel
// until one answers a DNS-over-TCP query with downlink bytes; the first
// success wins and a dead plane is declared within one probe timeout,
// not one per target.
func probeStreamData(open func(string) (net.Conn, error)) (string, error) {
	type result struct {
		target string
		err    error
	}
	results := make(chan result, len(streamProbeTargets))
	for _, target := range streamProbeTargets {
		go func(target string) {
			results <- result{target, probeOneTarget(open, target)}
		}(target)
	}
	var lastErr error
	for range streamProbeTargets {
		r := <-results
		if r.err == nil {
			return r.target, nil
		}
		lastErr = r.err
	}
	return "", lastErr
}

func probeOneTarget(open func(string) (net.Conn, error), target string) error {
	conn, err := open(target)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(streamProbeTimeout))
	if _, err := conn.Write(dnsProbeQuery()); err != nil {
		return err
	}
	var hdr [2]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint16(hdr[:]))
	if n < 12 { // a DNS response header at least
		return fmt.Errorf("probe %s: short response %d", target, n)
	}
	buf := make([]byte, min(n, 512))
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	return nil
}

// dnsProbeQuery is a length-prefixed DNS-over-TCP A query for example.com.
func dnsProbeQuery() []byte {
	q := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	for _, label := range strings.Split("example.com", ".") {
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	q = append(q, 0x00, 0x00, 0x01, 0x00, 0x01) // root, A, IN
	out := make([]byte, 2, len(q)+2)
	binary.BigEndian.PutUint16(out, uint16(len(q)))
	return append(out, q...)
}

// streamConn returns the stream connection for the current server, starting
// one if there is none (or the one there was belongs to another server).
func (c *Client) streamConn() *clientStreams {
	server := c.currentServer().String()
	c.streamMu.Lock()
	defer c.streamMu.Unlock()
	if c.streams != nil {
		select {
		case <-c.streams.conn.Done():
			c.streams = nil
		default:
			if c.streams.server == server && !c.streams.stale(time.Now()) {
				return c.streams
			}
			if c.streams.server == server {
				c.cfg.logf("stream 连接闲置超时换新 token (idle %s)", time.Since(time.Unix(0, c.streams.lastRecv.Load())).Round(time.Second))
			}
			if n := c.streams.conn.Close(); n > 0 { // another server knows nothing of these streams; a stale one the same server has forgotten
				c.cfg.logf("stream 连接替换关闭旧连接 %d 条", n)
			}
			c.streams = nil
		}
	}
	var tb [4]byte
	if _, err := rand.Read(tb[:]); err != nil {
		return nil
	}
	// Token namespace: top nibble = inner address last octet, so dual-open
	// sides on the same node (inner .2 vs .3) live in disjoint stream-token
	// and server path-memory lanes; the rest stays random.
	token := binary.BigEndian.Uint32(tb[:]) & 0x0fffffff
	if len(c.cfg.Inner) > 0 && c.cfg.Inner[0].Addr().Is4() {
		token |= uint32(c.cfg.Inner[0].Addr().As4()[3]&0x0f) << 28
	}
	cs := &clientStreams{token: token, server: server}
	cs.lastRecv.Store(time.Now().UnixNano())
	overhead := 0
	c.mu.Lock()
	if c.link != nil {
		overhead = c.link.StreamOverhead()
	}
	c.mu.Unlock()
	cs.conn = rstream.New(rstream.Config{
		Client:    true,
		Send:      func(p []byte, filler bool) error { return c.sendStream(cs, p, filler) },
		SendBatch: func(pkts [][]byte, filler []bool) error { return c.sendStreamBatch(cs, pkts, filler) },
		MaxPacket: c.maxStreamPacket,
		Overhead:  overhead,
		Path:      func() *cc.Estimator { return cs.path.of(c.currentLink()) },
		Reporting: func(again bool) {
			if l := c.currentLink(); l != nil {
				l.ReportNow(again)
			}
		},
		Reserve:      c.streamReserve(),
		IdleTimeout:  streamIdle,
		Keepalive:    streamKeepalive,
		TailRepair:   !c.cfg.NoTailRepair,
		StreamWindow: c.cfg.StreamWindow,
		ConnWindow:   c.cfg.ConnWindow,
		SendBuffer:   c.cfg.StreamSendBuffer,
		Logf:         c.cfg.logf,
	})
	cs.path.conn.Store(cs.conn)
	c.streams = cs
	traceStream(c.cfg.logf, "to the exit", cs.conn)
	return cs
}

// currentLink is the session's link as it is now; nil between sessions.
func (c *Client) currentLink() *link.Link {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.link
}

func (c *Client) maxStreamPacket() int {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	if l == nil {
		return 0
	}
	return l.MaxStreamPayload()
}

// sendStreamBatch seals one turn's stream packets and sends them in as
// few system calls as the wire allows: grouped by path, sendmmsg on
// each (batchwire.go), segmented runs only while the path loses few
// packets -- the server's rule (segmentMaxLoss), for the same reason.
// A wire with no batch (fake-TCP, a chain) sends them one at a time,
// as Send did. Pacing is the stream layer's and does not change: a
// batch is what one turn of its loop built.
func (c *Client) sendStreamBatch(cs *clientStreams, pkts [][]byte, filler []bool) error {
	c.mu.Lock()
	l, tun := c.link, c.tun
	c.lastTX = time.Now()
	c.mu.Unlock()
	if l == nil {
		return ErrNoStreams
	}
	cs.wires = cs.wires[:0]
	var firstErr error
	for i, p := range pkts {
		w, err := l.EncodeStream(cs.token, p, filler[i])
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		c.up.Add(uint64(len(p)))
		cs.wires = append(cs.wires, w)
	}
	if len(cs.wires) == 0 {
		return firstErr
	}
	var err error
	if bw, ok := tun.(bareWire); ok {
		for _, w := range cs.wires {
			if _, err = bw.writeBare(w); err != nil {
				break
			}
		}
	} else if bw, ok := tun.(batchWire); ok {
		err = bw.writeBatch(cs.wires, cs.conn.PacketLoss() < segmentMaxLoss)
	} else {
		for _, w := range cs.wires {
			if _, err = tun.Write(w); err != nil {
				break
			}
		}
	}
	clear(cs.wires)
	cs.wires = cs.wires[:0]
	c.wakeIdle() // a report may be owed on them, a generation open behind them
	if err != nil {
		return err
	}
	return firstErr
}

func (c *Client) sendStream(cs *clientStreams, p []byte, filler bool) error {
	now := time.Now()
	c.mu.Lock()
	l, tun := c.link, c.tun
	c.lastTX = now
	c.mu.Unlock()
	if l == nil {
		return ErrNoStreams
	}
	w, err := l.AppendStream(cs.room[:0], cs.token, p, filler, now)
	if err != nil {
		return err
	}
	cs.room = w
	c.up.Add(uint64(len(p)))
	if bw, ok := tun.(bareWire); ok {
		_, err = bw.writeBare(w) // the wire is a chain's: its hops repair no stream packet
		c.wakeIdle()
		return err
	}
	_, err = tun.Write(w)
	c.wakeIdle() // a report may be owed on it, a generation open behind it
	return err
}

// onStream hands a stream packet from the server to the stream connection.
func (c *Client) onStream(ev link.Event, now time.Time) {
	if bare, ok := c.app.(barePort); ok {
		bare.bareIn(ev.Token, ev.Data) // not a stream of this client's: payload its application carries, sent bare
		return
	}
	c.streamMu.Lock()
	cs := c.streams
	c.streamMu.Unlock()
	if cs != nil && cs.token == ev.Token {
		if n := now.UnixNano(); n-cs.lastRecv.Load() >= int64(100*time.Millisecond) {
			cs.lastRecv.Store(n) // staleness is judged in seconds
		}
		c.down.Add(uint64(len(ev.Data)))
		cs.conn.Receive(ev.Data)
	}
}

// flushStream hands one drain's stream packets to the stream
// connection together: one lock, one wake, the byte counter in one
// add. Packets of another token are dropped, as onStream drops them.
func (c *Client) flushStream(evs []link.Event, now time.Time) {
	c.streamMu.Lock()
	cs := c.streams
	c.streamMu.Unlock()
	if cs == nil {
		return
	}
	datas := c.streamDatas[:0]
	var bytes uint64
	for _, ev := range evs {
		if ev.Token != cs.token {
			continue
		}
		datas = append(datas, ev.Data)
		bytes += uint64(len(ev.Data))
	}
	c.streamDatas = datas
	if len(datas) == 0 {
		return
	}
	if n := now.UnixNano(); n-cs.lastRecv.Load() >= int64(100*time.Millisecond) {
		cs.lastRecv.Store(n) // staleness is judged in seconds
	}
	c.down.Add(bytes)
	cs.conn.ReceiveBatch(datas)
	clear(datas) // the copies are the inbox's; drop the wire buffers
	c.streamDatas = datas[:0]
}

// streamsAfterHandshake keeps the stream connection on the new session: a ping
// on it tells the server where to answer now. A session with another server
// (failover), or one without streams, ends it. So does a connection nothing
// has arrived on for streamIdle (the process slept through the server's idle
// close): pinging it would revive the token server-side as a fresh connection
// whose packet numbers this end drops as duplicates, so it is ended here and
// the next stream opened starts a new token.
func (c *Client) streamsAfterHandshake() {
	server := c.currentServer().String()
	ok := c.StreamsAvailable()
	stale := false
	c.streamMu.Lock()
	cs := c.streams
	if cs != nil {
		stale = cs.stale(time.Now())
		if cs.server != server || !ok || stale {
			c.streams = nil
		}
	}
	c.streamMu.Unlock()
	if cs == nil {
		if ok {
			// Pre-negotiate: start the stream connection and ping
			// it now, in parallel with whatever the application
			// does next, so the first TCP connection does not pay
			// for the far end's stream connection being made, its
			// path account recalled and its windows exchanged.
			// The capabilities themselves were settled in the
			// handshake; nothing here waits for an answer.
			if cs := c.streamConn(); cs != nil {
				cs.conn.Ping()
			}
		}
		return
	}
	if cs.server != server || !ok || stale {
		if stale && cs.server == server && ok {
			c.cfg.logf("stream 连接闲置超时换新 token (idle %s, handshake)", time.Since(time.Unix(0, cs.lastRecv.Load())).Round(time.Second))
		}
		if n := cs.conn.Close(); n > 0 {
			c.cfg.logf("stream handshake 后关闭旧连接 %d 条", n)
		}
		return
	}
	cs.conn.Ping()
	// Every session change that keeps the connection (reconnect, hop,
	// silence, way-out switch alike): Ping only tells the server
	// where to answer; it does not prove stream bytes still come
	// down. The zombie this guards is the far end having closed or
	// forgotten the token while control traffic kept lastRecv fresh
	// (far-end closing, then media-DC small packets trickling on the
	// old connection): pinging revives the token server-side as a
	// fresh connection whose packet numbers this end drops as
	// duplicates, and the passive watchdog needs minutes of
	// evidence to fire. Verify with a real downlink probe on the
	// existing token; on failure rotate so apps RST and reconnect
	// at once on a fresh token. Rotate only -- no core restart
	// escalation for what may be a transient post-change failure or
	// a filtered probe target; the wake probe keeps that escalation.
	// The shared probe cooldown bounds this to one probe a minute
	// however often sessions change.
	go c.probeAfterSession(cs)
}

// probeAfterSession verifies the stream data plane after a new
// session was installed on the same stream connection.
func (c *Client) probeAfterSession(cs *clientStreams) {
	c.probeAfterSessionWith(cs, func(got *clientStreams, addr string) (net.Conn, error) {
		return got.conn.Open(addr)
	})
}

// probeAfterSessionWith is probeAfterSession with the opener injected
// for tests. A connection already replaced is not probed, and the
// rotation is expect-checked, so a late verdict cannot kill the
// successor. The cooldown is the wake probe's own: one data-plane
// probe a minute however the trigger arose.
func (c *Client) probeAfterSessionWith(cs *clientStreams, open func(*clientStreams, string) (net.Conn, error)) {
	if c.currentStreams() != cs {
		return // already replaced; its successor is judged by use/watchdog
	}
	if at := c.health.lastProofAt.Load(); at != 0 && c.health.downCS.Load() == cs &&
		time.Since(time.Unix(0, at)) < 15*time.Second {
		return // kilobyte-scale downlink moments ago: the plane was just carrying
	}
	h := &c.health
	if !h.probing.CompareAndSwap(false, true) {
		return
	}
	defer h.probing.Store(false)
	now := time.Now()
	h.mu.Lock()
	left := streamProbeCooldown - now.Sub(h.lastProbe)
	if left <= 0 {
		h.lastProbe = now
		h.lastProbeWall = now.Round(0)
	}
	h.mu.Unlock()
	if left > 0 {
		c.cfg.logf("session 变化后 stream 验数据面冷却中 (还剩%s), 跳过", left.Round(time.Second))
		return
	}
	start := time.Now()
	target, err := probeStreamData(func(addr string) (net.Conn, error) { return open(cs, addr) })
	if err == nil {
		c.noteStreamAlive()
		c.cfg.logf("session 变化后 stream 验数据面成功 target=%s 耗时=%s", target, time.Since(start).Round(time.Millisecond))
		return
	}
	c.cfg.logf("session 变化后 stream 验数据面失败 (%v), 换新 token RST 旧连接逼应用重连", err)
	c.rotateStreams(cs)
}

func (c *Client) closeStreams() {
	c.streamMu.Lock()
	cs := c.streams
	c.streams = nil
	c.streamMu.Unlock()
	if cs != nil {
		if n := cs.conn.Close(); n > 0 {
			c.cfg.logf("stream 关闭全部旧连接 %d 条", n)
		}
	}
}
