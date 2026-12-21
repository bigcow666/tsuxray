// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
)

// The proxy mode run from a configuration in text, as a program that holds
// the package would: a page behind the exit is fetched through the proxy it
// opens, the exit taking the connection as a stream; and it ends when told.
func TestRunProxyFetchesThroughAnExit(t *testing.T) {
	const password = "a test password, not used anywhere else"
	t.Setenv("TSUBASA_PASSWORD", "")
	page := strings.Repeat("the page behind the exit. ", 4000)
	siteLn, siteAt := listenSite(t)
	site := &httptest.Server{Listener: siteLn, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, page) })}}
	site.Start()
	defer site.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srvConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srvConn.Close()
	sink, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	srv := relay.NewServer(srvConn, sink.LocalAddr().(*net.UDPAddr), relay.Config{
		PSK: pskFor(password), Win: sizing.Window{}, MaxWire: 1452, Policy: sizing.Auto, Streams: true, Dial: toSite,
	})
	go srv.Run(ctx)

	// A port that is free now: the configuration must name one.
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := free.Addr().String()
	free.Close()
	config := fmt.Sprintf(`
exits = ["test=%s"]
socks-listen = %q
password = %q
window = "none"
calibrate = false
`, srvConn.LocalAddr(), listen, password)

	listening := make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() { done <- RunProxy(ctx, []byte(config), func(a net.Addr) { listening <- a }) }()
	var proxyAt net.Addr
	select {
	case proxyAt = <-listening:
	case err := <-done:
		t.Fatalf("the proxy did not start: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the proxy was not listening after 20 s")
	}

	// Through the proxy as a browser goes to an https site: CONNECT, then the
	// request on the connection it gives.
	conn, err := net.DialTimeout("tcp", proxyAt.String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", siteAt, siteAt)
	br := bufio.NewReader(conn)
	if resp, err := http.ReadResponse(br, nil); err != nil || resp.StatusCode != 200 {
		t.Fatalf("CONNECT through the proxy: %v, %v", resp, err)
	}
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", siteAt)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("a fetch through the proxy: %v", err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(got) != page {
		t.Fatalf("the page through the proxy: %s, %d bytes (%v), want 200 and %d bytes", resp.Status, len(got), err, len(page))
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("told to stop, the proxy returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("told to stop, the proxy had not returned after 10 s")
	}
	if c, err := net.DialTimeout("tcp", proxyAt.String(), time.Second); err == nil {
		c.Close()
		t.Fatal("the proxy still listens after it returned")
	}

	// What is wrong with a configuration comes back as an error: nothing exits.
	for _, bad := range []struct{ name, text, want string }{
		{"no socks-listen", `exits = ["a=192.0.2.1:9000"]` + "\npassword = \"x\"\n", "socks-listen"},
		{"no password", `exits = ["a=192.0.2.1:9000"]` + "\nsocks-listen = \"127.0.0.1:39999\"\n", "password required"},
		{"not a configuration", "exits = [", ""},
	} {
		err := RunProxy(context.Background(), []byte(bad.text), nil)
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s: RunProxy returned %v, want an error naming %q", bad.name, err, bad.want)
		}
	}
}

// behind is where the tests say their site is: an address no host has. The
// site listens on this host's loopback, since a listener on another of this
// host's addresses has Windows ask about every new test binary. An exit opens
// nothing to its own loopback, so the tests' exits dial with toSite, and so
// does what a tunnel sends out from here.
const behind = "192.0.2.80"

// listenSite is the site's listener, and where the tests are to ask for it.
func listenSite(t *testing.T) (ln net.Listener, at string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	was := outsideDialer
	outsideDialer = dialFunc(toSite)
	t.Cleanup(func() { outsideDialer = was })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return ln, net.JoinHostPort(behind, port)
}

// toSite opens what is asked for at behind on this host's loopback, and
// anything else as asked.
func toSite(ctx context.Context, network, addr string) (net.Conn, error) {
	if host, port, _ := net.SplitHostPort(addr); host == behind {
		addr = net.JoinHostPort("127.0.0.1", port)
	}
	return (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, addr)
}
