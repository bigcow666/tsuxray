// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

type fakeInjector struct{ got [][]byte }

func (f *fakeInjector) Inject(p []byte) { f.got = append(f.got, append([]byte(nil), p...)) }

// tcp4 builds an IPv4 TCP packet header (no payload) between two addresses.
func tcp4(src, dst string, sp, dp uint16, flags byte) []byte {
	p := make([]byte, 40)
	p[0] = 0x45
	binary.BigEndian.PutUint16(p[2:4], 40)
	p[8] = 64
	p[9] = 6
	copy(p[12:16], net.ParseIP(src).To4())
	copy(p[16:20], net.ParseIP(dst).To4())
	binary.BigEndian.PutUint16(p[20:22], sp)
	binary.BigEndian.PutUint16(p[22:24], dp)
	p[32] = 5 << 4
	p[33] = flags
	return p
}

func tcp6(src, dst string, sp, dp uint16, flags byte) []byte {
	p := make([]byte, 60)
	p[0] = 0x60
	binary.BigEndian.PutUint16(p[4:6], 20)
	p[6] = 6
	p[7] = 64
	copy(p[8:24], net.ParseIP(src).To16())
	copy(p[24:40], net.ParseIP(dst).To16())
	binary.BigEndian.PutUint16(p[40:42], sp)
	binary.BigEndian.PutUint16(p[42:44], dp)
	p[52] = 5 << 4
	p[53] = flags
	return p
}

func TestStreamRouterPlacesConnectionsAtTheirFirstPacket(t *testing.T) {
	inj := &fakeInjector{}
	r := newStreamRouter(inj, true, true)
	opener := &fakeOpener{avail: true}
	r.setOpener(opener)

	// A new connection while the exit takes streams: every packet of it goes
	// to the engine, none to the tunnel.
	if r.RouteOutbound(tcp4("10.0.0.2", "93.184.216.34", 50000, 443, tcpSYN)) {
		t.Fatal("a SYN while the exit takes streams went to the tunnel")
	}
	if r.RouteOutbound(tcp4("10.0.0.2", "93.184.216.34", 50000, 443, tcpACK)) {
		t.Fatal("the connection's next packet went to the tunnel")
	}
	if len(inj.got) != 2 {
		t.Fatalf("%d packets reached the engine, want 2", len(inj.got))
	}

	// A packet of a connection that began before: the tunnel's.
	if !r.RouteOutbound(tcp4("10.0.0.2", "93.184.216.34", 50001, 443, tcpACK)) {
		t.Fatal("a connection from before was taken out of the tunnel")
	}

	// A connection begun while there were no streams stays in the tunnel when
	// they come.
	opener.avail = false
	if !r.RouteOutbound(tcp4("10.0.0.2", "1.1.1.1", 50002, 80, tcpSYN)) {
		t.Fatal("a SYN with no streams did not go to the tunnel")
	}
	opener.avail = true
	if !r.RouteOutbound(tcp4("10.0.0.2", "1.1.1.1", 50002, 80, tcpACK)) {
		t.Fatal("a connection placed in the tunnel moved to the streams")
	}

	// A SYN-ACK is not a new connection; UDP and IPv6 TCP as their kinds say.
	if !r.RouteOutbound(tcp4("10.0.0.2", "8.8.8.8", 50003, 80, tcpSYN|tcpACK)) {
		t.Fatal("a SYN-ACK opened a stream")
	}
	udp := tcp4("10.0.0.2", "8.8.8.8", 5353, 53, 0)
	udp[9] = 17
	if !r.RouteOutbound(udp) {
		t.Fatal("UDP left the tunnel")
	}
	if r.RouteOutbound(tcp6("fd00::2", "2001:db8::1", 50004, 443, tcpSYN)) {
		t.Fatal("an IPv6 SYN while the exit takes streams went to the tunnel")
	}
	if len(inj.got) != 3 {
		t.Fatalf("%d packets reached the engine, want 3", len(inj.got))
	}
}

func TestStreamRouterForgetsClosedAndIdleConnections(t *testing.T) {
	r := newStreamRouter(&fakeInjector{}, true, true)
	r.setOpener(&fakeOpener{avail: true})
	now := time.Unix(1000, 0)
	r.now = func() time.Time { return now }
	r.RouteOutbound(tcp4("10.0.0.2", "1.2.3.4", 40000, 443, tcpSYN))
	r.RouteOutbound(tcp4("10.0.0.2", "1.2.3.4", 40000, 443, tcpFIN|tcpACK))
	r.RouteOutbound(tcp4("10.0.0.2", "1.2.3.5", 40001, 443, tcpSYN))
	now = now.Add(2 * time.Minute)
	r.RouteOutbound(tcp4("10.0.0.2", "1.2.3.6", 40002, 443, tcpSYN)) // sweeps
	r.mu.Lock()
	n := len(r.flows)
	r.mu.Unlock()
	if n != 2 {
		t.Fatalf("%d connections remembered after one closed two minutes ago, want 2", n)
	}
	now = now.Add(flowIdle + time.Minute)
	r.RouteOutbound(tcp4("10.0.0.2", "1.2.3.7", 40003, 443, tcpSYN))
	r.mu.Lock()
	n = len(r.flows)
	r.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d connections remembered after the idle limit, want 1 (the newest)", n)
	}
}

