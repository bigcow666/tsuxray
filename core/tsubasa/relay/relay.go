// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package relay is the deployable plumbing: a Server that terminates tsubasa
// sessions and forwards their payloads to an upstream UDP service, and a Client
// that accepts plain UDP locally and tunnels it to the Server. The size-window
// shaping, framing and crypto all live below this layer in package link.
//
//	app  ──udp──▶  Client(:local)  ──tsubasa wire──▶  Server(:wan)  ──udp──▶  upstream
//	     ◀──udp──            ◀──tsubasa wire──                 ◀──udp──
//
// One Client carries one local application (e.g. a WireGuard interface or a
// QUIC application); run several Clients for several peers. The Server tracks
// each peer as its own keyed session and gives each its own upstream socket.
package relay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/internal/calib"
	"github.com/AFK-in-RL/tsubasa/internal/cc"
	"github.com/AFK-in-RL/tsubasa/internal/fec"
	"github.com/AFK-in-RL/tsubasa/internal/frame"
	"github.com/AFK-in-RL/tsubasa/internal/mimic"
	"github.com/AFK-in-RL/tsubasa/internal/obfs"
	"github.com/AFK-in-RL/tsubasa/internal/reorder"
	"github.com/AFK-in-RL/tsubasa/internal/report"
	"github.com/AFK-in-RL/tsubasa/internal/sitestack"
	"github.com/AFK-in-RL/tsubasa/link"
	"github.com/AFK-in-RL/tsubasa/sizing"
)

const maxDatagram = 65535

// Config is shared by Server and Client; both ends must agree on PSK and Policy.
// Win/MaxWire are the *starting* shaping parameters; with Calibrate set, the
// client discovers the real window at runtime and pushes it to the server.
type Config struct {
	PSK       []byte
	Win       sizing.Window
	MaxWire   int
	Policy    sizing.Policy
	Idle      time.Duration  // Server: reap sessions idle this long (0 -> 120s)
	Calibrate bool           // Client: run self-calibration after handshake
	Calib     calib.Settings // Client: calibration tuning (MaxWire/Logger filled in if unset)
	FEC       FECConfig      // forward error correction
	Measure   bool           // send periodic ACKs so RTT/bandwidth can be estimated
	CC        bool           // pace application datagrams at the path's rate (implies Measure)
	Report    time.Duration  // Client: emit a scorecard every interval (0 = off)
	OnReport  func(string)   // Client: sink for rendered scorecards (default: Logger)
	// OnSession (clients), if set, is told whether a session just made carries
	// streams: of the first, and of any that differs from the last in that or
	// in the server it is with.
	OnSession func(server string, streams bool)
	// Inner is the inner networks a client holds: its adapter's addresses.
	// It says them to a server of several clients when its session is made,
	// which then sends it what is for them before it has sent anything.
	Inner      []netip.Prefix
	Workers    int           // Server: parallel receive workers via SO_REUSEPORT (Linux; <=1 -> single)
	Autotune   time.Duration // Client: try the obfuscation's prefixes and keep the one that loses less, this often (0 = off)
	Obfs       bool          // wrap the wire in the PSK-keyed obfuscation layer (set on both ends)
	ObfsPrefix string        // obfs prefix: "" / "none" (random) or "tls" (each datagram begins like a TLS record)
	// Look is how the wire looks to someone watching it. "": as Obfs says. "quic":
	// a session opens as a browser's QUIC handshake and every packet after is a
	// QUIC short-header packet; it takes the obfuscation's place, and both ends
	// must be set alike. See look.go.
	Look string
	// LookName (Client) is the server name the handshake asks for under Look
	// "quic": the name of the site the server's LookTarget is.
	LookName string
	// LookTarget (Server) is the real site, host:port, that flights which are not
	// handshakes of this build are carried to under Look "quic", within three
	// times what their sender has sent. Empty: they get no answer.
	LookTarget string
	Transport  string // datagram wire: "" / "udp" (default), "faketcp", or "auto" (UDP, and fake-TCP where it delivers more: autowire.go)
	// Control, if set, is run on every socket a client opens to its server,
	// before it is connected (as net.Dialer.Control). A client that routes the
	// host's traffic into its own tunnel binds its wire to the physical
	// interface with it, so that the wire never rides in the tunnel.
	Control func(network, address string, c syscall.RawConn) error
	// Dial (Server), if set, opens what a stream asks for -- network "tcp" or
	// "udp", addr as the client gave it -- in place of the server's own
	// dialer and of what that refuses (dialTarget).
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Users (servers), if set, is where this server's clients are changed
	// while it runs and counted, with the other servers of the process made
	// with it (users.go).
	Users       *Users
	Reorder     bool          // resequence the received inner stream (undo path reordering so inner TCP doesn't false-retransmit); receiver-local, no peer agreement needed
	ReorderHold time.Duration // max hold for a missing packet before treating it as lost (default 40ms; kept above the FEC flush interval so a reconstructed packet fills the gap before it is skipped)
	// ReorderDepth is how many sequence numbers past the packet it waits for
	// the reorder buffer keeps slots for (default 256; made a power of two).
	// A packet further ahead than that has the buffer give the wait up.
	ReorderDepth int
	Logger       *log.Logger
	Paths        int // Client: sockets to the server, each a path of the session with a source port of its own (0 or 1: one); UDP transport only
	// Hop (Client): after about this long a session that has carried
	// something is left for a new one, made from fresh source ports with a
	// handshake of its own, as a reconnection is: the new one is serving
	// before the old one is let go, and streams go on across it. To an
	// observer a session is then a flow of minutes to one address and port,
	// not of days. 0: never.
	Hop      time.Duration
	noPQ     bool                                      // tests: do not announce the post-quantum exchange
	judgeOn  int                                       // tests: packets a path is judged on (link.JudgeOn); 0 for the link's own
	wayOutOf func(server *net.UDPAddr) (net.IP, error) // tests: the local address a socket to server would have
	carry    *CarryPort                                // the session's wire is a channel of a chain, not a socket (NewCarriedClient)
	bare     bool                                      // this end carries for others, and takes bare payloads to carry (crypto.CapCarry)
	relays   bool                                      // this end is a chain's relay: it says how the hops beyond it are doing (crypto.CapHops)
	noBare   bool                                      // tests: it carries, but does not announce crypto.CapCarry
	Router   PacketRouter                              // Client (VPN): optional per-app router; nil = plain split tunnel (unchanged path)
	// Peers (Server) are clients with a key of their own, each optionally bound
	// to the inner addresses it may use; see Peer. A server with peers may leave
	// PSK empty, and then serves nobody else.
	Peers []Peer
	// BlockIPv6 (Client, VPN) answers every IPv6 packet read from the TUN with an
	// ICMPv6 "no route" instead of tunnelling it. With the host's global IPv6
	// routed into the TUN, IPv6 then fails at once and applications fall back to
	// IPv4, where before it left by the physical interface, outside the tunnel.
	BlockIPv6 bool
	// Streams (Server) takes reliable streams from clients and opens the TCP
	// connections they ask for (crypto.CapStream). Off, the server does not
	// announce it and clients carry TCP inside the tunnel as before.
	Streams bool
	// NoTailRepair turns off the repair symbols a stream connection sends
	// ahead of loss (internal/stream, stripe.go) on what this end sends:
	// repairs then go only for what has been found lost.
	NoTailRepair bool
	// StreamWindow and ConnWindow are how much a stream connection lets
	// its peer send ahead of what the application has read: on one stream,
	// and on all of them together. It is what the receiving end may have to
	// hold, so an end short of memory sets them. 0 is the stream layer's
	// own: 32 MB for the connection, a quarter of it for a stream.
	StreamWindow uint64
	ConnWindow   uint64
	// MaxRate is the most bits a second, IP and UDP headers counted, that
	// the streams this end sends take on the wire, a server's shared by its
	// stream connections (rateLine). What goes as packets is not held to it.
	// 0: no bound.
	MaxRate int64
	// ClientToClient, on a VPN server of several clients over one TUN, hands a
	// packet from one client for another's inner address to that client, and
	// lets a stream be opened to one. Off, such a packet is dropped and such a
	// stream refused.
	ClientToClient bool
	// Carried, on a VPN server that serves several clients over one TUN, also
	// takes the clients whose sessions a chain of relays carries (carry.go):
	// the chain's last hop comes to Carried.Conn under Carried.PSK, and the
	// sessions inside are under this server's keys.
	Carried *Carried
	// StreamSendBuffer is how many bytes a stream takes from its writer
	// ahead of what it has sent: what the sending end may have to hold for
	// each stream that is written faster than the path carries. 0 is the
	// stream layer's own (8 MB).
	StreamSendBuffer int
}

// reorderDepth is how many sequence numbers past the packet it waits for the
// reorder buffer has slots for (its ring: a power of two at least this).
func (c Config) reorderDepth() int {
	if c.ReorderDepth <= 0 {
		return 256
	}
	return c.ReorderDepth
}

func (c Config) reorderHold() time.Duration {
	if c.ReorderHold <= 0 {
		return 40 * time.Millisecond // > FEC flush (25ms) so a reconstruction fills the gap before it is skipped
	}
	return c.ReorderHold
}

func (c Config) workers() int {
	if c.Workers < 1 {
		return 1
	}
	return c.Workers
}

// reclaimEvery is how often at most a session looks for its inner addresses
// where another session has them (tunHub.reclaim): on what it sends, and on
// its keepalives.
const reclaimEvery = 500 * time.Millisecond

// maxPaceWait caps how long the pacer delays a datagram before shedding it, so
// an unreliable tunnel never builds an unbounded queue.
const maxPaceWait = 50 * time.Millisecond

// ackInterval is how often each side ACKs delivery so the peer can estimate RTT
// and bandwidth. Short enough that the windowed-min RTT stays close to true.
const ackInterval = 20 * time.Millisecond

// pathTick is how often an end looks for keepalives due on its paths, and
// pathAckInterval how often it reports when nothing but the choice of paths
// needs the reports: that needs a loss figure, not a controller's sample rate.
const (
	pathTick        = 10 * time.Millisecond
	pathAckInterval = link.ReportEvery // what the link takes a silence against: no longer than that
)

// ackEvery is how often this end wants to be told what has arrived of its
// sending.
func (c Config) ackEvery() time.Duration {
	if c.Measure || c.CC || c.Autotune > 0 {
		return ackInterval
	}
	return pathAckInterval
}

// paths is how many paths a client opens.
func (c Config) paths() int {
	if c.Paths < 1 || (c.Transport != "" && c.Transport != "udp") || c.carry != nil {
		return 1
	}
	return min(c.Paths, crypto.MaxPaths)
}

// FECConfig tunes forward error correction. Each side measures the loss on its
// inbound path and tells the peer how much redundancy to add to that direction.
type FECConfig struct {
	Enabled       bool
	MaxGen        int           // source datagrams per generation (default 16)
	FlushInterval time.Duration // emit repairs for a partial generation this often (default 25ms)
	MinRedundancy int           // the least repairs a generation asked of the peer. 0 (default): one, and none once the path has shown itself clean (calm)
	MaxRedundancy int           // cap on repairs/generation (default = MaxGen)
	AdaptInterval time.Duration // re-evaluate loss and push a redundancy update (default 2s)
	// ResidualTarget is the fraction of source datagrams the redundancy asked of
	// the peer may leave unrecovered (default 1e-3). Repairs are sized for the
	// tail of the loss distribution rather than its mean, from a confidence bound
	// on the measured loss and the generation size the peer actually sends.
	ResidualTarget float64
	// HARQ has each end ask the other for fresh repairs for generations it still
	// cannot decode, and answer the other's requests. It takes effect only when
	// both ends run it.
	HARQ bool
}

// lateWindow is how long after the reorder buffer skips a gap a datagram from it
// may still be delivered, once. FEC rebuilds a lost datagram only when its
// generation's repair arrives, HARQ only when a fresh repair answers a NACK, and
// the path may simply hold one back; any of them can land after the gap was given
// up on, and for the transport inside, late beats never.
const lateWindow = time.Second

// strayLog counts datagrams that reached a wire without authenticating, and says
// so at most every ten seconds. They change nothing else. A client used to
// re-handshake on one, which let anyone able to put a datagram on the path -- or a
// previous session of the same server still sending to a reused NAT mapping --
// reset the tunnel every second and a half. What does mean a dead session is
// what was put to the server going unanswered (link.Silent).
type strayLog struct{ eventLog }

func (s *strayLog) note(cfg Config, who string, now time.Time) {
	if n, due := s.count(now); due {
		cfg.logf("%s: ignored %d datagram(s) that did not authenticate", who, n)
	}
}

type namedRunError struct {
	name string
	err  error
}

// runServerPair runs two sibling listeners under one child context. If either
// listener fails, its sibling is cancelled and the error is surfaced instead
// of leaving a half-dead dual-transport service running silently.
func runServerPair(ctx context.Context, aName string, a func(context.Context) error, bName string, b func(context.Context) error) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan namedRunError, 2)
	go func() { errs <- namedRunError{aName, a(runCtx)} }()
	go func() { errs <- namedRunError{bName, b(runCtx)} }()
	var first namedRunError
	received := 0
	select {
	case <-ctx.Done():
	case first = <-errs:
		received = 1
	}
	cancel()
	// Both runners are context-aware listeners owned by this package. Join them
	// before returning so callers can safely tear down shared devices/resources.
	for received < 2 {
		<-errs
		received++
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if first.err == nil {
		return fmt.Errorf("%s server stopped unexpectedly", first.name)
	}
	return fmt.Errorf("%s server: %w", first.name, first.err)
}

func (f FECConfig) maxGen() int {
	if f.MaxGen <= 0 {
		return 16
	}
	if f.MaxGen > fec.MaxGenK {
		return fec.MaxGenK
	}
	return f.MaxGen
}

func (f FECConfig) flushInterval() time.Duration {
	if f.FlushInterval <= 0 {
		return 25 * time.Millisecond
	}
	return f.FlushInterval
}

func (f FECConfig) adaptInterval() time.Duration {
	if f.AdaptInterval <= 0 {
		return 2 * time.Second
	}
	return f.AdaptInterval
}

func (f FECConfig) minR() int {
	if f.MinRedundancy <= 0 {
		return 1
	}
	return f.MinRedundancy
}

func (f FECConfig) maxR() int {
	if f.MaxRedundancy <= 0 {
		return f.maxGen()
	}
	if f.MaxRedundancy > f.maxGen() {
		return f.maxGen()
	}
	return f.MaxRedundancy
}

// target is the residual-loss budget redundancy is sized for.
func (f FECConfig) target() float64 {
	if f.ResidualTarget <= 0 {
		return 1e-3
	}
	return f.ResidualTarget
}

// generationFor is the generation size to size redundancy for: the size seen on
// the peer's generations once a repair has shown it -- the peer's own -fec-gen
// governs that, and it need not match ours -- else a full generation of ours.
func (f FECConfig) generationFor(k int) int {
	if k < 1 {
		return f.maxGen()
	}
	if k > fec.MaxGenK {
		return fec.MaxGenK
	}
	return k
}

// redundancyFor returns the repairs per generation to ask of the peer: the fewest
// that keep residual loss within target for generations of k sources (see
// generationFor), never below minR -- which the autotuner may raise at runtime --
// nor above the cap.
//
// It sizes for the tail of the loss distribution, not its mean. Covering the
// expected losses in a full generation plus a baseline repair left 1.7-4.5% of
// datagrams unrecovered on paths losing 6-12%, mostly in generations short by a
// single symbol. Nor does it take a thin sample at its word: when symbols > 0 the
// loss is first raised to the top of its one-sided 95% Wilson interval over that
// many symbols; symbols <= 0 takes the loss as given.
func (f FECConfig) redundancyFor(loss float64, symbols, k, minR int) int {
	if minR < 1 {
		minR = 1
	}
	p := loss
	if symbols > 0 {
		p = wilsonUpper(loss, symbols, 1.645)
	}
	return fec.RepairsFor(p, f.generationFor(k), f.target(), minR, f.maxR())
}

// wilsonUpper is the upper end of a one-sided Wilson score interval for a
// proportion p observed over n trials: how bad the loss could plausibly be, given
// how little has been seen.
func wilsonUpper(p float64, n int, z float64) float64 {
	if n <= 0 {
		return p
	}
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	nf, z2 := float64(n), z*z
	centre := p + z2/(2*nf)
	margin := z * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf))
	u := (centre + margin) / (1 + z2/nf)
	if u > 1 {
		u = 1
	}
	return u
}

// fecAdaptLog reports, when a logger is set, what an adaptive FEC loop measured
// and asked of the peer, beside the repairs this end generated per generation on
// its own egress since the last report, so the redundancy asked for can be
// checked against what went out. It reports when the request changes and
// otherwise every tenth round.
type fecAdaptLog struct {
	link                   *link.Link // the link the counters below were read from
	gens, sources, repairs uint64     // its egress counters at the last report
	lastR, rounds          int
}

func (a *fecAdaptLog) report(cfg Config, l *link.Link, who string, loss float64, symbols, k, r int) {
	if cfg.Logger == nil {
		return
	}
	a.rounds++
	if r == a.lastR && a.rounds < 10 {
		return
	}
	a.lastR, a.rounds = r, 0
	if l != a.link { // a new link after a handshake: its counters start at zero
		a.link, a.gens, a.sources, a.repairs = l, 0, 0, 0
	}
	gens, sources, repairs := l.RepairStats()
	dg, ds, dr := gens-a.gens, sources-a.sources, repairs-a.repairs
	a.gens, a.sources, a.repairs = gens, sources, repairs
	per, overhead := 0.0, 0.0
	if dg > 0 {
		per = float64(dr) / float64(dg)
	}
	if ds > 0 {
		overhead = 100 * float64(dr) / float64(ds)
	}
	nacks, answered := l.HARQStats()
	peerHARQ, peerHARQSeen := l.PeerHARQ()
	peerHARQState := "unknown(no FECCFG yet)"
	if peerHARQSeen {
		peerHARQState = "false"
		if peerHARQ {
			peerHARQState = "true"
		}
	}
	cfg.logf("fec: %s session %d: inbound loss %.2f%% over %d symbols, generations ~%d sources -> asking the peer for %d repairs/gen | egress: %.2f repairs/gen over %d generations of %d sources (%.1f%% repair overhead), peer asks %d | harq: %d NACK entries sent, %d repairs answered, peerHARQ=%s",
		who, l.ID(), 100*loss, symbols, k, r, per, dg, ds, overhead, l.Redundancy(), nacks, answered, peerHARQState)
}

func (c Config) idle() time.Duration {
	if c.Idle <= 0 {
		return 120 * time.Second
	}
	return c.Idle
}

func (c Config) logf(format string, a ...any) {
	if c.Logger != nil {
		c.Logger.Printf(format, a...)
	}
}

