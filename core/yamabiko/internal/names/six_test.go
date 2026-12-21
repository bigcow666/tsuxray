// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const (
	far6  = "2001:db8::5"
	near6 = "2001:db8:1::9"
)

// carrying is a rig whose tunnel carries IPv6.
func carrying(t *testing.T, auto bool, rules *Rules) *rig {
	t.Helper()
	return newRigWith(t, auto, func(o *Options) {
		o.Refuse6, o.Carry6 = false, true
		if rules != nil {
			o.Rules = rules
		}
	})
}

// to6 is a TCP segment's worth of IPv6 header, for dst.
func to6(dst string) []byte {
	pkt := make([]byte, 60)
	pkt[0], pkt[6] = 0x60, 6
	binary.BigEndian.PutUint16(pkt[4:], 20)
	a := netip.MustParseAddr(dst).As16()
	copy(pkt[24:], a[:])
	return pkt
}

// With IPv6 carried, what goes direct goes by IPv4: a name a rule sends
// direct is told of no IPv6 address, and nobody is asked for one. A name
// that goes through the tunnel has its AAAA question go on.
func TestWithIPv6CarriedADirectNameHasNoIPv6Address(t *testing.T) {
	r := carrying(t, false, rules(t, "", "domain,direct.example,direct", "domain,proxy.example,proxy"))
	if r.desk.RouteOutbound(ask(t, 1, "direct.example", typeAAAA)) {
		t.Fatal("the AAAA question of a name that goes direct went on")
	}
	if e := r.world.wait(t, "answer direct.example"); !strings.Contains(e, "id=1 rcode=0 []") {
		t.Fatalf("answer %q", e)
	}
	if a, b := r.domestic.askedFor(), r.tunnel.askedFor(); len(a)+len(b) != 0 {
		t.Fatalf("resolvers were asked: %v %v", a, b)
	}
	if !r.desk.RouteOutbound(ask(t, 2, "proxy.example", typeAAAA)) {
		t.Fatal("the AAAA question of a name that goes through the tunnel was held back")
	}
	// Its A question is answered at home as ever.
	r.desk.RouteOutbound(ask(t, 3, "direct.example", typeA))
	r.world.wait(t, "answer direct.example", "id=3", "[203.0.113.2]")
	if s := r.desk.Snapshot(); s.Refused6 != 1 || s.Direct != 1 || s.Proxy != 1 || s.Questions != 3 {
		t.Fatalf("stats %+v", s)
	}
}

// A name not sorted yet: its AAAA question waits for the probe as its A
// question does. Found domestic, it is told of no IPv6 address and the
// tunnel's answer is dropped; found foreign, the tunnel's answer goes on.
func TestWithIPv6CarriedAnAAAAQuestionWaitsForTheProbe(t *testing.T) {
	r := carrying(t, true, nil)
	r.tunnel.release = make(chan struct{})
	home := ask(t, 11, "bilibili.com", typeAAAA)
	if !r.desk.RouteOutbound(home) {
		t.Fatal("the question itself did not go on meanwhile")
	}
	if r.desk.RouteInbound(back(t, home, near6)) {
		t.Fatal("the tunnel's AAAA answer was let through before the probe sorted the name")
	}
	away := ask(t, 12, "google.com", typeAAAA)
	r.desk.RouteOutbound(away)
	if r.desk.RouteInbound(back(t, away, far6)) {
		t.Fatal("the tunnel's AAAA answer was let through before the probe sorted the name")
	}
	close(r.tunnel.release)
	if e := r.world.wait(t, "answer bilibili.com", "id=11"); !strings.Contains(e, "rcode=0 []") {
		t.Fatalf("a name found domestic: %q", e)
	}
	r.world.wait(t, "answer google.com", "id=12", "["+far6+"]")
	if r.world.index(near6) >= 0 {
		t.Fatalf("the tunnel's answer for a domestic name reached the application: %q", r.world.snapshot())
	}
	// The probes asked for IPv4 addresses, as for a client at home.
	for _, asked := range r.tunnel.askedFor() {
		if !strings.HasSuffix(asked, " subnet") {
			t.Fatalf("the tunnel was asked %q", asked)
		}
	}
	// Sorted now: the one is answered with nothing at once, the other goes on.
	if r.desk.RouteOutbound(ask(t, 13, "bilibili.com", typeAAAA)) {
		t.Fatal("the AAAA question of a name sorted domestic went on")
	}
	r.world.wait(t, "answer bilibili.com", "id=13", "rcode=0 []")
	if r.desk.RouteOutbound(ask(t, 14, "www.bilibili.com", typeAAAA)) {
		t.Fatal("the AAAA question of a name of a site sorted domestic went on")
	}
	r.world.wait(t, "answer www.bilibili.com", "id=14", "rcode=0 []")
	if !r.desk.RouteOutbound(ask(t, 15, "google.com", typeAAAA)) {
		t.Fatal("the AAAA question of a name sorted foreign was held back")
	}
	if s := r.desk.Snapshot(); s.Refused6 != 3 || s.Foreign != 2 || s.Domestic != 0 {
		t.Fatalf("stats %+v", s)
	}
	for _, e := range r.world.snapshot() {
		if strings.HasPrefix(e, "route ") {
			t.Fatalf("a route was made: %q", e)
		}
	}
	// Without IPv6 carried, an AAAA question waits for nothing.
	plain := newRigWith(t, true, func(o *Options) { o.Refuse6 = false })
	plain.tunnel.release = make(chan struct{})
	defer close(plain.tunnel.release)
	q := ask(t, 16, "bilibili.com", typeAAAA)
	if !plain.desk.RouteOutbound(q) || !plain.desk.RouteInbound(back(t, q, near6)) {
		t.Fatal("an AAAA question or its answer was held where IPv6 is not carried")
	}
	if s := plain.desk.Snapshot(); s.Probes != 0 || s.Refused6 != 0 {
		t.Fatalf("where IPv6 is not carried, an AAAA question had a probe or no answer: %+v", s)
	}
}

