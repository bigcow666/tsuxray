// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// to6 is the start of an IPv6 packet for dst.
func to6(dst string) []byte {
	pkt := make([]byte, 60)
	pkt[0], pkt[5], pkt[6] = 0x60, 20, 6
	a := netip.MustParseAddr(dst).As16()
	copy(pkt[24:], a[:])
	return pkt
}

// IPv6 through the tunnel is said twice, by route.ipv6 and by the address
// the adapter has for it, and a config that says it once is refused with
// the other half named.
func TestIPv6ThroughTheTunnelIsSaidInBothPlaces(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	config := func(tunAddr, route string) error {
		return validateYamabikoDoc(mustDoc(t, "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ntun-addr = \""+tunAddr+"\"\n"+route))
	}
	const carried = "[route]\nipv6 = \"tunnel\"\n"
	if err := config("10.9.0.2/24, fd09::2/64", carried); err != nil {
		t.Fatalf("both said: %v", err)
	}
	for name, c := range map[string]struct{ tunAddr, route, says string }{
		"the route alone":             {"10.9.0.2/24", carried, "needs the adapter's IPv6 address in tun-addr"},
		"the address alone":           {"10.9.0.2/24,fd09::2/64", "", `route.ipv6 = "tunnel"`},
		"the address, IPv6 refused":   {"10.9.0.2/24,fd09::2/64", "[route]\nipv6 = \"block\"\n", `route.ipv6 = "tunnel"`},
		"the address, IPv6 left out":  {"10.9.0.2/24,fd09::2/64", "[route]\nipv6 = \"direct\"\n", `route.ipv6 = "tunnel"`},
		"no IPv4 address":             {"fd09::2/64", carried, "usable IPv4 host prefix"},
		"two IPv6 addresses":          {"10.9.0.2/24,fd09::2/64,fd09::3/64", carried, "two addresses of one family"},
		"a link-local address":        {"10.9.0.2/24,fe80::2/64", carried, "not an IPv6 address an adapter can have"},
		"the unspecified address":     {"10.9.0.2/24,::/64", carried, "not an IPv6 address an adapter can have"},
		"a word that is none of them": {"10.9.0.2/24", "[route]\nipv6 = \"carry\"\n", `"block", "direct" or "tunnel"`},
	} {
		if err := config(c.tunAddr, c.route); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v; want an error that says %q", name, err, c.says)
		}
	}
	// Where the two are read from.
	doc := mustDoc(t, "tun-addr = \"10.9.0.2/24,fd09::2/64\"\n"+carried)
	if v4, v6 := tunAddrs(doc); v4.String() != "10.9.0.2/24" || v6.String() != "fd09::2/64" || !carryIPv6(doc) || blockIPv6(doc) {
		t.Fatalf("read back: %v, %v, carried %v, refused %v", v4, v6, carryIPv6(doc), blockIPv6(doc))
	}
	if doc := mustDoc(t, "tun-addr = \"10.9.0.2/24\"\n"); carryIPv6(doc) || !blockIPv6(doc) {
		t.Fatal("left out, IPv6 is not refused")
	}
}

// What an adapter's IPv6 says to its own link is not sent into the tunnel.
func TestWhatIsForTheLinkAloneIsNotCarried(t *testing.T) {
	v4 := make([]byte, 40)
	v4[0] = 0x45
	copy(v4[16:], []byte{224, 0, 0, 251})
	v4[24], v4[25] = 0xff, 0x80 // where an IPv6 packet has its destination, an IPv4 one has what it carries
	for name, c := range map[string]struct {
		pkt  []byte
		goes bool
	}{
		"to a global address":            {to6("2001:db8::1"), true},
		"to the adapter's own network":   {to6("fd09::1"), true},
		"to all nodes on the link":       {to6("ff02::1"), false},
		"to a multicast group elsewhere": {to6("ff0e::7"), false},
		"to a link-local address":        {to6("fe80::1"), false},
		"to the last link-local address": {to6("febf:ffff::1"), false},
		"to the address after those":     {to6("fec0::1"), true},
		"to the one before them":         {to6("fe7f:ffff::1"), true},
		"an IPv4 packet":                 {v4, true},
		"a header cut short":             {to6("ff02::1")[:39], true},
	} {
		if got := (linkOnly6{}).RouteOutbound(c.pkt); got != c.goes {
			t.Errorf("%s goes on: %v, want %v", name, got, c.goes)
		}
	}
	if !(linkOnly6{}).RouteInbound(to6("ff02::1")) {
		t.Error("what the tunnel brings is held back")
	}
}