func TestTCPFlowRefusesWhatItCannotRead(t *testing.T) {
	frag := tcp4("10.0.0.2", "1.2.3.4", 1, 2, tcpSYN)
	binary.BigEndian.PutUint16(frag[6:8], 100) // a later fragment
	short := tcp4("10.0.0.2", "1.2.3.4", 1, 2, tcpSYN)[:30]
	ext := tcp6("fd00::2", "2001:db8::1", 1, 2, tcpSYN)
	ext[6] = 0 // a hop-by-hop header first
	for name, p := range map[string][]byte{"later fragment": frag, "short": short, "extension header": ext, "empty": nil} {
		if _, _, ok := tcpFlow(p); ok {
			t.Errorf("%s: read as TCP", name)
		}
	}
}

// fakeDatagramOpener is a fakeOpener that also carries UDP.
type fakeDatagramOpener struct {
	fakeOpener
	dgAvail bool
	flows   []string
	sent    [][]byte
}

func (f *fakeDatagramOpener) DatagramsAvailable() bool { return f.dgAvail }
func (f *fakeDatagramOpener) OpenUDP(addr string) (relay.DatagramFlow, error) {
	f.flows = append(f.flows, addr)
	return &fakeFlow{o: f}, nil
}

type fakeFlow struct{ o *fakeDatagramOpener }

func (f *fakeFlow) SendDatagram(p []byte) error {
	f.o.sent = append(f.o.sent, append([]byte(nil), p...))
	return nil
}
func (f *fakeFlow) ReadDatagram() ([]byte, error)   { return []byte("back"), nil }
func (f *fakeFlow) SetReadDeadline(time.Time) error { return nil }
func (f *fakeFlow) Close() error                    { return nil }

// udp4 builds an IPv4 UDP packet with an 8-byte payload.
func udp4(src, dst string, sp, dp uint16) []byte {
	p := make([]byte, 36)
	p[0] = 0x45
	binary.BigEndian.PutUint16(p[2:4], 36)
	p[8] = 64
	p[9] = 17
	copy(p[12:16], net.ParseIP(src).To4())
	copy(p[16:20], net.ParseIP(dst).To4())
	binary.BigEndian.PutUint16(p[20:22], sp)
	binary.BigEndian.PutUint16(p[22:24], dp)
	binary.BigEndian.PutUint16(p[24:26], 16)
	return p
}

// UDP flows go to the engine, to become datagrams on streams, when the exit
// takes them and the config lets them -- placed at their first packet like
// TCP's -- but DNS stays in the tunnel; and either kind stays there when the
// config says so.
func TestStreamRouterPlacesUDPFlows(t *testing.T) {
	quic := udp4("10.0.0.2", "1.2.3.4", 50000, 443)
	dns := udp4("10.0.0.2", "1.1.1.1", 50001, 53)
	syn := tcp4("10.0.0.2", "1.2.3.4", 40000, 443, tcpSYN)
	for _, c := range []struct {
		tcp, udp, dg bool
		quic, syn    bool // to the engine
	}{
		{true, true, true, true, true},
		{true, true, false, false, true}, // the exit takes streams but no datagrams
		{true, false, true, false, true}, // streams.udp = false
		{false, true, true, true, false}, // streams.tcp = false
	} {
		inj := &fakeInjector{}
		r := newStreamRouter(inj, c.tcp, c.udp)
		r.setOpener(&fakeDatagramOpener{fakeOpener: fakeOpener{avail: true}, dgAvail: c.dg})
		gotQUIC := !r.RouteOutbound(quic)
		gotDNS := !r.RouteOutbound(dns)
		gotSYN := !r.RouteOutbound(syn)
		if gotQUIC != c.quic || gotSYN != c.syn || gotDNS {
			t.Errorf("tcp=%v udp=%v datagrams=%v: QUIC to the engine %v, SYN %v, DNS %v", c.tcp, c.udp, c.dg, gotQUIC, gotSYN, gotDNS)
		}
		// The flow keeps its place: a later packet goes where its first went.
		if later := !r.RouteOutbound(quic); later != c.quic {
			t.Errorf("tcp=%v udp=%v datagrams=%v: the flow's second packet went elsewhere", c.tcp, c.udp, c.dg)
		}
	}
}

// The engine's UDP dial opens a datagram flow; a write is one datagram, a
// read one back.
func TestStreamRouterDialsUDPAsDatagrams(t *testing.T) {
	r := newStreamRouter(&fakeInjector{}, true, true)
	o := &fakeDatagramOpener{fakeOpener: fakeOpener{avail: true}, dgAvail: true}
	r.setOpener(o)
	c, err := r.DialContext(context.Background(), "udp", "1.2.3.4:443")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	n, err := c.Read(buf)
	if err != nil || string(buf[:n]) != "back" {
		t.Fatalf("read %q, %v", buf[:n], err)
	}
	if len(o.flows) != 1 || o.flows[0] != "1.2.3.4:443" || len(o.sent) != 1 || string(o.sent[0]) != "hello" {
		t.Fatalf("flows %v, sent %q", o.flows, o.sent)
	}
}
