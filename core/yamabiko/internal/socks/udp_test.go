// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package socks

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"testing"
	"time"
)

// udpEchoDialer answers every UDP dial with a connection to a local echo,
// and remembers what it was asked for.
type udpEchoDialer struct {
	echo  string
	mu    sync.Mutex
	asked []string
}

func (d *udpEchoDialer) DialContext(_ context.Context, network, addr string) (net.Conn, error) {
	if network != "udp" {
		return nil, errors.New("tcp in a UDP test")
	}
	d.mu.Lock()
	d.asked = append(d.asked, addr)
	d.mu.Unlock()
	return net.Dial("udp", d.echo)
}

func (d *udpEchoDialer) dialed() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.asked...)
}

func startUDPEcho(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(append([]byte("echo:"), buf[:n]...), from)
		}
	}()
	return pc.LocalAddr().String()
}

// associate opens a SOCKS5 UDP association, naming fromPort as the port the
// client will send from (0: not said), and returns the control connection and
// the relay's address.
func associate(t *testing.T, proxy string, fromPort int) (net.Conn, *net.UDPAddr) {
	t.Helper()
	c, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	br := bufio.NewReader(c)
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	sel := make([]byte, 2)
	if _, err := io.ReadFull(br, sel); err != nil || sel[1] != 0 {
		t.Fatalf("method %v, %v", sel, err)
	}
	req := binary.BigEndian.AppendUint16([]byte{5, 3, 0, 1, 0, 0, 0, 0}, uint16(fromPort))
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(br, head); err != nil || head[1] != 0 || head[3] != 1 {
		t.Fatalf("reply %v, %v", head, err)
	}
	ab := make([]byte, 6)
	if _, err := io.ReadFull(br, ab); err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Time{})
	return c, &net.UDPAddr{IP: net.IP(ab[:4]), Port: int(binary.BigEndian.Uint16(ab[4:]))}
}

func udpDatagram(host string, port int, data string) []byte {
	return append(appendSocksAddr([]byte{0, 0, 0}, host, port), data...)
}

// receive reads one datagram from the relay and splits its header off.
func receive(t *testing.T, u *net.UDPConn, wait time.Duration) (string, string, bool) {
	t.Helper()
	buf := make([]byte, 65535)
	_ = u.SetReadDeadline(time.Now().Add(wait))
	n, err := u.Read(buf)
	if err != nil {
		return "", "", false
	}
	dst, data, ok := parseUDPHeader(buf[:n])
	if !ok {
		t.Fatalf("a reply without a proper header: %q", buf[:n])
	}
	return dst, string(data), true
}

func startUDPServer(t *testing.T) (string, *udpEchoDialer) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d := &udpEchoDialer{echo: startUDPEcho(t)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); ln.Close() })
	go func() { _ = NewServer(ln, d).Run(ctx) }()
	return ln.Addr().String(), d
}

// Datagrams go to the destination each names, by address or by name, and
// what comes back reaches the client with a header naming where it came from.
func TestUDPAssociateRelays(t *testing.T) {
	proxy, d := startUDPServer(t)
	_, relay := associate(t, proxy, 0)
	u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	for _, c := range []struct {
		host string
		port int
	}{{"192.0.2.7", 53}, {"example.com", 443}, {"2001:db8::1", 4500}} {
		if _, err := u.WriteToUDP(udpDatagram(c.host, c.port, "hi "+c.host), relay); err != nil {
			t.Fatal(err)
		}
		from, data, ok := receive(t, u, 3*time.Second)
		want := net.JoinHostPort(c.host, strconv.Itoa(c.port))
		if !ok || from != want || data != "echo:hi "+c.host {
			t.Fatalf("to %s: got %q from %q (%v)", want, data, from, ok)
		}
	}
	got := d.dialed()
	if len(got) != 3 || got[0] != "192.0.2.7:53" || got[1] != "example.com:443" || got[2] != "[2001:db8::1]:4500" {
		t.Fatalf("dialed %v", got)
	}
}