// A rule about addresses names a lane for an IPv6 network as for an IPv4
// one, and a packet's lane is read from either header.
func TestALaneByAnIPv6Network(t *testing.T) {
	lanes := map[string]string{"work": "office"}
	nets, rest, err := splitLaneRules([]string{"cidr,2001:db8:7::/48,work", "cidr,2001:db8:7:1::/64,WORK", "cidr,203.0.113.0/24,work", "cidr,8.8.8.0/24,direct"}, lanes)
	if err != nil || len(nets) != 3 || len(rest) != 1 {
		t.Fatalf("split: %v, %v, %v", nets, rest, err)
	}
	if nets[0].net.String() != "2001:db8:7:1::/64" {
		t.Fatalf("the narrowest is not first: %v", nets)
	}
	if _, _, err := splitLaneRules([]string{"cidr,2001:db8:7::/200,work"}, lanes); err == nil {
		t.Fatal("a network that is none was taken")
	}
	routing := &laneRouting{nets: nets}
	for dst, want := range map[string]string{"2001:db8:7::9": "work", "2001:db8:8::9": "", "203.0.113.4": "work"} {
		if got := routing.ofAddr(netip.MustParseAddr(dst)); got != want {
			t.Errorf("%s goes by %q, want %q", dst, got, want)
		}
	}
	if got := routing.ofPacket(to6("2001:db8:7::9")); got != "work" {
		t.Errorf("an IPv6 packet goes by %q", got)
	}
	if got := routing.ofPacket(to6("2001:db8:7::9")[:39]); got != "" {
		t.Errorf("a header cut short goes by %q", got)
	}
	// With the desk, a list's networks are asked about too: they are IPv4,
	// and an IPv6 address is none of theirs.
	withDesk := &laneRouting{desk: names.New(names.Options{}), nets: nets}
	if got := withDesk.ofPacket(to6("2001:db8:7::9")); got != "work" {
		t.Errorf("with the desk, an IPv6 packet goes by %q", got)
	}
}

