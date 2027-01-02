// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"context"
	"crypto/tls"
	"log"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/ferry"
	"github.com/AFK-in-RL/tsubasa/netstack"
	"github.com/AFK-in-RL/yamabiko/internal/approute"
	"github.com/AFK-in-RL/yamabiko/internal/flows"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// An address that the names desk has given to nobody. Its program has it from somebody else, a browser's own
// encrypted DNS or the system's, who may be wrong about it, and the desk does not know what it is for. The program says
// that first. So it begins where its program wants it, and beside that the desk looks for the name: an address that it
// finds too is the site's. One where nobody answers is not, and the connection goes to where the desk finds the name, with
// all that was said: its program has heard nothing yet, and notices nothing.
//
// One that answers may be somebody else's all the same. Only the site has a certificate with its name, so it is asked
// for that. The name alone would not do: a server may well be one that borrows another site's, and has that show its
// certificate for it.

// hearsay is what is known of such addresses.
type hearsay struct {
	desk    *names.Desk
	apps    *appsRouter
	outside netstack.Dialer                // what goes beside the tunnel
	asks    atomic.Pointer[netip.AddrPort] // the resolver that a program is to ask
	run     context.Context
	told    sync.Once // the log

	mu    sync.Mutex
	right map[claim]time.Time // these are the sites', until then
	wrong map[claim]time.Time // sites of which somebody has given a wrong one (anywhere): they go by the desk, until then
	looks map[claim]*look     // the scoreboard of what is looked at
	lied  time.Time           // when the last of those was
	took  time.Duration       // the longest that an address took to answer lately
}

// claim is that a site is at an address.
type claim struct {
	name string
	at   netip.AddrPort
}

// anywhere is that it is at any that is strange.
func (c claim) anywhere() claim {
	return claim{c.name, netip.AddrPortFrom(netip.Addr{}, c.at.Port())}
}

// look is how that is found out.
type look struct {
	claim
	open   func() (net.Conn, error) // connects to the address; nil: that has no certificate to show
	heard  chan error               // what its program has heard there first: nil, or why nothing
	done   chan struct{}
	byName bool // once done is closed: it does not hold
}

const (
	heardFor  = time.Hour        // how long what was found of a site holds
	doubtFor  = 24 * time.Hour   // and that somebody here gives wrong addresses
	farAway   = time.Second      // the farthest server there is has answered by then
	showsIn   = 10 * time.Second // and one that is slow has shown its certificate, for the next connection
	maxClaims = 4096
	maxLooks  = 128 // at once; what is more goes where its program wants it
)

func newHearsay(run context.Context, desk *names.Desk, apps *appsRouter, outside netstack.Dialer) *hearsay {
	return &hearsay{desk: desk, apps: apps, outside: outside, run: run, right: map[claim]time.Time{}, wrong: map[claim]time.Time{}, looks: map[claim]*look{}}
}

// goBy has it ask whom programs are to ask, or, where the system's resolvers are left alone, whom the probes do.
func (h *hearsay) goBy(d *conf.Doc) error {
	nc, err := parseNamesConfig(d)
	if err != nil {
		return err
	}
	h.asks.Store(nil)
	for _, a := range append(dnsOrNone(d), resolverAddrs(nc.Probe)...) {
		if a.Is4() {
			at := netip.AddrPortFrom(a, 53)
			h.asks.Store(&at)
			break
		}
	}
	return nil
}

// strange says whether nobody was given a here.
func (h *hearsay) strange(a netip.Addr) bool {
	return h != nil && !a.IsPrivate() && !h.desk.Told(a)
}

func (h *hearsay) seek(name string) names.Stand {
	at := h.asks.Load()
	if at == nil {
		return names.Answered(name, nil)
	}
	return h.desk.Seek(name, *at)
}

// look has it found out whether c holds. twice says that what its program says does no harm if it is said twice: if not, it
// goes by what is known already.
func (h *hearsay) look(c claim, open func() (net.Conn, error), twice bool) *look {
	h.mu.Lock()
	defer h.mu.Unlock()
	if l := h.looks[c]; l != nil && twice {
		return l
	}
	l, now := &look{claim: c, open: open, heard: make(chan error, 1), done: make(chan struct{})}, time.Now()
	right, wrong := h.right[c].After(now), h.wrong[c.anywhere()].After(now)
	if right || wrong || !twice || len(h.looks) >= maxLooks {
		l.byName = wrong && !right
		close(l.done)
		return l
	}
	h.looks[c] = l
	go h.find(l)
	return l
}