// notef is for what the operator has to be told whether or not they asked
// for the details: it goes to the standard logger when they did not.
func (c Config) notef(format string, a ...any) {
	if c.Logger != nil {
		c.Logger.Printf(format, a...)
		return
	}
	log.Printf("tsubasa: "+format, a...)
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// errUpTimeout is returned by an upstream's ReadApp when no payload arrived this
// interval; the caller loops (so it can re-check ctx) rather than treating it as
// fatal. Any other error means the upstream is gone.
var errUpTimeout = errors.New("relay: upstream read timeout")

// upConn is where a server session sends decoded downstream payloads, and from
// which it reads payloads to send back downstream. A plain Server forwards to a
// UDP service (udpUpstream); a Middle node forwards to the next tsubasa hop
// (hop, a Client of it), keeping that segment's own sizing / FEC / CC.
type upConn interface {
	WriteApp(app []byte) error // send one decoded downstream payload upstream
	ReadApp() ([]byte, error)  // block for a payload (errUpTimeout if none this interval)
	Close() error
}

// udpUpstream forwards a session's payloads to a plain UDP upstream service.
type udpUpstream struct {
	c    *net.UDPConn
	buf  []byte
	left int // reads until the deadline is set again (tunUpstream.ReadApp)
}

func (u *udpUpstream) WriteApp(app []byte) error { _, err := u.c.Write(app); return err }

func (u *udpUpstream) ReadApp() ([]byte, error) {
	if u.buf == nil {
		u.buf = make([]byte, maxDatagram)
	}
	if u.left == 0 {
		_ = u.c.SetReadDeadline(time.Now().Add(time.Second))
		u.left = 64
	}
	u.left--
	n, err := u.c.Read(u.buf)
	if err != nil {
		u.left = 0
		if isTimeout(err) {
			return nil, errUpTimeout
		}
		return nil, err
	}
	return u.buf[:n], nil
}

func (u *udpUpstream) Close() error { return u.c.Close() }

// ---- Server ---------------------------------------------------------------

// packetWire is the datagram socket a Server reads and writes — the subset of
// *net.UDPConn it uses. *net.UDPConn satisfies it directly (UDP transport); the
// fake-TCP listener is adapted to it for transport=faketcp.
type packetWire interface {
	ReadFromUDP(b []byte) (int, *net.UDPAddr, error)
	WriteToUDP(b []byte, addr *net.UDPAddr) (int, error)
	SetReadDeadline(t time.Time) error
	LocalAddr() net.Addr
	Close() error
}

type Server struct {
	conn     packetWire
	upstream *net.UDPAddr
	cfg      Config

	keys *keyring // the shared key and the peers'

	// newUpstream builds the upstream for a new session. The default dials the
	// configured UDP upstream; a Middle overrides it to splice in the next hop.
	newUpstream func(ctx context.Context, sid uint32) (upConn, error)

	mu       sync.Mutex
	sessions map[uint32]*serverSession
	// hints remembers, per source address, which key last unwrapped a datagram
	// from it, so a server with several keys and the outer obfuscation on tries
	// the likely key first instead of every key on every datagram. ipHints is
	// the same by address alone, and outlives the sessions: a client's next
	// session comes from a port of its own, and is tried under its key first
	// all the same.
	hints   map[netip.AddrPort]int
	ipHints map[netip.Addr]int

	look    *serverLook        // the QUIC look (Config.Look "quic"); nil without it
	segLook *mimic.SegAcceptor // a look on a wire of segments (fake-TCP): the front for its hellos; nil without it

	hub         *tunHub // multi-client VPN mode (NewMultiTunServer); nil for all others
	hubExternal bool    // hub.run is driven by an orchestrator (dual UDP+TCP), not this Server
	// single: one client, its sessions sharing one upstream (a TUN without
	// -multi). The upstream has one reader, which sends what it reads to the
	// current session: the newest one the client has sent on. A new session
	// becomes current with its first datagram -- not before, since until then
	// the server may not yet have the keys to send on it, nor the client be
	// listening -- and the one it replaces is closed a moment after that
	// (replacedGrace), not at once: a client that moves to a new session
	// while it is sending (Config.Hop) has datagrams of the old one on their
	// way still.
	sayPorts []uint16 // tests: the ports to tell a client of, in place of the ones listened on (a network in between that renumbers them)

	single     bool
	current    atomic.Pointer[serverSession]
	singleOnce sync.Once
	born       atomic.Uint64 // counts the sessions made, for serverSession.born

	streamMu    sync.Mutex
	streamConns map[streamKey]*serverStreams // each client's stream connection (Streams)
	flowMu      sync.Mutex
	flows       map[*flow]struct{}                                       // connections opened for clients, while open (users.go)
	rateOnce    sync.Once                                                // sets rateLine up
	rateLine    *rateLine                                                // MaxRate's, its stream connections' together
	streamDial  func(ctx context.Context, addr string) (net.Conn, error) // tests: in place of dialTarget("tcp")
	udpDial     func(ctx context.Context, addr string) (net.Conn, error) // tests: in place of dialTarget("udp")
	udpIdle     time.Duration                                            // tests: in place of udpFlowIdle
	streamFails eventLog
	pathMem     map[pathKey]pathMemory // each client's path, as its last stream connection measured it
	siteMu      sync.Mutex
	site        *sitestack.Stack // what strangers' fake-TCP flows are answered by, under a look (toSite)
	siteDone    bool             // closed, or could not be made: no other is
}

// tellTo writes a datagram that tells the peer something, where there is one:
// a declaration that stands is not made again, and has none.
func tellTo(w wireConn, b []byte) {
	if len(b) > 0 {
		_, _ = w.Write(b)
	}
}

// writeTo sends one wire datagram to a session's peer, applying the outer
// obfuscation layer -- keyed as the session's key is -- when enabled. All server
// egress goes through here.
func (s *Server) writeTo(ss *serverSession, b []byte, addr *net.UDPAddr) (int, error) {
	if len(b) == 0 {
		return 0, nil // a declaration that stands is not made again
	}
	b, addr = s.outbound(ss, b, addr)
	return s.conn.WriteToUDP(b, addr)
}

// outbound is a sealed datagram as it goes on the wire, and where: a packet of
// the session sealed for another path than the first goes to that path's
// address (the client's other socket), and the outer obfuscation wraps it.
func (s *Server) outbound(ss *serverSession, b []byte, addr *net.UDPAddr) ([]byte, *net.UDPAddr) {
	addr = ss.leaving(b, addr)
	if ss.key != nil && ss.key.obf != nil {
		b = ss.key.obf.Wrap(b)
	}
	return b, addr
}

// leaving counts a sealed datagram out, and is where it goes: addr, or the
// address of the path it was sealed for.
func (ss *serverSession) leaving(b []byte, addr *net.UDPAddr) *net.UDPAddr {
	if ss.link != nil && len(b) >= 12 && binary.BigEndian.Uint32(b[0:4]) == ss.link.ID() {
		if path := b[4] & 0x7f; path != 0 && path < crypto.MaxPaths {
			if a := ss.pathAddr(path); a != nil {
				addr = a
			}
		}
	}
	ss.out.Add(uint64(len(b)))
	return addr
}

type serverSession struct {
	link *link.Link

	sent     atomic.Uint64 // packets from the upstream sent on to the client
	sentSeen uint64        // and as the reaper last saw it

	reclaimed atomic.Int64  // when its inner addresses were last looked for elsewhere (reclaim)
	ask       func()        // puts the link's questions to the client (doubt)
	key       *serverKey    // the key the handshake was made under
	in, out   atomic.Uint64 // the session's datagrams' bytes, received and sent
	up        upConn
	rb        *reorder.Buffer // resequences this client's upload stream (nil if Reorder off)
	rbMu      sync.Mutex      // serializes rb, its timer and writeUp (the receive path and the timer)
	rbEmit    func([]byte)    // writes a packet that has left rb to the upstream
	rbTimer   *time.Timer     // fires when rb gives up the packet it waits for (releaseAt)
	rbDue     time.Time       // the time rbTimer is set for; zero when it is not
	done      chan struct{}   // closed when the session is reaped
	born      uint64          // its number among the server's sessions, in the order made

	fecMu    sync.Mutex
	fecRest  calm   // fecLoops' own, kept here for the session that takes this one's place
	fecAsked fecAsk // (see inPlaceOf)

	after atomic.Pointer[serverSession] // the session this one has just taken the place of, until fecLoops has taken its state
	heir  atomic.Pointer[serverSession] // the session that took this one's place, and its upstream with it

	// hub mode: every inner (tun) source address this client has sent from.
	// One address is not enough: a freshly-up TUN emits IPv6 link-local
	// chatter before any IPv4 traffic, so binding the session to whichever
	// address happened to arrive first left the client's real address
	// unrouted and blackholed every reply until it re-handshaked.
	innerAddrs []netip.Addr
	saidAddrs  []netip.Addr // of innerAddrs, those the client said it holds (holds)

	mu    sync.Mutex
	peer  *net.UDPAddr                  // where the session's first path comes from
	paths [crypto.MaxPaths]*net.UDPAddr // and each further one, by path
	last  time.Time
}

// maxInnerAddrs caps the inner addresses one session may claim, so a misbehaving
// peer cannot grow the hub's routing table by spraying source addresses. A real
// client needs a handful at most (IPv4 + IPv6 link-local + IPv6 global).
const maxInnerAddrs = 8

// touch notes that the session is alive at now and, given peer, where a path's
// packets come from. It reports whether that is elsewhere than they came from
// before.
func (ss *serverSession) touch(path uint8, peer *net.UDPAddr, now time.Time) (moved bool) {
	ss.mu.Lock()
	if peer != nil {
		at := &ss.paths[path]
		if path == 0 {
			at = &ss.peer
		}
		moved = *at != nil && ((*at).Port != peer.Port || !(*at).IP.Equal(peer.IP))
		*at = peer
	}
	ss.last = now
	ss.mu.Unlock()
	return moved
}

// pathAddr is where a path's datagrams come from, nil if none has yet.
func (ss *serverSession) pathAddr(path uint8) *net.UDPAddr {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.paths[path]
}

// addInner records src as one of this session's inner addresses, reporting true
// only the first time it is seen (and while under the cap) so the caller installs
// exactly one hub route per address.
func (ss *serverSession) addInner(src netip.Addr) bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if hasAddr(ss.innerAddrs, src) || len(ss.innerAddrs) >= maxInnerAddrs {
		return false
	}
	ss.innerAddrs = append(ss.innerAddrs, src)
	return true
}

// inners returns a copy of the session's registered hub inner addresses under the
// lock, so the reaper reads a value consistent with addInner's writes.
func (ss *serverSession) inners() []netip.Addr {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return append([]netip.Addr(nil), ss.innerAddrs...)
}

// upstream is the session's upstream: its own, or after inPlaceOf the one of
// the session it took the place of.
func (ss *serverSession) upstream() upConn {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.up
}

func (ss *serverSession) snapshot() (*net.UDPAddr, time.Time) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.peer, ss.last
}

// gone and doubt make the session a holder of its inner addresses
// (tunHub.reclaim).
func (ss *serverSession) gone() bool { return ss.link == nil || ss.link.Silent() }

func (ss *serverSession) doubt() {
	if ss.ask == nil || time.Since(ss.heardAt()) < ss.link.AnswerTime() || ss.link.Asking() {
		return
	}
	ss.ask()
}

// heardAt is when the session's client was last heard from.
func (ss *serverSession) heardAt() time.Time {
	_, last := ss.snapshot()
	return last
}

// NewServer binds nothing new; it takes an already-listening UDP socket and the
// upstream address to forward decrypted payloads to.
func NewServer(conn packetWire, upstream *net.UDPAddr, cfg Config) *Server {
	s := &Server{
		conn:     conn,
		upstream: upstream,
		cfg:      cfg,
		keys:     newKeyring(cfg),
		sessions: make(map[uint32]*serverSession),
		hints:    make(map[netip.AddrPort]int),
		ipHints:  make(map[netip.Addr]int),
	}
	if cfg.Users != nil {
		cfg.Users.add(s)
	}
	if ft, ok := conn.(*faketcpServerConn); ok && cfg.lookSegments() {
		// Under a look a client's flow is told from a stranger's at its SYN,
		// and a stranger's is carried to the look's site, where there is one.
		var stranger func([]byte)
		if cfg.LookTarget != "" {
			stranger = s.toSite(ft)
		}
		ft.admit(s.keys.syn, stranger)
	}
	s.newUpstream = func(_ context.Context, _ uint32) (upConn, error) {
		c, err := net.DialUDP("udp", nil, s.upstream)
		if err != nil {
			return nil, err
		}
		// The service's replies queue here whenever the session falls behind for a
		// moment (a descheduled host, a busy core); at a small host's default buffer
		// a stall of well under a second overflows it.
		setUDPBuffers(c)
		return &udpUpstream{c: c}, nil
	}
	return s
}

// unwrap removes the outer obfuscation from a datagram and reports which key it
// was wrapped under. With one key that is all there is to it. With several, the
// first four inner bytes are read under a candidate key -- the one this source
// address last used, then the rest -- and the key is the one under which they
// name a session of that key, or a handshake-init.
func (s *Server) unwrap(pkt []byte, addr *net.UDPAddr) (inner []byte, key int, ok bool) {
	ks := s.keys.list()
	if len(ks) == 1 {
		inner, err := unwrapIn(ks[0].obf, pkt)
		return inner, 0, err == nil
	}
	fits := func(i int) bool {
		if ks[i].removed.Load() {
			return false
		}
		sid, ok := ks[i].obf.PeekSID(pkt)
		if !ok {
			return false
		}
		if sid == 0 {
			return true // a handshake-init, if under this key: the handshake decides
		}
		s.mu.Lock()
		ss := s.sessions[sid]
		s.mu.Unlock()
		return ss != nil && ss.key == ks[i]
	}
	from := addr.AddrPort()
	hint, exact, hinted := s.hinted(from)
	key = -1
	if hinted && hint < len(ks) && fits(hint) {
		key = hint
	} else {
		start := time.Now()
		if !s.keys.gate.open(start) {
			return nil, 0, false // see trialGate
		}
		for i := range ks {
			if !(hinted && i == hint) && fits(i) {
				key = i
				break
			}
		}
		if key < 0 {
			s.keys.gate.spent(time.Since(start), time.Now())
		}
	}
	if key < 0 {
		return nil, 0, false
	}
	if !exact || hint != key {
		s.hint(from, key)
	}
	inner, err := unwrapIn(ks[key].obf, pkt)
	return inner, key, err == nil
}

// hinted is the key a datagram from from was last under: from its address and
// port (exact), or failing that from its address.
func (s *Server) hinted(from netip.AddrPort) (key int, exact, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key, ok = s.hints[from]; ok {
		return key, true, true
	}
	key, ok = s.ipHints[from.Addr()]
	return key, false, ok
}

// hint notes that a datagram from from was under key.
func (s *Server) hint(from netip.AddrPort, key int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.hints) > 4*len(s.sessions)+1024 {
		clear(s.hints) // addresses come and go; start over rather than grow
	}
	if len(s.ipHints) > 4*len(s.sessions)+1024 {
		clear(s.ipHints)
	}
	s.hints[from], s.ipHints[from.Addr()] = key, key
}

