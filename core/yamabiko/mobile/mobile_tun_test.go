// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build linux

package mobile

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
	"golang.org/x/sys/unix"
)

type fakeProtector struct{ calls int }

func (p *fakeProtector) Protect(fd int64) bool {
	p.calls++
	return fd >= 0
}

// The TUN calls in the order the application makes them, and their
// exclusion with the proxy's: one run at a time, each stopped by its own
// call, the descriptor left the application's.
func TestStartTunUseStop(t *testing.T) {
	const password = "a test password, not used anywhere else"
	t.Setenv("TSUBASA_PASSWORD", "")

	// 312 removed the single-TCP tunnel; this test now needs UDP loopback.
	// Some sandboxes block UDP entirely: probe and skip honestly there.
	{
		echo, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Skipf("no UDP loopback: %v", err)
		}
		go func() {
			b := make([]byte, 64)
			n, a, e := echo.ReadFromUDP(b)
			if e == nil {
				_, _ = echo.WriteToUDP(b[:n], a)
			}
		}()
		c, err := net.DialUDP("udp", nil, echo.LocalAddr().(*net.UDPAddr))
		if err != nil {
			echo.Close()
			t.Skipf("no UDP loopback: %v", err)
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = c.Write([]byte("ping"))
		b := make([]byte, 64)
		_, err = c.Read(b)
		c.Close()
		echo.Close()
		if err != nil {
			t.Skipf("UDP loopback blocked in this sandbox: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// A stream (TCP) exit: this sandbox cannot send UDP at all.
	srvLn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srvLn.Close()
	sink, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	go relay.NewServer(srvLn, sink.LocalAddr().(*net.UDPAddr), relay.Config{
		PSK: crypto.DerivePSK(password), Win: sizing.Window{}, MaxWire: 1452, Policy: sizing.Auto, Streams: true,
	}).Run(ctx)

	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pair[0])
	defer unix.Close(pair[1])
	fd := int64(pair[1])
	config := fmt.Sprintf("exits = [\"test=%s\"]\npassword = %q\ntun-addr = \"172.19.0.1/30\"\ntransport = \"udp\"\nwindow = \"none\"\ncalibrate = false\n\n[android]\nmode = \"split\"\n",
		srvLn.LocalAddr(), password)
	p := &fakeProtector{}

	if TunRunning() || Running() {
		t.Fatal("a run is going before anything was started")
	}
	if err := StartTun(config, fd, nil); err == nil {
		t.Fatal("StartTun without a Protector returned no error")
	}
	if err := StartTun(config, -1, p); err == nil {
		t.Fatal("StartTun with a bad descriptor returned no error")
	}
	if err := StartTun("exits = [", fd, p); err == nil || TunRunning() {
		t.Fatalf("a configuration that is not one: StartTun returned %v, tunRunning %v", err, TunRunning())
	}
	if err := StartTun(config, fd, p); err != nil {
		t.Fatalf("StartTun: %v", err)
	}
	defer StopTun()
	if !TunRunning() || !Running() || Listening() != "" {
		t.Fatalf("started: tunRunning %v, running %v, listening on %q", TunRunning(), Running(), Listening())
	}
	if p.calls == 0 {
		t.Error("Protect was never called")
	}
	if err := StartTun(config, fd, p); err == nil {
		t.Fatal("a second StartTun while one runs returned no error")
	}
	if err := Start(config); err == nil {
		t.Fatal("Start while the TUN runs returned no error")
	}
	if l := Logs(); !strings.Contains(l, "transport=udp") ||
		!strings.Contains(l, "android TUN up") {
		t.Fatalf("the log kept for the application does not say the TUN came up:\n%s", l)
	}
	Stop() // the proxy's stop does not end the TUN run
	if !TunRunning() {
		t.Fatal("Stop ended the TUN run")
	}
	StopTun()
	if TunRunning() || Running() || LastError() != "" {
		t.Fatalf("stopped: tunRunning %v, running %v, last error %q", TunRunning(), Running(), LastError())
	}
	// The descriptor is still the application's.
	if _, err := unix.Write(pair[0], []byte("mine")); err != nil {
		t.Fatal(err)
	}
	fds := []unix.PollFd{{Fd: int32(pair[1]), Events: unix.POLLIN}}
	if n, err := unix.Poll(fds, 2000); err != nil || n == 0 {
		t.Fatalf("the descriptor was closed by the core (poll %d, %v)", n, err)
	}
	StopTun() // with nothing running: does nothing

	// It can be started again, and the proxy after it.
	if err := StartTun(config, fd, p); err != nil {
		t.Fatalf("a StartTun after a StopTun: %v", err)
	}
	StopTun()
}