func (h *hearsay) find(l *look) {
	ctx, cancel := context.WithTimeout(h.run, showsIn)
	defer cancel()
	defer h.settle(l, false)
	found, shown := make(chan []netip.Addr, 1), make(chan shows, 1)
	go func() { found <- h.seek(l.name).Addrs(ctx) }()
	ask := sync.OnceFunc(func() { go func() { shown <- certificateAt(ctx, l.open, l.name) }() })
	patience := farAway
	if l.open != nil && h.lies() {
		ask() // at once, for its answer is kept back until this is known
		patience = h.patience()
	}
	late := time.After(patience)
	var addrs []netip.Addr
	var is shows
	answers, silent := false, false
	for {
		select {
		case addrs = <-found:
			if len(addrs) == 0 {
				return // nobody knows better
			}
		case err := <-l.heard: // of several that its program has opened there one that is answered is enough
			answers = answers || err == nil
			silent = !answers
		case <-late:
			silent = !answers
		case is = <-shown:
		}
		switch {
		case slices.Contains(addrs, l.at.Addr()), is == itsOwn, answers && (l.open == nil || is == noneThere):
			h.holds(l) // the last of these answers its program, and nobody else: that is meant, too
			return
		case len(addrs) == 0:
		case silent || is == anothers:
			if h.settle(l, true); l.open == nil {
				return
			} else if is != notYet {
				h.tell(l)
				return
			}
			ask() // it may be slow, and right
		case answers:
			ask()
		}
	}
}

// settle says once what became of l: with byName that it does not hold.
func (h *hearsay) settle(l *look, byName bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.looks[l.claim] != l {
		return
	}
	delete(h.looks, l.claim)
	if l.byName = byName; byName {
		h.wrong[l.anywhere()] = room(h.wrong).Add(heardFor)
		if l.open != nil {
			h.lied = time.Now()
		}
	}
	close(l.done)
}

// holds notes that l does.
func (h *hearsay) holds(l *look) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.right[l.claim] = room(h.right).Add(heardFor)
	if l.byName { // it was slow, and no more
		delete(h.wrong, l.anywhere())
		h.lied = time.Time{}
	}
}

// tell has it be known that l does not hold: its address has not shown the site's certificate.
func (h *hearsay) tell(l *look) {
	if h.run.Err() != nil {
		return
	}
	h.told.Do(func() {
		log.Printf("yamabiko: %s is not at %s, as a program here was told: this machine has names from somebody else than yamabiko too, such as an encrypted DNS of the system's or of a browser's. What goes to a wrong address goes to where yamabiko finds the name", l.name, l.at.Addr())
	})
	h.desk.Wrong(l.name, l.at.Addr())
}

// lies says whether an address was wrong lately.
func (h *hearsay) lies() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return time.Since(h.lied) < doubtFor
}

func (h *hearsay) answered(in time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.took = max(in, h.took*7/8)
}

// patience is how long an address has to answer where one was wrong lately: twice as long as others took, and not as long as
// the farthest server needs, for a site is not to wait that for each where nobody is.
func (h *hearsay) patience() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.took == 0 {
		return farAway
	}
	return min(2*h.took, farAway)
}

// room makes some in m, if it is full, and is now.
func room(m map[claim]time.Time) time.Time {
	now := time.Now()
	if len(m) >= maxClaims {
		maps.DeleteFunc(m, func(_ claim, until time.Time) bool { return !until.After(now) })
	}
	if len(m) >= maxClaims {
		clear(m)
	}
	return now
}

// shows is what an address has to show to who asks it for a site's certificate.
type shows int

const (
	notYet    shows = iota
	noneThere       // or not for everybody
	itsOwn
	anothers // or that it has none for that site
)

// certificateAt is whose certificate there is at what open connects to. What it is worth is for the program to say, which looks
// at it as ever; one that somebody has made himself is known to whoever connects to him.
func certificateAt(ctx context.Context, open func() (net.Conn, error), name string) (is shows) {
	c, err := open()
	if err != nil {
		return noneThere
	}
	defer c.Close()
	m := &monitor{Conn: c}
	_ = tls.Client(m, &tls.Config{ServerName: name, InsecureSkipVerify: true, MinVersion: tls.VersionTLS10, CipherSuites: everySuite,
		NextProtos: []string{"h2", "http/1.1"}, VerifyConnection: func(s tls.ConnectionState) error {
			is = anothers
			if leaf := s.PeerCertificates[0]; leaf.VerifyHostname(name) == nil || bytes.Equal(leaf.RawIssuer, leaf.RawSubject) {
				is = itsOwn
			}
			return nil
		}}).HandshakeContext(ctx)
	if is != notYet {
		return is
	}
	if m.heard && ctx.Err() == nil {
		return anothers
	}
	return noneThere
}