// Fragments, and datagrams from another port than the one the client said
// it would send from, are dropped; the association ends with its TCP
// connection.
func TestUDPAssociateRefusesWhatIsNotTheClients(t *testing.T) {
	proxy, d := startUDPServer(t)
	u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	ctl, relay := associate(t, proxy, u.LocalAddr().(*net.UDPAddr).Port)

	other, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.WriteToUDP(udpDatagram("192.0.2.9", 9, "not mine"), relay); err != nil {
		t.Fatal(err)
	}
	frag := udpDatagram("192.0.2.9", 9, "a fragment")
	frag[2] = 1
	if _, err := u.WriteToUDP(frag, relay); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := receive(t, other, 300*time.Millisecond); ok {
		t.Fatal("a datagram from another port was relayed")
	}
	if _, _, ok := receive(t, u, 300*time.Millisecond); ok {
		t.Fatal("a fragment was relayed")
	}
	if got := d.dialed(); len(got) != 0 {
		t.Fatalf("dialed %v for datagrams that should have been dropped", got)
	}
	// The client's own datagram goes; then the TCP connection closes, and the
	// relay with it.
	if _, err := u.WriteToUDP(udpDatagram("192.0.2.9", 9, "mine"), relay); err != nil {
		t.Fatal(err)
	}
	if _, data, ok := receive(t, u, 3*time.Second); !ok || data != "echo:mine" {
		t.Fatalf("own datagram: %q %v", data, ok)
	}
	ctl.Close()
	time.Sleep(200 * time.Millisecond)
	_, _ = u.WriteToUDP(udpDatagram("192.0.2.9", 9, "after"), relay)
	if _, _, ok := receive(t, u, 500*time.Millisecond); ok {
		t.Fatal("the relay outlived its TCP connection")
	}
}

func TestParseUDPHeader(t *testing.T) {
	for _, c := range []struct {
		b   []byte
		dst string
		ok  bool
	}{
		{udpDatagram("10.0.0.1", 53, "x"), "10.0.0.1:53", true},
		{udpDatagram("a.example", 80, "x"), "a.example:80", true},
		{udpDatagram("10.0.0.1", 0, "x"), "", false}, // port 0
		{[]byte{0, 0, 0, 1, 10, 0}, "", false},       // short
		{[]byte{0, 0, 0, 3, 0, 0, 80}, "", false},    // empty name
		{[]byte{0, 0, 0, 9, 1, 2, 3, 4, 0, 80}, "", false},
	} {
		dst, _, ok := parseUDPHeader(c.b)
		if ok != c.ok || dst != c.dst {
			t.Errorf("%v: %q %v, want %q %v", c.b, dst, ok, c.dst, c.ok)
		}
	}
	if a, err := netip.ParseAddr("::ffff:10.0.0.1"); err == nil {
		if b := appendSocksAddr(nil, a.String(), 1); b[0] != 0x01 {
			t.Errorf("a mapped IPv4 address went as ATYP %d", b[0])
		}
	}
}

// A datagram from another address than the client's is dropped, even before
// the client has sent anything (it must not take the client's place).
func TestUDPAssociateOnlyTheClientsAddress(t *testing.T) {
	proxy, d := startUDPServer(t)
	_, relay := associate(t, proxy, 0)
	stranger, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	if err != nil {
		t.Skipf("no second loopback address here: %v", err)
	}
	defer stranger.Close()
	if _, err := stranger.WriteToUDP(udpDatagram("192.0.2.9", 9, "not mine"), relay); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := receive(t, stranger, 300*time.Millisecond); ok {
		t.Fatal("a datagram from another address was relayed")
	}
	u, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	if _, err := u.WriteToUDP(udpDatagram("192.0.2.9", 9, "mine"), relay); err != nil {
		t.Fatal(err)
	}
	if _, data, ok := receive(t, u, 3*time.Second); !ok || data != "echo:mine" {
		t.Fatalf("the client's own datagram after a stranger's: %q %v", data, ok)
	}
	if got := d.dialed(); len(got) != 1 {
		t.Fatalf("dialed %v", got)
	}
}