// Run serves until ctx is cancelled. With Config.Workers > 1 on Linux it runs
// several SO_REUSEPORT receive sockets in parallel for multi-core scaling.
// Replies always go out the primary socket, which shares the same address, so
// the peer sees a stable source. An unexpected listener failure stops the whole
// server and is returned to the caller.
func (s *Server) Run(ctx context.Context) error {
	if s.conn == nil {
		return errors.New("relay: server wire is required")
	}
	if err := s.cfg.Validate(); err != nil {
		return err
	}
	if s.cfg.Look == "tls" && s.cfg.Transport != "faketcp" {
		return errLookNeedsStream
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.cfg.lookQUIC() {
		if err := s.startLook(runCtx); err != nil {
			return err
		}
	}
	if s.cfg.lookSegments() {
		s.startSegLook(runCtx)
	}
	go s.reaper(runCtx)
	var hubErr <-chan error
	if s.hub != nil && !s.hubExternal {
		ch := make(chan error, 1)
		hubErr = ch
		go func() { ch <- s.hub.run(runCtx) }() // multi-client: one device reader demuxes replies
		alsoCarried(runCtx, s.hub, s.cfg)
	}
	conns := reusePortConns(s.conn, s.cfg.workers())
	if set, ok := s.conn.(*PortSet); ok {
		conns = set.listeners() // a receive loop for each socket
		if n := len(set.ports()); n > 1 {
			s.cfg.logf("server: listening on %d ports", n)
		}
		if set.own > 0 {
			s.cfg.logf("server: %d of this machine's addresses have a socket of their own, to answer from the address a client sent to", set.own)
		}
		if len(set.twins) > 0 {
			s.cfg.logf("server: %d receive workers at each socket (SO_REUSEPORT)", len(conns)/len(set.socks))
		}
	} else if len(conns) > 1 {
		s.cfg.logf("server: %d receive workers (SO_REUSEPORT)", len(conns))
	} else if want := s.cfg.workers(); want > 1 {
		s.cfg.logf("server: %d receive workers requested but only 1 socket opened (wire lacks SO_REUSEPORT or the platform has none)", want)
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(conns))
	for _, c := range conns {
		wg.Add(1)
		go func(c packetWire) {
			defer wg.Done()
			if err := s.recvLoop(runCtx, c); err != nil {
				errs <- err
			}
		}(c)
	}
	var runErr error
	select {
	case <-ctx.Done():
		runErr = ctx.Err()
	case runErr = <-errs:
	case runErr = <-hubErr:
	}
	cancel()
	for _, c := range conns {
		if c != s.conn {
			_ = c.Close() // primary is owned by the caller
		}
	}
	wg.Wait()
	s.closeStreams()
	s.closeAllSessions()
	s.closeSite()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("relay: server listener: %w", runErr)
}

// recvLoop reads datagrams from one socket and dispatches each to handle.
func (s *Server) recvLoop(ctx context.Context, conn packetWire) error {
	buf := make([]byte, maxDatagram)
	left := 0 // reads until the deadline is set again (tunUpstream.ReadApp)
	for {
		if ctx.Err() != nil {
			return nil
		}
		if left == 0 {
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			left = 64
		}
		left--
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			left = 0
			if isTimeout(err) {
				continue
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		pkt := buf[:n]
		key := -1 // which key the datagram is under, when the wire says
		if s.look != nil && n > 0 && pkt[0]&0x80 != 0 {
			s.lookLong(ctx, pkt, addr) // a long header: a handshake flight, or a stranger's
			continue
		}
		if s.cfg.shaped() { // unwrap before demux (the session id is inside)
			inner, k, ok := s.unwrap(pkt, addr)
			if !ok {
				if s.look != nil {
					s.lookStray(pkt, addr)
				}
				if s.segLook != nil {
					s.lookSegment(ctx, pkt, addr)
				}
				continue // stray/garbled datagram
			}
			pkt, key = inner, k
		}
		// The datagram is taken from the read buffer as it is, and decrypted
		// there: what handle keeps of it is a copy.
		s.handle(ctx, pkt, addr, key, conn)
	}
}

// handle takes one wire datagram, outer obfuscation removed. key is the key the
// obfuscation was under, or -1 where there is none to say; from is the socket
// it was read from.
func (s *Server) handle(ctx context.Context, pkt []byte, addr *net.UDPAddr, key int, from packetWire) {
	if crypto.IsInit(pkt) {
		if s.look != nil {
			return // under the look a session is made by its handshake flight, and no other way
		}
		s.accept(ctx, pkt, addr, key)
		return
	}
	if len(pkt) < 4 {
		return
	}
	id := binary.BigEndian.Uint32(pkt[0:4])
	s.mu.Lock()
	ss := s.sessions[id]
	s.mu.Unlock()
	if ss == nil || (key >= 0 && ss.key != s.keys.list()[key]) {
		return
	}
	ss.in.Add(uint64(len(pkt)))
	var room [1]link.Event
	now := time.Now()
	evs, path, newest, err := ss.link.DecodeOn(room[:], pkt, now)
	if err != nil {
		return
	}
	// Roaming: the source is trusted only after the AEAD verified, and only
	// of the newest packet of its path, so that one overtaken on the way does
	// not send the answers back to a flow the path has left.
	if !newest {
		ss.touch(path, nil, now)
	} else {
		if port, ok := from.(*portSock); ok {
			port.confirm(addr) // and the answers leave from the port it came to
		}
		if ss.touch(path, addr, now) {
			// The path's packets come from elsewhere than they did: another
			// flow, and another way through the network. What was measured
			// of the old one is not this one's.
			ss.link.PathMoved(path)
		}
	}
	for _, ev := range evs {
		switch ev.Type {
		case link.EventData:
			s.deliverUp(ss, ev)
		case link.EventPlace:
			s.inPlaceOf(ss, ev.InPlaceOf)
		case link.EventAddrs:
			if s.hub != nil {
				s.holds(ss, ev.Addrs, ev.Six)
			}
		case link.EventAnswer:
			// A keepalive asks what has arrived, and is answered with that:
			// how a client whose answer is late asks whether the path is
			// there (link.Silent).
			_, _ = s.writeTo(ss, ss.link.TellOn(ev.Path), addr)
		case link.EventKeepalive:
			if s.single {
				s.heard(ss) // a client that has moved here and has nothing to send says so with one
			}
			if s.hub != nil {
				s.reclaim(ss)
			}
		case link.EventCarry:
			// The ports a client may make its further paths to. A server with
			// one says so too: the client then knows not to look for others.
			ports := s.sayPorts
			if set, ok := s.conn.(interface{ ports() []uint16 }); ok && ports == nil {
				ports = set.ports()
			} else if la, ok := s.conn.LocalAddr().(*net.UDPAddr); ok && ports == nil {
				ports = []uint16{uint16(la.Port)}
			}
			if len(ports) > 1 {
				// The client will try flows over these and wants its traffic
				// on the best few: so will this end, in what it sends.
				ss.link.Carry(ev.Carry)
			}
			if len(ports) > 0 {
				ss.link.SayPorts(ports) // goes with the answer to what told this, or at the next round (ackLoop)
			}
		case link.EventProbeReq:
			s.respondProbeReq(ss, ev.Gen, ev.Specs)
		case link.EventShapeCfg:
			if err := ss.link.SetWindow(ev.Win, ev.MaxWire); err != nil {
				s.cfg.logf("session %d shapecfg rejected: %v", id, err)
			} else {
				s.cfg.logf("session %d egress shaped to wire [%d,%d] mtu %d",
					id, ev.Win.Lo, ev.Win.Hi, ev.MaxWire)
			}
		case link.EventFecCfg:
			ss.link.SetRedundancy(ev.Redundancy) // peer's loss feedback for our egress
			ss.link.SetEgressLoss(ev.LossPPM)
		case link.EventNack:
			s.answerNack(ss, ev.Nacks)
		case link.EventReply: // the post-quantum exchange, answered where it came from
			for _, w := range ev.Reply {
				if _, err := s.writeTo(ss, w, addr); err != nil {
					break
				}
			}
		case link.EventStream:
			if s.single {
				s.heard(ss) // a client whose traffic is streams is there on the session as one that sends datagrams
			}
			s.onStream(ctx, ss, ev)
		}
	}
}

// deliverUp writes a decoded inner packet to the session's upstream. With Reorder
// on it first resequences the client->server stream so path reordering doesn't
// reach the upstream (the kernel routing the TUN, or a UDP service) out of order.
// rbMu serializes this with the timer's release, so that the two never interleave
// the resequenced output (which would reintroduce the reordering rb exists to remove).
func (s *Server) deliverUp(ss *serverSession, ev link.Event) {
	if ss.rb == nil {
		s.writeUp(ss, ev.Data)
		return
	}
	now := time.Now()
	ss.rbMu.Lock()
	ss.rb.Push(ev.Seq, ev.Data, now, ss.rbEmit)
	s.releaseAt(ss, now)
	ss.rbMu.Unlock()
}

// releaseAt releases what rb has waited long enough for, and sets the timer
// for when it next gives a packet up: the one time the buffer has, and none
// while nothing is held. (A ticker of the hold's length looked instead, for
// the life of the session: a packet waited for was given up between one
// hold and two after it was missed, as the ticks fell.) Caller holds rbMu.
func (s *Server) releaseAt(ss *serverSession, now time.Time) {
	ss.rb.Release(now, ss.rbEmit)
	due := ss.rb.Deadline()
	if due.Equal(ss.rbDue) {
		return
	}
	if ss.rbDue = due; due.IsZero() {
		ss.rbTimer.Stop()
	} else {
		ss.rbTimer.Reset(due.Sub(now))
	}
}

// releaseDue is rb's timer: the packet at its head is given up now.
func (s *Server) releaseDue(ss *serverSession) {
	select {
	case <-ss.done:
		return
	default:
	}
	ss.rbMu.Lock()
	ss.rbDue = time.Time{} // it has fired
	s.releaseAt(ss, time.Now())
	ss.rbMu.Unlock()
}

// reclaim gives ss back its inner addresses where another session has them
// and has been silent for as long as a client waits before it asks whether
// its path is there. A client whose reports come in time asks nothing: what
// it sends from them is as good.
func (s *Server) reclaim(ss *serverSession) {
	now := time.Now()
	if now.UnixNano()-ss.reclaimed.Load() < int64(reclaimEvery) {
		return
	}
	ss.reclaimed.Store(now.UnixNano())
	deliver := s.deliverTo(ss)
	for _, ip := range ss.inners() {
		s.hub.reclaim(ip, ss, deliver)
	}
}

func (s *Server) writeUp(ss *serverSession, pkt []byte) {
	if s.hub != nil {
		if !s.keys.admit(s.cfg, ss.key, pkt) {
			return // from an inner address this client does not hold
		}
		s.registerHub(ss, pkt)
		s.reclaim(ss)
		if err := s.hub.fromClient(ss, pkt, s.cfg.ClientToClient, s.cfg.logf); err != nil {
			s.cfg.logf("upstream write (sid %d): %v", ss.link.ID(), err)
		}
		return
	}
	if s.single {
		s.heard(ss)
	}
	if err := ss.upstream().WriteApp(pkt); err != nil {
		s.cfg.logf("upstream write (sid %d): %v", ss.link.ID(), err)
	}
}

// answerNack sends the fresh repairs the peer asked for to its current address.
func (s *Server) answerNack(ss *serverSession, nacks []frame.NackEntry) {
	peer, _ := ss.snapshot()
	if peer == nil {
		return
	}
	for _, w := range ss.link.AnswerNack(nacks) {
		if _, err := s.writeTo(ss, w, peer); err != nil {
			return
		}
	}
}

// respondProbeReq emits the calibration probes the peer asked for, each sealed
// to the requested wire size, to the session's current peer address.
func (s *Server) respondProbeReq(ss *serverSession, gen uint32, specs []frame.ProbeSpec) {
	peer, _ := ss.snapshot()
	if peer == nil {
		return
	}
	for _, size := range probeSizes(specs) {
		wire, err := ss.link.EncodeProbe(gen, size)
		if err != nil {
			continue
		}
		if _, err := s.writeTo(ss, wire, peer); err != nil {
			return
		}
	}
}

func (s *Server) accept(ctx context.Context, pkt []byte, addr *net.UDPAddr, only int) {
	from := addr.AddrPort()
	if only < 0 && len(s.keys.list()) > 1 {
		// Without the outer obfuscation nothing has said which key this is under.
		// An address that completed a handshake before is tried under that key
		// first: a peer coming back needs no trial of every key, and is not held
		// up by the budget for those (trialGate).
		if hint, _, hinted := s.hinted(from); hinted && hint < len(s.keys.list()) {
			only = hint
		}
	}
	resp, sess, key, err := s.keys.accept(s.cfg, pkt, only, addr)
	if err != nil && only >= 0 && errors.Is(err, crypto.ErrAuth) && len(s.keys.list()) > 1 {
		resp, sess, key, err = s.keys.accept(s.cfg, pkt, -1, addr) // not that key after all
	}
	if err != nil {
		// One line for all of them every ten seconds: these arrive at whatever
		// rate a stranger sends them.
		if n, due := s.keys.failed.count(time.Now()); due {
			s.cfg.logf("%d handshake(s) did not complete, the latest from %v: %v", n, addr, err)
		}
		if resp != nil { // an answer that says why, for a peer that authenticated
			_, _ = s.writeTo(&serverSession{key: key}, resp, addr)
		}
		return
	}
	if len(s.keys.list()) > 1 {
		for i, k := range s.keys.list() {
			if k == key {
				s.hint(from, i)
				break
			}
		}
	}
	s.adopt(ctx, sess, key, addr, func(ss *serverSession) error {
		_, err := s.writeTo(ss, resp, addr)
		return err
	})
}

// adopt takes a session a handshake has made, under key, with the client at
// addr: it makes the session's link and state, sends the handshake's answer
// (answer, once the session is where a packet of it would be found) and starts
// serving it. Whichever handshake made the session, it is the same from here.
func (s *Server) adopt(ctx context.Context, sess *crypto.Session, key *serverKey, addr *net.UDPAddr, answer func(*serverSession) error) {
	cfg := s.cfg.linkConfig()
	l, err := link.New(sess, cfg.Win, cfg.MaxWire, cfg.Policy)
	if err != nil {
		s.cfg.logf("link: %v", err)
		return
	}
	l.JudgeOn(cfg.judgeOn)
	if cfg.FEC.Enabled {
		l.EnableFEC(cfg.FEC.maxGen(), cfg.FEC.minR())
		if cfg.FEC.HARQ {
			l.EnableHARQ(link.HARQConfig{})
		}
	}
	if n := cfg.wireOverhead(true); n > 0 {
		l.EnableObfs(n)
	}
	if cfg.Measure || cfg.CC {
		l.WantReports(cfg.ackEvery())
	}
	up, err := s.newUpstream(ctx, l.ID())
	if err != nil {
		s.cfg.logf("upstream for session %d: %v", l.ID(), err)
		return
	}
	ss := &serverSession{link: l, key: key, up: up, peer: addr, last: time.Now(), done: make(chan struct{}), born: s.born.Add(1)}
	ss.ask = func() {
		if peer, _ := ss.snapshot(); peer != nil {
			for _, w := range l.Ask() {
				_, _ = s.writeTo(ss, w, peer)
			}
		}
	}
	if s.cfg.relays {
		l.HopsFrom(func() []link.HopStatus { // of the hop the session has when it asks: it may take another's (inPlaceOf)
			if h, ok := ss.upstream().(interface{ Hops() []link.HopStatus }); ok {
				return h.Hops()
			}
			return nil
		})
	}
	if s.cfg.Reorder {
		ss.rb = reorder.New(0, s.cfg.reorderDepth(), s.cfg.reorderHold())
		ss.rb.AcceptLate(lateWindow)
		ss.rbEmit = func(p []byte) { s.writeUp(ss, p) }
		ss.rbTimer = time.AfterFunc(time.Hour, func() { s.releaseDue(ss) })
		ss.rbTimer.Stop()
	}
	s.mu.Lock()
	if _, exists := s.sessions[l.ID()]; exists {
		s.mu.Unlock()
		_ = up.Close()
		s.cfg.logf("session id collision %d; rejecting new handshake", l.ID())
		return
	}
	s.sessions[l.ID()] = ss
	s.mu.Unlock()
	if err := answer(ss); err != nil {
		s.cfg.logf("write resp: %v", err)
		s.mu.Lock()
		if s.sessions[l.ID()] == ss {
			delete(s.sessions, l.ID())
		}
		s.mu.Unlock()
		close(ss.done)
		_ = up.Close()
		return
	}
	if key.name != "" {
		s.cfg.logf("session %d up for %v (%s) -> %v", l.ID(), addr, key.who(), s.upstream)
	} else {
		s.cfg.logf("session %d up for %v -> %v", l.ID(), addr, s.upstream)
	}
	switch {
	case s.single:
		s.singleOnce.Do(func() { go s.pumpSingle(ctx, up) })
	case s.hub == nil:
		go s.pumpUpstream(ctx, ss) // hub mode replies via the shared device reader
	}
	if s.cfg.FEC.Enabled {
		go s.fecLoops(ctx, ss)
	}
	go s.ackLoop(ctx, ss)
}

// ackLoop sends what a session owes its client on a timer: reports of what has
// arrived, when the link makes them (a client that measures its sending, or a
// session with several paths), and keepalives on the paths that carry none of
// the traffic, so that they stay measured.
// wantsSoon says whether l's peer wants its reports oftener than a session
// with nothing to measure is looked at.
func wantsSoon(l *link.Link) bool {
	every := l.ReportsEvery()
	return every > 0 && every < pathAckInterval
}

func (s *Server) ackLoop(ctx context.Context, ss *serverSession) {
	// Most sessions have one path and a client that wants no reports: for
	// those this wakes four times a second to see whether that has changed. A
	// session with several paths, or one whose reports feed a controller at
	// either end, is looked at every pathTick.
	period := func() time.Duration {
		if ss.link.Multipath() || s.cfg.ackEvery() < pathAckInterval || wantsSoon(ss.link) || ss.link.Asking() {
			return pathTick
		}
		return pathAckInterval
	}
	cur := period()
	t := time.NewTicker(cur)
	defer t.Stop()
	var lastPaths string
	var lastLog time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ss.done:
			return
		case now := <-t.C:
			if p := period(); p != cur {
				cur = p
				t.Reset(cur)
			}
			peer, _ := ss.snapshot()
			if peer == nil {
				continue
			}
			for _, w := range ss.link.PathProbes() {
				_, _ = s.writeTo(ss, w, peer)
			}
			// What the client asked for and no datagram has carried since
			// the last round, and what it has not yet said it has.
			for _, w := range ss.link.Tell() {
				_, _ = s.writeTo(ss, w, peer)
			}
			if ss.link.Multipath() && now.Sub(lastLog) >= pathLogEvery {
				lastLog = now
				if line := describePaths(ss.link.Paths()); line != lastPaths {
					lastPaths = line
					s.cfg.logf("session %d paths (* carries traffic): %s", ss.link.ID(), line)
				}
			}
		}
	}
}

// fecLoops runs the per-session FEC flush timer (emit repairs for partial
// generations) and the loss-feedback timer (tell the peer how much redundancy
// to use for our inbound path).
func (s *Server) fecLoops(ctx context.Context, ss *serverSession) {
	flush := time.NewTicker(s.cfg.FEC.flushInterval())
	adapt := time.NewTimer(jittered(s.cfg.FEC.adaptInterval())) // drawn each time: a report every two seconds to the millisecond is a beat
	var fecLog fecAdaptLog
	var reported fecReported
	var rest calm
	var asked fecAsk
	ask := func(peer *net.UDPAddr) {
		w, r, loss, symbols, k := s.cfg.FEC.ask(ss.link, &rest)
		_, _ = s.writeTo(ss, w, peer)
		if r < 0 {
			return // nothing counted, nothing asked: what was asked before stands
		}
		asked = fecAsk{l: ss.link, rest: r == 0, wide: rest.level == calmWide, r: r, loss: loss}
		ss.fecMu.Lock()
		ss.fecRest, ss.fecAsked = rest, asked
		ss.fecMu.Unlock()
		fecLog.report(s.cfg, ss.link, "server", loss, symbols, k, r)
	}
	// With HARQ on, the peer asks us for repairs only once we have said we answer:
	// say so at the first flush rather than an adapt interval into the session.
	announced := !s.cfg.FEC.HARQ
	defer flush.Stop()
	defer adapt.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ss.done:
			return
		case <-flush.C:
			peer, _ := ss.snapshot()
			if peer == nil {
				continue
			}
			for _, w := range ss.link.Flush() {
				if _, err := s.writeTo(ss, w, peer); err != nil {
					break
				}
			}
			if !announced {
				announced = true
				_, _ = s.writeTo(ss, ss.link.EncodeFecKeep(s.cfg.FEC.minR(), false), peer)
			}
			if prev := ss.after.Swap(nil); prev != nil {
				// The session has taken the place of prev, over the same path:
				// what was asked on prev is asked on this one, and the path's
				// rest goes on. The next report waits a whole interval for
				// something to count.
				prev.fecMu.Lock()
				carriedRest, carried := prev.fecRest, prev.fecAsked
				prev.fecMu.Unlock()
				if carried.l != nil {
					rest, asked = carriedRest, carried
					_, _ = s.writeTo(ss, asked.again(ss.link, s.cfg.FEC.minR()), peer)
					asked.l = ss.link
					ss.fecMu.Lock() // for the session that takes this one's place in turn, should nothing be counted on this one
					ss.fecRest, ss.fecAsked = rest, asked
					ss.fecMu.Unlock()
					adapt.Reset(jittered(s.cfg.FEC.adaptInterval()))
				}
			}
			if s.cfg.FEC.stirred(ss.link, &rest) { // the rest is over: repairs again, now
				ask(peer)
			}
			for _, w := range ss.link.NackScan() {
				if _, err := s.writeTo(ss, w, peer); err != nil {
					break
				}
			}
		case <-adapt.C:
			adapt.Reset(jittered(s.cfg.FEC.adaptInterval()))
			peer, _ := ss.snapshot()
			if peer == nil {
				continue
			}
			if !reported.due(ss.link) {
				continue
			}
			ask(peer)
		}
	}
}

// pumpUpstream relays upstream replies back over the link to the peer.
func (s *Server) pumpUpstream(ctx context.Context, ss *serverSession) {
	pacer := cc.NewPacer(0)
	up := ss.upstream() // the one this session was made with: the reader stays with it
	bare, _ := up.(bareUpstream)
	for {
		if ctx.Err() != nil {
			return
		}
		// What the upstream sends goes to the session that has it now: this
		// one, or the one that took its place, and its upstream with it
		// (inPlaceOf).
		for h := ss.heir.Load(); h != nil; h = ss.heir.Load() {
			ss, pacer = h, cc.NewPacer(0)
		}
		select {
		case <-ss.done:
			// Closed: stop reading. Closing the upstream does not stop a
			// reader of a device the sessions share (a single-client TUN), so
			// this must.
			return
		default:
		}
		var cl classed
		var err error
		if bare != nil {
			cl, err = bare.nextBack()
		} else {
			cl.b, err = up.ReadApp()
		}
		idleCounters.PumpLocalReads.Add(1)
		if err != nil {
			if err == errUpTimeout {
				idleCounters.PumpLocalTout.Add(1)
				continue
			}
			return // upstream closed by reaper, or fatal
		}
		if cl.bare {
			if w, ok := encodeBare(ss.link, cl); ok {
				ss.sent.Add(1)
				peer, _ := ss.snapshot()
				if _, err := s.writeTo(ss, w, peer); err != nil {
					s.cfg.logf("write to peer: %v", err)
				}
				continue
			}
			cl.b = cl.datagram() // this client takes none bare: behind its channel, as a datagram
		}
		s.sendUp(ss, cl.b, pacer)
	}
}

// pumpSingle is the one reader of a single-client server's upstream: each
// packet goes to the session current when it is read. With a reader per
// session, a session being replaced could be inside a read (up to a second on
// a TUN) and take the next packet with it, to an address nobody listens on.
func (s *Server) pumpSingle(ctx context.Context, up upConn) {
	pacer := cc.NewPacer(0)
	var last *serverSession
	for ctx.Err() == nil {
		app, err := up.ReadApp()
		if err != nil {
			if err == errUpTimeout {
				continue
			}
			return
		}
		cur := s.current.Load()
		if cur == nil {
			continue // no client: dropped, as with no session at all
		}
		if cur != last {
			pacer, last = cc.NewPacer(0), cur
		}
		s.sendUp(cur, app, pacer)
	}
}

// sendUp encodes one packet from the upstream for ss and sends it to ss's
// client.
func (s *Server) sendUp(ss *serverSession, app []byte, pacer *cc.Pacer) {
	ss.sent.Add(1)
	peer, _ := ss.snapshot()
	// The rate holds a datagram back before it is sealed: one that does not
	// go is not entered in the path's account as sent and lost, and no
	// repair is made for it.
	gated := 0
	if s.cfg.CC {
		ss.link.Offer(time.Now())
		gated = len(app)
		drop := pacer.Pace(ss.link.PacingRate(), gated, maxPaceWait)
		if pacer.Held() {
			ss.link.Held(time.Now())
		}
		if drop {
			return // shed: over the paced rate
		}
	}
	wires, err := ss.link.Encode(app)
	if err != nil {
		s.cfg.logf("encode: %v", err)
		return
	}
	defer func() {
		if s.cfg.CC && gated < 0 {
			pacer.Spend(-gated) // what the wire took beyond the datagram: its wrapping, repairs
		}
	}()
	for _, w := range wires {
		gated -= len(w)
		if _, err := s.writeTo(ss, w, peer); err != nil {
			s.cfg.logf("write to peer: %v", err)
			return
		}
	}
}

func (s *Server) reaper(ctx context.Context) {
	t := time.NewTicker(s.cfg.idle() / 2)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if set, ok := s.conn.(*PortSet); ok {
				set.prune(time.Now())
			}
			cutoff := time.Now().Add(-s.cfg.idle())
			type expiredSession struct {
				id uint32
				ss *serverSession
			}
			var expired []expiredSession
			s.mu.Lock()
			for id, ss := range s.sessions {
				if n := ss.sent.Load(); n != ss.sentSeen {
					// Sent to since the last look: alive, as a packet from
					// it would say. Counted, not timed, on the way out: the
					// clock was read for every packet sent to say so.
					ss.sentSeen = n
					ss.touch(0, nil, time.Now())
				}
				if _, last := ss.snapshot(); last.Before(cutoff) {
					delete(s.sessions, id)
					expired = append(expired, expiredSession{id, ss})
				}
			}
			s.mu.Unlock()
			for _, item := range expired {
				s.closeSession(item.ss)
				s.cfg.logf("session %d reaped (idle)", item.id)
			}
		}
	}
}

func (s *Server) closeSession(ss *serverSession) {
	close(ss.done)
	if ss.key != nil {
		ss.key.in.Add(ss.in.Load())
		ss.key.out.Add(ss.out.Load())
	}
	if ss.heir.Load() == nil { // else the session that took its place has the upstream
		_ = ss.upstream().Close()
	}
	s.current.CompareAndSwap(ss, nil)
	if peer, _ := ss.snapshot(); peer != nil {
		s.mu.Lock()
		delete(s.hints, peer.AddrPort())
		s.mu.Unlock()
	}
	if s.hub != nil {
		for _, ip := range ss.inners() {
			s.hub.unregister(ip, ss)
		}
	}
}

// replacedGrace is how long a single-client server leaves a session open
// after its client was heard on a newer one: what the client sent on it before
// it moved arrives in that time.
const replacedGrace = 2 * time.Second

// closeUnheard closes, when the client of a single-client server is first
// heard on ss, the sessions that are neither ss nor cur, the one ss replaces:
// sessions the client made and did not take. A client whose handshake is
// answered later than handshakeRetry sends another, and takes the answer
// that arrives first; which that was, the server learns when the client
// sends. Closed as each newer one was made, the session the client had
// taken was gone before its first datagram arrived, and a client whose
// handshake took longer than handshakeRetry never connected.
func (s *Server) closeUnheard(ss, cur *serverSession) {
	s.mu.Lock()
	var old []*serverSession
	for id, o := range s.sessions {
		if o != ss && o != cur {
			delete(s.sessions, id)
			old = append(old, o)
		}
	}
	s.mu.Unlock()
	for _, o := range old {
		s.closeSession(o)
	}
}