// everySuite is for the oldest server that a browser still talks to.
var everySuite = func() (ids []uint16) {
	for _, s := range slices.Concat(tls.CipherSuites(), tls.InsecureCipherSuites()) {
		ids = append(ids, s.ID)
	}
	return ids
}()

// monitor notes whether anything has come.
type monitor struct {
	net.Conn
	heard bool
}

func (m *monitor) Read(p []byte) (int, error) {
	n, err := m.Conn.Read(p)
	m.heard = m.heard || n > 0
	return n, err
}

// visit is a connection to an address that is strange, for what is begun there.
type visit struct {
	r       *streamRouter
	network string
	k       flowKey
	by      any           // the client that it began by, or outside{}
	seen    *flows.Flow   // as the connections page has it
	known   chan struct{} // closed once it is known whether it goes elsewhere

	name string       // that its program has said
	said time.Time    // and when
	way  approute.Way // the rules' for that
	goes bool         // and that is another than it began by
	l    *look        // nil: nothing is looked at
}

// toASite opens k, which goes to an address that is strange, as its program wants it, and has it begin again if the name that
// is said first is somewhere else, or goes another way by the rules.
func (r *streamRouter) toASite(ctx context.Context, network string, k flowKey) (net.Conn, error) {
	seen, _ := ctx.Value(booked{}).(*flows.Flow)
	c, err := r.opens(seen, k, k.Dst)
	if err != nil {
		return nil, err
	}
	return r.visits(&visit{network: network, k: k, by: r.openerAt(seen, k, k.Dst.Addr()), seen: seen}, c), nil
}

// visits is c, by which v began.
func (r *streamRouter) visits(v *visit, c net.Conn) net.Conn {
	v.r, v.known = r, make(chan struct{})
	b := newBegun(c, v.again)
	b.known, b.other, b.at = v.known, v.elsewhere, v
	return b
}

// outside is what goes beside the tunnel goes by.
type outside struct{}

// clientOf is what w is by: what is blocked is by none (blockedLane).
func (r *streamRouter) clientOf(w approute.Way) any {
	if w.To == approute.Direct {
		return outside{}
	}
	return r.openerBy(laneOfWay(w))
}

// strangers has a dialer for what goes direct ask what goes to an address that is strange for its name as well: a rule about that may
// have it go another way, or nowhere.
type strangers struct {
	netstack.Dialer
	apps *appsRouter
}

func (d strangers) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := d.Dialer.DialContext(ctx, network, addr)
	at, perr := netip.ParseAddrPort(addr)
	if r := d.apps.streams.Load(); err == nil && perr == nil && network[0] == 't' && r != nil && r.heard.strange(at.Addr()) {
		return r.beside(ctx, network, flowKey{Src: netstack.Source(ctx), Dst: at}, c), nil
	}
	return c, err
}

// beside is c, which k, to an address that is strange, has begun by beside the tunnel.
func (r *streamRouter) beside(ctx context.Context, network string, k flowKey, c net.Conn) net.Conn {
	seen, _ := ctx.Value(booked{}).(*flows.Flow)
	return r.visits(&visit{network: network, k: k, by: outside{}, seen: seen}, &ahead{Conn: c})
}

// ahead is a socket of which a Read of nothing waits until something has come, or it is over, as of a stream (begun): it takes what
// there is, and has that for the next.
type ahead struct {
	net.Conn
	looked bool
	kept   []byte
	err    error
}

func (c *ahead) Read(p []byte) (int, error) {
	if len(p) == 0 {
		if !c.looked {
			b := make([]byte, 4<<10)
			n, err := c.Conn.Read(b)
			c.looked, c.kept, c.err = true, b[:n], err
		}
		if len(c.kept) > 0 {
			return 0, nil
		}
		return 0, c.err
	}
	if len(c.kept) > 0 {
		n := copy(p, c.kept)
		c.kept = c.kept[n:]
		return n, nil
	}
	if c.err != nil {
		return 0, c.err
	}
	return c.Conn.Read(p)
}

