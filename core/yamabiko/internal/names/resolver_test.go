// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// dohServer answers DNS over HTTPS with addr for every question, through
// handle when the test gives one. It counts the connections made to it.
type dohServer struct {
	*httptest.Server
	conns   atomic.Int32
	asked   atomic.Int32
	gone    atomic.Int32 // connections that have closed
	roots   atomic.Int32 // of the requests, those that asked for the root's name servers
	resumed atomic.Int32 // of the requests, those on a TLS session that was resumed
	mu      sync.Mutex
	lastErr string // what was wrong with a request, if anything was
}

func newDoH(t *testing.T, h2 bool, addr string, handle func(n int32, w http.ResponseWriter, r *http.Request) bool) *dohServer {
	t.Helper()
	s := &dohServer{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := s.asked.Add(1)
		body, _ := io.ReadAll(r.Body)
		if bytes.Equal(body, rootQuestion) {
			s.roots.Add(1)
		}
		if r.TLS != nil && r.TLS.DidResume {
			s.resumed.Add(1)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/dns-query" || r.Header.Get("Content-Type") != "application/dns-message" ||
			r.Header.Get("Accept") != "application/dns-message" || len(r.Header.Values("Idempotency-Key")) != 0 || (r.ProtoMajor == 2) != h2 {
			s.mu.Lock()
			s.lastErr = r.Method + " " + r.URL.Path + " " + r.Proto + " " + r.Header.Get("Content-Type") + " key=" + strings.Join(r.Header.Values("Idempotency-Key"), ",")
			s.mu.Unlock()
		}
		if handle != nil && handle(n, w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(makeAnswer(body, 60, addr))
	}))
	s.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		switch st {
		case http.StateNew:
			s.conns.Add(1)
		case http.StateClosed:
			s.gone.Add(1)
		}
	}
	s.EnableHTTP2 = h2
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func (s *dohServer) trust() *tls.Config {
	pool := x509.NewCertPool()
	pool.AddCert(s.Certificate())
	return &tls.Config{RootCAs: pool}
}

func (s *dohServer) wrong(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastErr != "" {
		t.Fatalf("a request was not as RFC 8484 has it: %s", s.lastErr)
	}
}

func (s *dohServer) at() netip.AddrPort {
	return netip.MustParseAddrPort(s.Listener.Addr().String())
}

func firstA(t *testing.T, resp []byte, id uint16) string {
	t.Helper()
	rid, _, rcode, _, addrs, ok := parseResponse(resp)
	if !ok || rid != id || rcode != 0 || len(addrs) != 1 {
		t.Fatalf("answer: ok=%v id=%#x rcode=%d addrs=%v", ok, rid, rcode, addrs)
	}
	return addrs[0].Addr.String()
}

func TestUpstreamAsksOverHTTPS(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		srv := newDoH(t, h2, "203.0.113.7", nil)
		var dialed []string
		up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust(),
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				dialed = append(dialed, network+" "+address)
				return (&net.Dialer{}).DialContext(ctx, network, address)
			}}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		for i, name := range []string{"one.example", "two.example", "three.example"} {
			resp, err := up.Exchange(ctx, query(t, uint16(0x1000+i), name, typeA))
			if err != nil {
				t.Fatalf("h2=%v %s: %v", h2, name, err)
			}
			if got := firstA(t, resp, uint16(0x1000+i)); got != "203.0.113.7" {
				t.Fatalf("h2=%v %s: answered %s", h2, name, got)
			}
		}
		cancel()
		srv.wrong(t)
		if n := srv.conns.Load(); n != 1 {
			t.Fatalf("h2=%v: three questions took %d connections; the first is to be kept", h2, n)
		}
		if len(dialed) != 1 || dialed[0] != "tcp4 "+srv.Listener.Addr().String() {
			t.Fatalf("h2=%v: dialed through Dial: %v", h2, dialed)
		}
	}
}