// Where the adapter is the system's and IPv6 is carried: the adapter is told
// its IPv6 address; a connection to an IPv6 address goes through the tunnel
// and is opened by the exit; a name that goes direct is told of no IPv6
// address; and what the adapter says to its own link stays out of the tunnel.
func TestRunTunnelCarriesIPv6(t *testing.T) {
	const password = "a test password, not used anywhere else"
	t.Setenv("TSUBASA_PASSWORD", "")
	page := strings.Repeat("the page behind the exit, over IPv6. ", 3000)
	siteLn, _ := listenSite(t)
	site := &httptest.Server{Listener: siteLn, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, page) })}}
	site.Start()
	defer site.Close()
	_, port, _ := net.SplitHostPort(siteLn.Addr().String())
	const far = "2001:db8::80" // where the site is, as the phone knows it
	var opened atomic.Int32
	toFar := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, p, _ := net.SplitHostPort(addr); host == far {
			opened.Add(1)
			addr = net.JoinHostPort("127.0.0.1", p)
		}
		return toSite(ctx, network, addr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srvConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srvConn.Close()
	beyond, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer beyond.Close()
	// What the exit sends on as packets, by the IPv6 address each is for.
	var mu sync.Mutex
	carried := map[string]int{}
	go func() {
		buf := make([]byte, 2048)
		for {
			n, _, err := beyond.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n >= 40 && buf[0]>>4 == 6 {
				mu.Lock()
				carried[netip.AddrFrom16([16]byte(buf[24:40])).String()]++
				mu.Unlock()
			}
		}
	}()
	go relay.NewServer(srvConn, beyond.LocalAddr().(*net.UDPAddr), relay.Config{
		PSK: pskFor(password), Win: sizing.Window{}, MaxWire: 1452, Policy: sizing.Auto, Streams: true, Dial: toFar,
	}).Run(ctx)

	r := startTunnelWith(t, fmt.Sprintf(`
exits = ["test=%s"]
password = %q
tun-addr = "10.9.0.2/24,fd09::2/64"
dns = ["198.51.100.53"]
window = "none"
calibrate = false

[route]
domestic = "none"
ipv6 = "tunnel"
rules = ["domain,direct.example,direct"]

[names]
auto = false
`, srvConn.LocalAddr(), password))
	if s := r.settings; !s.IPv6 || s.Address6 != "fd09::2" || s.Prefix6 != 64 || s.Address != "10.9.0.2" {
		t.Fatalf("what the adapter is to be given: %+v", s)
	}
	if err := r.phone.apps.AddAddress(netip.MustParseAddr("fd09::2")); err != nil {
		t.Fatal(err)
	}

	// A page over IPv6: through the tunnel, opened by the exit.
	if got := r.phone.fetch(t, net.JoinHostPort(far, port)); got != page {
		t.Fatalf("the page over IPv6: %d bytes, want %d", len(got), len(page))
	}
	if opened.Load() != 1 || r.directTCP(t) != 0 {
		t.Fatalf("the exit opened %d connections to the site, and %d were sent out from here", opened.Load(), r.directTCP(t))
	}

	// A name that goes direct has no IPv6 address: answered at once, with none.
	c, err := r.phone.apps.DialContext(context.Background(), "udp", "198.51.100.53:53")
	if err != nil {
		t.Fatal(err)
	}
	question := dnsQuestion(78, "direct.example")
	question[len(question)-3] = 28 // AAAA
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(question); err != nil {
		t.Fatal(err)
	}
	answer := make([]byte, 512)
	n, err := c.Read(answer)
	c.Close()
	if err != nil || n < 12 || binary.BigEndian.Uint16(answer) != 78 || answer[3]&0x0f != 0 || binary.BigEndian.Uint16(answer[6:]) != 0 {
		t.Fatalf("the answer about a direct name's IPv6 address: % x (%v), want one with no records", answer[:n], err)
	}

	// What is for the link alone is not carried; what is for the world is.
	packet := func(dst string) []byte {
		p := to6(dst)
		copy(p[8:24], net.ParseIP("fd09::2"))
		p[7] = 64
		binary.BigEndian.PutUint16(p[40:], 50000)
		binary.BigEndian.PutUint16(p[42:], 443)
		p[52], p[53] = 5<<4, 0x10 // a segment of a connection from before
		return p
	}
	for _, dst := range []string{"ff02::1", "fe80::1", "2001:db8::99"} {
		r.phone.out <- packet(dst)
	}
	// A new connection to the adapter's own IPv6 network goes as packets,
	// from this end's own address, and not as a stream the exit would open.
	own := packet("fd09::7")
	own[53] = 0x02 // a SYN
	r.phone.out <- own
	waitFor(t, "the packets for addresses beyond the link to pass the exit", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return carried["2001:db8::99"] > 0 && carried["fd09::7"] > 0
	})
	mu.Lock()
	defer mu.Unlock()
	if carried["ff02::1"]+carried["fe80::1"] != 0 {
		t.Fatalf("packets for the link alone went through the tunnel: %v", carried)
	}
}