// heard makes ss the current session of a single-client server, if it is
// newer than the one that is: the client has sent on it, so it has the keys
// and is listening, and the upstream's packets go to it from here on. A
// datagram of an older session, late on its way, does not take that back.
func (s *Server) heard(ss *serverSession) {
	for {
		cur := s.current.Load()
		if cur == ss || (cur != nil && cur.born > ss.born) {
			return
		}
		select {
		case <-ss.done:
			return // closed while this datagram was on its way through
		default:
		}
		if cur != nil {
			s.follows(ss, cur)
		}
		if !s.current.CompareAndSwap(cur, ss) {
			continue
		}
		select {
		case <-ss.done:
			s.current.CompareAndSwap(ss, nil) // closed meanwhile
		default:
		}
		if cur != nil {
			s.cfg.logf("session %d replaced by session %d", cur.link.ID(), ss.link.ID())
			time.AfterFunc(replacedGrace, func() { s.drop(cur) })
		}
		s.closeUnheard(ss, cur)
		return
	}
}

// drop closes ss if nothing has closed it yet.
func (s *Server) drop(ss *serverSession) {
	s.mu.Lock()
	mine := s.sessions[ss.link.ID()] == ss
	if mine {
		delete(s.sessions, ss.link.ID())
	}
	s.mu.Unlock()
	if mine {
		s.closeSession(ss)
	}
}

// inPlaceOf takes ss, on its client's word, for the session that client has
// moved to from another: a hop, a way out that changed. The word is a
// datagram of the other session that names ss, so it comes from an end with
// the keys of both, and of the same key as far as this server tells its
// clients apart. What was the client's and not the session's is then ss's:
// the inner addresses the hub sends to it (a server of several clients,
// which would otherwise send to the old session until the client sent
// something from each address again, and to nobody once the client had let
// the old session go); the upstream socket (a relay: the service behind it
// goes on seeing the source port it knew); and what was asked for error
// correction, each way.
func (s *Server) inPlaceOf(ss *serverSession, proof []byte) {
	if len(proof) < 4 {
		return
	}
	sid := binary.BigEndian.Uint32(proof)
	s.mu.Lock()
	old := s.sessions[sid]
	s.mu.Unlock()
	if old == nil || old == ss || old.key != ss.key || old.born > ss.born || !old.link.MovedTo(proof, ss.link.ID()) {
		return
	}
	// Once, and not of a session that is being closed: whoever takes a
	// session out of the table closes its upstream unless it has an heir.
	s.mu.Lock()
	took := s.sessions[sid] == old && old.heir.CompareAndSwap(nil, ss)
	s.mu.Unlock()
	if !took {
		return
	}
	if !s.single && s.hub == nil {
		// A relay: each session has an upstream socket of its own. The one
		// made for ss has carried nothing; ss takes old's, whose reader goes
		// on reading it and sends what it reads to ss (pumpUpstream).
		ss.mu.Lock()
		fresh := ss.up
		ss.up = old.upstream()
		ss.mu.Unlock()
		_ = fresh.Close()
		if seg, ok := ss.upstream().(interface{ movedTo(uint32) }); ok {
			seg.movedTo(ss.link.ID()) // a chain's segment reports to the session that has it
		}
	}
	if s.hub != nil {
		for _, ip := range old.inners() {
			s.route(ss, ip)
		}
	}
	s.follows(ss, old)
	s.cfg.logf("session %d takes the place of session %d", ss.link.ID(), old.link.ID())
	if !s.single { // a single-client server lets the old session go when it hears the new one (heard)
		// What the client sent on the old session before it moved is still on
		// its way for a moment; after that nothing comes on it again, and it
		// need not wait out the idle time with its loops and buffers.
		time.AfterFunc(replacedGrace, func() { s.drop(old) })
	}
}

// follows has ss begin where old was: the same client over the same path.
// For error correction, what old was asked for holds for ss from its next
// packet, and fecLoops asks on ss what was asked on old; and its path starts
// from the rate old's account measured (link.InheritRate).
func (s *Server) follows(ss, old *serverSession) {
	if s.cfg.FEC.Enabled && ss.after.CompareAndSwap(nil, old) {
		ss.link.InheritFEC(old.link)
	}
	ss.link.InheritRate(old.link)
}

func (s *Server) closeAllSessions() {
	s.mu.Lock()
	sessions := make([]*serverSession, 0, len(s.sessions))
	for id, ss := range s.sessions {
		delete(s.sessions, id)
		sessions = append(sessions, ss)
	}
	s.mu.Unlock()
	for _, ss := range sessions {
		s.closeSession(ss)
	}
}

// ---- Client ---------------------------------------------------------------

// PacketRouter optionally diverts/rewrites TUN packets for per-app routing
// (implemented by internal/appengine). It is invoked only in VPN mode and only
// when set on Config; the plain split tunnel passes nil and is untouched.
type PacketRouter interface {
	// RouteOutbound is called for each packet read from the TUN. It returns
	// true if the (possibly rewritten) packet should be tunnelled, or false if
	// the router already handled it out-of-band (e.g. sent it out directly).
	RouteOutbound(pkt []byte) (forward bool)
	// RouteInbound is called for each packet arriving from the tunnel before it
	// is written to the TUN, to undo any outbound rewrite (e.g. DNS steering).
	// It returns false to keep the packet from the TUN: the router has taken
	// it, and writes it itself if and when it is due.
	RouteInbound(pkt []byte) (deliver bool)
}

// Routers chains packet routers. Outbound, each is asked in turn until one
// takes the packet; inbound, in the reverse order, so that a router sees its
// own rewrites undone by the ones after it before it reads a packet.
type Routers []PacketRouter

func (rs Routers) RouteOutbound(pkt []byte) bool {
	for _, r := range rs {
		if !r.RouteOutbound(pkt) {
			return false
		}
	}
	return true
}

func (rs Routers) RouteInbound(pkt []byte) bool {
	for i := len(rs) - 1; i >= 0; i-- {
		if !rs[i].RouteInbound(pkt) {
			return false
		}
	}
	return true
}

// udpApp is the proxy-mode application side: a local UDP socket. It remembers the
// last sender so replies go back to it (one local application per client).
type udpApp struct {
	conn *net.UDPConn
	buf  []byte
	left int // reads until the deadline is set again (tunUpstream.ReadApp)
	mu   sync.Mutex
	peer *net.UDPAddr
}

func (u *udpApp) ReadPacket() ([]byte, error) {
	if u.buf == nil {
		u.buf = make([]byte, maxDatagram)
	}
	if u.left == 0 {
		_ = u.conn.SetReadDeadline(time.Now().Add(time.Second))
		u.left = 64
	}
	u.left--
	n, addr, err := u.conn.ReadFromUDP(u.buf)
	if err != nil {
		u.left = 0
		if isTimeout(err) {
			return nil, errUpTimeout
		}
		return nil, err
	}
	u.mu.Lock()
	u.peer = addr
	u.mu.Unlock()
	return u.buf[:n], nil
}

// WakeRead ends the wait of a ReadPacket under way.
func (u *udpApp) WakeRead() { _ = u.conn.SetReadDeadline(time.Now()) }

func (u *udpApp) WritePacket(pkt []byte) error {
	u.mu.Lock()
	peer := u.peer
	u.mu.Unlock()
	if peer == nil {
		return nil // no local application has spoken yet
	}
	_, err := u.conn.WriteToUDP(pkt, peer)
	return err
}

func (u *udpApp) Close() error { return u.conn.Close() }

type Client struct {
	app       PacketIO              // application side: a local UDP socket (proxy) or a TUN device (VPN)
	servers   []*net.UDPAddr        // one or more server addresses; multi-route fails over between them
	madeIn    map[int]time.Duration // how long the session last made with each server took to make (answerSilence)
	cfg       Config
	keepalive time.Duration
	cal       *calib.Calibrator

	hsMu sync.Mutex    // serializes (re)handshakes so failover and auth-recovery don't race
	made chan struct{} // closed once there is a session, while Start waits for the first

	obf           *obfs.Obfuscator // owned outer obfuscator (nil if Config.Obfs off); reused across re-handshakes so an autotuned shaping mode persists
	useFakeTCP    atomic.Bool      // transport=auto: the session is, or is being, made on fake-TCP
	probeOK       atomic.Bool      // transport=auto: the fake-TCP connection tried got through
	started       atomic.Bool      // Start is one-shot; duplicate starts would create competing app readers
	peerHARQState atomic.Int32     // last FEC declaration HARQ announcement logged: 0 unknown, 1 not supported, 2 supported
	recent        report.Recent    // how the session has been in the last two minutes
	lifecycleMu   sync.Mutex
	runDone       chan struct{} // closed after every goroutine from the current Start has stopped
	wireDone      chan struct{} // closed once the wire is, after Start's context is done (WireClosed)

	mu        sync.Mutex
	serverIdx int
	tun       wireConn
	link      *link.Link
	lastHS    time.Time
	wayOut    net.IP        // the local address the session was made from (watchWayOut)
	sessionOf string        // the server the session is with
	told      string        // what OnSession was last told (hsMu)
	exp       explorer      // the flows it tries (exploreLoop)
	asked     chan struct{} // closed when something first waits for a datagram to ride and none may come: ackLoop sees to it
	askedOnce sync.Once
	dial      map[string]*dialPlan // by server: its ports, and which the next handshake goes to (dialports.go)
	began     uint16               // the port the session was made on
	lastTX    time.Time            // last time an application datagram was sent (health)
	silence   chan *link.Link      // a session found silent (ackLoop), for failoverLoop
	// Silent-reconnect backoff (2026-12-23): with no network at all the
	// handshake fails at once, ackLoop re-reports the silence every tick
	// and failoverLoop redialled ~5x/s, spinning CPU/radio and flooding
	// the log. Failed silence answers back off 1s doubling to 8s; a
	// way-out change (network back) or a successful install clears it,
	// so recovery speed is unchanged. Guarded by mu.
	silenceBackoff    time.Duration
	silenceRetryAt    time.Time
	silenceSuppressed int
	// no-answer port-cycling log aggregation, same spin: first line,
	// then at most one per 10s carrying the suppressed count.
	noAnswerSuppressed int
	noAnswerLoggedAt   time.Time
	// ackWake/fecWake wake ackLoop/fecLoops when activity makes work while
	// they are parked on a deadline further off than their old tick
	// (pathTick / the FEC flush interval). Parked says so: activity while a
	// loop is awake, or due within its tick, does not wake it -- the tick
	// it already waits on comes round first -- so a stream of packets does
	// not become a stream of wakeups. A loop that parks rechecks the work
	// after saying so, so activity that raced the parking is seen either
	// by the recheck or by the wake, never neither.
	ackWake   chan struct{}
	fecWake   chan struct{}
	ackParked atomic.Bool
	fecParked atomic.Bool
	// lastTell is when ackLoop last sent owed reports (unix nano):
	// wakeIdle wakes a parked ackLoop for a report newly owed only
	// once a ReportEvery has passed since then, so the wake is the
	// report round itself, not a stream of them under traffic
	// whose reports ride outgoing datagrams anyway.
	lastTell atomic.Int64
	// fecParkUntil is the deadline fecLoops parked on (unix nano;
	// 0: no timer armed). wakeIdle wakes it for a NACK due before
	// that deadline -- or any NACK at all while no timer is armed,
	// the tail-of-burst case: the last packets make the shortfall
	// and then the wire goes quiet, so no later drain can rescan.
	// The scan itself is never cached across drains: a cached
	// "none due" from a drain moments before the tail packet
	// stood for the tail too, and the NACK slept until the adapt
	// report. While parked the traffic is light by construction,
	// so a fresh scan a drain is the cheap side of that trade.
	fecParkUntil atomic.Int64
	wokeFor      atomic.Pointer[link.Link] // the session wakeIdle last forced both loops awake for
	// last calibration result, replayed onto a fresh link after re-handshake
	haveCalib  bool
	calWin     sizing.Window
	calMaxW    int
	calFakeTCP bool // whether calMaxW was measured while fake-TCP was the active wire
	// The chain beyond, as the relay this client is of last said it (keyed by
	// absolute hop, 1-based; hop 0 is the client's own segment).
	hops map[int]link.HopStatus

	reading *link.Link // the session pumpWire is inside a read of, or decoding from: drainOld waits it out on the replaced one (under mu)

	strays strayLog // datagrams on the wire that did not authenticate

	streamMu    sync.Mutex
	streams     *clientStreams // the stream connection, once a stream was opened
	streamDatas [][]byte       // pumpWire's scratch for one drain's stream packets
	health      streamHealth   // stream watchdog / probe state (streams.go)

	chain *Client // the client of the chain that carries this one's session, when this one runs it (NewCarriedClientVia)

	traffic // the application's bytes in and out
}

// traffic counts the application's bytes through a client.
type traffic struct{ up, down atomic.Uint64 }

// handUp gives a packet that came out of the tunnel to the application.
func (c *Client) handUp(pkt []byte) error {
	c.down.Add(uint64(len(pkt)))
	return c.app.WritePacket(pkt)
}

// NewClient takes an already-listening local UDP socket and the server address.
// keepalive <= 0 disables keepalives.
func NewClient(local *net.UDPConn, server *net.UDPAddr, cfg Config, keepalive time.Duration) *Client {
	return &Client{app: &udpApp{conn: local}, servers: cloneServers([]*net.UDPAddr{server}), cfg: cfg, keepalive: keepalive, obf: cfg.newObf(), silence: make(chan *link.Link, 1)}
}

// NewMultiClient is like NewClient but takes several server addresses (e.g. one
// that reaches the exit over a leased line and one over the public internet). The client uses one at a
// time, and goes to the next when the one in use falls silent while it is
// sending and the next answers (answerSilence). A single end-to-end flow can't
// split its bytes across two egress IPs, so this buys resilience rather than
// aggregate bandwidth.
func NewMultiClient(local *net.UDPConn, servers []*net.UDPAddr, cfg Config, keepalive time.Duration) *Client {
	return &Client{app: &udpApp{conn: local}, servers: cloneServers(servers), cfg: cfg, keepalive: keepalive, obf: cfg.newObf(), silence: make(chan *link.Link, 1)}
}

func cloneServers(servers []*net.UDPAddr) []*net.UDPAddr {
	out := make([]*net.UDPAddr, len(servers))
	for i, addr := range servers {
		if addr != nil {
			cp := *addr
			cp.IP = append(net.IP(nil), addr.IP...)
			out[i] = &cp
		}
	}
	return out
}

// currentServer returns the address the client is presently using.
func (c *Client) currentServer() *net.UDPAddr {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.servers[c.serverIdx]
}

// rotateServer advances to the next server (no-op with a single address).
func (c *Client) rotateServer() {
	c.mu.Lock()
	c.serverIdx = (c.serverIdx + 1) % len(c.servers)
	c.mu.Unlock()
}

// SwitchTo re-handshakes to server/exit index i, reusing the same local app and
// TUN device so the interface, routes and DNS never drop on a switch — only the
// wire re-handshakes (the new session replays the discovered shaping). This is
// what makes yamabiko's exit switching seamless, unlike a full proxy-config
// reload that tears the interface down.
func (c *Client) SwitchTo(i int) error {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	c.mu.Lock()
	n := len(c.servers)
	cur := c.serverIdx
	c.mu.Unlock()
	if i < 0 || i >= n {
		return fmt.Errorf("relay: exit index %d out of range [0,%d)", i, n)
	}
	if i == cur {
		return nil // already there
	}
	c.mu.Lock()
	c.serverIdx = i
	c.mu.Unlock()
	if err := c.handshake(); err != nil {
		// dialHandshake is make-before-break: a failed attempt leaves the old
		// wire serving traffic. Keep the advertised active index consistent with
		// that still-live wire instead of claiming that the failed exit is active.
		c.mu.Lock()
		c.serverIdx = cur
		c.mu.Unlock()
		return err
	}
	return nil
}

// ActiveServer returns the index of the server/exit currently in use.
func (c *Client) ActiveServer() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverIdx
}

// ServerCount returns how many servers/exits the client was configured with.
func (c *Client) ServerCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.servers)
}

// Start performs the initial handshake (retrying until ctx is cancelled or it
// succeeds) and launches the relay goroutines. It returns once the tunnel is up.
func (c *Client) Start(ctx context.Context) error {
	if err := c.validateStart(); err != nil {
		return err
	}
	if !c.started.CompareAndSwap(false, true) {
		return errors.New("relay: client already started")
	}
	done, wireDone := make(chan struct{}), make(chan struct{})
	c.lifecycleMu.Lock()
	c.runDone, c.wireDone = done, wireDone
	c.lifecycleMu.Unlock()
	started := false
	defer func() {
		if !started {
			c.started.Store(false)
			close(done)
			close(wireDone)
		}
	}()
	if c.chain != nil {
		// The chain first: the session's handshake goes through it.
		if err := c.chain.Start(ctx); err != nil {
			return err
		}
	}
	if err := c.firstSession(ctx); err != nil {
		return err
	}
	if c.cfg.Calibrate {
		cs := c.cfg.Calib
		if cs.MaxWire <= 0 {
			c.mu.Lock()
			l := c.link
			c.mu.Unlock()
			if l != nil {
				cs.MaxWire = l.Params().MaxWire
			} else {
				cs.MaxWire = c.cfg.linkConfig().MaxWire
			}
		}
		if cs.Logger == nil {
			cs.Logger = c.cfg.Logger
		}
		c.cal = calib.New(cs, c.sendProbeReq, c.applyCalibration)
	}
	c.exp.paths = make(chan struct{})
	c.asked = make(chan struct{})
	if c.ackWake == nil {
		c.ackWake = make(chan struct{}, 1)
		c.fecWake = make(chan struct{}, 1)
	}
	var workers sync.WaitGroup
	run := func(fn func()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			fn()
		}()
	}
	run(func() { c.pumpWire(ctx) })
	run(func() { c.pumpLocal(ctx) })
	run(func() { c.failoverLoop(ctx) })
	if c.cfg.Transport == "auto" {
		run(func() { c.autoTransportLoop(ctx) })
	}
	if c.keepalive > 0 {
		run(func() { c.keepaliveLoop(ctx) })
	}
	if c.cfg.Hop > 0 {
		run(func() { c.hopLoop(ctx) })
	}
	run(func() { c.watchWayOut(ctx) })
	run(func() { c.exploreLoop(ctx) })
	if c.cal != nil {
		run(func() { c.cal.Run(ctx) })
	}
	if c.cfg.FEC.Enabled {
		run(func() { c.fecLoops(ctx) })
	}
	if c.cfg.Measure || c.cfg.CC || c.cfg.Autotune > 0 || c.cfg.paths() > 1 {
		run(func() { c.ackLoop(ctx) }) // autotune needs measurements to score against; several paths, to choose among them
	} else {
		// One path, and nothing that measures: no keepalives on paths,
		// nothing to wake for -- until a second path is tried (explore), or
		// the server asks, on what it sends, what has arrived of it (asked).
		run(func() {
			select {
			case <-ctx.Done():
			case <-c.exp.paths:
				c.ackLoop(ctx)
			case <-c.asked:
				c.ackLoop(ctx)
			}
		})
	}
	run(func() { c.watchLoop(ctx) })
	if c.cfg.Autotune > 0 {
		run(func() { c.autotuneLoop(ctx) })
	}
	run(func() { c.closeWireOnDone(ctx, wireDone) })
	go func() {
		workers.Wait()
		close(done)
	}()
	started = true
	return nil
}

func (c *Client) validateStart() error {
	switch app := c.app.(type) {
	case nil:
		return errors.New("relay: client application endpoint is required")
	case *udpApp:
		if app == nil || app.conn == nil {
			return errors.New("relay: client UDP application socket is required")
		}
	case *tunApp:
		if app == nil || app.dev == nil {
			return errors.New("relay: client TUN device is required")
		}
	case *routedApp:
		if app == nil || app.inner == nil || app.inner.dev == nil || app.r == nil {
			return errors.New("relay: routed client application endpoint is invalid")
		}
	}
	if len(c.servers) == 0 {
		return errors.New("relay: at least one server is required")
	}
	if len(c.cfg.PSK) != crypto.PSKSize { // only a server may run on its peers' keys alone
		return fmt.Errorf("relay: client PSK must be %d bytes, got %d", crypto.PSKSize, len(c.cfg.PSK))
	}
	if c.cfg.Look != "" && c.cfg.LookName == "" {
		return errors.New("relay: a look needs the server name to ask for (LookName)")
	}
	if c.cfg.Look == "tls" && c.cfg.Transport != "faketcp" {
		return errLookNeedsStream
	}
	for i, server := range c.servers {
		if server == nil {
			return fmt.Errorf("relay: server %d is nil", i)
		}
	}
	return c.cfg.Validate()
}