// A certificate that is not the server's, or not for the URL's host, is no
// answer: the question is not put to whoever holds the address.
func TestUpstreamChecksTheHTTPSServer(t *testing.T) {
	srv := newDoH(t, false, "203.0.113.7", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	q := query(t, 7, "one.example", typeA)
	unknown := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}} // the system's roots
	if _, err := unknown.Exchange(ctx, q); err == nil {
		t.Fatal("a server whose certificate no root signed was believed")
	}
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	other := &Upstream{Servers: []Server{{URL: "https://other.invalid:" + port + "/dns-query"}}, TLS: srv.trust(),
		Lookup: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{srv.at().Addr()}, nil }}
	if _, err := other.Exchange(ctx, q); err == nil {
		t.Fatal("a certificate for another name was believed")
	}
	if n := srv.asked.Load(); n != 0 {
		t.Fatalf("%d questions reached a server that was not to be believed", n)
	}
}

// The host of an https address that is a name: Lookup is asked where it is,
// and the first address that takes a connection is used.
func TestUpstreamLooksUpAnHTTPSServersName(t *testing.T) {
	srv := newDoH(t, false, "203.0.113.9", nil) // its certificate is for example.com
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	var lookups atomic.Int32
	var dialed sync.Map
	up := &Upstream{
		Servers: []Server{{URL: "https://example.com:" + port + "/dns-query"}},
		TLS:     srv.trust(),
		Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			lookups.Add(1)
			if host != "example.com" {
				return nil, errors.New("asked for " + host)
			}
			// 127.0.0.2 with the server's port: nothing listens there.
			return []netip.Addr{netip.MustParseAddr("127.0.0.2"), srv.at().Addr()}, nil
		},
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			dialed.Store(address, network)
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		resp, err := up.Exchange(ctx, query(t, uint16(20+i), "one.example", typeA))
		if err != nil {
			t.Fatal(err)
		}
		if got := firstA(t, resp, uint16(20+i)); got != "203.0.113.9" {
			t.Fatalf("answered %s", got)
		}
	}
	srv.wrong(t)
	if n := lookups.Load(); n != 1 {
		t.Fatalf("%d lookups for two questions on one kept connection", n)
	}
	for _, want := range []string{"127.0.0.2:" + port, srv.Listener.Addr().String()} {
		if network, ok := dialed.Load(want); !ok || network != "tcp4" {
			t.Fatalf("%s was not dialed through Dial as tcp4 (%v)", want, network)
		}
	}

	nobody := &Upstream{Servers: up.Servers, TLS: srv.trust()}
	if _, err := nobody.Exchange(ctx, query(t, 30, "one.example", typeA)); err == nil || !strings.Contains(err.Error(), "example.com") {
		t.Fatalf("with nobody to ask where the server is: %v", err)
	}
}

// A kept connection the server closes as the next question goes out on it:
// the question is asked again on a new one, and the caller sees an answer.
func TestUpstreamAsksAgainWhenAKeptConnectionIsClosed(t *testing.T) {
	srv := newDoH(t, false, "203.0.113.7", func(n int32, w http.ResponseWriter, _ *http.Request) bool {
		if n != 2 {
			return false
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
		return true
	})
	up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust()}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		resp, err := up.Exchange(ctx, query(t, uint16(40+i), "one.example", typeA))
		if err != nil {
			t.Fatalf("question %d: %v", i+1, err)
		}
		firstA(t, resp, uint16(40+i))
	}
	// Besides the questions, a connection may have been opened in the closed one's place.
	if questions := srv.asked.Load() - srv.roots.Load(); questions != 3 {
		t.Fatalf("%d requests for two questions; want the second asked twice", questions)
	}
}

// What an https server sends that is no answer to the question is refused:
// another status, another question's answer, something that is no message.
func TestUpstreamRefusesWhatIsNoAnswer(t *testing.T) {
	q := query(t, 50, "one.example", typeA)
	for name, handle := range map[string]func(w http.ResponseWriter){
		"status": func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write(makeAnswer(q, 60, "203.0.113.7"))
		},
		"question": func(w http.ResponseWriter) {
			_, _ = w.Write(makeAnswer(query(t, 50, "two.example", typeA), 60, "203.0.113.7"))
		},
		"id": func(w http.ResponseWriter) {
			_, _ = w.Write(makeAnswer(query(t, 51, "one.example", typeA), 60, "203.0.113.7"))
		},
		"page": func(w http.ResponseWriter) { _, _ = io.WriteString(w, "<html>sign in to the network</html>") },
	} {
		srv := newDoH(t, false, "", func(_ int32, w http.ResponseWriter, _ *http.Request) bool { handle(w); return true })
		up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust()}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if resp, err := up.Exchange(ctx, q); err == nil {
			t.Fatalf("%s: taken as an answer: %x", name, resp)
		}
		cancel()
	}
}