// The IPv6 addresses a lane's name is answered with are the lane's, and no
// route is made for them: all of IPv6 is in the tunnel already.
func TestWithIPv6CarriedALanesNameHasItsIPv6Addresses(t *testing.T) {
	lanes := NewRules("media")
	for _, line := range []string{"suffix,media.example,media", "domain,direct.example,direct"} {
		if err := lanes.Add(line, ""); err != nil {
			t.Fatal(err)
		}
	}
	r := carrying(t, false, lanes)
	q := ask(t, 21, "media.example", typeAAAA)
	if !r.desk.RouteOutbound(q) || !r.desk.RouteInbound(back(t, q, far6)) {
		t.Fatal("a lane's AAAA question or its answer was held")
	}
	if got := r.desk.LaneOf(netip.MustParseAddr(far6)); got != "media" {
		t.Fatalf("the lane of %s is %q", far6, got)
	}
	if got := r.desk.Lane(to6(far6)); got != "media" {
		t.Fatalf("a packet for %s goes by %q", far6, got)
	}
	if got := r.desk.Lane(to6(near6)); got != "" {
		t.Fatalf("a packet for an address nobody was told of goes by %q", got)
	}
	// An address outside what is routed is none of the table's.
	q2 := ask(t, 22, "media.example", typeAAAA)
	r.desk.RouteOutbound(q2)
	r.desk.RouteInbound(back(t, q2, "fd00::7", "fe80::7", "::1"))
	for _, a := range []string{"fd00::7", "fe80::7", "::1"} {
		if got := r.desk.LaneOf(netip.MustParseAddr(a)); got != "" {
			t.Fatalf("the lane of %s is %q", a, got)
		}
	}
	if ev := r.world.snapshot(); len(ev) != 0 {
		t.Fatalf("something was routed or written: %q", ev)
	}
	// Where IPv6 is not carried, its addresses are not remembered.
	plain := newRigWith(t, false, func(o *Options) { o.Refuse6, o.Rules = false, lanes })
	q3 := ask(t, 23, "media.example", typeAAAA)
	plain.desk.RouteOutbound(q3)
	plain.desk.RouteInbound(back(t, q3, far6))
	if got := plain.desk.LaneOf(netip.MustParseAddr(far6)); got != "" {
		t.Fatalf("not carried, the lane of %s is %q", far6, got)
	}
}

// An IPv6 address never has a route outside the tunnel, whatever name
// resolved to it.
func TestAnIPv6AddressIsNeverRoutedOutside(t *testing.T) {
	direct, _ := NewSet([]string{"198.18.0.0/15"})
	tb := newTable(direct, nil, true)
	now := time.Unix(1_000_000, 0)
	six := []addrTTL{{netip.MustParseAddr(far6), 60}}
	if ch := tb.learn(now, "direct.example", Direct, true, six); len(ch) != 0 || len(tb.entries) != 0 {
		t.Fatalf("a name ruled direct on an IPv6 address: changes %v, %d entries", ch, len(tb.entries))
	}
	if ch := tb.learn(now, "proxy.example", Proxy, true, six); len(ch) != 0 || len(tb.entries) != 1 {
		t.Fatalf("a name ruled proxy on an IPv6 address: changes %v, %d entries", ch, len(tb.entries))
	}
	if ch := tb.learn(now, "direct.example", Direct, true, six); len(ch) != 0 {
		t.Fatalf("a name ruled direct on an IPv6 address held in the tunnel: changes %v", ch)
	}
	if ch := tb.sweep(now.Add(48 * time.Hour)); len(ch) != 0 {
		t.Fatalf("when it ran out: changes %v", ch)
	}
}