// Wait blocks until all goroutines launched by the current Start have stopped.
// It is primarily used by transport fallback so two clients never consume the
// same application/TUN concurrently during a handoff.
func (c *Client) Wait() {
	c.lifecycleMu.Lock()
	done := c.runDone
	c.lifecycleMu.Unlock()
	if done != nil {
		<-done
	}
	if c.chain != nil {
		c.chain.Wait()
	}
}

// WireClosed is closed once the client's wire is, after the context its Start
// was given is done: what the wire holds -- a fake-TCP wire's firewall rule
// on Linux -- has been given back by then. A process that ends at once when
// its context is done ends before that; one that waits for this, not.
func (c *Client) WireClosed() <-chan struct{} {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	return c.wireDone
}

func (c *Client) closeWireOnDone(ctx context.Context, wireDone chan struct{}) {
	defer close(wireDone)
	<-ctx.Done()
	c.closeStreams()
	// Serialize with all make-before-break handshakes. The application side is
	// caller-owned (and may be reused by a TCP fallback), so only close the wire
	// this client opened.
	c.hsMu.Lock()
	c.mu.Lock()
	w := c.tun
	c.mu.Unlock()
	if w != nil {
		_ = w.Close()
	}
	c.hsMu.Unlock()
}

func (c *Client) currentWireFakeTCP() bool {
	return c.cfg.Transport == "faketcp" || c.useFakeTCP.Load()
}

// cardSample is the session as the scorecard reads it: each path's account
// (link.Paths). With no session nothing gets through.
func (c *Client) cardSample() report.Sample {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	if l == nil {
		return report.Sample{Silent: true}
	}
	delivered, recovered := l.DatagramDelivery()
	s := report.Sample{Silent: l.Silent(), Sent: l.PeerSent(), Delivered: delivered, Recovered: recovered, Window: l.Params().Win}
	for _, p := range l.Paths() {
		s.Paths = append(s.Paths, report.PathSample{
			ID: p.ID, Active: p.Active, CarriesIn: p.CarriesIn(), MinRTT: p.MinRTT, SRTT: p.SRTT, RTTVar: p.RTTVar, Queue: p.Queue,
			Rate: p.Rate, Pressed: p.Pressed, LossOut: p.Loss, OutKnown: p.Known, LossIn: p.LossIn, InKnown: p.InKnown,
			Came: p.Came, Went: p.Went,
		})
	}
	return s
}

// Score is how good a line the session has had in the last two minutes, out of a
// hundred; ok is false while nothing has been measured.
func (c *Client) Score() (points int, ok bool) { return c.recent.Score() }

// wakeIdle tells ackLoop and fecLoops that activity may have made work for
// them, if either is parked past its tick. Call it after the activity has
// changed the link's state, never before: a loop parking meanwhile
// rechecks that state after saying it is parked.
//
// It wakes a loop only for work that is actually due sooner than the
// deadline it parked on: a probe or report due within a tick, a
// silent link, a FEC generation open, a NACK scan due within a flush
// interval -- or a new session, whose greeting and paths are the
// loops' to take up. Waking on every packet made each inbound
// keepalive report wake both loops to find nothing due: on a phone
// at idle that was ~100 fecLoops wakeups a second on top of the
// probes themselves. Work that falls due later is met by the timer
// the loop parked on, at the same time as before.
func (c *Client) wakeIdle() {
	ackParked, fecParked := c.ackParked.Load(), c.fecParked.Load()
	if !ackParked && !fecParked {
		return
	}
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	force := l != nil && c.wokeFor.Load() != l
	if force {
		c.wokeFor.Store(l)
	}
	now := time.Now()
	if ackParked {
		// Coalescing, with the report round driven by the debt
		// itself: a report newly owed wakes a parked ackLoop at
		// once and is told in that round, but only once a
		// ReportEvery has passed since the last Tell -- the rate
		// reports are asked for at, and the cap the park already
		// had. Waking on every owed bit under traffic would make
		// ackLoop chase reports that ride outgoing datagrams;
		// never waking made it wake at the cap, find the debt,
		// and wake again a tick later to tell it (some twenty
		// extra wakes in ten seconds of small traffic). The cap
		// stays as the backstop whatever happens, so no report
		// goes later than before; most go a little earlier.
		// What must not wait wakes it at once as before: a new
		// session (force), a silent link, an urgent declaration,
		// and a trial path on the probeNew schedule, whose
		// measurement rate is the schedule itself. Only those are
		// asked after first: scanning NextProbe/NextTell on every
		// drain of the wire, to then not wake for what they said,
		// was hot-path work for a discarded answer. The due scan
		// still gates those wakes, and Silent is asked once.
		silent := l != nil && l.Silent()
		fast := l != nil && l.FastProbing()
		// While a trial is on the probeNew schedule the loop is
		// already coming round every pathTick for the probes, and
		// reports ride the outgoing datagrams between its Tell
		// rounds (throttled to ReportEvery in ackLoop): an owed
		// wake on top only turned a report that was about to ride
		// into one sent by itself. The debt-driven wake is for
		// the parked, light-traffic loop it was made for.
		owedDue := l != nil && !fast && l.Owed() &&
			now.UnixNano()-c.lastTell.Load() >= int64(link.ReportEvery)
		urgent := force || l == nil || silent || l.TellUrgent() || fast
		if (owedDue || urgent && (force || ackWorkDue(l, now, silent))) && c.ackParked.Swap(false) {
			select {
			case c.ackWake <- struct{}{}:
			default:
			}
		}
	}
	if fecParked && (force || fecWorkDue(c, l, now)) && c.fecParked.Swap(false) {
		select {
		case c.fecWake <- struct{}{}:
		default:
		}
	}
}

// ackWorkDue says whether ackLoop has work due within its tick.
// silent is the caller's Silent answer, asked once there.
func ackWorkDue(l *link.Link, now time.Time, silent bool) bool {
	if l == nil {
		return true
	}
	if silent {
		return true
	}
	if at, ok := l.NextProbe(); ok && !at.After(now.Add(pathTick)) {
		return true
	}
	if at, ok := l.NextTell(); ok && !at.After(now.Add(pathTick)) {
		return true
	}
	return false
}

// fecWorkDue says whether fecLoops, parked, has work its parked
// timer would miss or meet late: a generation open, or a NACK due
// before the deadline it parked on -- any NACK at all while it
// parked with no timer armed. That last case is a burst's tail:
// the settle (50ms) outlasts the flush interval the old horizon
// allowed, the wire then goes quiet, and no later drain rescans,
// so the shortfall slept until the adapt report and the sticker
// at the tail never buffered. Waking lets fecLoops park on the
// NACK's own deadline instead. A NACK due at or after the parked
// deadline needs no wake: the timer already meets it.
func fecWorkDue(c *Client, l *link.Link, now time.Time) bool {
	if l == nil {
		return true
	}
	if l.FECPending() {
		return true
	}
	at, ok := l.NextNack()
	if !ok {
		return false
	}
	until := c.fecParkUntil.Load()
	return until == 0 || at.UnixNano() < until
}

// nextSecond is how long until the next whole second: the phase the
// client's one-second loops share, so they wake together once a second
// instead of once each at phases of their own. Their intervals and what
// they judge are unchanged; only the phase moves, by less than a second,
// once.
func nextSecond() time.Duration {
	now := time.Now()
	return now.Truncate(time.Second).Add(time.Second).Sub(now)
}

// watchLoop looks at the session once a second, for its score, and emits a
// scorecard every Report interval (and once on shutdown).
func (c *Client) watchLoop(ctx context.Context) {
	look := time.NewTimer(nextSecond())
	defer look.Stop()
	var card *report.Card
	var emit <-chan time.Time
	emitCard := func() {
		if card == nil {
			return
		}
		if c.cfg.OnReport != nil {
			c.cfg.OnReport(card.Render())
		} else {
			c.cfg.logf("%s", card.Render())
		}
		card = report.New()
	}
	if c.cfg.Report > 0 {
		card = report.New()
		t := time.NewTicker(c.cfg.Report)
		defer t.Stop()
		emit = t.C
	}
	for {
		select {
		case <-ctx.Done():
			emitCard()
			return
		case <-look.C:
			idleCounters.WatchLooks.Add(1)
			look.Reset(nextSecond())
			s := c.cardSample()
			c.recent.Observe(s)
			if card == nil {
				continue
			}
			card.Observe(s)
			if hops := c.Hops(); len(hops) > 1 { // link-aware: only when a chain is seen
				hs := make([]report.HopSample, len(hops))
				for i, h := range hops {
					hs[i] = report.HopSample{Hop: h.Hop, MinRTT: h.MinRTT, Loss: h.Loss, BtlBw: h.BtlBw, Win: h.Win}
				}
				card.ObserveHops(hs)
			}
		case <-emit:
			emitCard()
		}
	}
}

// tuneModes is what the tuner tries: the obfuscation's two prefixes, which the
// path may treat differently and which cost the same, the one it is set to
// first. Without obfuscation there is nothing to try. Nor are the repairs asked
// for: they follow the loss that is counted, all the time (FECConfig.ask).
func (c *Client) tuneModes() []obfs.Mode {
	if c.obf == nil {
		return nil
	}
	set := c.cfg.obfsMode()
	if set == obfs.ModeTLS {
		return []obfs.Mode{set, obfs.ModePlain}
	}
	return []obfs.Mode{set, obfs.ModeTLS}
}

// fate is packets this end sent whose fate is known, and those that did not
// arrive.
type fate struct{ known, lost uint64 }

func (f fate) since(was fate) fate { return fate{f.known - was.known, f.lost - was.lost} }

// less says that f lost less than g, beyond what chance would show: what a path
// is chosen by.
func (f fate) less(g fate) bool {
	if f.known == 0 || g.known == 0 {
		return false
	}
	return link.LessLoss(float64(f.lost)/float64(f.known), float64(f.known), float64(g.lost)/float64(g.known), float64(g.known))
}

// sentOn is the fate of what this end has sent, on the paths the session has.
func (c *Client) sentOn() (f fate) {
	for _, p := range c.Paths() {
		f.known, f.lost = f.known+p.Fated, f.lost+p.Lost
	}
	return f
}

// fateFor is the fate of what goes in the next d.
func (c *Client) fateFor(ctx context.Context, d time.Duration) fate {
	was := c.sentOn()
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	now := c.sentOn()
	if now.known < was.known || now.lost < was.lost {
		return fate{} // another session meanwhile: its counts begin again
	}
	return now.since(was)
}

// bestMode is the mode of those whose packets fared as tried says that loses
// least; the first, which is the one that is set, unless another clearly does.
func bestMode(tried []fate) int {
	best := 0
	for i, f := range tried {
		if f.less(tried[best]) {
			best = i
		}
	}
	return best
}

// autotuneLoop tries the prefixes and keeps the one that loses less on the way
// out, the only way they go; and again after the interval, or once the path
// loses clearly more than it did then.
func (c *Client) autotuneLoop(ctx context.Context) {
	const settle, measure = 4 * time.Second, 12 * time.Second
	modes := c.tuneModes()
	if modes == nil {
		return
	}
	for {
		c.cfg.logf("autotune: trying %d prefixes (~%s)", len(modes), time.Duration(len(modes))*(settle+measure))
		tried := make([]fate, len(modes))
		for i, m := range modes {
			c.obf.SetMode(m) // both are the same length, and the peer reads either
			c.fateFor(ctx, settle)
			tried[i] = c.fateFor(ctx, measure)
		}
		if ctx.Err() != nil {
			return
		}
		best := bestMode(tried)
		c.obf.SetMode(modes[best])
		c.cfg.logf("autotune: chose obfs=%s (%d of %d packets lost)", modes[best], tried[best].lost, tried[best].known)
		for end := time.Now().Add(c.cfg.Autotune); ctx.Err() == nil && time.Now().Before(end); {
			if now := c.fateFor(ctx, min(30*time.Second, time.Until(end))); tried[best].less(now) {
				c.cfg.logf("autotune: %d of %d packets lost now, trying again", now.lost, now.known)
				break
			}
		}
	}
}

// Retained from the formal build (acktick tests); ackLoop now parks
// on due times instead of ticking. Historically: the client's ack loop stretched its tick from pathTick to ackIdleTick
// while application traffic is light, saving wakeups: at pathTick it wakes
// 100 times a second even for a few KB/s of background chatter. The gate
// goes by rate over a sampling window, not by whether the counter moved:
// below ackSlowRate it stretches, above ackFastRate it returns to
// pathTick, and between the two it keeps whichever state it is in, so a
// rate hovering near one threshold cannot flap the tick. Nothing the loop
// sends is reduced: path keepalives stay due on the same schedule
// (probeIdle is 5s, so a stretched tick lands a due probe at most
// ackIdleTick late) and owed reports (Tell) land at most ackIdleTick
// late while light — the server's RTT estimate does
// not need 10ms freshness at a few KB/s, and a burst flips the tick back
// at the next window. The one schedule a stretched tick would starve is
// a trial path's probeNew keepalives, which this loop emits: while the
// link is fast-probing (an unjudged trial path), the tick stays at
// pathTick whatever the rate, or the trial is measured at a tenth of
// the assumed rate and drags to the explorer's limit unjudged.
const (
	ackIdleTick   = 100 * time.Millisecond
	ackRateWindow = 500 * time.Millisecond
	ackSlowRate   = 50 * 1024  // bytes/s: below this, stretch
	ackFastRate   = 100 * 1024 // bytes/s: above this, busy tick
)

// ackTickGate picks the ack loop's next tick from the application byte
// counters (streams and datagrams both count there; keepalives and probes
// do not move them, so they cannot hold it busy).
type ackTickGate struct {
	anchorTime    time.Time
	anchorTraffic uint64
	anchored      bool
	slow          bool
}

// tick picks the next tick; fastProbing (a trial path on the probeNew
// schedule) holds it at pathTick regardless of the traffic rate.
func (g *ackTickGate) tick(now time.Time, traffic uint64, fastProbing bool) time.Duration {
	if !g.anchored || traffic < g.anchorTraffic {
		g.anchorTime, g.anchorTraffic, g.anchored = now, traffic, true
	} else if elapsed := now.Sub(g.anchorTime); elapsed >= ackRateWindow {
		rate := float64(traffic-g.anchorTraffic) / elapsed.Seconds()
		switch {
		case rate < ackSlowRate:
			g.slow = true
		case rate > ackFastRate:
			g.slow = false
		}
		g.anchorTime, g.anchorTraffic = now, traffic
	}
	if g.slow && !fastProbing {
		return ackIdleTick
	}
	return pathTick
}

// ackLoop reports what the client has received and asks after its paths,
// so the server can estimate the server->client RTT and delivery rate, and
// a path that stops answering is found dead.
//
// It used to come round every pathTick whenever the session had several
// paths -- which, once the explorer has tried a flow, is always -- to
// find, nearly every time, that no probe was due (probeIdle is five
// seconds), no report was owed (ReportEvery is 250 ms) and nothing was
// silent: a hundred wakeups a second on an idle phone, for nothing. Now
// it parks on the next time any of that falls due (link.NextProbe,
// link.NextTell) and activity wakes it sooner when it makes work: a
// packet sent or received, a keepalive's question, a path opened, a new
// session. The intervals are the link's own and unchanged -- a probe goes
// when it fell due, a report within pathTick of being owed, as the tick
// had it -- and while paths are measured (Measure/CC/autotune) it still
// comes round every pathTick, as it did.
func (c *Client) ackLoop(ctx context.Context) {
	measures := c.cfg.Measure || c.cfg.CC || c.cfg.Autotune > 0
	var lastPaths string
	var tellDue, silencedAt time.Time
	nextLog := time.Now().Add(time.Second) // 首报 1 秒, 之后 pathLogEvery (正式版口径)
	var silenced *link.Link
	rechecks := 0
	t := time.NewTimer(0)
	if !t.Stop() {
		<-t.C
	}
	defer t.Stop()
	for {
		idleCounters.AckWakes.Add(1)
		now := time.Now()
		c.mu.Lock()
		tun, l := c.tun, c.link
		c.mu.Unlock()
		var next time.Time
		fastProbing := false
		if tun != nil && l != nil {
			// FastProbing scans the paths under their mutex; this
			// round asked it twice (the Tell throttle and the park
			// cap below, the cap after this block). Ask once, at
			// the round's start: a trial that becomes fast
			// mid-round is woken by wakeIdle, which asks fresh on
			// the drain that made it fast, so parking on the
			// round-start answer cannot leave it unprobed.
			fastProbing = !measures && l.FastProbing()
			probeAt, probeOK := l.NextProbe()
			tellAt, tellOK := l.NextTell()
			switch {
			case !tellOK:
				tellDue = time.Time{}
			case !tellAt.After(now):
				// Owed now, whatever a declaration's again
				// time had set tellDue to: tell this round.
				tellDue = now
			case tellDue.IsZero():
				if tellAt.After(now) {
					tellDue = tellAt
				} else {
					// Already owed: tell it in this round. Waiting
					// a tick only bought another wake to say the
					// same thing; earlier, never later.
					tellDue = now
				}
			}
			// tellNow is the one place owed reports go out, so
			// lastTell is stamped on every Tell, whichever
			// branch of the round reaches it: a Tell that left
			// lastTell stale would leave owedDue true in
			// wakeIdle and wake this loop on every drain.
			tellNow := func() {
				l.ReportSync()
				c.lastTell.Store(time.Now().UnixNano())
				for _, w := range l.Tell() {
					_, _ = tun.Write(w)
				}
				tellDue = time.Time{}
			}
			doProbe := probeOK && !now.Before(probeAt)
			doTell := tellOK && !tellDue.IsZero() && !now.Before(tellDue)
			if measures {
				doProbe, doTell = true, true
			}
			// While a trial is being measured (FastProbing) this
			// loop comes round every pathTick for the probes, and
			// owed is near always lit under a download (ReportNow
			// owes every path with news; only the steady path's
			// report rides an outgoing datagram), so an unthrottled
			// Tell sent a report datagram a path some sixty times
			// a second -- the peer asked for one every ReportEvery.
			// Probes keep their schedule; the Tell round is held to
			// ReportEvery, urgent declarations excepted, and the
			// reports still ride outgoing datagrams meanwhile.
			tellHeld := false
			if doTell && !measures && !l.TellUrgent() && fastProbing {
				if at := time.Unix(0, c.lastTell.Load()).Add(link.ReportEvery); now.Before(at) {
					doTell, tellHeld, tellDue = false, true, at
				}
			}
			if doProbe {
				for _, w := range l.PathProbes() {
					_, _ = tun.Write(w)
				}
			}
			if doTell {
				// Every path with news reports in this round, so
				// their next reports fall due together: at their
				// own phases of the 250 ms interval, five paths
				// woke this loop some twenty times a second to
				// send one report each (ack 196 in ten seconds of
				// small traffic on a phone).
				tellNow()
			}
			if doProbe || doTell {
				// Measures keep the official tick: park one pathTick
				// instead of spinning. The same floor applies when a
				// due probe made no progress and still reads due.
				// Otherwise fall through and reckon what is due next
				// from what just went, in this same turn: continuing
				// round the loop to do it doubled ackLoop's wakeups
				// (measured ~200 a second for ~100 probes a second).
				stillDue := measures
				if !stillDue {
					if at, ok := l.NextProbe(); ok && !now.Before(at) {
						stillDue = true
					}
				}
				if stillDue {
					next = now.Add(pathTick)
				} else {
					probeAt, probeOK = l.NextProbe()
					tellAt, tellOK = l.NextTell()
					switch {
					case !tellOK:
						tellDue = time.Time{}
					case tellAt.After(now):
						if tellDue.IsZero() {
							tellDue = tellAt
						}
					default:
						if tellHeld {
							// Held to the ReportEvery round
							// above: tellDue already names it.
							break
						}
						// Owed since this round's Tell (or
						// beside its probes): tell it now,
						// through tellNow so lastTell is
						// stamped here too. If a debt still
						// stands after it, floor the next
						// round at a tick instead of spinning.
						tellNow()
						if at, ok := l.NextTell(); ok {
							if at.After(now) {
								tellDue = at
							} else {
								tellDue = now.Add(pathTick)
							}
						}
					}
				}
			}
			if l.Silent() && (silenced != l || now.Sub(silencedAt) >= time.Second) {
				select {
				case c.silence <- l:
				default:
				}
				silenced, silencedAt = l, now
			}
			if l.Multipath() {
				if nextLog.IsZero() {
					nextLog = now.Add(pathLogEvery)
				} else if !now.Before(nextLog) {
					if line := describePaths(l.Paths()); line != lastPaths {
						lastPaths = line
						c.cfg.logf("paths (* carries traffic): %s", line)
					}
					nextLog = now.Add(pathLogEvery)
				}
			}
			consider := func(at time.Time, ok bool) {
				if ok && at.After(now) && (next.IsZero() || at.Before(next)) {
					next = at
				}
			}
			consider(probeAt, probeOK)
			consider(tellDue, !tellDue.IsZero())
			consider(nextLog, l.Multipath())
			if silenced == l {
				consider(silencedAt.Add(time.Second), true)
			}
			if measures {
				next = now.Add(pathTick)
			}
		}
		// Park cap: while no trial is on the probeNew schedule,
		// wake at least every ReportEvery, whether or not the peer
		// asked for reports. That cap is the guarantee behind
		// wakeIdle's coalescing: probe/report work that fell due
		// while parked is met within ReportEvery, never left
		// waiting on a far deadline.
		if tun != nil && l != nil && !measures && !fastProbing {
			if capAt := now.Add(link.ReportEvery); next.IsZero() || next.After(capAt) {
				next = capAt
			}
		}
		// Park until the next work falls due, or activity makes some.
		// Parked only past pathTick: within it the timer comes first and
		// activity need not wake the loop at all.
		parked := next.IsZero() || next.Sub(now) > pathTick
		if parked {
			c.ackParked.Store(true)
			// Activity that raced the parking: seen here, or it wakes
			// the select below. Never neither.
			c.mu.Lock()
			cur := c.link
			c.mu.Unlock()
			if cur != l {
				c.ackParked.Store(false)
				idleCounters.AckRechecks.Add(1)
				if rechecks++; rechecks > 2 {
					rechecks = 0
					next = now.Add(pathTick)
					goto parkAck
				}
				continue
			}
			if l != nil {
				if at, ok := l.NextProbe(); ok && (next.IsZero() || at.Before(next)) {
					c.ackParked.Store(false)
					idleCounters.AckRechecks.Add(1)
					if rechecks++; rechecks > 2 {
						rechecks = 0
						next = now.Add(pathTick)
						goto parkAck
					}
					continue
				}
				if at, ok := l.NextTell(); ok && tellDue.IsZero() && !at.After(now) {
					c.ackParked.Store(false)
					idleCounters.AckRechecks.Add(1)
					if rechecks++; rechecks > 2 {
						rechecks = 0
						next = now.Add(pathTick)
						goto parkAck
					}
					continue
				}
				if l.Silent() && (silenced != l || time.Since(silencedAt) >= time.Second) {
					c.ackParked.Store(false)
					idleCounters.AckRechecks.Add(1)
					if rechecks++; rechecks > 2 {
						rechecks = 0
						next = now.Add(pathTick)
						goto parkAck
					}
					continue
				}
			}
		}
	parkAck:
		rechecks = 0
		idleCounters.AckParks.Add(1)
		if next.IsZero() {
			t.Stop()
		} else {
			// Floor: a deadline already past with the work just done
			// could not progress; retry at the official tick, not
			// a tenth of it. Activity wakes sooner by channel.
			t.Reset(max(next.Sub(time.Now()), pathTick))
		}
		select {
		case <-ctx.Done():
			c.ackParked.Store(false)
			return
		case <-t.C:
		case <-c.ackWake:
		}
		c.ackParked.Store(false)
	}
}