// udpAnswering is a resolver on UDP that answers every question with addr.
func udpAnswering(t *testing.T, addr string) netip.AddrPort {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if resp := makeAnswer(buf[:n], 60, addr); resp != nil {
				_, _ = pc.WriteTo(resp, from)
			}
		}
	}()
	return netip.MustParseAddrPort(pc.LocalAddr().String())
}

// The two kinds in one list: an https server that does not answer is waited
// for Stagger, and then the next, on UDP, is asked and answers.
func TestUpstreamAsksTheNextWhenAnHTTPSServerIsSilent(t *testing.T) {
	release := make(chan struct{})
	srv := newDoH(t, false, "203.0.113.7", func(_ int32, _ http.ResponseWriter, r *http.Request) bool {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		return true
	})
	defer close(release)
	plain := udpAnswering(t, "203.0.113.53")
	up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}, {Addr: plain}},
		TLS: srv.trust(), Stagger: 150 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	t0 := time.Now()
	resp, err := up.Exchange(ctx, query(t, 60, "one.example", typeA))
	if err != nil {
		t.Fatal(err)
	}
	if got := firstA(t, resp, 60); got != "203.0.113.53" {
		t.Fatalf("answered %s, not by the resolver on UDP", got)
	}
	if took := time.Since(t0); took < 150*time.Millisecond || took > 3*time.Second {
		t.Fatalf("answered after %v; the second is asked 150 ms after the first", took)
	}
	if srv.asked.Load() != 1 {
		t.Fatalf("the https server was asked %d times", srv.asked.Load())
	}
}

func TestUpstreamAddrs(t *testing.T) {
	plain := udpAnswering(t, "203.0.113.53")
	up := &Upstream{Servers: []Server{{Addr: plain}}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := up.Addrs(ctx, "dns.example")
	if err != nil || len(got) != 1 || got[0].String() != "203.0.113.53" {
		t.Fatalf("Addrs: %v, %v", got, err)
	}
	if _, err := up.Addrs(ctx, "not a name"+strings.Repeat("x", 300)); err == nil {
		t.Fatal("something that is no name was asked about")
	}
}

func TestServerString(t *testing.T) {
	u, _ := url.Parse("https://203.0.113.1/dns-query")
	for want, s := range map[string]Server{
		"203.0.113.1":   {Addr: netip.MustParseAddrPort("203.0.113.1:53")},
		u.String():      {Addr: netip.MustParseAddrPort("203.0.113.1:443"), URL: u.String()},
		"https://a.b/q": {URL: "https://a.b/q"},
	} {
		if s.String() != want {
			t.Fatalf("%+v prints as %q, want %q", s, s.String(), want)
		}
	}
}

// until waits for cond, a second at most.
func until(cond func() bool) bool {
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}

// A connection the server closes while the server is in use has another
// opened in its place, with nobody asking: the next question finds it.
func TestUpstreamOpensAConnectionInAClosedOnesPlace(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		srv := newDoH(t, h2, "203.0.113.7", nil)
		up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust()}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if _, err := up.Exchange(ctx, query(t, 70, "one.example", typeA)); err != nil {
			t.Fatal(err)
		}
		srv.CloseClientConnections()
		if !until(func() bool { return srv.conns.Load() == 2 && srv.roots.Load() == 1 }) {
			t.Fatalf("h2=%v: after the server closed the connection: %d connections, %d openings", h2, srv.conns.Load(), srv.roots.Load())
		}
		if srv.resumed.Load() != 1 {
			t.Fatalf("h2=%v: the connection opened in its place did not resume the session", h2)
		}
		resp, err := up.Exchange(ctx, query(t, 71, "two.example", typeA))
		if err != nil {
			t.Fatal(err)
		}
		firstA(t, resp, 71)
		if n := srv.conns.Load(); n != 2 {
			t.Fatalf("h2=%v: the next question made a connection of its own (%d in all)", h2, n)
		}
		// Closed again at once: no second opening so soon after the first.
		srv.CloseClientConnections()
		time.Sleep(300 * time.Millisecond)
		if c, r := srv.conns.Load(), srv.roots.Load(); c != 2 || r != 1 {
			t.Fatalf("h2=%v: closed twice in a moment: %d connections, %d openings", h2, c, r)
		}
		srv.wrong(t)
		cancel()
	}
}