// WaitRead is ferry.Waiter's.
func (c *ahead) WaitRead() bool { return len(c.kept) > 0 || c.err != nil || ferry.Wait(c.Conn) }

func (c *ahead) CloseWrite() error { closeWrite(c.Conn); return nil }

// Cut is ferry.Cut's.
func (c *ahead) Cut() { ferry.Cut(c.Conn) }

// says is told all that its program has said: whole says that no more would say more, and gone that it goes elsewhere, as is
// known already. Then the last of it is not for whom it began with: a request that is whole would be answered twice.
func (v *visit) says(sent []byte) (whole, gone bool) {
	if v.name, whole = nameIn(sent); !whole {
		return false, false
	}
	v.said = time.Now()
	if v.name = aName(v.name); v.name == "" {
		close(v.known)
		return true, false
	}
	if v.way = v.r.heard.way(v.k, v.name); v.way.To == "" && v.by == any(outside{}) {
		v.way.To = approute.Direct // for its address
	}
	if v.way = v.r.dealt(v.way, v.k, v.name); v.way.To != approute.Ask && v.way.To != approute.Wait { // these have been asked about
		v.goes = v.r.clientOf(v.way) != v.by
		v.seen.Goes(v.name, v.r.seenBy(v.way))
	}
	if v.goes {
		close(v.known)
		return true, true
	}
	if v.by == any(outside{}) {
		close(v.known) // it is where its program says: whether that is right is not looked into
		return true, false
	}
	var open func() (net.Conn, error)
	if sent[0] == 0x16 {
		open = func() (net.Conn, error) { return v.r.opens(v.seen, v.k, v.k.Dst) }
	}
	v.l = v.r.heard.look(claim{v.name, v.k.Dst}, open, open != nil || bytes.HasPrefix(sent, []byte("GET ")) || bytes.HasPrefix(sent, []byte("HEAD ")))
	select {
	case <-v.l.done:
		close(v.known)
		return true, v.l.byName
	default:
	}
	go func() { <-v.l.done; close(v.known) }()
	return true, false
}

// way is where the rules have k go, now that it has said that it is for name.
func (h *hearsay) way(k flowKey, name string) approute.Way {
	if r := h.apps.router.Load(); r != nil {
		r.Called(k, name)
		if w, ok := h.apps.way(k); ok {
			return w
		}
	}
	w, _ := (*approute.Lines)(nil).Of(flowKey{}, approute.Known{For: names.For{Name: name, Addr: k.Dst.Addr()}}, h.desk, time.Time{})
	return w
}

// hears is told the first that has come for its program, or why nothing will, and says whether that is kept back until it is known
// whether it goes elsewhere: if nothing has come, or somebody here gives wrong addresses.
func (v *visit) hears(err error) bool {
	if v.l == nil {
		return v.goes
	}
	if err == nil && v.l.open != nil {
		v.r.heard.answered(time.Since(v.said))
	}
	select {
	case v.l.heard <- err:
	default:
	}
	return err != nil || v.r.heard.lies()
}

func (v *visit) elsewhere() bool { return v.goes || v.l != nil && v.l.byName }

// again opens it by its name.
func (v *visit) again(ctx context.Context) (net.Conn, error) {
	h := v.r.heard
	if v.way.To == approute.Block {
		h.desk.Advert(v.name)
		h.apps.view.refused(v.k, v.name, v.way, h.apps)
		return nil, errRefused
	}
	s, by := h.seek(v.name), v.r.openerBy(laneOfWay(v.way))
	toOne := func(ctx context.Context) (net.Conn, error) {
		if addrs := s.Addrs(ctx); len(addrs) > 0 {
			return v.r.toItsName(context.WithValue(ctx, booked{}, v.seen), v.network, names.Answered(v.name, addrs), v.k)
		}
		to := v.k.Dst.String() // nobody knows better than its program
		if v.way.To == approute.Direct {
			return h.outside.DialContext(ctx, v.network, to)
		}
		if o, ok := by.(streamOpener); ok {
			return o.OpenStream(to)
		}
		return nil, errLaneClosed
	}
	if _, known := s.Known(); !known && v.goes && v.way.To != approute.Direct { // by a rule about the name, whatever its address is
		if o, ok := by.(namedOpener); ok && o.NamesAvailable() {
			if c, err := o.OpenNamed(s.Resolver, net.JoinHostPort(v.name, strconv.Itoa(int(v.k.Dst.Port())))); err == nil {
				return newBegun(c, toOne), nil
			}
		}
	}
	return toOne(ctx)
}