// Paths is how each path of the current session stands, as this end sees its
// own sending on it. One entry on a session with one path.
func (c *Client) Paths() []link.PathStat {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	if l == nil {
		return nil
	}
	return l.Paths()
}

// pathLogEvery is how often an end with several paths says how they stand, when
// that has changed.
const pathLogEvery = 10 * time.Second

// describePaths is one line on a session's paths: which carry the traffic, and
// the loss and round trip measured on each.
func describePaths(paths []link.PathStat) string {
	var b strings.Builder
	for i, p := range paths {
		if i > 0 {
			b.WriteString(" | ")
		}
		fmt.Fprintf(&b, "%d", p.ID)
		if p.Active {
			b.WriteString("*")
		}
		switch {
		case p.Dead:
			b.WriteString(" dead")
		case !p.Known || p.MinRTT < 10*time.Millisecond || p.MinRTT > 5*time.Second:
			// Loss may be known before any RTT report lands, after the
			// last sample went stale across a freeze, or the only sample
			// is a sub-10ms freeze artifact: that is "measuring", never
			// a 0ms (or <1ms) round trip.
			b.WriteString(" measuring")
		default:
			fmt.Fprintf(&b, " %.1f%% %dms", 100*p.Loss, p.MinRTT.Milliseconds())
		}
	}
	return b.String()
}

// Stats is a snapshot of the client's measured path quality.
type Stats struct {
	MinRTT    time.Duration
	LastRTT   time.Duration
	BtlBw     float64 // bytes/sec
	Loss      float64 // 0..1, the inbound wire loss (stream packets included); the FEC figure until the wire one is measured
	LossKnown bool    // the wire-loss estimate rests on enough packets; Loss is a fallback figure until then
	Window    sizing.Window
	MaxWire   int    // current max wire payload (reduced if PMTU discovery found fragmentation)
	Delivered uint64 // handed up: application datagrams and stream packets
	Recovered uint64 // of those, rebuilt without a retransmission: FEC reconstructions and stream tail-repair rebuilds (loss masked)
	// The stream connection's own counters, zero while there is none:
	// packets handed to its send path, every kind (data, repairs,
	// reports, probes), packets it found lost on the way out (and sent
	// again), packets it rebuilt from the peer's tail repairs, and the
	// share of its packets lost lately, as its sender-side fate sharing
	// measures it. Like Delivered, they are the current connection's: a
	// rotation restarts them.
	StreamSent                 uint64
	StreamLost, StreamRebuilt  uint64
	FecDelivered, FecRecovered uint64 // FEC-generation datagrams only (streams bypass FEC)
	// The downlink account: every application data packet classified
	// once, the stream connection's frames and datagrams plus the
	// link's FEC and plain datagrams. DlExpected == DlDirect +
	// DlRecovered + DlMissing at every instant; expected is entered
	// only as a packet is classified direct, recovered (FEC or tail
	// reconstruction, or a retransmission filling a known hole), or
	// missing (a stream hole past its grace or open at reset/close, or
	// an FEC source short at its generation's finalize). Like
	// Delivered, the counts are the current link/connection's: a
	// rotation restarts them and the reader windows over the restart.
	DlExpected, DlDirect, DlRecovered, DlMissing uint64
	FecLoss                                      float64 // FEC source loss estimate (datagrams only)
	StreamLoss                                   float64
	// The application's bytes that have gone into the tunnel and come out of it
	// since the client started, across every session it has had.
	BytesUp, BytesDown uint64
	Secured            bool // the session is under its post-quantum keys
}

// Stats returns the current measured path quality (zero until ACKs arrive).
func (c *Client) Stats() Stats {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	streamSent, streamLost, streamRebuilt, streamLoss, sDlDirect, sDlRecovered, sDlMissing := c.streamCounters()
	if l == nil {
		return Stats{StreamSent: streamSent, BytesUp: c.up.Load(), BytesDown: c.down.Load()}
	}
	delivered, recovered := l.Delivery()
	fecDelivered, fecRecovered := l.FecDelivery()
	recovered += streamRebuilt
	lDlDirect, lDlRecovered, lDlMissing := l.Downlink()
	dlDirect := sDlDirect + lDlDirect
	dlRecovered := sDlRecovered + lDlRecovered
	dlMissing := sDlMissing + lDlMissing
	loss, known := l.RecvLoss()
	if !known {
		// No wire sample yet: the stream layer's sender-side loss if it
		// has one, else the FEC figure, such as it is.
		if loss = streamLoss; loss <= 0 {
			loss = l.Loss()
		}
	}
	p := l.Params()
	return Stats{
		MinRTT:        l.MinRTT(),
		LastRTT:       l.LastRTT(),
		BtlBw:         l.BtlBw(),
		Loss:          loss,
		LossKnown:     known,
		Window:        p.Win,
		MaxWire:       p.MaxWire,
		Delivered:     delivered,
		Recovered:     recovered,
		StreamSent:    streamSent,
		StreamLost:    streamLost,
		StreamRebuilt: streamRebuilt,
		StreamLoss:    streamLoss,
		FecDelivered:  fecDelivered,
		FecRecovered:  fecRecovered,
		DlExpected:    dlDirect + dlRecovered + dlMissing,
		DlDirect:      dlDirect,
		DlRecovered:   dlRecovered,
		DlMissing:     dlMissing,
		FecLoss:       l.Loss(),
		BytesUp:       c.up.Load(),
		BytesDown:     c.down.Load(),
		Secured:       l.Secured(),
	}
}

// fecLoops runs the client's FEC flush timer (emit repairs for partial
// generations) and loss-feedback timer (tell the server how much redundancy to
// use for the server->client path). It follows link/tun across re-handshakes.
//
// The flush used to tick every flush interval whether or not a generation
// was open: forty wakeups a second on an idle phone to flush nothing, scan
// for NACKs nobody owed and check a calm nobody had earned. Now the timer
// is armed by the first packet of a generation and fires one flush
// interval later, as the tick would have closed it; a NACK is scanned for
// when one falls due (link.NextNack); a new session is greeted and a calm
// found stirred on the activity that made them so, not up to a tick
// later. With nothing pending, nothing short and nobody to greet, the
// loop parks until activity or the adapt report. No interval changes:
// the first packet is not delayed, and its generation is closed one
// flush interval after it, never an idle-stretched one.
func (c *Client) fecLoops(ctx context.Context) {
	flush := time.NewTimer(0)
	if !flush.Stop() {
		<-flush.C
	}
	defer flush.Stop()
	adapt := time.NewTimer(jittered(c.cfg.FEC.adaptInterval())) // drawn each time: a report every two seconds to the millisecond is a beat
	defer adapt.Stop()
	var reported fecReported
	var fecLog fecAdaptLog
	var rest calm
	var announced *link.Link // the link whose peer has heard what we ask of it, and that we answer NACKs
	var asked fecAsk         // what was last asked, and of whom
	var flushDue, nackDue time.Time
	rechecks := 0
	ask := func(l *link.Link, tun wireConn) {
		w, r, loss, symbols, k := c.cfg.FEC.ask(l, &rest)
		tellTo(tun, w)
		if r < 0 {
			return // nothing counted, nothing asked: what was asked before stands
		}
		asked = fecAsk{l: l, of: c.currentServer().String(), rest: r == 0, wide: rest.level == calmWide, r: r, loss: loss}
		fecLog.report(c.cfg, l, "client", loss, symbols, k, r)
	}
	// greet tells a new session's peer at once what is asked of it: before
	// anything else is said on the session, at whichever wake finds it.
	greet := func(l *link.Link, tun wireConn) {
		if l == announced {
			return
		}
		announced = l
		if asked.l != nil && asked.of == c.currentServer().String() {
			// A session in place of one to the same server (a hop, a way out
			// that moved): the path is the one that was counted, and what was
			// asked on it is asked again, not the least until this session
			// has been counted too. The next report waits a whole interval
			// for something to count.
			tellTo(tun, asked.again(l, c.cfg.FEC.minR()))
			asked.l = l
			adapt.Reset(jittered(c.cfg.FEC.adaptInterval()))
			return
		}
		rest, asked = calm{}, fecAsk{} // another server is another path
		if c.cfg.FEC.HARQ {
			tellTo(tun, l.EncodeFecKeep(c.cfg.FEC.minR(), false))
		}
	}
	for {
		idleCounters.FecWakes.Add(1)
		now := time.Now()
		c.mu.Lock()
		l, tun := c.link, c.tun
		c.mu.Unlock()
		var next time.Time
		if l != nil && tun != nil {
			greet(l, tun)
			if c.cfg.FEC.stirred(l, &rest) { // the rest is over: repairs again, now
				ask(l, tun)
			}
			if !flushDue.IsZero() && !now.Before(flushDue) {
				flushDue = time.Time{}
				for _, w := range l.Flush() {
					if _, err := tun.Write(w); err != nil {
						break
					}
				}
			}
			nackScanned := false
			if at, ok := l.NextNack(); ok && !now.Before(at) {
				nackScanned = true
				nackDue = time.Time{}
				for _, w := range l.NackScan() {
					if _, err := tun.Write(w); err != nil {
						break
					}
				}
			}
			if l.FECPending() {
				if flushDue.IsZero() {
					flushDue = now.Add(c.cfg.FEC.flushInterval())
				}
			} else {
				flushDue = time.Time{} // sealed full, or nothing open: no flush owed
			}
			if at, ok := l.NextNack(); ok {
				nackDue = at
				if nackScanned && !nackDue.After(now) {
					// Scan made no progress; recheck after one flush
					// interval instead of spinning on a past deadline.
					nackDue = now.Add(c.cfg.FEC.flushInterval())
				}
			} else {
				nackDue = time.Time{}
			}
			consider := func(at time.Time) {
				if !at.IsZero() && (next.IsZero() || at.Before(next)) {
					next = at
				}
			}
			consider(flushDue)
			consider(nackDue)
			if rest.judging {
				consider(rest.due)
			}
		} else {
			flushDue, nackDue = time.Time{}, time.Time{}
		}
		// Parked only past a flush interval, as ackLoop parks past its
		// tick: within it the timer comes first.
		parked := next.IsZero() || next.Sub(now) > c.cfg.FEC.flushInterval()
		if parked {
			c.fecParked.Store(true)
			c.mu.Lock()
			cur := c.link
			c.mu.Unlock()
			if cur != l || (l != nil && announced != l) ||
				(l != nil && l.FECPending() && flushDue.IsZero()) {
				c.fecParked.Store(false)
				idleCounters.FecRechecks.Add(1)
				if rechecks++; rechecks > 2 {
					rechecks = 0
					next = now.Add(c.cfg.FEC.flushInterval())
					goto parkFec
				}
				continue
			}
			if l != nil {
				if at, ok := l.NextNack(); ok && (next.IsZero() || at.Before(next)) {
					c.fecParked.Store(false)
					idleCounters.FecRechecks.Add(1)
					if rechecks++; rechecks > 2 {
						rechecks = 0
						next = now.Add(c.cfg.FEC.flushInterval())
						goto parkFec
					}
					continue
				}
			}
		}
	parkFec:
		rechecks = 0
		idleCounters.FecParks.Add(1)
		if next.IsZero() {
			c.fecParkUntil.Store(0)
			flush.Stop()
		} else {
			c.fecParkUntil.Store(next.UnixNano())
			// Floor as in ackLoop: a past deadline (calm judging, a
			// nack already scanned) retries at the flush interval,
			// not a tenth of it. Activity wakes sooner by channel.
			flush.Reset(max(next.Sub(time.Now()), c.cfg.FEC.flushInterval()))
		}
		select {
		case <-ctx.Done():
			c.fecParked.Store(false)
			return
		case <-flush.C:
		case <-c.fecWake:
		case <-adapt.C:
			adapt.Reset(jittered(c.cfg.FEC.adaptInterval()))
			c.mu.Lock()
			l, tun := c.link, c.tun
			c.mu.Unlock()
			if l != nil && tun != nil {
				greet(l, tun)
				if reported.due(l) {
					ask(l, tun)
				}
			}
		}
		c.fecParked.Store(false)
		c.fecParkUntil.Store(0)
	}
}

// CurrentWindow reports the window the client is currently shaping its egress
// to (inactive until calibration finds one, unless seeded via Config.Win).
func (c *Client) CurrentWindow() sizing.Window {
	c.mu.Lock()
	l := c.link
	c.mu.Unlock()
	if l == nil {
		return sizing.Window{}
	}
	return l.Params().Win
}

// sendProbeReq transmits a PROBEREQ over the current tunnel (used by the calibrator).
func (c *Client) sendProbeReq(gen uint32, specs []frame.ProbeSpec) error {
	c.mu.Lock()
	l, tun := c.link, c.tun
	c.mu.Unlock()
	if l == nil || tun == nil {
		return errors.New("relay: tunnel not ready")
	}
	wire, err := l.EncodeProbeReq(gen, specs)
	if err != nil {
		return err
	}
	_, err = tun.Write(wire)
	return err
}

// applyCalibration is the calibrator's result hook: shape our own egress and
// tell the server to shape the (filtered) return path.
func (c *Client) applyCalibration(win sizing.Window, maxWire int) {
	curFakeTCP := c.currentWireFakeTCP()
	c.mu.Lock()
	c.haveCalib, c.calWin, c.calMaxW = true, win, maxWire
	c.calFakeTCP = curFakeTCP
	l, tun := c.link, c.tun
	c.mu.Unlock()
	if l == nil {
		return
	}
	if err := l.SetWindow(win, maxWire); err != nil {
		c.cfg.logf("self-shape rejected: %v", err)
	}
	if tun != nil {
		tellTo(tun, l.EncodeShapeCfg(win, maxWire))
	}
	c.cfg.logf("calibrated: shaping wire [%d,%d] (IP total [%d,%d]) mtu %d",
		win.Lo, win.Hi, win.Lo+28, win.Hi+28, maxWire)
}

// handshakeTimeout is how long a dial waits for a handshake to be answered, and
// handshakeRetry how long after its first handshake-init it sends another; each
// later one waits twice as long as the one before.
var (
	handshakeTimeout = 5 * time.Second
	handshakeRetry   = 250 * time.Millisecond
)

// handshakeOver makes the handshake on a wire, and returns the session and the
// round trip of the init that was answered.
//
// A handshake is two datagrams, and on the paths this is built for either is
// lost about one time in seven. So the init is not sent once and waited on: a
// new one goes after a quarter of a second, then after half, and so on, until
// one is answered or the timeout runs out. Each is a fresh handshake with its
// own ephemeral key -- a server takes the same init only once -- and an answer
// to any of them is taken, so a late answer to an early init is not wasted.
func handshakeOver(tun wireConn, cfg Config) (*crypto.Session, time.Duration, error) {
	type attempt struct {
		init *crypto.Initiator
		sent time.Time
	}
	var tries []attempt
	end := time.Now().Add(handshakeTimeout)
	wait := handshakeRetry
	buf := make([]byte, 2048)
	for {
		init, err := cfg.newInitiator()
		if err != nil {
			return nil, 0, err
		}
		hello, err := init.Hello()
		if err != nil {
			return nil, 0, err
		}
		now := time.Now()
		if _, err := tun.Write(hello); err != nil {
			return nil, 0, err
		}
		tries = append(tries, attempt{init, now})
		next := now.Add(wait)
		wait *= 2
		if next.After(end) {
			next = end
		}
		for {
			_ = tun.SetReadDeadline(next)
			n, err := tun.Read(buf)
			if err != nil {
				if isTimeout(err) && time.Now().Before(end) {
					break // send another
				}
				return nil, 0, err
			}
			for k := len(tries) - 1; k >= 0; k-- {
				sess, err := tries[k].init.Finish(buf[:n])
				if err == nil {
					return sess, time.Since(tries[k].sent), nil
				}
				// Not this init's answer, or not an answer at all: try the others, and
				// keep waiting. Anything else is an answer that says no.
				if !errors.Is(err, crypto.ErrAuth) && !errors.Is(err, crypto.ErrShort) {
					return nil, 0, err
				}
			}
		}
	}
}

// dialUDP opens a client's socket to its server, through Control if there is
// one.
func (c Config) dialUDP(addr *net.UDPAddr) (*net.UDPConn, error) {
	if c.Control == nil {
		return net.DialUDP("udp", nil, addr)
	}
	d := net.Dialer{Control: c.Control}
	conn, err := d.Dial("udp", addr.String())
	if err != nil {
		return nil, err
	}
	return conn.(*net.UDPConn), nil
}