// Nothing is opened in a closed connection's place for a server that has
// answered nothing, for one not asked for the time connections are kept, or
// once the resolver is closed.
func TestUpstreamLetsAnUnusedServerGo(t *testing.T) {
	q := query(t, 80, "one.example", typeA)
	quiet := func(t *testing.T, srv *dohServer, conns int32, what string) {
		t.Helper()
		time.Sleep(300 * time.Millisecond)
		if c, r := srv.conns.Load(), srv.roots.Load(); c != conns || r != 0 {
			t.Fatalf("%s: %d connections, %d openings; want %d and none", what, c, r, conns)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	never := newDoH(t, false, "", func(_ int32, w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	})
	up := &Upstream{Servers: []Server{{Addr: never.at(), URL: never.URL + "/dns-query"}}, TLS: never.trust()}
	if _, err := up.Exchange(ctx, q); err == nil {
		t.Fatal("a 503 was an answer")
	}
	never.CloseClientConnections()
	quiet(t, never, 1, "a server that answered nothing")
	up.Warm() // answered 503: not the start of a time it is kept for
	if !until(func() bool { return never.roots.Load() == 1 }) {
		t.Fatal("Warm asked nothing")
	}
	never.roots.Store(0)
	never.CloseClientConnections()
	quiet(t, never, 2, "a server that answered its opening with a 503")

	old := newDoH(t, false, "203.0.113.7", nil)
	up = &Upstream{Servers: []Server{{Addr: old.at(), URL: old.URL + "/dns-query"}}, TLS: old.trust(), keepFor: 200 * time.Millisecond}
	if _, err := up.Exchange(ctx, q); err != nil {
		t.Fatal(err)
	}
	// Past the time it is kept, the resolver lets the connection go itself.
	if !until(func() bool { return old.gone.Load() == 1 }) {
		t.Fatal("a connection was kept past the time connections are kept for")
	}
	quiet(t, old, 1, "a server not asked for the time connections are kept")

	closed := newDoH(t, false, "203.0.113.7", nil)
	up = &Upstream{Servers: []Server{{Addr: closed.at(), URL: closed.URL + "/dns-query"}}, TLS: closed.trust()}
	if _, err := up.Exchange(ctx, q); err != nil {
		t.Fatal(err)
	}
	up.Close()
	if !until(func() bool { return closed.gone.Load() == 1 }) {
		t.Fatal("Close left the connection open")
	}
	quiet(t, closed, 1, "a resolver that was closed")

	// A connection opened in another's place is no use of the server: the
	// time it is kept for runs from the last question, not from there.
	spare := newDoH(t, false, "203.0.113.7", nil)
	up = &Upstream{Servers: []Server{{Addr: spare.at(), URL: spare.URL + "/dns-query"}}, TLS: spare.trust(), keepFor: time.Second, reopenGap: time.Millisecond}
	t0 := time.Now()
	if _, err := up.Exchange(ctx, q); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300*time.Millisecond - time.Since(t0))
	spare.CloseClientConnections()
	if !until(func() bool { return spare.conns.Load() == 2 && spare.roots.Load() == 1 }) {
		t.Fatalf("closed 0.3 s after the question: %d connections, %d openings", spare.conns.Load(), spare.roots.Load())
	}
	time.Sleep(1150*time.Millisecond - time.Since(t0))
	spare.CloseClientConnections()
	time.Sleep(300 * time.Millisecond)
	if c, r := spare.conns.Load(), spare.roots.Load(); c != 2 || r != 1 {
		t.Fatalf("closed 1.15 s after the question, kept for 1 s: %d connections, %d openings", c, r)
	}
}

// A kept connection whose path has gone silent is pinged, found dead and
// dropped: the next question goes on a new one and does not wait on it.
func TestUpstreamDropsAConnectionWhosePathIsGone(t *testing.T) {
	srv := newDoH(t, true, "203.0.113.7", nil)
	// A relay in front of the server, which can stop carrying what it has.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var silent atomic.Bool
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s, err := net.Dial("tcp4", srv.Listener.Addr().String())
			if err != nil {
				c.Close()
				continue
			}
			old := !silent.Load() // made before the path went: not carried once it has
			carry := func(dst, src net.Conn) {
				buf := make([]byte, 16<<10)
				for {
					n, err := src.Read(buf)
					if err != nil {
						return
					}
					if old && silent.Load() {
						continue // dropped: neither end is told
					}
					if _, err := dst.Write(buf[:n]); err != nil {
						return
					}
				}
			}
			go carry(s, c)
			go carry(c, s)
			t.Cleanup(func() { c.Close(); s.Close() })
		}
	}()
	via := netip.MustParseAddrPort(ln.Addr().String())
	up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust(), pingAfter: 150 * time.Millisecond,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, via.String())
		}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := up.Exchange(ctx, query(t, 90, "one.example", typeA)); err != nil {
		t.Fatal(err)
	}
	silent.Store(true)
	time.Sleep(600 * time.Millisecond) // a ping after 150 ms, given up on 50 ms later
	silent.Store(false)                // the path is back, for connections made from now
	t0 := time.Now()
	qctx, qcancel := context.WithTimeout(ctx, 2*time.Second)
	defer qcancel()
	resp, err := up.Exchange(qctx, query(t, 91, "two.example", typeA))
	if err != nil {
		t.Fatalf("the question after the path went: %v (after %v)", err, time.Since(t0))
	}
	firstA(t, resp, 91)
	if n := srv.conns.Load(); n < 2 {
		t.Fatalf("%d connections; the question was to go on a new one", n)
	}
}

