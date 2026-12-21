// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
)

// The calls an application makes, in the order it makes them: start with a
// configuration, use the proxy, read the log, stop; and what each says when
// made out of turn or with a configuration that is wrong.
func TestStartUseStop(t *testing.T) {
	const password = "a test password, not used anywhere else"
	t.Setenv("TSUBASA_PASSWORD", "")
	page := strings.Repeat("the page behind the exit. ", 2000)
	// The site is on this host's loopback, which an exit opens nothing to by
	// itself: the test asks for it at an address no host has, and the exit is
	// given a dialer that takes that to the site. (A listener on another of
	// this host's addresses has Windows ask about every new test binary.)
	siteLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer siteLn.Close()
	_, port, _ := net.SplitHostPort(siteLn.Addr().String())
	siteAt := net.JoinHostPort("192.0.2.80", port)
	toSite := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != siteAt {
			return nil, fmt.Errorf("the exit was asked for %s, not %s", addr, siteAt)
		}
		return (&net.Dialer{}).DialContext(ctx, network, siteLn.Addr().String())
	}
	go http.Serve(siteLn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, page) }))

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
	go relay.NewServer(srvConn, sink.LocalAddr().(*net.UDPAddr), relay.Config{
		PSK: crypto.DerivePSK(password), Win: sizing.Window{}, MaxWire: 1452, Policy: sizing.Auto, Streams: true, Dial: toSite,
	}).Run(ctx)

	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := free.Addr().String()
	free.Close()
	config := fmt.Sprintf("exits = [\"test=%s\"]\nsocks-listen = %q\npassword = %q\nwindow = \"none\"\ncalibrate = false\n", srvConn.LocalAddr(), listen, password)

	if Running() || Listening() != "" {
		t.Fatalf("before anything was started: running %v, listening on %q", Running(), Listening())
	}
	if err := Start("exits = ["); err == nil || Running() {
		t.Fatalf("a configuration that is not one: Start returned %v, running %v", err, Running())
	}
	if err := Start(config); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer Stop()
	if !Running() || Listening() != listen {
		t.Fatalf("started: running %v, listening on %q, want %q", Running(), Listening(), listen)
	}
	if err := Start(config); err == nil {
		t.Fatal("a second Start while one runs returned no error")
	}

	conn, err := net.DialTimeout("tcp", Listening(), 5*time.Second)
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
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || string(got) != page {
		t.Fatalf("the page through the proxy: %d bytes (%v), want %d", len(got), err, len(page))
	}

	if l := Logs(); !strings.Contains(l, "SOCKS5/HTTP inbound") {
		t.Fatalf("the log kept for the application does not say the proxy came up:\n%s", l)
	}
	if l := Logs(); l != "" {
		t.Fatalf("a second read of the log returned what the first had:\n%s", l)
	}

	Stop()
	if Running() || Listening() != "" || LastError() != "" {
		t.Fatalf("stopped: running %v, listening on %q, last error %q", Running(), Listening(), LastError())
	}
	if c, err := net.DialTimeout("tcp", listen, time.Second); err == nil {
		c.Close()
		t.Fatal("the proxy still listens after Stop returned")
	}
	Stop() // with nothing running: does nothing

	// It can be started again.
	if err := Start(config); err != nil {
		t.Fatalf("a Start after a Stop: %v", err)
	}
	Stop()
	if !strings.Contains(Version(), "wire protocol") {
		t.Fatalf("Version: %q", Version())
	}
}