// wayOut is the local address this machine would send to server from now: a
// socket made the way the wire's are, asked where it is, and closed. Nothing
// is sent.
func (c Config) wayOut(server *net.UDPAddr) (net.IP, error) {
	if c.wayOutOf != nil {
		return c.wayOutOf(server)
	}
	conn, err := c.dialUDP(server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP, nil
}

// dialHandshake dials addr and completes the initiator side of the handshake,
// returning the connected socket and an established, cfg-shaped link. obf, when
// non-nil, is the caller-owned obfuscator to reuse so an autotuned shaping mode
// survives a reconnect; pass nil to derive a fresh one from cfg.
func dialHandshake(addr *net.UDPAddr, cfg Config, obf *obfs.Obfuscator) (wireConn, *link.Link, error) {
	var wc wireConn
	if cfg.carry != nil {
		cc, derr := cfg.carry.dial() // a channel of the chain that carries the session
		if derr != nil {
			return nil, nil, derr
		}
		wc = cc
	} else if cfg.Transport == "faketcp" {
		fc, derr := dialFakeTCPWire(addr, 5*time.Second, cfg.synISN(time.Now())) // the wire under TCP headers
		if derr != nil {
			return nil, nil, derr
		}
		wc = fc
	} else {
		udp, derr := cfg.dialUDP(addr)
		if derr != nil {
			return nil, nil, derr
		}
		setUDPBuffers(udp) // high-BDP paths need a big socket buffer or bursts drop (inner TCP reads loss)
		wc = udp
	}
	cfg = cfg.linkConfig()
	var tun wireConn
	var sess *crypto.Session
	var rtt time.Duration
	var err error
	if cfg.lookSegments() {
		// Under TCP headers the look's handshake is a TLS one, in segments.
		sess, rtt, err = handshakeSegments(wc, cfg)
		tun = wrapWire(wc, cfg, obf)
	} else if cfg.lookQUIC() {
		// The handshake is a flight of its own on the bare socket; what wraps the
		// session's packets comes after it.
		sess, rtt, err = handshakeQUIC(wc, cfg)
		tun = wrapWire(wc, cfg, obf)
	} else {
		tun = wrapWire(wc, cfg, obf) // adds the obfuscation layer when Config.Obfs is set
		sess, rtt, err = handshakeOver(tun, cfg)
	}
	if err != nil {
		tun.Close()
		return nil, nil, err
	}
	l, err := link.New(sess, cfg.Win, cfg.MaxWire, cfg.Policy)
	if err != nil {
		tun.Close()
		return nil, nil, err
	}
	l.JudgeOn(cfg.judgeOn)
	// Before anything else crosses: the keys that do not rest on X25519 alone.
	answered := time.Now()
	err = upgradeLink(pqIO{
		read:     tun.Read,
		write:    func(b []byte) error { _, err := tun.Write(b); return err },
		deadline: tun.SetReadDeadline,
	}, l, rtt)
	if err != nil {
		tun.Close()
		return nil, nil, err
	}
	switch {
	case cfg.lookQUIC(), cfg.lookSegments():
		cfg.logf("session %d: handshake %v, post-quantum keys with it", l.ID(), rtt.Round(time.Millisecond))
	case sess.Upgraded():
		took := time.Since(answered)
		cfg.logf("session %d: handshake round trip %v, post-quantum keys %v after it",
			l.ID(), rtt.Round(time.Millisecond), took.Round(time.Millisecond))
		// A second round trip. The first packet of a flow may be held on its
		// way, by a neighbour not yet resolved or a router making the flow's
		// state, and the first round trip then says nothing of the path.
		rtt = min(rtt, took)
	}
	l.SetHandshakeRTT(rtt) // what the first timers go by
	if cfg.FEC.Enabled {
		l.EnableFEC(cfg.FEC.maxGen(), cfg.FEC.minR())
		if cfg.FEC.HARQ {
			l.EnableHARQ(link.HARQConfig{})
		}
	}
	if ov := cfg.wireOverhead(false); ov > 0 {
		l.EnableObfs(ov)
	}
	// Reports of what this end sends, whether or not it measures by them:
	// what tells it that the server hears it at all (link.Silent).
	l.WantReports(cfg.ackEvery())
	_ = tun.SetReadDeadline(time.Time{})
	if n := cfg.paths(); n > 1 {
		// The session is made; the other paths are sockets of their own to the same
		// server, which learns each from the first packet it authenticates on it.
		var raws []wireConn
		for i := 1; i < n; i++ {
			udp, derr := cfg.dialUDP(addr)
			if derr != nil {
				for _, w := range raws {
					w.Close()
				}
				tun.Close()
				return nil, nil, derr
			}
			setUDPBuffers(udp)
			raws = append(raws, udp)
		}
		if cfg.lookQUIC() {
			// Under the look each further path opens with a handshake, as the
			// connection it looks like would: a flow that began with data would
			// not be one. All at once, and for no longer than it takes to send a
			// flight twice; a path whose handshake has not come by then carries
			// the session all the same.
			within := 2*rtt + lookResend
			failed := make([]error, len(raws))
			var wg sync.WaitGroup
			for i, w := range raws {
				wg.Add(1)
				go func(i int, w wireConn) {
					defer wg.Done()
					_, _, failed[i] = lookHandshake(w, cfg, &crypto.PathJoin{SID: l.ID(), Path: uint8(i + 1)}, within)
					_ = w.SetReadDeadline(time.Time{})
				}(i, w)
			}
			wg.Wait()
			if n := len(raws) - countNil(failed); n > 0 {
				cfg.logf("session %d: %d of its %d further paths began without their handshake being answered in %v", l.ID(), n, len(raws), within)
			}
		}
		var more []wireConn
		for _, w := range raws {
			more = append(more, wrapWire(w, cfg, obf))
		}
		tun = newMultiWire(tun, more)
		l.OpenPaths(n)
	} else if cfg.Transport != "faketcp" && !cfg.lookSegments() && cfg.carry == nil {
		// One wire, as itself; and a place for the paths a client may come to
		// add (explore).
		tun = newMultiWire(tun, nil)
	}
	return tun, l, nil
}

func (c *Client) handshake() error {
	c.mu.Lock()
	idx := c.serverIdx
	c.mu.Unlock()
	d := c.dialServer(idx)
	if d.err != nil {
		return d.err
	}
	c.install(d)
	return nil
}

// firstSession asks the server the client is set to for a session, and the
// next while none answers. SwitchTo may make it meanwhile, with the server that
// was chosen: nothing is waited for then, and what answers later goes unused.
func (c *Client) firstSession(ctx context.Context) error {
	made := make(chan struct{}) // closed by install
	c.mu.Lock()
	c.made = made
	c.mu.Unlock()
	got := make(chan dialed, 1)
	drop := func() {
		if d := <-got; d.err == nil {
			_ = d.tun.Close()
		}
	}
	take := func(d dialed) error {
		c.hsMu.Lock() // SwitchTo's, while it is at it
		defer c.hsMu.Unlock()
		select {
		case <-made:
			got <- d
			drop()
			return nil
		default:
		}
		if d.err != nil {
			c.cfg.logf("handshake: %v (retrying)", d.err)
			c.rotateServer() // try the next server (no-op with one)
			return d.err
		}
		c.install(d)
		return nil
	}
	for backoff := 200 * time.Millisecond; ; {
		go func(idx int) { got <- c.dialServer(idx) }(c.ActiveServer())
		select {
		case <-ctx.Done():
			go drop()
			return ctx.Err()
		case <-made:
			go drop()
			return nil
		case d := <-got:
			if take(d) == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-made:
			return nil
		case <-time.After(backoff):
			if backoff < 3*time.Second {
				backoff *= 2
			}
		}
	}
}

// dialed is a handshake made with server idx: a session, not yet the client's.
type dialed struct {
	idx     int
	addr    *net.UDPAddr
	fakeTCP bool
	tun     wireConn
	link    *link.Link
	took    time.Duration // from the first handshake-init to the session's keys
	err     error
}

// dialServer makes a handshake with server idx, on the port and transport it is
// to be reached by.
func (c *Client) dialServer(idx int) dialed {
	server := c.servers[idx]
	cfg := c.cfg
	d := dialed{idx: idx, fakeTCP: c.currentWireFakeTCP()}
	if d.fakeTCP { // explicit fake-TCP, or transport=auto chose fake-TCP for this (re)handshake
		cfg.Transport = "faketcp"
	} else if cfg.Transport == "auto" {
		cfg.Transport = "udp"
	}
	d.addr = c.dialAddr(server)
	start := time.Now()
	d.tun, d.link, d.err = dialHandshake(d.addr, cfg, c.obf)
	d.took = time.Since(start)
	if d.err != nil {
		if next := c.dialFailed(server, d.addr); next != 0 {
			now := time.Now()
			c.mu.Lock()
			suppressed := c.noAnswerSuppressed
			logIt := suppressed == 0 || now.Sub(c.noAnswerLoggedAt) >= 10*time.Second
			if logIt {
				c.noAnswerSuppressed = 0
				c.noAnswerLoggedAt = now
			} else {
				c.noAnswerSuppressed++
			}
			c.mu.Unlock()
			if logIt && suppressed > 0 {
				c.cfg.logf("no answer on port %d: the next handshake goes to port %d (期间抑制 %d 条同类日志)", d.addr.Port, next, suppressed)
			} else if logIt {
				c.cfg.logf("no answer on port %d: the next handshake goes to port %d", d.addr.Port, next)
			}
		}
	} else {
		c.mu.Lock()
		c.noAnswerSuppressed = 0
		c.mu.Unlock()
	}
	return d
}

// install makes d the client's session; the one it replaces drains
// (make-before-break).
func (c *Client) install(d dialed) {
	server, addr, curFakeTCP, tun, l := c.servers[d.idx], d.addr, d.fakeTCP, d.tun, d.link
	now := time.Now()
	c.mu.Lock()
	c.serverIdx = d.idx
	if c.madeIn == nil {
		c.madeIn = make(map[int]time.Duration)
	}
	c.madeIn[d.idx] = d.took
	c.began = uint16(addr.Port)
	old, oldLink := c.tun, c.link
	sameServer := c.sessionOf == server.String()
	c.sessionOf = server.String()
	c.tun, c.link, c.lastHS = tun, l, now
	c.silenceBackoff, c.silenceRetryAt, c.silenceSuppressed = 0, time.Time{}, 0
	c.peerHARQState.Store(0) // new session: log its FEC declaration HARQ announcement afresh
	if c.made != nil {
		close(c.made)
		c.made = nil
	}
	haveCalib, calWin, calMaxW, calFakeTCP := c.haveCalib, c.calWin, c.calMaxW, c.calFakeTCP
	c.mu.Unlock()
	if old != nil && oldLink != nil && sameServer {
		l.InheritFEC(oldLink) // what the server asked of the old session holds for this one: see fecLoops
		l.InheritRate(oldLink)
	}
	if f := c.cfg.OnSession; f != nil {
		streams := l.Has(crypto.CapStream)
		if now := fmt.Sprint(server, streams); now != c.told {
			c.told = now
			name := server.String()
			if c.cfg.carry != nil {
				name = "the chain's end"
			}
			f(name, streams)
		}
	}
	if len(c.cfg.Inner) > 0 {
		l.SayAddrs(c.cfg.Inner) // goes with the keepalive below, or by itself
	}
	if old == nil {
		for _, w := range l.Tell() {
			_, _ = tun.Write(w)
		}
	}
	if old != nil {
		// A server goes on sending on the old session until it hears this
		// one, and a client with nothing to send says so with a keepalive; to
		// the same server the keepalive says, with proof, which session this
		// one takes the place of (Server.inPlaceOf). drainOld says it again
		// if that was lost.
		_, _ = tun.Write(c.arrival(l, oldLink, sameServer))
		// pumpWire may sit in a read of the old wire for up to its read
		// deadline (a second) while the new wire's datagrams wait unread: end
		// that read now, and let drainOld take the old wire over.
		_ = old.SetReadDeadline(time.Now())
		// Make-before-break: the new session is already serving, so instead of
		// slamming the old wire shut (and losing whatever replies were still in
		// flight on it), keep draining it to the app for a short grace period,
		// then close. For a same-exit re-handshake the egress IP is unchanged, so
		// this makes the switch genuinely lossless.
		go c.drainOld(old, oldLink)
	}
	if haveCalib { // restore shaping immediately on the fresh session
		calW := calibratedMaxWire(calMaxW, calFakeTCP, curFakeTCP)
		if err := l.SetWindow(calWin, calW); err != nil {
			c.cfg.logf("replay shape: %v", err)
		}
		tellTo(tun, l.EncodeShapeCfg(calWin, calW))
	}
	c.cfg.logf("tunnel up, session %d -> %v", l.ID(), addr)
	if ip, err := c.cfg.wayOut(server); err == nil {
		c.mu.Lock()
		c.wayOut = ip
		c.mu.Unlock()
	}
	c.streamsAfterHandshake()
	c.wakeIdle() // a new session to greet, and its paths to keep measured
}

// arrival is the keepalive a client sends on l when it has moved there from
// old.
func (c *Client) arrival(l, old *link.Link, sameServer bool) []byte {
	if old == nil || !sameServer {
		return l.Keepalive()
	}
	return l.KeepaliveInPlaceOf(old)
}

// drainOld keeps a just-replaced wire/link alive for a short grace period after a
// (re)handshake, delivering any in-flight replies still arriving on the old
// session (including FEC-reconstructed ones) before closing it. The old link is
// no longer referenced by the client, so only this goroutine touches it.
func (c *Client) drainOld(w wireConn, l *link.Link) {
	const grace = 2 * time.Second
	// pumpWire may be inside a read of this old wire that began before
	// handshake swapped c.tun/c.link: Link.Decode has one receiver, so that
	// read is waited out. It ends at once (handshake moved its deadline to
	// now), and no other begins: pumpWire takes its wire and says what it
	// reads in one step, under c.mu, and the wire it takes from here on is the
	// new one. This waits for that one read and not, as a lock held across
	// pumpWire's reads did, for whatever next arrives on the new wire: what
	// the server still sends on the old one meanwhile would wait unread and
	// then reach the application behind what was sent after it.
	for {
		c.mu.Lock()
		busy := c.reading == l
		c.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(200 * time.Microsecond)
	}
	// The last generation sent on the old session is closed here: the flush
	// that would have closed it goes to the current session only. Its repairs
	// go out now, and the peer's requests for more are answered below.
	for _, r := range l.Flush() {
		_, _ = w.Write(r)
	}
	deadline := time.Now().Add(grace)
	buf := make([]byte, maxDatagram)
	var said time.Time
	// The word that the new session took this one's place went out when the
	// session was made. Nothing answers it, and it may be lost: it is said
	// twice more whatever comes, and again below for as long as the server
	// shows, by sending here, that it has not heard.
	again := []time.Time{time.Now().Add(150 * time.Millisecond), time.Now().Add(600 * time.Millisecond)}
	arrived := func() {
		said = time.Now()
		c.mu.Lock()
		tun, cur := c.tun, c.link
		c.mu.Unlock()
		if tun != nil && cur != nil && cur != l {
			_, _ = tun.Write(c.arrival(cur, l, true))
		}
	}
	for time.Now().Before(deadline) {
		if len(again) > 0 && time.Now().After(again[0]) {
			again = again[1:]
			arrived()
		}
		_ = w.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, err := w.Read(buf)
		if err != nil {
			if isTimeout(err) {
				continue
			}
			break
		}
		evs, err := l.Decode(buf[:n])
		if err != nil {
			continue
		}
		for _, ev := range evs {
			switch ev.Type {
			case link.EventData:
				_ = c.handUp(ev.Data)
				// Data on the old session still: the server has not heard the
				// new one. The keepalive that said so was lost, or is on its way.
				if time.Since(said) > 100*time.Millisecond {
					arrived()
				}
			case link.EventNack:
				for _, r := range l.AnswerNack(ev.Nacks) {
					_, _ = w.Write(r)
				}
			case link.EventStream:
				c.onStream(ev, time.Now())
			}
		}
	}
	w.Close()
}

// reconnect re-handshakes. It is serialized and skips if a handshake landed
// very recently, so that two that find the wire gone do not both connect.
func (c *Client) reconnect() {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	c.mu.Lock()
	fresh := time.Since(c.lastHS) < 1500*time.Millisecond
	c.mu.Unlock()
	if fresh {
		return
	}
	if err := c.handshake(); err != nil {
		c.cfg.logf("reconnect: %v", err)
	}
}

// failoverLoop tells the server again what it has not acknowledged, and
// answers a session found silent (answerSilence).
func (c *Client) failoverLoop(ctx context.Context) {
	if len(c.servers) == 0 {
		return
	}
	t := time.NewTimer(nextSecond())
	defer t.Stop()
	var lastTickWall int64 // unix nanoseconds, wall clock
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			idleCounters.FailoverLooks.Add(1)
			t.Reset(nextSecond())
			// A tick gap far past the 1s period means the process was
			// frozen (Doze/screen off; nothing ran, nothing woke it).
			// On resume, probe the stream data plane at once instead of
			// letting the first app discover a zombie connection: the
			// control plane can look healthy (paths RTT, FEC, ACKs)
			// while no stream byte comes down. The gap is measured on
			// the wall clock: the monotonic clock pauses while the
			// device is suspended, so a monotonic gap would read ~1s
			// after a whole night asleep. A wall-clock step (NTP) can
			// false-trigger one check; past streamIdle it rotates the
			// token first, and only a failed fresh-token probe asks
			// the app to rebuild the core.
			nowWall := time.Now().UnixNano()
			if lastTickWall != 0 && shouldProbeAfterGap(time.Unix(0, lastTickWall), time.Unix(0, nowWall)) {
				rotateFirst := rotateFirstAfterGap(time.Unix(0, lastTickWall), time.Unix(0, nowWall))
				go c.probeStreams(fmt.Sprintf("休眠间隔%s后唤醒", time.Duration(nowWall-lastTickWall).Round(time.Second)), rotateFirst)
			}
			lastTickWall = nowWall
			// Periodic stream-watchdog scan: a stuck long
			// connection generates no stream event of its own.
			c.scanStreamWatch()
			c.mu.Lock()
			told, tl := c.tun, c.link
			c.mu.Unlock()
			if told != nil && tl != nil {
				// What the server has not yet said it has goes again here,
				// whether or not anything else comes round (ackLoop).
				for _, w := range tl.Tell() {
					_, _ = told.Write(w)
				}
			}
		case l := <-c.silence:
			// Every way to the server has left what was put to it unanswered
			// more times than chance would, less than once in a million
			// (link.Silent): the server no longer hears this session, or this
			// end no longer hears it -- it was started again, let the session
			// go, or the way is gone. Nothing but a new session brings back
			// what others send this client. With several servers, one that
			// carried traffic goes to the next; an idle client leaves the
			// server it was set to to no other.
			c.mu.Lock()
			cur, idx, tx := c.link, c.serverIdx, c.lastTX
			c.mu.Unlock()
			if l != cur || !l.Silent() {
				continue // a session already left, or that answered while the last silence was answered
			}
			asked, active := 0, false
			for _, st := range l.Paths() {
				asked = max(asked, st.Asked)
				active = active || !tx.IsZero() && time.Since(tx) < st.Unanswered // the application sent into the silence
			}
			next := -1
			if len(c.servers) > 1 && active {
				next = (idx + 1) % len(c.servers)
			}
			now := time.Now()
			c.mu.Lock()
			if now.Before(c.silenceRetryAt) {
				c.silenceSuppressed++
				c.mu.Unlock()
				continue // backing off: no network, redialling only spins
			}
			suppressed := c.silenceSuppressed
			c.silenceSuppressed = 0
			c.mu.Unlock()
			if suppressed > 0 {
				c.cfg.logf("path %v silent: %d questions unanswered on every path, reconnecting (退避期间抑制 %d 次重复触发)", c.servers[idx], asked, suppressed)
			} else {
				c.cfg.logf("path %v silent: %d questions unanswered on every path, reconnecting", c.servers[idx], asked)
			}
			if !c.answerSilence(l, next) {
				c.mu.Lock()
				if c.silenceBackoff < time.Second {
					c.silenceBackoff = time.Second
				} else if c.silenceBackoff < 8*time.Second {
					c.silenceBackoff *= 2
				}
				backoff := c.silenceBackoff
				c.silenceRetryAt = time.Now().Add(backoff)
				c.mu.Unlock()
				c.cfg.logf("silent 重连无应答, 退避 %s 后重试 (网络恢复立即清退避)", backoff)
			}
		}
	}
}

// answerSilence asks the server of a session found silent for a new one,
// and server next as well (-1: none). The new session is taken only if the
// silent one has not answered meanwhile, and next's only if the silent
// server has not made one in as long as it took the last time, and an
// answer's time more: a line that carried nothing for a moment answers them
// all when it carries again, and the session that has the path measured,
// and the server whose exit the application's connections go out by, are
// kept.
func (c *Client) answerSilence(l *link.Link, next int) bool {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	c.mu.Lock()
	fresh := time.Since(c.lastHS) < 1500*time.Millisecond
	cur, idx, tun := c.link, c.serverIdx, c.tun
	took := c.madeIn[idx]
	c.mu.Unlock()
	if fresh || cur != l {
		return true // not a failure: someone else already answered it
	}
	by := time.Now().Add(took + l.AnswerTime()) // when the silent server's answer is no longer waited for
	got := make(chan dialed, 2)
	pending := 1
	go func() { got <- c.dialServer(idx) }()
	if next >= 0 {
		pending++
		go func() { got <- c.dialServer(next) }()
	}
	var mine, theirs *dialed
	var grace <-chan time.Time
	var take *dialed
	for take == nil && pending > 0 {
		select {
		case d := <-got:
			pending--
			if d.idx == idx {
				mine = &d
			} else {
				theirs = &d
			}
		case <-grace:
			take = theirs
			continue
		}
		switch {
		case mine != nil && mine.err == nil:
			take = mine
		case theirs != nil && theirs.err == nil && mine != nil:
			take = theirs // this server did not answer at all
		case theirs != nil && theirs.err == nil && grace == nil:
			grace = time.After(time.Until(by))
		}
	}
	if pending > 0 {
		go func(n int) { // what answers later goes unused
			for ; n > 0; n-- {
				if d := <-got; d.err == nil {
					d.tun.Close()
				}
			}
		}(pending)
	}
	for _, d := range []*dialed{mine, theirs} {
		if d != nil && d != take && d.err == nil {
			d.tun.Close()
		}
	}
	if take == nil {
		return false // nothing answered: caller backs off before asking again
	}
	if c.answeredAgain(l, tun) {
		take.tun.Close()
		c.cfg.logf("path %v answered again: the session goes on", c.servers[idx])
		return true
	}
	if take.idx != idx {
		c.cfg.logf("failing over to %v: it answered and %v did not", c.servers[take.idx], c.servers[idx])
	}
	c.install(*take)
	return true
}