// Close ends a connection with a question on its way, and a dial under way;
// a question asked afterwards makes no connection.
func TestUpstreamCloseEndsWhatIsUnderWay(t *testing.T) {
	hold := make(chan struct{})
	srv := newDoH(t, false, "203.0.113.7", func(n int32, _ http.ResponseWriter, r *http.Request) bool {
		if n == 1 {
			return false
		}
		select {
		case <-hold:
		case <-r.Context().Done():
		}
		return true
	})
	defer close(hold)
	var dials atomic.Int32
	up := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust(),
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			dials.Add(1)
			return (&net.Dialer{}).DialContext(ctx, network, address)
		}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := up.Exchange(ctx, query(t, 100, "one.example", typeA)); err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	go func() {
		_, err := up.Exchange(ctx, query(t, 101, "two.example", typeA))
		failed <- err
	}()
	if !until(func() bool { return srv.asked.Load() == 2 }) {
		t.Fatal("the second question did not reach the server")
	}
	up.Close()
	select {
	case err := <-failed:
		if err == nil {
			t.Fatal("a question was answered on a connection that was to be closed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close left a question waiting on its connection")
	}
	if !until(func() bool { return srv.gone.Load() == srv.conns.Load() }) {
		t.Fatalf("%d of %d connections were closed", srv.gone.Load(), srv.conns.Load())
	}
	// Not so much as a dial: its first packet would be out before anything could end it.
	before := dials.Load()
	if _, err := up.Exchange(ctx, query(t, 102, "three.example", typeA)); err == nil {
		t.Fatal("a question was answered after Close")
	}
	if n := dials.Load(); n != before {
		t.Fatalf("%d dials after Close", n-before)
	}

	// A dial under way.
	dialing := make(chan struct{})
	slow := &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust(),
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			close(dialing)
			<-ctx.Done() // a host that does not answer
			return nil, ctx.Err()
		}}
	go func() {
		_, err := slow.Exchange(ctx, query(t, 103, "four.example", typeA))
		failed <- err
	}()
	<-dialing
	slow.Close()
	select {
	case err := <-failed:
		if err == nil {
			t.Fatal("answered through a dial that never finished")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close left a dial under way")
	}

	// A dial that finishes as the resolver is closed: its connection is not used.
	asked := srv.asked.Load()
	var late *Upstream
	late = &Upstream{Servers: []Server{{Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust(),
		Dial: func(_ context.Context, network, address string) (net.Conn, error) {
			c, err := (&net.Dialer{}).Dial(network, address)
			late.Close()
			return c, err
		}}
	if _, err := late.Exchange(ctx, query(t, 104, "five.example", typeA)); err == nil {
		t.Fatal("answered on a connection made as the resolver was closed")
	}
	if !until(func() bool { return srv.gone.Load() == srv.conns.Load() }) || srv.asked.Load() != asked {
		t.Fatalf("a connection made as the resolver was closed: %d of %d closed, %d requests on it", srv.gone.Load(), srv.conns.Load(), srv.asked.Load()-asked)
	}
}

// Warm opens the connection ahead of the first question, and the time the
// server is kept ready for starts there.
func TestUpstreamWarm(t *testing.T) {
	srv := newDoH(t, true, "203.0.113.7", nil)
	plain := udpAnswering(t, "203.0.113.53")
	up := &Upstream{Servers: []Server{{Addr: plain}, {Addr: srv.at(), URL: srv.URL + "/dns-query"}}, TLS: srv.trust()}
	up.Warm()
	// Until the answer is here, not only the question there: a connection
	// closed before it has answered anything is not one to open again.
	had := up.https(srv.URL + "/dns-query")
	if !until(func() bool { return srv.conns.Load() == 1 && srv.roots.Load() == 1 && had.answered.Load() != 0 }) {
		t.Fatalf("Warm: %d connections, %d openings, answered: %v", srv.conns.Load(), srv.roots.Load(), had.answered.Load() != 0)
	}
	srv.CloseClientConnections()
	if !until(func() bool { return srv.conns.Load() == 2 && srv.roots.Load() == 2 }) {
		t.Fatalf("closed after Warm: %d connections, %d openings", srv.conns.Load(), srv.roots.Load())
	}
	srv.wrong(t)
}

// warmed is a resolver that says when it is warmed and when it is closed.
type warmed struct {
	mu     sync.Mutex
	events []string
}

func (w *warmed) Exchange(context.Context, []byte) ([]byte, error) {
	return nil, errors.New("not asked in this test")
}
func (w *warmed) Warm()  { w.mu.Lock(); w.events = append(w.events, "warm"); w.mu.Unlock() }
func (w *warmed) Close() { w.mu.Lock(); w.events = append(w.events, "close"); w.mu.Unlock() }
func (w *warmed) said() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.events, ",")
}