// A question asked of a resolver over IPv6 is read and answered as one asked
// over IPv4 is: the answer goes back as from that resolver.
func TestQuestionsAskedOverIPv6(t *testing.T) {
	r := carrying(t, false, rules(t, "", "suffix,ads.example,block", "domain,direct.example,direct"))
	app6, resolver6 := netip.MustParseAddrPort("[fd09::2]:50000"), netip.MustParseAddrPort("[2001:db8:53::1]:53")
	blocked, ok := buildUDP(app6, resolver6, query(t, 31, "x.ads.example", typeA))
	if !ok {
		t.Fatal("buildUDP")
	}
	if r.desk.RouteOutbound(blocked) {
		t.Fatal("a question over IPv6 about a blocked name went on")
	}
	r.world.wait(t, "answer x.ads.example [2001:db8:53::1]:53->[fd09::2]:50000 id=31 rcode=3")
	here, _ := buildUDP(app6, resolver6, query(t, 32, "direct.example", typeA))
	if r.desk.RouteOutbound(here) {
		t.Fatal("a question over IPv6 about a direct name went on")
	}
	r.world.wait(t, "answer direct.example [2001:db8:53::1]:53->[fd09::2]:50000 id=32", "[203.0.113.2]")
	// And an answer that comes back over IPv6 is read.
	lanes := NewRules("media")
	if err := lanes.Add("suffix,media.example,media", ""); err != nil {
		t.Fatal(err)
	}
	r2 := carrying(t, false, lanes)
	q, _ := buildUDP(app6, resolver6, query(t, 33, "media.example", typeAAAA))
	if got := r2.desk.Lane(q); got != "media" {
		t.Fatalf("a question over IPv6 for a lane's name goes by %q", got)
	}
	r2.desk.RouteOutbound(q)
	u, _ := parseUDP(q)
	a, _ := buildUDP(u.Dst, u.Src, answerTo(t, u.Payload, 60, far6))
	r2.desk.RouteInbound(a)
	if got := r2.desk.LaneOf(netip.MustParseAddr(far6)); got != "media" {
		t.Fatalf("after an answer over IPv6 the lane of %s is %q", far6, got)
	}
}

func TestUDPOverIPv6IsReadAndWritten(t *testing.T) {
	src, dst := netip.MustParseAddrPort("[2001:db8::1]:53"), netip.MustParseAddrPort("[fd09::2]:40001")
	for _, payload := range [][]byte{nil, []byte("x"), []byte("an even one."), make([]byte, 1200)} {
		pkt, ok := buildUDP(src, dst, payload)
		if !ok {
			t.Fatal("buildUDP")
		}
		d, ok := parseUDP(pkt)
		if !ok || d.Src != src || d.Dst != dst || string(d.Payload) != string(payload) {
			t.Fatalf("read back: %v %+v", ok, d)
		}
		// The checksum covers the addresses, the length and the protocol.
		if c := fold(sum16(pkt[40:], sum16(pkt[8:40], 17+uint32(len(pkt)-40)))); c != 0 {
			t.Fatalf("the checksum of a %d-byte datagram does not hold: %#x", len(payload), c)
		}
		if pkt[6] != 17 || pkt[7] == 0 || int(binary.BigEndian.Uint16(pkt[4:])) != 8+len(payload) {
			t.Fatalf("header: next %d, hops %d, length %d", pkt[6], pkt[7], binary.BigEndian.Uint16(pkt[4:]))
		}
	}
	pkt, _ := buildUDP(src, dst, []byte("payload"))
	for name, bad := range map[string][]byte{
		"cut short":           pkt[:len(pkt)-1],
		"not UDP":             func() []byte { p := append([]byte(nil), pkt...); p[6] = 6; return p }(),
		"an extension header": func() []byte { p := append([]byte(nil), pkt...); p[6] = 44; return p }(),
		"a wrong UDP length":  func() []byte { p := append([]byte(nil), pkt...); p[45]++; return p }(),
		"a wrong length":      func() []byte { p := append([]byte(nil), pkt...); p[5]--; return p }(),
	} {
		if _, ok := parseUDP(bad); ok {
			t.Errorf("%s: read as a datagram", name)
		}
	}
	if _, ok := buildUDP(src, netip.MustParseAddrPort("10.9.0.2:1"), nil); ok {
		t.Error("a packet from an IPv6 address to an IPv4 one was built")
	}
	if _, ok := buildUDP(netip.AddrPort{}, dst, nil); ok {
		t.Error("a packet from no address was built")
	}
	// An AAAA record holds sixteen bytes, and one of another length no address.
	q := query(t, 9, "x.example", typeAAAA)
	long := append(append([]byte(nil), answerTo(t, q, 60)...), 0xC0, dnsHeader, 0, typeAAAA, 0, classIN, 0, 0, 0, 60, 0, 17)
	long = append(long, make([]byte, 17)...)
	binary.BigEndian.PutUint16(long[6:], 1)
	if _, _, _, _, addrs, ok := parseResponse(long); !ok || len(addrs) != 0 {
		t.Errorf("an AAAA record of seventeen bytes: read %v, addresses %v", ok, addrs)
	}
	if _, _, _, _, addrs, ok := parseResponse(answerTo(t, q, 60, far6, "203.0.113.9")); !ok || len(addrs) != 2 || addrs[0].Addr != netip.MustParseAddr(far6) {
		t.Errorf("an answer with both kinds of record: %v", addrs)
	}
	if dst, ok := Destination(pkt); !ok || dst != netip.MustParseAddr("fd09::2") {
		t.Errorf("Destination: %v %v", dst, ok)
	}
	if _, ok := Destination(pkt[:39]); ok {
		t.Error("Destination read a header cut short")
	}
}