// answeredAgain reports whether the silent session l answers once a new one
// shows the way carries again: asked on every path, it has an answer's time.
func (c *Client) answeredAgain(l *link.Link, tun wireConn) bool {
	if !l.Silent() {
		return true
	}
	for _, q := range l.Ask() {
		_, _ = tun.Write(q)
	}
	for end := time.Now().Add(l.AnswerTime()); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if !l.Silent() {
			return true
		}
	}
	return false
}

// autoTransportLoop is transport=auto: it steps the autoWire machine once a
// tick with what the session has delivered, and carries out what it says.
// (For fake-TCP to be had the server must listen for it too: a dual UDP and
// fake-TCP exit.)
func (c *Client) autoTransportLoop(ctx context.Context) {
	aw := newAutoWire()
	t := time.NewTicker(autoEvery)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			took := now.Sub(last)
			last = now
			c.mu.Lock()
			l := c.link
			c.mu.Unlock()
			// What the application was brought and what it gave: what a wire
			// is for, whatever it lost and repaired on the way. (What it gave
			// is not what arrived; an application gives what it sees arrive.)
			in := autoIn{bytes: c.down.Load() + c.up.Load(), took: took, probeUp: c.probeOK.Load()}
			if l != nil {
				in.silent = l.Silent()
				for _, p := range l.Paths() {
					if p.Active {
						in.rtt = max(in.rtt, p.SRTT)
						in.lossy = in.lossy || p.InKnown && p.LossIn > 0 || p.Known && p.Loss > 0
					}
				}
			}
			c.autoTransportStep(aw, in, func() { go c.probeFakeTCP() }, c.switchWire)
		}
	}
}

// autoTransportStep steps the transport=auto machine and carries out what it
// decides; startProbe and switchWire do the work on the wires.
func (c *Client) autoTransportStep(aw *autoWire, in autoIn, startProbe func(), switchWire func(fake bool) bool) {
	name := map[bool]string{false: "UDP", true: "fake-TCP"}
	was, phase := aw.fake, aw.phase
	act := aw.step(in)
	switch act {
	case actStartProbe:
		c.cfg.logf("transport auto: UDP loses, or answers nothing (%v): seeing whether fake-TCP gets through", in.silent)
		c.probeOK.Store(false)
		startProbe()
	case actStopProbe:
		c.probeOK.Store(false)
	case actToFakeTCP, actToUDP:
		c.probeOK.Store(false)
		switch {
		case phase == autoTrial && aw.phase == autoConfirm:
			c.cfg.logf("transport auto: %s delivered more than %s had: back on %s for a moment, to see it deliver less again", name[was], name[!was], name[!was])
		case phase == autoTrial:
			c.cfg.logf("transport auto: %s delivered no more than %s: back on %s", name[was], name[!was], name[!was])
		case phase == autoConfirm:
			c.cfg.notef("transport auto: %s delivers more than %s: the session goes on it", name[!was], name[was])
		case aw.phase == autoTrial:
			c.cfg.logf("transport auto: on %s for a while, to see what it delivers", name[!was])
		default:
			c.cfg.notef("transport auto: %s answers nothing: the session goes on %s", name[was], name[!was])
		}
		if !switchWire(act == actToFakeTCP) {
			aw.switchFailed()
		}
	case actNone:
		if phase == autoConfirm && aw.phase == autoSteady {
			c.cfg.logf("transport auto: %s delivers as much now as %s did: it was the traffic, and the session stays on %s", name[was], name[!was], name[was])
		}
	}
}

// switchWire has the session made again on fake-TCP, or on UDP, and says
// whether it was: where it was not, the wire is as it was.
func (c *Client) switchWire(fake bool) bool {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	return c.trySwitchWire(fake, c.handshake)
}

func (c *Client) trySwitchWire(fake bool, handshake func() error) bool {
	if c.useFakeTCP.Swap(fake) == fake {
		return true
	}
	if err := handshake(); err != nil {
		c.useFakeTCP.Store(!fake)
		c.cfg.logf("transport auto: the session could not be made on the other wire, and stays: %v", err)
		return false
	}
	return true
}

// probeFakeTCP attempts a fake-TCP handshake to the current server and flags the
// auto loop on success; the probe is torn down immediately (it only tests whether
// the path passes TCP). A no-op result on platforms without fake-TCP support.
func (c *Client) probeFakeTCP() {
	cfg := c.cfg
	cfg.Transport = "faketcp" // what the switch will dial with, token and all
	wc, err := dialFakeTCP(c.currentServer(), 3*time.Second, cfg.synISN(time.Now()))
	if err != nil {
		return
	}
	c.probeOK.Store(true)
	_ = wc.Close()
}

// pumpLocal relays application packets (from a local UDP socket or a TUN device)
// out over the tunnel.
func (c *Client) pumpLocal(ctx context.Context) {
	pacer := cc.NewPacer(0)
	bare, _ := c.app.(barePort) // an application that says what is to go bare (carry.go)
	for {
		if ctx.Err() != nil {
			return
		}
		var cl classed
		var err error
		if bare != nil {
			cl, err = bare.nextOut()
		} else {
			cl.b, err = c.app.ReadPacket()
		}
		if err != nil {
			if err == errUpTimeout {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if ctx.Err() != nil {
			return
		}
		c.up.Add(uint64(len(cl.b)))
		c.mu.Lock()
		c.lastTX = time.Now()
		l, tun := c.link, c.tun
		c.mu.Unlock()
		gated := 0
		if c.cfg.CC {
			// Before it is sealed (sendUp).
			l.Offer(time.Now())
			gated = len(cl.b)
			drop := pacer.Pace(l.PacingRate(), gated, maxPaceWait)
			if pacer.Held() {
				l.Held(time.Now())
			}
			if drop {
				continue // shed: over the paced rate
			}
		}
		var wires [][]byte
		if cl.bare {
			if w, ok := encodeBare(l, cl); ok {
				wires = [][]byte{w}
			} else {
				cl.b = cl.datagram() // this hop takes none bare: behind its channel, as a datagram
			}
		}
		if wires == nil {
			if wires, err = l.Encode(cl.b); err != nil {
				c.cfg.logf("encode: %v", err)
				continue
			}
		}
		for _, w := range wires {
			gated -= len(w)
		}
		if c.cfg.CC && gated < 0 {
			pacer.Spend(-gated)
		}
		for _, w := range wires {
			if _, err := tun.Write(w); err != nil {
				c.cfg.logf("tunnel write: %v", err)
				if ctx.Err() != nil {
					return
				}
				c.reconnect()
				break
			}
		}
		c.wakeIdle() // a generation may be open, a report owed: arm the timers
	}
}

// pumpWire relays tunnel datagrams back to the local application. When Reorder
// is set it resequences the inner DATA stream (by the per-link send order) so
// path reordering doesn't make the inner TCP false-retransmit; in-order arrivals
// pass through immediately, and a real gap is skipped after ReorderHold.
func (c *Client) pumpWire(ctx context.Context) {
	buf := make([]byte, maxDatagram)
	var room [1]link.Event
	var streamEvs []link.Event // stream packets of one drain, handed over together
	var pending []*[]byte      // their wire buffers, released after the hand-over
	var rb *reorder.Buffer
	var rbLink uint32
	if c.cfg.Reorder || c.cfg.paths() > 1 { // packets that took different paths arrive out of order
		rb = reorder.New(0, c.cfg.reorderDepth(), c.cfg.reorderHold()) // tsubasa numbers each link's DATA from 0
		rb.AcceptLate(lateWindow)
	}
	deliver := func(p []byte) {
		if err := c.handUp(p); err != nil {
			c.cfg.logf("app write: %v", err)
		}
	}
	// The read looks up when the reorder buffer gives up the packet it waits
	// for, and once a second otherwise. Its deadline is set when that time
	// changes, on a wire it was not set on, and every 64th read: not for
	// every datagram, which was a clock read and a timer moved for each.
	var (
		armedOn wireConn
		armed   time.Time // the buffer's deadline the read's was set for; zero: a second from then
		left    int       // reads until it is set again
	)
	done := func() {
		c.mu.Lock()
		c.reading = nil
		c.mu.Unlock()
	}
	defer done()
	for {
		// The wire and link are taken, and said to be read from, in one step,
		// which says that this loop is out of the ones before: drainOld takes
		// a replaced link over only then. Link.Decode deliberately has one
		// receiver.
		c.mu.Lock()
		tun, l := c.tun, c.link
		c.reading = l
		c.mu.Unlock()
		if rb != nil && l != nil && l.ID() != rbLink {
			rb.Reset() // session changed: the peer's sequence space restarts at 0
			rbLink = l.ID()
		}
		var due time.Time
		if rb != nil {
			due = rb.Deadline()
			if !due.IsZero() && !time.Now().Before(due) {
				rb.Release(time.Now(), deliver)
				due = rb.Deadline()
			}
		}
		if left == 0 || tun != armedOn || !due.Equal(armed) {
			if ctx.Err() != nil {
				return
			}
			at := due
			if at.IsZero() {
				at = time.Now().Add(nextSecond()) // the shared phase: one wakeup a second, not one each
			}
			_ = tun.SetReadDeadline(at)
			armedOn, armed, left = tun, due, 64
			c.mu.Lock()
			replaced := c.tun != tun
			c.mu.Unlock()
			if replaced {
				// Between taking the wire and setting its deadline: the deadline
				// handshake set to end this read has just been overwritten.
				done()
				continue
			}
		}
		left--
		// The datagram in its own buffer where the wire can hand it
		// over (multiWire), and no copy into buf is made. DecodeInto
		// reads a stream packet where it lies in pkt, so the buffer
		// goes back only once the events are dealt with, below.
		var pkt []byte
		var release *[]byte
		var err error
		if ow, ok := tun.(interface {
			readOwned() ([]byte, *[]byte, error)
		}); ok {
			pkt, release, err = ow.readOwned()
		} else {
			var n int
			n, err = tun.Read(buf)
			pkt = buf[:n]
		}
		now := time.Now()
		if err != nil {
			done()
			left = 0 // the deadline has passed, or the wire is gone
			if isTimeout(err) {
				idleCounters.PumpWireTout.Add(1)
				if rb != nil {
					rb.Release(now, deliver)
				}
				continue
			}
			if ctx.Err() != nil {
				return
			}
			c.cfg.logf("tunnel read: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
			c.reconnect()
			continue
		}
		// Process this datagram, then any already queued behind it: a burst
		// that has arrived is drained without a timer, deadline lookup, or
		// wakeIdle per packet. Nothing waits to accumulate a batch.
		// Stream packets in the burst are handed to the stream
		// connection together at the end of the drain (flushStream):
		// one inbox lock and one wake for the batch, so its loop
		// turns once over all of it instead of waking mid-batch.
		// Their wire buffers are released only after that hand-over.
		streamEvs = streamEvs[:0]
		pending = pending[:0]
		reads := uint64(1)
		process := func(pkt []byte, now time.Time) {
			evs, err := l.DecodeInto(room[:], pkt, now)
			if l.Due() {
				c.askedOnce.Do(func() { close(c.asked) })
			}
			if err != nil {
				if errors.Is(err, crypto.ErrAuth) || errors.Is(err, crypto.ErrWrongSession) {
					c.strays.note(c.cfg, "tunnel", now)
				}
				return
			}
			for _, ev := range evs {
				switch ev.Type {
				case link.EventData:
					if rb != nil {
						rb.Push(ev.Seq, ev.Data, now, deliver)
						rb.Release(now, deliver) // a packet given up while others kept arriving
					} else if err := c.handUp(ev.Data); err != nil {
						c.cfg.logf("app write: %v", err)
					}
				case link.EventAnswer:
					tellTo(tun, l.TellOn(ev.Path))
				case link.EventProbe:
					if c.cal != nil {
						c.cal.OnProbe(ev.Gen, ev.ProbeSize)
					}
				case link.EventProbeReq:
					c.respondProbeReq(tun, l, ev.Gen, ev.Specs)
				case link.EventShapeCfg:
					if err := l.SetWindow(ev.Win, ev.MaxWire); err != nil {
						c.cfg.logf("shapecfg rejected: %v", err)
					}
				case link.EventPorts:
					c.exp.heard(l, ev.Ports)
					c.learnPorts(c.currentServer(), ev.Ports)
				case link.EventFecCfg:
					l.SetRedundancy(ev.Redundancy) // server's loss feedback for our egress
					l.SetEgressLoss(ev.LossPPM)
					// One line when the server's HARQ announcement first arrives
					// (and if it ever changes), so a HARQ counter stuck at zero
					// can be told apart from a server that never offered HARQ.
					state := int32(1)
					if ev.PeerHARQ {
						state = 2
					}
					if c.peerHARQState.Swap(state) != state {
						if ev.PeerHARQ {
							c.cfg.logf("fec: peerHARQ=true 服务端支持 HARQ 后补偿 (FECCFG 已宣布, 会应答 NACK)")
						} else {
							c.cfg.logf("fec: peerHARQ=false 服务端未宣布 HARQ 后补偿 (FECCFG 无 HARQ 标志, 本端不会发 NACK)")
						}
					}
				case link.EventNack:
					for _, w := range l.AnswerNack(ev.Nacks) {
						if _, err := tun.Write(w); err != nil {
							break
						}
					}
				case link.EventHops:
					c.setHops(ev.Hops)
				case link.EventStream:
					if _, bare := c.app.(barePort); bare {
						c.onStream(ev, now)
					} else {
						streamEvs = append(streamEvs, ev)
					}
				}
			}
		}
		for batch := 0; ; batch++ {
			process(pkt, now)
			if release != nil {
				if len(streamEvs) > 0 {
					pending = append(pending, release)
				} else {
					multiReadPool.Put(release) // events dealt with; a stream packet lay in pkt until now
				}
				release = nil
			}
			if batch >= 63 {
				break
			}
			mw, ok := tun.(*multiWire)
			if !ok {
				break
			}
			bp, rel, ok := mw.tryReadOwned()
			if !ok {
				break
			}
			reads++
			pkt, release, now = bp, rel, time.Now()
		}
		if len(streamEvs) > 0 {
			c.flushStream(streamEvs, now)
		}
		for _, rel := range pending {
			multiReadPool.Put(rel)
		}
		// The monitor counter in one add a drain, not one a packet.
		idleCounters.PumpWireReads.Add(reads)
		c.wakeIdle() // a report may be owed, a generation short: arm the timers
	}
}

// setHops takes what the relay this client is of said of the hops beyond it.
// Its own hop onward, which it calls hop 0, is one past this client's own.
func (c *Client) setHops(hops []link.HopStatus) {
	tbl := make(map[int]link.HopStatus, len(hops))
	for _, hs := range hops {
		hs.Hop++
		tbl[hs.Hop] = hs
	}
	c.mu.Lock()
	c.hops = tbl
	c.mu.Unlock()
}

// Hops returns the per-hop chain picture, ordered from the client outward. Hop 0
// is the client's own segment (measured directly); hops >= 1 are the segments
// beyond, as the relay this client is of last said them. Each call asks it
// again, so what one call returns is what the call before it asked for: a
// chain is looked at for as long as somebody looks, and no longer.
func (c *Client) Hops() []link.HopStatus {
	if c.chain != nil {
		return c.chain.Hops() // the hops are the chain's: the session inside sees one path, end to end
	}
	c.mu.Lock()
	l := c.link
	tbl := make(map[int]link.HopStatus, len(c.hops))
	maxHop := 0
	for k, v := range c.hops {
		tbl[k] = v
		if k > maxHop {
			maxHop = k
		}
	}
	c.mu.Unlock()
	if l != nil && l.PeerAnnounced(crypto.CapHops) && l.AskHops() {
		c.askedOnce.Do(func() { close(c.asked) }) // the question goes behind what next goes, or by itself (ackLoop)
		c.wakeIdle()
	}

	var out []link.HopStatus
	if l != nil && l.MinRTT() > 0 {
		own := l.SegmentStatus()
		own.Hop = 0
		out = append(out, own)
	}
	for h := 1; h <= maxHop; h++ {
		if hs, ok := tbl[h]; ok {
			out = append(out, hs)
		}
	}
	return out
}

// respondProbeReq answers a peer's calibration request by emitting sized probes
// back over the tunnel (symmetric: lets the server calibrate client->server too).
func (c *Client) respondProbeReq(tun wireConn, l *link.Link, gen uint32, specs []frame.ProbeSpec) {
	if tun == nil {
		return
	}
	for _, size := range probeSizes(specs) {
		wire, err := l.EncodeProbe(gen, size)
		if err != nil {
			continue
		}
		if _, err := tun.Write(wire); err != nil {
			return
		}
	}
}

func (c *Client) keepaliveLoop(ctx context.Context) {
	t := time.NewTimer(jittered(c.keepalive)) // a drawn beat, not a fixed one
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			t.Reset(jittered(c.keepalive))
			c.mu.Lock()
			tun, l := c.tun, c.link
			c.mu.Unlock()
			if tun != nil && l != nil {
				idleCounters.Keepalives.Add(1)
				_, _ = tun.Write(l.Keepalive()) // a question: unanswered, the link asks again (PathProbes)
				c.wakeIdle()
			}
		}
	}
}

// wayOutConfirm decides when a changed way out is believed. One look from
// another address is not: networks trading places while they settle showed a
// new address for a single look and then the old one again, and each look
// made a new session. The same new address on two consecutive looks is. A
// look back at the session's own address cancels a candidate, as does a look
// at a third address (which becomes the candidate). A session already silent
// does not wait for confirmation: its way is gone whatever the address says,
// and the new session is the recovery.
type wayOutConfirm struct {
	candidate net.IP // the new address seen once, awaiting a second look
}

// step records one look: was is the address the session was made from, now
// the address a socket to the server would leave from, silent whether the
// session is already found silent. It reports whether to make a new session
// now. A look that could not be taken at all is the caller's to pass as
// now == nil, which breaks the run of consecutive looks.
func (w *wayOutConfirm) step(was, now net.IP, silent bool) bool {
	if now == nil || was == nil || now.Equal(was) {
		w.candidate = nil
		return false
	}
	if silent {
		w.candidate = nil
		return true
	}
	if w.candidate != nil && now.Equal(w.candidate) {
		w.candidate = nil
		return true
	}
	w.candidate = append(net.IP(nil), now...)
	return false
}

// watchWayOut makes a new session when this machine's way to the server
// leaves from another address: the network it was on is gone, or another has
// become the way out. The sockets of the session are bound to the address they
// were made on, and what they send goes nowhere from then; found out only by
// the silence, that was five seconds of nothing and then the handshake. The
// server needs nothing new: it is a reconnection, and streams go on across
// it. (An address that changes on the far side of a translator the server
// follows by itself, packet by packet.)
func (c *Client) watchWayOut(ctx context.Context) {
	if len(c.servers) == 0 {
		return
	}
	t := time.NewTimer(nextSecond())
	defer t.Stop()
	var confirm wayOutConfirm
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			idleCounters.WayOutLooks.Add(1)
			t.Reset(nextSecond())
			c.mu.Lock()
			was, l := c.wayOut, c.link
			c.mu.Unlock()
			now, err := c.cfg.wayOut(c.currentServer())
			if err != nil {
				confirm.step(was, nil, false) // no way out at all just now: the run of looks breaks
				continue
			}
			if !confirm.step(was, now, l != nil && l.Silent()) {
				continue // the same way out, or a new one seen only once so far
			}
			c.cfg.logf("the way to %v left from %v and leaves from %v now: a new session", c.currentServer(), was, now)
			c.mu.Lock()
			c.silenceBackoff, c.silenceRetryAt, c.silenceSuppressed = 0, time.Time{}, 0
			c.mu.Unlock()
			c.reconnect()
		}
	}
}

// hopLoop leaves the session for a new one every Config.Hop or so, at drawn
// intervals. A session that has carried nothing since it was made stays: a
// new one would be a handshake on the wire for nothing.
func (c *Client) hopLoop(ctx context.Context) {
	t := time.NewTimer(jittered(c.cfg.Hop))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			t.Reset(jittered(c.cfg.Hop))
			c.mu.Lock()
			used := c.lastTX.After(c.lastHS)
			c.mu.Unlock()
			if used {
				c.reconnect()
			}
		}
	}
}

// countNil is how many of errs are nil.
func countNil(errs []error) int {
	n := 0
	for _, err := range errs {
		if err == nil {
			n++
		}
	}
	return n
}