// The desk opens the domestic resolvers' connections when it starts, and the
// tunnel's when told its routes are made; it closes both when it stops.
func TestDeskWarmsAndClosesItsResolvers(t *testing.T) {
	domestic, tunnel := &warmed{}, &warmed{}
	d := New(Options{Domestic: domestic, Tunnel: tunnel})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	if !until(func() bool { return domestic.said() == "warm" }) || tunnel.said() != "" {
		t.Fatalf("at the start: domestic %q, tunnel %q", domestic.said(), tunnel.said())
	}
	d.TunnelUp()
	if domestic.said() != "warm" || tunnel.said() != "warm" {
		t.Fatalf("with the tunnel's routes made: domestic %q, tunnel %q", domestic.said(), tunnel.said())
	}
	cancel()
	<-done
	if domestic.said() != "warm,close" || tunnel.said() != "warm,close" {
		t.Fatalf("at the end: domestic %q, tunnel %q", domestic.said(), tunnel.said())
	}
}

// A connection to an https server ends with a reset: the other end reads an
// error, not an end of file. See closedByReset.
func TestUpstreamClosesItsConnectionsByReset(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	read := make(chan error, 2)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, err := c.Read(make([]byte, 16))
				read <- err
			}()
		}
	}()
	up := &Upstream{Lookup: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	for _, address := range []string{ln.Addr().String(), "dns.example:" + port} {
		conn, err := up.dialHost(context.Background(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond) // accepted, and reading
		conn.Close()
		select {
		case err := <-read:
			if err == nil || errors.Is(err, io.EOF) {
				t.Fatalf("%s: the other end read %v; it was to be reset", address, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: the other end was told nothing", address)
		}
	}
}
