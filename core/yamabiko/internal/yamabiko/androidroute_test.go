// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/binary"
	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/relay"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Packet builders for the router tests: checksums are left zero, as the
// router (like tcpFlow and udpFlow) does not read them.

func ipv4Packet(proto byte, src, dst string, payload []byte) []byte {
	pkt := make([]byte, 20+len(payload))
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:], uint16(len(pkt)))
	pkt[8] = 64
	pkt[9] = proto
	s, d := netip.MustParseAddr(src).As4(), netip.MustParseAddr(dst).As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	copy(pkt[20:], payload)
	return pkt
}

func udpPacket(src, dst string, sport, dport uint16, payload []byte) []byte {
	u := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint16(u[0:], sport)
	binary.BigEndian.PutUint16(u[2:], dport)
	binary.BigEndian.PutUint16(u[4:], uint16(len(u)))
	copy(u[8:], payload)
	return ipv4Packet(17, src, dst, u)
}

func tcpPacket(src, dst string, sport, dport uint16, flags byte) []byte {
	t := make([]byte, 20)
	binary.BigEndian.PutUint16(t[0:], sport)
	binary.BigEndian.PutUint16(t[2:], dport)
	t[12] = 5 << 4
	t[13] = flags
	return ipv4Packet(6, src, dst, t)
}

func ipv6Packet(next byte, src, dst string, payload []byte) []byte {
	pkt := make([]byte, 40+len(payload))
	pkt[0] = 0x60
	binary.BigEndian.PutUint16(pkt[4:], uint16(len(payload)))
	pkt[6] = next
	pkt[7] = 64
	s, d := netip.MustParseAddr(src).As16(), netip.MustParseAddr(dst).As16()
	copy(pkt[8:24], s[:])
	copy(pkt[24:40], d[:])
	copy(pkt[40:], payload)
	return pkt
}

func androidDNSQuestion(id uint16, name string, qtype uint16) []byte {
	msg := make([]byte, 12)
	binary.BigEndian.PutUint16(msg[0:], id)
	binary.BigEndian.PutUint16(msg[2:], 0x0100) // RD
	binary.BigEndian.PutUint16(msg[4:], 1)
	for _, label := range splitName(name) {
		msg = append(msg, byte(len(label)))
		msg = append(msg, label...)
	}
	msg = append(msg, 0)
	msg = binary.BigEndian.AppendUint16(msg, qtype)
	msg = binary.BigEndian.AppendUint16(msg, 1)
	return msg
}

func splitName(name string) []string {
	var out []string
	start := 0
	for i := 0; i < len(name); i++ {
		if name[i] == '.' {
			out = append(out, name[start:i])
			start = i + 1
		}
	}
	return append(out, name[start:])
}

// dnsAnswer is a response to the question, its A records under a
// compression pointer to the question name, as resolvers send them.
func dnsAnswer(id uint16, name string, ttl uint32, addrs ...string) []byte {
	msg := androidDNSQuestion(id, name, 1)
	binary.BigEndian.PutUint16(msg[2:], 0x8180) // QR RD RA
	binary.BigEndian.PutUint16(msg[6:], uint16(len(addrs)))
	for _, a := range addrs {
		msg = append(msg, 0xC0, 0x0C) // pointer to the question name
		msg = binary.BigEndian.AppendUint16(msg, 1)
		msg = binary.BigEndian.AppendUint16(msg, 1)
		msg = binary.BigEndian.AppendUint32(msg, ttl)
		msg = binary.BigEndian.AppendUint16(msg, 4)
		ip := netip.MustParseAddr(a).As4()
		msg = append(msg, ip[:]...)
	}
	return msg
}

// recordingInjector is locked (3893 test harness only, as
// 3892 had it): dnsRetry and ask goroutines inject while the
// test goroutine reads, which -race rightly flagged on the
// 3891 baseline. No production behaviour rides on this.
type recordingInjector struct {
	mu   sync.Mutex
	pkts [][]byte
}

func (f *recordingInjector) Inject(pkt []byte) {
	f.mu.Lock()
	f.pkts = append(f.pkts, append([]byte(nil), pkt...))
	f.mu.Unlock()
}

func (f *recordingInjector) Has(src, dst netip.AddrPort) bool { return false }

func testRouter(mode androidMode, blockIPv6 bool) (*androidRouter, *recordingInjector, *[][]byte) {
	ipv6 := routeIPv6Direct
	if blockIPv6 {
		ipv6 = routeIPv6Block
	}
	direct := &recordingInjector{}
	var back [][]byte
	ranges := newIPRanges([]netip.Prefix{
		netip.MustParsePrefix("203.0.113.0/24"), // stands in for the China list
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.0.0/16"),
	})
	manual, err := parseManualRules([]string{"suffix,baidu.com,direct"})
	if err != nil {
		panic(err)
	}
	r := newAndroidRouter(mode, ipv6, ranges, manual, suffixSet{"example.cn": true},
		func(pkt []byte) error { back = append(back, append([]byte(nil), pkt...)); return nil })
	r.direct = direct
	return r, direct, &back
}

const tunSrc = "172.19.0.1"

func TestAndroidSplitByAddress(t *testing.T) {
	r, direct, _ := testRouter(androidSplit, true)
	cases := []struct {
		dst    string
		tunnel bool
	}{
		{"203.0.113.9", false}, // in the direct ranges
		{"198.51.100.9", true}, // outside them
		{"192.168.1.1", false}, // private
		{"10.1.2.3", false},    // private
		{"8.8.8.8", true},      // a resolver outside the ranges: tunnelled
		{"224.0.0.251", false}, // multicast: dropped, neither
		{"255.255.255.255", false},
	}
	for i, c := range cases {
		before := len(direct.pkts)
		got := r.RouteOutbound(udpPacket(tunSrc, c.dst, uint16(40000+i), 8443, []byte("x"))) // placement by address (QUIC placement has its own test below)
		if got != c.tunnel {
			t.Errorf("%s: tunnel=%v, want %v", c.dst, got, c.tunnel)
		}
		injected := len(direct.pkts) > before
		if c.tunnel && injected {
			t.Errorf("%s: tunnelled but also injected direct", c.dst)
		}
		if !c.tunnel && c.dst != "224.0.0.251" && c.dst != "255.255.255.255" && !injected {
			t.Errorf("%s: direct but not injected", c.dst)
		}
		if (c.dst == "224.0.0.251" || c.dst == "255.255.255.255") && injected {
			t.Errorf("%s: dropped packet was injected", c.dst)
		}
	}
	// ICMP has no flow: placed by address each time.
	if r.RouteOutbound(ipv4Packet(1, tunSrc, "203.0.113.9", make([]byte, 8))) {
		t.Error("ICMP to a direct address was tunnelled")
	}
	if !r.RouteOutbound(ipv4Packet(1, tunSrc, "198.51.100.9", make([]byte, 8))) {
		t.Error("ICMP to an outside address was not tunnelled")
	}
	// Garbage is dropped.
	if r.RouteOutbound([]byte{0x50, 1, 2, 3}) || r.RouteOutbound(nil) {
		t.Error("a non-IP packet was tunnelled")
	}
}

func TestAndroidGlobalAndDirect(t *testing.T) {
	r, direct, _ := testRouter(androidGlobal, true)
	for _, dst := range []string{"203.0.113.9", "192.168.1.1", "8.8.8.8"} {
		if !r.RouteOutbound(udpPacket(tunSrc, dst, 40000, 8443, []byte("x"))) {
			t.Errorf("global: %s was not tunnelled", dst)
		}
	}
	if len(direct.pkts) != 0 {
		t.Errorf("global: %d packets went direct", len(direct.pkts))
	}
	if r.RouteOutbound(udpPacket(tunSrc, "224.0.0.251", 40000, 5353, []byte("x"))) {
		t.Error("global: multicast was tunnelled")
	}

	r, direct, _ = testRouter(androidDirect, true)
	for _, dst := range []string{"203.0.113.9", "8.8.8.8"} {
		if r.RouteOutbound(udpPacket(tunSrc, dst, 40000, 8443, []byte("x"))) {
			t.Errorf("direct: %s was tunnelled", dst)
		}
	}
	if len(direct.pkts) != 2 {
		t.Errorf("direct: %d packets injected, want 2", len(direct.pkts))
	}
}

func TestAndroidIPv6(t *testing.T) {
	udp6 := func() []byte {
		u := make([]byte, 8)
		binary.BigEndian.PutUint16(u[0:], 40000)
		binary.BigEndian.PutUint16(u[2:], 443)
		return ipv6Packet(17, "fd00::2", "2606:4700:4700::1111", u)
	}
	tcp6 := func() []byte {
		tc := make([]byte, 20)
		binary.BigEndian.PutUint16(tc[0:], 40000)
		binary.BigEndian.PutUint16(tc[2:], 443)
		tc[12] = 5 << 4
		tc[13] = tcpSYN
		return ipv6Packet(6, "fd00::2", "2606:4700:4700::1111", tc)
	}

	// split/global with block: refused here, a reset for TCP and an
	// ICMPv6 error for UDP, nothing tunnelled or injected.
	for _, mode := range []androidMode{androidSplit, androidGlobal} {
		r, direct, back := testRouter(mode, true)
		if r.RouteOutbound(tcp6()) || r.RouteOutbound(udp6()) {
			t.Errorf("%s/block: an IPv6 packet was tunnelled", mode)
		}
		if len(direct.pkts) != 0 {
			t.Errorf("%s/block: an IPv6 packet went direct", mode)
		}
		if len(*back) != 2 {
			t.Fatalf("%s/block: %d refusals written back, want 2", mode, len(*back))
		}
		if (*back)[0][6] != 6 || (*back)[0][40+13]&tcpRST == 0 {
			t.Errorf("%s/block: the TCP refusal is not a reset: %v", mode, (*back)[0][:60])
		}
		if (*back)[1][6] != 58 {
			t.Errorf("%s/block: the UDP refusal is not ICMPv6 (next header %d)", mode, (*back)[1][6])
		}
	}
	// route.ipv6 = direct, and direct mode either way: the direct engine.
	for _, tc := range []struct {
		mode  androidMode
		block bool
	}{{androidSplit, false}, {androidGlobal, false}, {androidDirect, true}, {androidDirect, false}} {
		r, direct, back := testRouter(tc.mode, tc.block)
		if r.RouteOutbound(udp6()) {
			t.Errorf("%s/block=%v: an IPv6 packet was tunnelled", tc.mode, tc.block)
		}
		if len(direct.pkts) != 1 || len(*back) != 0 {
			t.Errorf("%s/block=%v: injected %d, refusals %d, want 1 and 0", tc.mode, tc.block, len(direct.pkts), len(*back))
		}
	}
}

func TestAndroidDNSLearning(t *testing.T) {
	r, direct, _ := testRouter(androidSplit, true)
	now := time.Now()
	r.now = func() time.Time { return now }

	// A question about a direct name, addressed to a tunnelled resolver:
	// steered to the domestic resolver and direct, and remembered under it.
	q := udpPacket(tunSrc, "1.1.1.1", 53000, 53, androidDNSQuestion(0x1234, "www.baidu.com", 1))
	if r.RouteOutbound(q) {
		t.Fatal("the DNS question was tunnelled")
	}
	if got := netip.AddrFrom4([4]byte(direct.pkts[len(direct.pkts)-1][16:20])); got != dnsDirectResolver {
		t.Fatalf("the question went direct to %v, want the domestic resolver %v", got, dnsDirectResolver)
	}
	// Before the answer, the address it will name is tunnelled.
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.20", 41000, 443, tcpSYN)) {
		t.Fatal("an unlearned address was not tunnelled")
	}
	// The answer comes back from the domestic resolver through the direct
	// engine: learned, and its source restored to the resolver addressed.
	ans := udpPacket("223.5.5.5", tunSrc, 53, 53000, dnsAnswer(0x1234, "www.baidu.com", 60, "198.51.100.20", "198.51.100.21"))
	r.rewriteInbound(ans)
	if got := netip.AddrFrom4([4]byte(ans[12:16])); got.String() != "1.1.1.1" {
		t.Fatalf("the answer's source is %v, want the addressed resolver 1.1.1.1", got)
	}
	before := len(direct.pkts)
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.20", 41001, 443, tcpSYN)) {
		t.Error("a learned address was tunnelled")
	}
	if r.RouteOutbound(udpPacket(tunSrc, "198.51.100.21", 41002, 443, []byte("x"))) {
		t.Error("the second learned address was tunnelled")
	}
	if len(direct.pkts) != before+2 {
		t.Errorf("%d packets injected direct, want 2", len(direct.pkts)-before)
	}
	// The connection placed before the answer stays in the tunnel.
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.20", 41000, 443, tcpACK)) {
		t.Error("a connection under way moved direct when its address was learned")
	}
	// The TTL was 60s but the floor holds it direct for learnMin; past
	// that, a new connection is tunnelled again, while the direct
	// connection under way stays direct.
	now = now.Add(learnMin + time.Minute)
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.20", 41003, 443, tcpSYN)) {
		t.Error("an expired learned address stayed direct for a new connection")
	}
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.20", 41001, 443, tcpACK)) {
		t.Error("a direct connection under way moved to the tunnel when its address expired")
	}
}

func TestAndroidDNSLearningRefusals(t *testing.T) {
	r, _, _ := testRouter(androidSplit, true)
	ask := func(id uint16, name string, qtype uint16) {
		r.RouteOutbound(udpPacket(tunSrc, "1.1.1.1", 53000, 53, androidDNSQuestion(id, name, qtype)))
	}
	answer := func(id uint16, name, addr string) {
		// From the tunnel resolver: where a question that was not steered
		// direct is answered.
		r.RouteInbound(udpPacket("1.1.1.1", tunSrc, 53, 53000, dnsAnswer(id, name, 300, addr)))
	}
	answerDirect := func(id uint16, name, addr string) {
		r.rewriteInbound(udpPacket("223.5.5.5", tunSrc, 53, 53000, dnsAnswer(id, name, 300, addr)))
	}
	learned := func(addr string) bool {
		return !r.RouteOutbound(udpPacket(tunSrc, addr, 42000, 8443, []byte("x")))
	}

	// A name under no direct suffix teaches nothing.
	ask(1, "www.google.com", 1)
	answer(1, "www.google.com", "198.51.100.30")
	if learned("198.51.100.30") {
		t.Error("a non-direct name's answer was learned")
	}
	// Nor does a suffix lookalike.
	ask(2, "notbaidu.com", 1)
	answer(2, "notbaidu.com", "198.51.100.31")
	ask(3, "baidu.com.evil.example", 1)
	answer(3, "baidu.com.evil.example", "198.51.100.32")
	if learned("198.51.100.31") || learned("198.51.100.32") {
		t.Error("a suffix lookalike's answer was learned")
	}
	// An answer to a question never asked (or with another ID) teaches
	// nothing.
	answer(99, "www.baidu.com", "198.51.100.33")
	ask(4, "www.baidu.com", 1)
	answer(5, "www.baidu.com", "198.51.100.34")
	if learned("198.51.100.33") || learned("198.51.100.34") {
		t.Error("an unremembered answer was learned")
	}
	// An AAAA question is not remembered: its answer carries no A record
	// to learn from, and IPv6 is not tunnelled anyway.
	ask(6, "www.baidu.com", 28)
	answerDirect(6, "www.baidu.com", "198.51.100.35")
	if learned("198.51.100.35") {
		t.Error("an AAAA question's answer was learned")
	}
	// The suffix itself, and a name under the other suffix, do learn.
	ask(7, "baidu.com", 1)
	answerDirect(7, "baidu.com", "198.51.100.36")
	ask(8, "a.b.example.cn", 1)
	answerDirect(8, "a.b.example.cn", "203.0.113.37")
	if !learned("198.51.100.36") || !learned("203.0.113.37") {
		t.Error("a direct name's answer was not learned")
	}
	// In global mode a manual direct rule still wins: steered to the
	// domestic resolver, learned, and placed direct.
	gr, gdirect, _ := testRouter(androidGlobal, true)
	if gr.RouteOutbound(udpPacket(tunSrc, "1.1.1.1", 53000, 53, androidDNSQuestion(1, "www.baidu.com", 1))) {
		t.Error("global mode tunnelled a manually direct question")
	}
	gr.rewriteInbound(udpPacket("223.5.5.5", tunSrc, 53, 53000, dnsAnswer(1, "www.baidu.com", 300, "198.51.100.40")))
	if gr.RouteOutbound(udpPacket(tunSrc, "198.51.100.40", 42000, 8443, []byte("x"))) {
		t.Error("global mode did not place a manually direct address direct")
	}
	_ = gdirect
}

func TestAndroidDNSParseMalformed(t *testing.T) {
	good := dnsAnswer(7, "www.baidu.com", 60, "198.51.100.20")
	if id, name, addrs, ok := parseDNSResponse(good); !ok || id != 7 || name != "www.baidu.com" ||
		len(addrs) != 1 || addrs[0].addr.String() != "198.51.100.20" || addrs[0].ttl != 60 {
		t.Fatalf("a good answer parsed as %d %q %v %v", id, name, addrs, ok)
	}
	for i := 0; i < len(good); i++ {
		// Every truncation: no panic, and nothing half-learned.
		_, _, _, _ = parseDNSResponse(good[:i])
		_, _, _, _ = parseDNSQuery(good[:i])
	}
	loop := androidDNSQuestion(1, "www.baidu.com", 1)
	loop[12], loop[13] = 0xC0, 12 // the name points at itself
	if _, _, _, ok := parseDNSQuery(loop); ok {
		t.Error("a pointer loop parsed as a question")
	}
	reserved := androidDNSQuestion(1, "www.baidu.com", 1)
	reserved[12] = 0x80
	if _, _, _, ok := parseDNSQuery(reserved); ok {
		t.Error("a reserved label type parsed as a question")
	}
}

func TestIPRanges(t *testing.T) {
	r := newIPRanges([]netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("10.128.0.0/9"), // inside the first
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("192.169.0.0/16"), // adjacent: merged
		netip.MustParsePrefix("203.0.113.7/32"),
		netip.MustParsePrefix("2001:db8::/32"), // not IPv4: passed over
	})
	for addr, want := range map[string]bool{
		"9.255.255.255": false, "10.0.0.0": true, "10.255.255.255": true,
		"11.0.0.0": false, "192.167.255.255": false, "192.168.0.1": true,
		"192.169.255.255": true, "192.170.0.0": false,
		"203.0.113.7": true, "203.0.113.8": false,
	} {
		if got := r.contains(netip.MustParseAddr(addr)); got != want {
			t.Errorf("contains(%s) = %v, want %v", addr, got, want)
		}
	}
	if r.len() != 3 {
		t.Errorf("%d merged ranges, want 3", r.len())
	}
}

func TestSuffixSetAndLoad(t *testing.T) { // smart-domains file
	path := filepath.Join(t.TempDir(), "smart-domains.txt")
	content := "# a comment\n\nBaidu.COM\n.example.cn. \nwww.example.org # trailing\nnot a name!\nfoo_bar.example\ncom\nbaidu\ncn\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	set, skipped, err := loadSuffixFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// com and baidu are bare labels (whole TLDs as suffixes) and are
	// skipped; cn is kept bare.
	if skipped != 3 || len(set) != 5 {
		t.Fatalf("loaded %d suffixes, %d skipped; want 5 and 3 (%v)", len(set), skipped, set)
	}
	for name, want := range map[string]bool{
		"baidu.com": true, "www.baidu.com": true, "notbaidu.com": false,
		"baidu.com.evil.example": false, "a.example.cn": true,
		"www.example.org": true, "example.org": false,
		"anything.cn": true, "anything.com": false, "www.baidu": false,
	} {
		if got := set.contains(name); got != want {
			t.Errorf("contains(%q) = %v, want %v", name, got, want)
		}
	}
	if _, _, err := loadSuffixFile(filepath.Join(t.TempDir(), "absent.txt")); err == nil {
		t.Error("a missing file loaded without error")
	}
}

func TestParseAndroidMode(t *testing.T) {
	for raw, want := range map[string]androidMode{
		"": androidSplit, "split": androidSplit, " Global ": androidGlobal, "direct": androidDirect,
	} {
		got, err := parseAndroidMode(raw)
		if err != nil || got != want {
			t.Errorf("parseAndroidMode(%q) = %v, %v; want %v", raw, got, err, want)
		}
	}
	if _, err := parseAndroidMode("rule"); err == nil {
		t.Error("an unknown mode parsed without error")
	}
}

func dstOf(pkt []byte) string { return netip.AddrFrom4([4]byte(pkt[16:20])).String() }
func srcOf(pkt []byte) string { return netip.AddrFrom4([4]byte(pkt[12:16])).String() }

// DNS steering: the resolver that answers is chosen by the name, not by
// the address the system was configured with, and the answer comes back
// from the address that was addressed.
func TestAndroidDNSSteering(t *testing.T) {
	r, direct, _ := testRouter(androidSplit, true)

	// A foreign name asked of the domestic resolver (the old system-DNS
	// leak): rewritten to the tunnel resolver and tunnelled.
	q := udpPacket(tunSrc, "223.5.5.5", 53001, 53, androidDNSQuestion(1, "www.google.com", 1))
	if !r.RouteOutbound(q) {
		t.Fatal("a foreign question was not tunnelled")
	}
	if dstOf(q) != "1.1.1.1" {
		t.Fatalf("a foreign question was tunnelled to %s, want 1.1.1.1", dstOf(q))
	}
	ans := udpPacket("1.1.1.1", tunSrc, 53, 53001, dnsAnswer(1, "www.google.com", 60, "198.51.100.50"))
	r.RouteInbound(ans)
	if srcOf(ans) != "223.5.5.5" {
		t.Fatalf("the answer came from %s, want the addressed 223.5.5.5", srcOf(ans))
	}

	// A direct name asked of a foreign resolver: rewritten to the
	// domestic resolver and direct, the answer restored likewise.
	q = udpPacket(tunSrc, "8.8.8.8", 53002, 53, androidDNSQuestion(2, "www.baidu.com", 1))
	if r.RouteOutbound(q) {
		t.Fatal("a direct question was tunnelled")
	}
	if got := dstOf(direct.pkts[len(direct.pkts)-1]); got != "223.5.5.5" {
		t.Fatalf("a direct question went direct to %s, want 223.5.5.5", got)
	}
	ans = udpPacket("223.5.5.5", tunSrc, 53, 53002, dnsAnswer(2, "www.baidu.com", 60, "198.51.100.51"))
	r.rewriteInbound(ans)
	if srcOf(ans) != "8.8.8.8" {
		t.Fatalf("the answer came from %s, want the addressed 8.8.8.8", srcOf(ans))
	}

	// An unparseable question is tunnelled, never asked in the clear.
	q = udpPacket(tunSrc, "223.5.5.5", 53003, 53, []byte{0, 1, 2, 3})
	if !r.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
		t.Fatalf("an unparseable question: tunnelled to %s, want the tunnel to 1.1.1.1", dstOf(q))
	}

	// The LAN's own resolver is left alone: placed by address (direct in
	// split), unrewritten either way.
	q = udpPacket(tunSrc, "192.168.1.1", 53004, 53, androidDNSQuestion(3, "www.google.com", 1))
	if r.RouteOutbound(q) || dstOf(direct.pkts[len(direct.pkts)-1]) != "192.168.1.1" {
		t.Fatal("a LAN resolver question was steered or tunnelled in split mode")
	}

	// TCP DNS to a public resolver: tunnelled whole to 1.1.1.1, the
	// reply's source restored.
	syn := tcpPacket(tunSrc, "223.5.5.5", 53005, 53, tcpSYN)
	if !r.RouteOutbound(syn) || dstOf(syn) != "1.1.1.1" {
		t.Fatalf("TCP DNS: tunnelled to %s, want the tunnel to 1.1.1.1", dstOf(syn))
	}
	rep := tcpPacket("1.1.1.1", tunSrc, 53, 53005, tcpSYN|tcpACK)
	r.rewriteInbound(rep)
	if srcOf(rep) != "223.5.5.5" {
		t.Fatalf("the TCP DNS reply came from %s, want 223.5.5.5", srcOf(rep))
	}

	// Global: a manually direct name is still asked direct (manual
	// rules override the mode); an unruled name goes through the tunnel.
	gr, gdirect, _ := testRouter(androidGlobal, true)
	q = udpPacket(tunSrc, "8.8.8.8", 53006, 53, androidDNSQuestion(4, "www.baidu.com", 1))
	if gr.RouteOutbound(q) || len(gdirect.pkts) != 1 || dstOf(gdirect.pkts[0]) != "223.5.5.5" {
		t.Fatalf("global: a manually direct question was not steered direct")
	}
	q = udpPacket(tunSrc, "223.5.5.5", 53006, 53, androidDNSQuestion(4, "www.google.com", 1))
	if !gr.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
		t.Fatalf("global: an unruled question was tunnelled to %s, want 1.1.1.1", dstOf(q))
	}

	// Direct mode: nothing is steered.
	dr, ddirect, _ := testRouter(androidDirect, true)
	q = udpPacket(tunSrc, "223.5.5.5", 53007, 53, androidDNSQuestion(5, "www.google.com", 1))
	if dr.RouteOutbound(q) || dstOf(ddirect.pkts[len(ddirect.pkts)-1]) != "223.5.5.5" {
		t.Fatal("direct mode steered a question")
	}
}

// Tunnel-bound QUIC is not ICMP-refused here: it passes to the
// stream router for the official VN (streams.http3=false);
// direct QUIC is untouched. No switch, no graft.
func TestAndroidQUICPassedForOfficialVN(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	quic := func(dst string, sport uint16) []byte {
		return udpPacket(tunSrc, dst, sport, 443, []byte("x"))
	}
	if !r.RouteOutbound(quic("198.51.100.9", 40001)) {
		t.Fatal("split: foreign QUIC was not passed to the tunnel for VN")
	}
	if len(*back) != 0 || len(direct.pkts) != 0 {
		t.Fatalf("split: %d ICMP refusals, %d direct; want 0, 0", len(*back), len(direct.pkts))
	}
	// Domestic and private QUIC goes direct, unrefused.
	for _, dst := range []string{"203.0.113.9", "192.168.1.1"} {
		if r.RouteOutbound(quic(dst, 40002)) {
			t.Errorf("split: QUIC to %s was tunnelled", dst)
		}
	}
	if len(direct.pkts) != 2 || len(*back) != 0 {
		t.Errorf("split: %d direct, %d refusals; want 2 and 0", len(direct.pkts), len(*back))
	}
	// TCP 443 tunnels as before.
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 40003, 443, tcpSYN)) {
		t.Error("split: TCP 443 was not tunnelled")
	}
	// Global: everything tunnel-bound passes for VN, domestic and
	// private included; no ICMP anywhere.
	gr, _, gback := testRouter(androidGlobal, true)
	for _, dst := range []string{"198.51.100.9", "203.0.113.9", "192.168.1.1"} {
		if !gr.RouteOutbound(quic(dst, 40004)) {
			t.Errorf("global: QUIC to %s was not passed for VN", dst)
		}
	}
	if len(*gback) != 0 {
		t.Errorf("global: %d ICMP refusals, want 0", len(*gback))
	}
	// Direct mode: QUIC goes direct like everything else.
	dr, ddirect, dback := testRouter(androidDirect, true)
	if dr.RouteOutbound(quic("198.51.100.9", 40006)) || len(ddirect.pkts) != 1 || len(*dback) != 0 {
		t.Error("direct: QUIC was not simply direct")
	}
}

// No ICMP QUIC refusal at all now (official VN only): every
// placement keeps its old verdict — other UDP ports, TCP 443, a
// source port of 443, non-UDP protocols, fragments and truncated
// headers, manual direct/proxy, and IPv6 under route.ipv6=tunnel.
func TestAndroidQUICNoICMPRefusal(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	foreign := "198.51.100.9"
	tunnelled := map[string][]byte{
		"UDP 8443":       udpPacket(tunSrc, foreign, 41001, 8443, []byte("x")),
		"UDP 123":        udpPacket(tunSrc, foreign, 41002, 123, []byte("x")),
		"UDP 853":        udpPacket(tunSrc, foreign, 41003, 853, []byte("x")),
		"sport 443":      udpPacket(tunSrc, foreign, 443, 8443, []byte("x")),
		"TCP 443 SYN":    tcpPacket(tunSrc, foreign, 41004, 443, tcpSYN),
		"ICMP echo":      ipv4Packet(1, tunSrc, foreign, []byte{8, 0, 0, 0, 0, 1, 0, 1}),
		"truncated UDP":  ipv4Packet(17, tunSrc, foreign, []byte{0x01, 0xbb}),
		"non-first frag": nil, // built below
		"v6 ext-header":  nil, // built below; port unreadable, tunnels
	}
	frag := udpPacket(tunSrc, foreign, 41005, 443, []byte("x"))
	binary.BigEndian.PutUint16(frag[6:], 0x2001) // MF, offset 1: no UDP header here
	tunnelled["non-first frag"] = frag
	// IPv6 hop-by-hop extension header in front of a UDP/443 header:
	// udpFlow does not walk extension headers, so no refusal (a miss,
	// never a false refusal).
	ext := make([]byte, 8+8)
	ext[0] = 17 // next header: UDP
	binary.BigEndian.PutUint16(ext[8:], 41006)
	binary.BigEndian.PutUint16(ext[10:], 443)
	tunnelled["v6 ext-header"] = ipv6Packet(0, "fd09::3", "2606:4700:4700::1111", ext)
	for name, pkt := range tunnelled {
		if name == "v6 ext-header" {
			continue // route.ipv6=block here; exercised in the v6 block below
		}
		if !r.RouteOutbound(pkt) {
			t.Errorf("%s: was not tunnelled", name)
		}
	}
	if len(*back) != 0 || len(direct.pkts) != 0 {
		t.Errorf("false positives: %d refusals, %d direct; want 0,0",
			len(*back), len(direct.pkts))
	}

	// Manual direct: foreign QUIC placed direct by rule goes
	// direct. Manual proxy in direct mode is tunnel-bound, so its
	// QUIC passes to the tunnel for VN like any tunnel QUIC.
	manual, err := parseManualRules([]string{
		"cidr,198.51.100.0/24,direct",
		"cidr,192.0.2.0/24,proxy",
	})
	if err != nil {
		t.Fatal(err)
	}
	mkManual := func(mode androidMode) (*androidRouter, *recordingInjector, *[][]byte) {
		d := &recordingInjector{}
		var b [][]byte
		mr := newAndroidRouter(mode, routeIPv6Tunnel, newIPRanges(nil), manual, nil,
			func(pkt []byte) error { b = append(b, append([]byte(nil), pkt...)); return nil })
		mr.direct = d
		mr.own6 = netip.MustParsePrefix("fd09::/64")
		return mr, d, &b
	}
	mr, mdirect, mback := mkManual(androidSplit)
	if mr.RouteOutbound(udpPacket(tunSrc, foreign, 41007, 443, []byte("x"))) ||
		len(mdirect.pkts) != 1 || len(*mback) != 0 {
		t.Error("manual direct: QUIC was not simply direct")
	}
	mr, _, mback = mkManual(androidDirect)
	if !mr.RouteOutbound(udpPacket(tunSrc, "192.0.2.9", 41008, 443, []byte("x"))) || len(*mback) != 0 {
		t.Error("manual proxy in direct mode: tunnel QUIC was not passed for VN")
	}

	// IPv6 under route.ipv6=tunnel: private and the adapter's own
	// network tunnel/direct, other ports, TCP and global QUIC all
	// tunnel unrefused (VN downstream).
	udp6 := func(dst string, dport uint16) []byte {
		u := make([]byte, 8)
		binary.BigEndian.PutUint16(u[0:], 41010)
		binary.BigEndian.PutUint16(u[2:], dport)
		return ipv6Packet(17, "fd09::3", dst, u)
	}
	vr, vdirect, vback := mkManual(androidSplit)
	if !vr.RouteOutbound(udp6("2606:4700:4700::1111", 8443)) {
		t.Error("v6 UDP 8443: was not tunnelled")
	}
	if !vr.RouteOutbound(tcp6Packet("fd09::3", "2606:4700:4700::1111", 41011, 443, tcpSYN)) {
		t.Error("v6 TCP 443 SYN: was not tunnelled")
	}
	if !vr.RouteOutbound(udp6("fd09::1", 443)) {
		t.Error("v6 own-network QUIC: was refused, want tunnelled unrefused")
	}
	if vr.RouteOutbound(udp6("fd00::1", 443)) || len(vdirect.pkts) != 1 {
		t.Error("v6 private QUIC: did not go direct unrefused")
	}
	if !vr.RouteOutbound(tunnelled["v6 ext-header"]) {
		t.Error("v6 extension-header UDP: was refused, want tunnelled (port unreadable)")
	}
	if !vr.RouteOutbound(udp6("2606:4700:4700::1111", 443)) {
		t.Error("v6 global QUIC: was not passed to the tunnel for VN")
	}
	if len(*vback) != 0 {
		t.Errorf("v6: %d ICMP refusals, want 0", len(*vback))
	}
}

// A private IPv6 destination goes direct whatever route.ipv6 says; a
// global one is still refused under block.
func TestAndroidIPv6PrivateDirect(t *testing.T) {
	udp6 := func(dst string) []byte {
		u := make([]byte, 8)
		binary.BigEndian.PutUint16(u[0:], 40000)
		binary.BigEndian.PutUint16(u[2:], 443)
		return ipv6Packet(17, "fd00::2", dst, u)
	}
	for _, mode := range []androidMode{androidSplit, androidGlobal} {
		r, direct, back := testRouter(mode, true) // block
		for _, dst := range []string{"fd00::1", "fc12:3456::1", "fe80::1", "::1"} {
			if r.RouteOutbound(udp6(dst)) {
				t.Errorf("%s/block: IPv6 to %s was tunnelled", mode, dst)
			}
		}
		if len(direct.pkts) != 4 || len(*back) != 0 {
			t.Errorf("%s/block: %d direct, %d refusals; want 4 and 0", mode, len(direct.pkts), len(*back))
		}
		if r.RouteOutbound(udp6("2606:4700:4700::1111")) || len(direct.pkts) != 4 || len(*back) != 1 {
			t.Errorf("%s/block: a global IPv6 destination was not refused", mode)
		}
		// Multicast is dropped, not refused and not direct.
		if r.RouteOutbound(udp6("ff02::fb")) || len(direct.pkts) != 4 || len(*back) != 1 {
			t.Errorf("%s/block: multicast IPv6 was not simply dropped", mode)
		}
	}
}

// Under route.ipv6 = block an AAAA question is answered NODATA on the
// spot, so the application falls back to IPv4 instead of waiting on an
// IPv6 refusal; under direct it is steered like any other question.
func TestAndroidAAAAAnsweredNoData(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	for _, name := range []string{"www.google.com", "www.baidu.com"} {
		q := udpPacket(tunSrc, "223.5.5.5", 53010, 53, androidDNSQuestion(9, name, 28))
		if r.RouteOutbound(q) {
			t.Fatalf("%s: an AAAA question was tunnelled under block", name)
		}
	}
	if len(direct.pkts) != 0 {
		t.Fatal("an AAAA question went direct under block")
	}
	if len(*back) != 2 {
		t.Fatalf("%d NODATA answers, want 2", len(*back))
	}
	ans := (*back)[0]
	if srcOf(ans) != "223.5.5.5" || dstOf(ans) != tunSrc {
		t.Fatalf("the answer is %s -> %s, want 223.5.5.5 -> %s", srcOf(ans), dstOf(ans), tunSrc)
	}
	msg := ans[28:]
	if binary.BigEndian.Uint16(msg[0:]) != 9 || binary.BigEndian.Uint16(msg[2:])&0x8000 == 0 ||
		binary.BigEndian.Uint16(msg[2:])&0x000f != 0 || binary.BigEndian.Uint16(msg[6:]) != 0 {
		t.Fatalf("not a NOERROR empty answer: %v", msg[:12])
	}
	// route.ipv6 = direct: the question is steered as usual.
	dr, ddirect, dback := testRouter(androidSplit, false)
	q := udpPacket(tunSrc, "8.8.8.8", 53011, 53, androidDNSQuestion(10, "www.baidu.com", 28))
	if dr.RouteOutbound(q) || len(ddirect.pkts) != 1 || len(*dback) != 0 {
		t.Fatal("AAAA under ipv6=direct was not steered direct")
	}
}

// Manual rules override every mode, and smart DNS is only the
// fallback under them.
func TestAndroidManualRulesAndSmart(t *testing.T) {
	manual, err := parseManualRules([]string{
		"suffix,proxy.example,proxy",
		"suffix,block.example,block",
		"cidr,198.51.100.0/24,direct",
		"cidr,203.0.113.128/25,block",
		"cidr,2001:db8::/32,direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseManualRules([]string{"cidr,999.0.0.0/24,direct"}); err == nil {
		t.Error("a bad CIDR rule parsed")
	}
	if _, err := parseManualRules([]string{"list,cn.txt,direct"}); err == nil {
		t.Error("a list rule parsed in android rules")
	}
	for _, mode := range []androidMode{androidSplit, androidGlobal, androidDirect} {
		direct := &recordingInjector{}
		var back [][]byte
		ranges := newIPRanges([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})
		r := newAndroidRouter(mode, routeIPv6Block, ranges, manual, suffixSet{"smart.example": true},
			func(pkt []byte) error { back = append(back, append([]byte(nil), pkt...)); return nil })
		r.direct = direct
		// Manual CIDR direct beats global, block beats the China range.
		if r.RouteOutbound(udpPacket(tunSrc, "198.51.100.9", 40000, 8443, []byte("x"))) {
			t.Errorf("%s: manual direct CIDR was tunnelled", mode)
		}
		if r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.200", 40001, 443, tcpSYN)) {
			t.Errorf("%s: manual block CIDR was tunnelled", mode)
		}
		if len(back) == 0 || back[len(back)-1][33]&tcpRST == 0 {
			t.Errorf("%s: blocked TCP got no reset", mode)
		}
		// Manual proxy name: DNS through the tunnel, answer learned
		// into the tunnel even on a China-range address.
		q := udpPacket(tunSrc, "223.5.5.5", 53000, 53, androidDNSQuestion(1, "www.proxy.example", 1))
		if !r.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
			t.Errorf("%s: manual proxy question not tunnelled to 1.1.1.1", mode)
		}
		r.RouteInbound(udpPacket("1.1.1.1", tunSrc, 53, 53000, dnsAnswer(1, "www.proxy.example", 300, "203.0.113.9")))
		if !r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.9", 40002, 443, tcpSYN)) {
			t.Errorf("%s: manual proxy address was not tunnelled", mode)
		}
		// Manual block name: NODATA, nothing direct or tunnelled.
		before := len(direct.pkts)
		q = udpPacket(tunSrc, "8.8.8.8", 53001, 53, androidDNSQuestion(2, "ads.block.example", 1))
		if r.RouteOutbound(q) || len(direct.pkts) != before {
			t.Errorf("%s: blocked name was not answered in place", mode)
		}
		// Manual direct IPv6 CIDR beats IPv6 block.
		u := make([]byte, 8)
		binary.BigEndian.PutUint16(u[0:], 40000)
		binary.BigEndian.PutUint16(u[2:], 8443)
		before = len(direct.pkts)
		if r.RouteOutbound(ipv6Packet(17, "fd00::2", "2001:db8::1", u)) || len(direct.pkts) != before+1 {
			t.Errorf("%s: manual direct IPv6 CIDR did not go direct", mode)
		}
	}
	// Smart fallback (split only): a geosite name is asked direct,
	// a China answer learned direct, a foreign answer learned proxy.
	r, direct, _ := testRouter(androidSplit, true)
	q := udpPacket(tunSrc, "8.8.8.8", 53010, 53, androidDNSQuestion(3, "www.example.cn", 1))
	if r.RouteOutbound(q) || dstOf(direct.pkts[len(direct.pkts)-1]) != "223.5.5.5" {
		t.Fatal("smart name was not asked of the domestic resolver")
	}
	r.rewriteInbound(udpPacket("223.5.5.5", tunSrc, 53, 53010, dnsAnswer(3, "www.example.cn", 300, "198.51.100.60")))
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.60", 40003, 443, tcpSYN)) {
		t.Error("smart foreign answer was not learned into the tunnel")
	}
}

// GitHub is blacklisted foreign: an updated geosite:cn carrying it must
// not steer its DNS to the domestic resolver or learn a China mirror
// answer direct (the smart-DNS github-direct report).
func TestAndroidSmartGithubNeverDirect(t *testing.T) {
	direct := &recordingInjector{}
	ranges := newIPRanges([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})
	r := newAndroidRouter(androidSplit, routeIPv6Block, ranges, nil,
		suffixSet{"github.com": true, "example.cn": true},
		func(pkt []byte) error { return nil })
	r.direct = direct
	q := udpPacket(tunSrc, "223.5.5.5", 53020, 53, androidDNSQuestion(7, "api.github.com", 1))
	if !r.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
		t.Fatalf("github question tunnelled to %s, want tunnel to 1.1.1.1", dstOf(q))
	}
	if len(direct.pkts) != 0 {
		t.Fatal("github question went direct")
	}
	// A China-range answer is learned into the tunnel, not direct.
	r.rewriteInbound(udpPacket("1.1.1.1", tunSrc, 53, 53020,
		dnsAnswer(7, "api.github.com", 300, "203.0.113.9")))
	if !r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.9", 40010, 443, tcpSYN)) {
		t.Error("github China-mirror address was placed direct")
	}
	if len(direct.pkts) != 0 {
		t.Error("github flow went direct")
	}
	// The generated smart file drops github lines at load, too.
	path := filepath.Join(t.TempDir(), "smart-domains.txt")
	if err := os.WriteFile(path, []byte("github.com\napi.github.com\nbaidu.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	set, skipped, err := loadSuffixFile(path)
	if err != nil || skipped != 2 || set.contains("api.github.com") || !set.contains("baidu.com") {
		t.Errorf("loadSuffixFile github: set=%v skipped=%d err=%v", set, skipped, err)
	}
}

// A core restart under the applications (smart DNS toggled, node
// switched) kills the engine state their pooled TCP sockets were
// ended in. Their next packet is an orphan: no SYN, connection this
// router never saw. It must be reset at once so the application
// reconnects fresh, not blackholed until its own timeout or an
// application restart.
func TestAndroidOrphanTCPReset(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	// Orphan to a tunnel address: reset, not tunnelled, not direct.
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 41000, 443, tcpACK)) {
		t.Fatal("orphan TCP was tunnelled")
	}
	if len(direct.pkts) != 0 {
		t.Fatal("orphan TCP went direct")
	}
	if len(*back) != 1 || (*back)[0][33]&tcpRST == 0 || srcOf((*back)[0]) != "198.51.100.9" {
		t.Fatalf("orphan TCP got no reset from its destination: %v", *back)
	}
	// Its retransmit is reset too.
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 41000, 443, tcpACK)) || len(*back) != 2 {
		t.Fatal("orphan retransmit was not reset")
	}
	// A fresh SYN on the same tuple is a new connection: placed
	// afresh (tunnel here), and its continuation follows it.
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 41000, 443, tcpSYN)) {
		t.Fatal("fresh SYN on an orphan tuple was not tunnelled")
	}
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 41000, 443, tcpACK)) {
		t.Fatal("continuation of the fresh connection was reset")
	}
	if len(*back) != 2 {
		t.Fatal("fresh connection got a reset")
	}
	// Orphan to a direct-range address: reset, not injected direct.
	if r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.9", 41001, 443, tcpACK)) {
		t.Fatal("direct orphan TCP was tunnelled")
	}
	if len(direct.pkts) != 0 || len(*back) != 3 || (*back)[2][33]&tcpRST == 0 {
		t.Fatal("direct orphan TCP was injected or got no reset")
	}
	// An orphan reset is dropped silently, never answered.
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.10", 41002, 443, tcpRST|tcpACK)) || len(*back) != 3 {
		t.Fatal("orphan RST was answered")
	}
	// A connection begun here is no orphan: SYN then ACK, both ways.
	if !r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.11", 41003, 443, tcpSYN)) ||
		!r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.11", 41003, 443, tcpACK)) {
		t.Fatal("a live tunnel connection was reset")
	}
	if r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.11", 41004, 443, tcpSYN)) ||
		r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.11", 41004, 443, tcpACK)) {
		t.Fatal("a live direct connection was tunnelled")
	}
	if len(direct.pkts) != 2 || len(*back) != 3 {
		t.Fatalf("live connections: direct %d, resets %d, want 2 and 3", len(direct.pkts), len(*back))
	}
	// TCP DNS: an orphan is reset; a connection begun here steers
	// its continuation through the tunnel as before.
	if r.RouteOutbound(tcpPacket(tunSrc, "8.8.8.8", 41005, 53, tcpACK)) || len(*back) != 4 {
		t.Fatal("orphan TCP DNS was not reset")
	}
	if !r.RouteOutbound(tcpPacket(tunSrc, "8.8.8.8", 41006, 53, tcpSYN)) ||
		!r.RouteOutbound(tcpPacket(tunSrc, "8.8.8.8", 41006, 53, tcpACK)) {
		t.Fatal("live TCP DNS was not tunnelled")
	}
	if len(*back) != 4 {
		t.Fatal("live TCP DNS got a reset")
	}
	// UDP has no orphan state: placed by address as before.
	if !r.RouteOutbound(udpPacket(tunSrc, "198.51.100.12", 41007, 8443, []byte("x"))) {
		t.Fatal("UDP was not tunnelled")
	}
}

// Smart DNS off (no table loaded) must not probe or learn: the
// unknown-name tunnel probe is part of smart, and leaving it running
// kept classifying addresses after the user turned smart off.
func TestAndroidSmartOffDoesNotLearn(t *testing.T) {
	ranges := newIPRanges([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})
	for _, smart := range []suffixSet{nil, {"example.cn": true}} {
		direct := &recordingInjector{}
		r := newAndroidRouter(androidSplit, routeIPv6Block, ranges, nil, smart,
			func(pkt []byte) error { return nil })
		r.direct = direct
		q := udpPacket(tunSrc, "8.8.8.8", 53030, 53, androidDNSQuestion(11, "www.unknown.example", 1))
		if !r.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
			t.Fatalf("smart=%v: unknown question not tunnelled to 1.1.1.1", smart)
		}
		r.rewriteInbound(udpPacket("1.1.1.1", tunSrc, 53, 53030,
			dnsAnswer(11, "www.unknown.example", 300, "203.0.113.50")))
		if len(smart) == 0 && len(r.learned) != 0 {
			t.Errorf("smart off learned %v, want nothing learned", r.learned)
		}
		if len(smart) > 0 && len(r.learned) == 0 {
			t.Error("smart on did not probe-learn the unknown name")
		}
	}
}

// Smart DNS failure: geosite questions to the domestic resolver that
// keep going unanswered trip smart-dns-failed once, so the app can
// turn smart off instead of hanging every domestic name. A smart
// answer resets the count.
func TestAndroidSmartDnsFailure(t *testing.T) {
	ask := func(r *androidRouter, id uint16, sport uint16) {
		q := udpPacket(tunSrc, "8.8.8.8", sport, 53, androidDNSQuestion(id, "www.example.cn", 1))
		if r.RouteOutbound(q) {
			t.Fatal("smart question was tunnelled")
		}
	}
	// Six unanswered, spanning the window: failed.
	r, _, _ := testRouter(androidSplit, true)
	now := time.Now()
	r.now = func() time.Time { return now }
	for i := 0; i < 6; i++ {
		ask(r, uint16(20+i), uint16(53100+i))
	}
	now = now.Add(smartFailSpan + time.Second)
	r.RouteOutbound(udpPacket(tunSrc, "198.51.100.9", 41010, 8443, []byte("x")))
	if !r.smartFailed {
		t.Fatal("six unanswered smart questions did not trip smart-dns-failed")
	}
	// One answered of six: the answer resets, five failures remain
	// under the threshold.
	r, _, _ = testRouter(androidSplit, true)
	r.now = func() time.Time { return now }
	for i := 0; i < 6; i++ {
		ask(r, uint16(30+i), uint16(53200+i))
	}
	r.rewriteInbound(udpPacket("223.5.5.5", tunSrc, 53, 53200,
		dnsAnswer(30, "www.example.cn", 300, "203.0.113.60")))
	now = now.Add(smartFailSpan + time.Second)
	r.RouteOutbound(udpPacket(tunSrc, "198.51.100.9", 41011, 8443, []byte("x")))
	if r.smartFailed {
		t.Fatal("a smart answer did not reset the failure count")
	}
	if r.smartFailures != 5 {
		t.Fatalf("smartFailures=%d, want 5", r.smartFailures)
	}
	// Smart off: no questions are steered direct, nothing to fail.
	direct := &recordingInjector{}
	ranges := newIPRanges([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})
	off := newAndroidRouter(androidSplit, routeIPv6Block, ranges, nil, nil,
		func(pkt []byte) error { return nil })
	off.direct = direct
	off.now = func() time.Time { return now }
	for i := 0; i < 6; i++ {
		q := udpPacket(tunSrc, "8.8.8.8", uint16(53300+i), 53,
			androidDNSQuestion(uint16(40+i), "www.example.cn", 1))
		if !off.RouteOutbound(q) {
			t.Fatal("smart-off question was not tunnelled")
		}
	}
	now = now.Add(smartFailSpan + time.Second)
	off.RouteOutbound(udpPacket(tunSrc, "198.51.100.9", 41012, 8443, []byte("x")))
	if off.smartFailed {
		t.Fatal("smart off tripped smart-dns-failed")
	}
}

func tcp6Packet(src, dst string, sport, dport uint16, flags byte) []byte {
	t := make([]byte, 20)
	binary.BigEndian.PutUint16(t[0:], sport)
	binary.BigEndian.PutUint16(t[2:], dport)
	t[12] = 5 << 4
	t[13] = flags
	return ipv6Packet(6, src, dst, t)
}

// IPv6 direct orphans get the same reset as IPv4: after a core rebuild
// a pooled IPv6 socket's next packet must not be injected into a
// netstack that never saw its SYN. A connection begun here (SYN first)
// is injected as before, private and public-direct alike.
func TestAndroidOrphanTCP6DirectReset(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	// Private IPv6 goes direct even with block on: orphan ACK reset.
	if r.RouteOutbound(tcp6Packet("fd00::2", "fd00::9", 42000, 443, tcpACK)) {
		t.Fatal("v6 orphan tunnelled")
	}
	if len(direct.pkts) != 0 || len(*back) != 1 || (*back)[0][53]&tcpRST == 0 {
		t.Fatalf("v6 private orphan: direct %d back %d, want 0 and 1 RST", len(direct.pkts), len(*back))
	}
	// Retransmit reset too; fresh SYN on the tuple injected, then ACK.
	if r.RouteOutbound(tcp6Packet("fd00::2", "fd00::9", 42000, 443, tcpACK)) || len(*back) != 2 {
		t.Fatal("v6 orphan retransmit not reset")
	}
	if r.RouteOutbound(tcp6Packet("fd00::2", "fd00::9", 42000, 443, tcpSYN)) ||
		r.RouteOutbound(tcp6Packet("fd00::2", "fd00::9", 42000, 443, tcpACK)) {
		t.Fatal("live v6 direct connection tunnelled")
	}
	if len(direct.pkts) != 2 || len(*back) != 2 {
		t.Fatalf("live v6: direct %d resets %d, want 2 and 2", len(direct.pkts), len(*back))
	}
	// Orphan RST is never answered.
	if r.RouteOutbound(tcp6Packet("fd00::2", "fd00::10", 42001, 443, tcpRST|tcpACK)) || len(*back) != 2 {
		t.Fatal("v6 orphan RST was answered")
	}
	// Direct mode, public IPv6: orphan reset, live connection injected.
	r2, direct2, back2 := testRouter(androidDirect, false)
	if r2.RouteOutbound(tcp6Packet("2001:db8::2", "2001:db8::9", 42002, 443, tcpACK)) {
		t.Fatal("v6 direct-mode orphan tunnelled")
	}
	if len(direct2.pkts) != 0 || len(*back2) != 1 || (*back2)[0][53]&tcpRST == 0 {
		t.Fatalf("v6 direct-mode orphan: direct %d back %d, want 0 and 1 RST", len(direct2.pkts), len(*back2))
	}
	if r2.RouteOutbound(tcp6Packet("2001:db8::2", "2001:db8::9", 42003, 443, tcpSYN)) ||
		r2.RouteOutbound(tcp6Packet("2001:db8::2", "2001:db8::9", 42003, 443, tcpACK)) {
		t.Fatal("live v6 direct-mode connection tunnelled")
	}
	if len(direct2.pkts) != 2 {
		t.Fatalf("live v6 direct-mode: direct %d, want 2", len(direct2.pkts))
	}
}

func TestAndroidRefusalTokenBucket(t *testing.T) {
	now := time.Now()
	r := &androidRouter{now: func() time.Time { return now }}
	take := func(n int) int {
		got := 0
		for i := 0; i < n; i++ {
			if r.takeRefusalToken() {
				got++
			}
		}
		return got
	}
	// The whole burst passes at once; the next one is refused.
	if got := take(refusalBurst + 1); got != refusalBurst {
		t.Fatalf("burst: %d tokens, want %d", got, refusalBurst)
	}
	// One second refills exactly refusalPerSec, no more.
	now = now.Add(time.Second)
	if got := take(refusalPerSec + 1); got != refusalPerSec {
		t.Fatalf("after 1s: %d tokens, want %d", got, refusalPerSec)
	}
	// A long idle refills only up to the burst cap.
	now = now.Add(time.Hour)
	if got := take(refusalBurst + 1); got != refusalBurst {
		t.Fatalf("after idle: %d tokens, want cap %d", got, refusalBurst)
	}
}

// route.ipv6 = "tunnel": IPv6 is tunnelled in split and global mode
// (the domestic list is IPv4, so no IPv6 range stays direct but the
// private ones and manual rules) and orphans reset, as for IPv4. Direct mode still leaves it direct,
// and a manual proxy rule tunnels it even there.
func TestAndroidIPv6Tunnel(t *testing.T) {
	udp6 := func(dst string, dport uint16) []byte {
		u := make([]byte, 8)
		binary.BigEndian.PutUint16(u[0:], 40000)
		binary.BigEndian.PutUint16(u[2:], dport)
		return ipv6Packet(17, "fd09::3", dst, u)
	}
	mk := func(mode androidMode, manual *manualRules) (*androidRouter, *recordingInjector, *[][]byte) {
		direct := &recordingInjector{}
		var back [][]byte
		r := newAndroidRouter(mode, routeIPv6Tunnel, newIPRanges(nil), manual, nil,
			func(pkt []byte) error { back = append(back, append([]byte(nil), pkt...)); return nil })
		r.direct = direct
		r.own4 = netip.MustParsePrefix("10.9.0.0/24")
		r.own6 = netip.MustParsePrefix("fd09::/64")
		return r, direct, &back
	}
	for _, mode := range []androidMode{androidSplit, androidGlobal} {
		r, direct, back := mk(mode, nil)
		// A global destination tunnels, TCP SYN and UDP alike.
		if !r.RouteOutbound(tcp6Packet("fd09::3", "2606:4700:4700::1111", 40000, 443, tcpSYN)) {
			t.Errorf("%s/tunnel: IPv6 TCP was not tunnelled", mode)
		}
		if !r.RouteOutbound(udp6("2606:4700:4700::1111", 8443)) {
			t.Errorf("%s/tunnel: IPv6 UDP was not tunnelled", mode)
		}
		// The adapter's own IPv6 network tunnels too, private though it is.
		if !r.RouteOutbound(udp6("fd09::1", 8443)) {
			t.Errorf("%s/tunnel: the tunnel's own IPv6 network was not tunnelled", mode)
		}
		// Other private destinations stay direct.
		if r.RouteOutbound(udp6("fd00::1", 8443)) || len(direct.pkts) != 1 {
			t.Errorf("%s/tunnel: private IPv6 did not go direct", mode)
		}
		// QUIC bound for the tunnel passes for official VN, no ICMP.
		if !r.RouteOutbound(udp6("2606:4700:4700::1111", 443)) || len(*back) != 0 {
			t.Errorf("%s/tunnel: IPv6 QUIC was not passed for VN", mode)
		}
		// An orphan (no SYN, never seen) is reset, not tunnelled.
		if r.RouteOutbound(tcp6Packet("fd09::3", "2606:4700:4700::1111", 40001, 443, tcpACK)) ||
			len(*back) != 1 || (*back)[0][53]&tcpRST == 0 {
			t.Errorf("%s/tunnel: IPv6 orphan was not reset", mode)
		}
		// AAAA is not answered NODATA: the question is steered (here
		// tunnelled, no manual or smart rule names it).
		q := udpPacket(tunSrc, "8.8.8.8", 53012, 53, androidDNSQuestion(11, "www.google.com", 28))
		if !r.RouteOutbound(q) {
			t.Errorf("%s/tunnel: AAAA question was not steered to the tunnel", mode)
		}
	}
	// Direct mode: IPv6 direct even under "tunnel", manual proxy apart.
	manual, err := parseManualRules([]string{
		"cidr,2001:db8:1::/48,proxy",
		"cidr,2001:db8:2::/48,direct",
		"cidr,2001:db8:3::/48,block",
	})
	if err != nil {
		t.Fatal(err)
	}
	r, direct, back := mk(androidDirect, manual)
	if r.RouteOutbound(udp6("2606:4700:4700::1111", 8443)) || len(direct.pkts) != 1 {
		t.Error("direct/tunnel: IPv6 did not go direct")
	}
	if !r.RouteOutbound(udp6("2001:db8:1::1", 8443)) {
		t.Error("direct/tunnel: manual proxy IPv6 was not tunnelled")
	}
	// Manual direct and block beat the tunnel in split mode.
	r, direct, back = mk(androidSplit, manual)
	if r.RouteOutbound(udp6("2001:db8:2::1", 8443)) || len(direct.pkts) != 1 {
		t.Error("split/tunnel: manual direct IPv6 did not go direct")
	}
	if r.RouteOutbound(udp6("2001:db8:3::1", 8443)) || len(*back) != 1 {
		t.Error("split/tunnel: manual block IPv6 was not refused")
	}
	// The adapter's own IPv4 network tunnels despite the private ranges.
	r, _, _ = mk(androidSplit, nil)
	r.ranges = newIPRanges([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	if !r.RouteOutbound(tcpPacket("10.9.0.3", "10.9.0.1", 40000, 443, tcpSYN)) {
		t.Error("split: the tunnel's own IPv4 network was not tunnelled")
	}
	if r.RouteOutbound(tcpPacket("10.9.0.3", "10.1.2.3", 40001, 443, tcpSYN)) {
		t.Error("split: a private IPv4 destination outside the tunnel network was tunnelled")
	}
}

// The android split's direct set is the domestic country's networks
// (internal/countries through domesticCIDRs): route.china-direct still
// reads as cn, route.domestic = "none" keeps none of them, and the
// private ranges are always there.
func TestAndroidDirectRangesDomestic(t *testing.T) {
	cn := androidDirectRanges(mustDoc(t, "password = \"x\"\n"))
	if len(cn.lo) < 1000 {
		t.Fatalf("default domestic ranges: %d intervals, want the cn table", len(cn.lo))
	}
	none := androidDirectRanges(mustDoc(t, "password = \"x\"\n[route]\ndomestic = \"none\"\n"))
	if len(none.lo) >= len(cn.lo) {
		t.Errorf("domestic=none kept %d intervals, default %d", len(none.lo), len(cn.lo))
	}
	if !none.contains(netip.MustParseAddr("192.168.1.1")) {
		t.Error("domestic=none lost the private ranges")
	}
	off := androidDirectRanges(mustDoc(t, "password = \"x\"\n[route]\nchina-direct = false\n"))
	if len(off.lo) != len(none.lo) {
		t.Errorf("china-direct=false: %d intervals, want domestic=none's %d", len(off.lo), len(none.lo))
	}
}

// The configuration the phone application writes for the IPv6 tunnel
// setting — a dual tun-addr whose host part is the node's own (not
// necessarily .2), route.ipv6 = "tunnel", the [android] split and a
// control-token — validates as one; the single-address block setting
// does too, and a dual address with block is refused.
func TestAndroidConfigIPv6TunnelValidates(t *testing.T) {
	base := "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ncontrol-token = \"tok\"\n"
	tail := "[android]\nmode = \"split\"\nrules = [\"suffix,example.com,direct\"]\n"
	// tun-addr and [route] follow the base, then the [android] tail.
	for name, c := range map[string]struct {
		config string
		ok     bool
	}{
		"dual address, tunnel":  {base + "tun-addr = \"10.9.0.3/24,fd09::3/64\"\n[route]\nipv6 = \"tunnel\"\n" + tail, true},
		"single address, block": {base + "tun-addr = \"10.9.0.3/24\"\n[route]\nipv6 = \"block\"\n" + tail, true},
		"single, direct":        {base + "tun-addr = \"10.9.0.254/24\"\n[route]\nipv6 = \"direct\"\n" + tail, true},
		"dual address, block":   {base + "tun-addr = \"10.9.0.3/24,fd09::3/64\"\n[route]\nipv6 = \"block\"\n" + tail, false},
		"tunnel, no v6 address": {base + "tun-addr = \"10.9.0.3/24\"\n[route]\nipv6 = \"tunnel\"\n" + tail, false},
	} {
		err := validateYamabikoDoc(mustDoc(t, c.config))
		if c.ok && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: validated, want refused", name)
		}
	}
}

// 3855: refusal is per-flow, not per-packet. The same manual-
// blocked flow's repeats inside the TTL spend no bucket token
// and get no second ICMP; a new flow still refuses at once.
// After the TTL the flow refuses again. (Manual block is a kept
// refusal; QUIC itself is VN-only now.)
func TestAndroidRefusalPerFlow(t *testing.T) {
	manual, err := parseManualRules([]string{"cidr,198.51.100.0/24,block"})
	if err != nil {
		t.Fatal(err)
	}
	var backPkts [][]byte
	r := newAndroidRouter(androidSplit, routeIPv6Block, newIPRanges(nil), manual, nil,
		func(pkt []byte) error { backPkts = append(backPkts, append([]byte(nil), pkt...)); return nil })
	r.direct = &recordingInjector{}
	back := &backPkts
	now := time.Now()
	r.now = func() time.Time { return now }
	blocked := func(sport uint16) []byte {
		return udpPacket(tunSrc, "198.51.100.9", sport, 8443, []byte("x"))
	}
	for i := 0; i < 5; i++ {
		if r.RouteOutbound(blocked(40001)) {
			t.Fatal("manual-blocked packet tunnelled")
		}
	}
	if len(*back) != 1 {
		t.Fatalf("%d refusals for one flow, want 1", len(*back))
	}
	if r.RouteOutbound(blocked(40002)) || len(*back) != 2 {
		t.Fatalf("new flow refusals=%d, want 2", len(*back))
	}
	now = now.Add(refusedFlowTTL + time.Second)
	if r.RouteOutbound(blocked(40001)) || len(*back) != 3 {
		t.Fatalf("after TTL refusals=%d, want 3", len(*back))
	}
	// Bucket-denied drops aggregate-log (held counter), and a
	// reply that cannot be built spends no token.
	r2 := &androidRouter{now: func() time.Time { return now }}
	r2.refuseLogAt = now // inside the aggregate window
	r2.sendRefusal("BUCKET", netip.MustParseAddr("198.51.100.9"), nil, true)
	if r2.refuseHeldBucket != 1 || r2.nRefuseBucketDropped.Load() != 1 {
		t.Fatalf("bucket drop held=%d counted=%d, want 1/1",
			r2.refuseHeldBucket, r2.nRefuseBucketDropped.Load())
	}
	if reply, dropped := r2.refuse4([]byte{0x45}); reply != nil || dropped {
		t.Fatalf("unbuildable reply=%v dropped=%v, want nil/false", reply, dropped)
	}
	if r2.refuseTok != 0 {
		t.Fatalf("unbuildable packet spent a token: tok=%v", r2.refuseTok)
	}
	// AAAA NODATA is counted/logged through the same aggregate.
	r3, _, back3 := testRouter(androidSplit, true)
	r3.now = func() time.Time { return now }
	r3.refuseLogAt = now
	q := udpPacket(tunSrc, "223.5.5.5", 53020, 53, androidDNSQuestion(9, "www.google.com", 28))
	if r3.RouteOutbound(q) || len(*back3) != 1 {
		t.Fatalf("AAAA back=%d, want 1 NODATA", len(*back3))
	}
	if r3.refuseHeldAAAA != 1 {
		t.Fatalf("AAAA held=%d, want 1 (counted/logged consistently)", r3.refuseHeldAAAA)
	}
}

// 3856: a steered DNS question is retransmitted once after the
// retry delay if unanswered, an identical question in flight is
// coalesced instead of forwarded twice, a different name under
// the same ID/port is not coalesced, and an answer closes the
// flight so the next identical question forwards again.
type dnsCountInjector struct {
	mu   sync.Mutex
	pkts [][]byte
}

func (f *dnsCountInjector) Inject(pkt []byte) {
	f.mu.Lock()
	f.pkts = append(f.pkts, append([]byte(nil), pkt...))
	f.mu.Unlock()
}

func (f *dnsCountInjector) Has(src, dst netip.AddrPort) bool { return false }

func (f *dnsCountInjector) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pkts)
}

func TestAndroidDNSRetryAndCoalesce(t *testing.T) {
	r, _, _ := testRouter(androidSplit, true)
	direct := &dnsCountInjector{}
	r.direct = direct
	r.dnsRetryAfter = 30 * time.Millisecond
	q := func(name string) []byte {
		return udpPacket(tunSrc, "1.1.1.1", 53000, 53, androidDNSQuestion(0x4242, name, 1))
	}
	if r.RouteOutbound(q("www.baidu.com")) {
		t.Fatal("direct DNS question tunnelled")
	}
	if direct.count() != 1 {
		t.Fatalf("injects=%d, want 1", direct.count())
	}
	// Duplicate in flight: coalesced, not forwarded.
	if r.RouteOutbound(q("www.baidu.com")) || direct.count() != 1 {
		t.Fatalf("duplicate forwarded: injects=%d", direct.count())
	}
	// Same ID/port, different name: not coalesced.
	if r.RouteOutbound(q("other.baidu.com")) || direct.count() != 2 {
		t.Fatalf("different name coalesced: injects=%d", direct.count())
	}
	// Unanswered: each tracked question retransmits once.
	deadline := time.Now().Add(3 * time.Second)
	for direct.count() < 4 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if direct.count() != 4 {
		t.Fatalf("after retry injects=%d, want 4 (2 questions + 2 retries)", direct.count())
	}
	time.Sleep(90 * time.Millisecond)
	if direct.count() != 4 {
		t.Fatalf("retried more than once: injects=%d", direct.count())
	}
	// An answer closes the flight; the same question then
	// forwards again instead of coalescing into a dead flight.
	ans := androidDNSQuestion(0x4242, "www.baidu.com", 1)
	binary.BigEndian.PutUint16(ans[2:], 0x8180)
	r.RouteInbound(udpPacket("223.5.5.5", tunSrc, 53, 53000, ans))
	if r.RouteOutbound(q("www.baidu.com")) || direct.count() != 5 {
		t.Fatalf("post-answer question not forwarded: injects=%d", direct.count())
	}
}

// 3856: the periodic sweep runs in the background, bounded to
// one goroutine, and still expires idle entries.
func TestAndroidSweepRunsInBackground(t *testing.T) {
	r, _, _ := testRouter(androidSplit, true)
	now := time.Now()
	key := flowKey{Src: netip.MustParseAddrPort("172.19.0.1:40000"), Dst: netip.MustParseAddrPort("198.51.100.9:443")}
	r.mu.Lock()
	r.flows[key] = &flowState{verdict: 1, last: now.Add(-2 * flowIdle)}
	r.sweep = now.Add(-flowSweep)
	// A SYN defers the sweep: not claimed, entry untouched.
	r.maybeSweepLocked(now, true)
	if !r.sweep.Equal(now.Add(-flowSweep)) {
		t.Fatal("SYN claimed the sweep")
	}
	r.maybeSweepLocked(now, false)
	r.mu.Unlock()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		_, seen := r.flows[key]
		r.mu.Unlock()
		if !seen && !r.sweepRunning.Load() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("background sweep did not expire the idle flow")
}

// Official VN only: no Reject QUIC switch, no android.quic-hard
// known key, router passes QUIC (v4 and v6) to the stream router
// with no ICMP; VN refusals still count in the aggregate log.
func TestQuicOfficialVNOnly(t *testing.T) {
	if knownKeys["android.quic-hard"] {
		t.Error("android.quic-hard is still a known key")
	}
	quic := udpPacket(tunSrc, "198.51.100.9", 40007, 443, []byte("x"))
	r, _, back := testRouter(androidSplit, true)
	if !r.RouteOutbound(quic) || len(*back) != 0 {
		t.Error("v4: QUIC not passed to stream router for VN, or ICMP sent")
	}
	var back6 [][]byte
	r6 := newAndroidRouter(androidSplit, routeIPv6Tunnel, newIPRanges(nil), nil, nil,
		func(pkt []byte) error { back6 = append(back6, append([]byte(nil), pkt...)); return nil })
	r6.direct = &recordingInjector{}
	u := make([]byte, 8)
	binary.BigEndian.PutUint16(u[0:], 40008)
	binary.BigEndian.PutUint16(u[2:], 443)
	if !r6.RouteOutbound(ipv6Packet(17, "fd09::3", "2606:4700:4700::1111", u)) || len(back6) != 0 {
		t.Error("v6: QUIC not passed to stream router for VN, or ICMP sent")
	}
	// VN counter: first of a burst logs at once, the rest are held.
	r.logRefusal("VN", netip.MustParseAddr("198.51.100.9"))
	r.logRefusal("VN", netip.MustParseAddr("198.51.100.9"))
	if r.refuseHeldVN != 1 {
		t.Errorf("held VN=%d, want 1 (first of burst logs at once)", r.refuseHeldVN)
	}
}

// ---- 3886 DNS local layer / AAAA convergence / pure-v6 ----

func dnsAnswer6(id uint16, name string, ttl uint32, addrs ...string) []byte {
	msg := androidDNSQuestion(id, name, 28)
	binary.BigEndian.PutUint16(msg[2:], 0x8180)
	binary.BigEndian.PutUint16(msg[6:], uint16(len(addrs)))
	for _, a := range addrs {
		msg = append(msg, 0xC0, 0x0C)
		msg = binary.BigEndian.AppendUint16(msg, 28)
		msg = binary.BigEndian.AppendUint16(msg, 1)
		msg = binary.BigEndian.AppendUint32(msg, ttl)
		msg = binary.BigEndian.AppendUint16(msg, 16)
		ip := netip.MustParseAddr(a).As16()
		msg = append(msg, ip[:]...)
	}
	return msg
}

type fakeDatagramFlow struct {
	mu      sync.Mutex
	sent    [][]byte
	answers [][]byte
}

func (f *fakeDatagramFlow) SendDatagram(p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, append([]byte(nil), p...))
	return nil
}
func (f *fakeDatagramFlow) ReadDatagram() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.answers) == 0 {
		return nil, errFakeNoAnswer
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a, nil
}
func (f *fakeDatagramFlow) SetReadDeadline(time.Time) error { return nil }
func (f *fakeDatagramFlow) Close() error                    { return nil }

var errFakeNoAnswer = &fakeErr{"no answer"}

type fakeErr struct{ s string }

func (e *fakeErr) Error() string { return e.s }

type fakeOpener struct {
	mu      sync.Mutex
	flows   []*fakeDatagramFlow
	answers [][]byte // one per OpenUDP, in order
	opened  []string
}

func (o *fakeOpener) StreamsAvailable() bool { return true }
func (o *fakeOpener) OpenStream(string) (net.Conn, error) {
	return nil, errFakeNoAnswer
}
func (o *fakeOpener) DatagramsAvailable() bool { return true }
func (o *fakeOpener) OpenUDP(addr string) (relay.DatagramFlow, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, addr)
	f := &fakeDatagramFlow{}
	if len(o.answers) > 0 {
		f.answers = [][]byte{o.answers[0]}
		o.answers = o.answers[1:]
	}
	o.flows = append(o.flows, f)
	return f, nil
}

// Tunnel DNS must ride the stream datagram ask even when
// streams.udp is off (the app default): packet-form DNS depends
// on the server NAT/peer binding for its return path, and when
// that binding does not match the inner source the answer never
// comes back while stream TCP (TG) works — the web-dead split.
func TestAndroidDNSAskWithoutStreamsUDP(t *testing.T) {
	r, _, back := testRouter(androidSplit, true)
	opener := &fakeOpener{answers: [][]byte{dnsAnswer(7, "www.example.org", 60, "198.51.100.7")}}
	streams := newStreamRouter(&recordingInjector{}, true, false) // streams.udp off
	streams.setOpener(opener)
	var backMu sync.Mutex
	streams.toApps = func(pkt []byte) error {
		if r.RouteInbound(pkt) {
			backMu.Lock()
			*back = append(*back, append([]byte(nil), pkt...))
			backMu.Unlock()
		}
		return nil
	}
	r.streams = streams
	q := udpPacket(tunSrc, "223.5.5.5", 53100, 53, androidDNSQuestion(7, "www.example.org", 1))
	if r.RouteOutbound(q) {
		t.Fatal("tunnel DNS went packet-form instead of the datagram ask")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		backMu.Lock()
		n := len(*back)
		backMu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	backMu.Lock()
	defer backMu.Unlock()
	if len(*back) != 1 {
		t.Fatalf("ask answer not delivered: %d packets back", len(*back))
	}
	if srcOf((*back)[0]) != "223.5.5.5" {
		t.Fatalf("answer source %s, want addressed resolver restored", srcOf((*back)[0]))
	}
	opener.mu.Lock()
	defer opener.mu.Unlock()
	if len(opener.opened) != 1 || opener.opened[0] != "1.1.1.1:53" {
		t.Fatalf("ask opened %v, want one datagram flow to the tunnel resolver", opener.opened)
	}
}

// AAAA NODATA carries an SOA with a TTL so resolvers negative-
// cache instead of re-asking (churn). Manual proxy names kept
// their AAAA under block from 3886; 3893 closed that
// retention, so they are answered NODATA like unruled names
// and a learned v6 address is refused in route6, while an
// explicit manual CIDR proxy range still tunnels.
func TestAndroidAAAAConvergence(t *testing.T) {
	manual, err := parseManualRules([]string{"suffix,proxy.example,proxy", "cidr,2001:db8:1::/48,proxy"})
	if err != nil {
		t.Fatal(err)
	}
	direct := &recordingInjector{}
	var back [][]byte
	r := newAndroidRouter(androidSplit, routeIPv6Block,
		newIPRanges([]netip.Prefix{netip.MustParsePrefix("192.168.0.0/16")}), manual, nil,
		func(pkt []byte) error { back = append(back, append([]byte(nil), pkt...)); return nil })
	r.direct = direct

	// Unruled AAAA: NODATA with SOA authority, TTL 60.
	q := udpPacket(tunSrc, "8.8.8.8", 53101, 53, androidDNSQuestion(11, "www.example.org", 28))
	if r.RouteOutbound(q) || len(back) != 1 {
		t.Fatal("unruled AAAA under block was not answered in place")
	}
	msg := back[0][28:]
	if binary.BigEndian.Uint16(msg[6:]) != 0 || binary.BigEndian.Uint16(msg[8:]) != 1 {
		t.Fatalf("NODATA counts an=%d ns=%d, want 0/1 (SOA)", binary.BigEndian.Uint16(msg[6:]), binary.BigEndian.Uint16(msg[8:]))
	}
	_, off, ok := dnsName(msg, 12)
	if !ok {
		t.Fatal("NODATA question unparseable")
	}
	off += 4
	_, next, ok := dnsName(msg, off)
	if !ok || binary.BigEndian.Uint16(msg[next:]) != 6 {
		t.Fatal("NODATA authority is not an SOA record")
	}
	if ttl := binary.BigEndian.Uint32(msg[next+4:]); ttl != 60 {
		t.Fatalf("SOA TTL=%d, want 60", ttl)
	}

	// Manual proxy AAAA (3893): answered NODATA in place under
	// block, not asked through the tunnel; a v6 address for it
	// is refused, not tunnelled.
	before := len(back)
	q = udpPacket(tunSrc, "8.8.8.8", 53102, 53, androidDNSQuestion(12, "www.proxy.example", 28))
	if r.RouteOutbound(q) || len(back) != before+1 {
		t.Fatal("manual proxy AAAA was tunnelled instead of NODATA under block")
	}
	if r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41020, 443, tcpSYN)) {
		t.Fatal("manual proxy v6 address tunnelled under block")
	}
	// Manual CIDR proxy v6 tunnels under block too.
	u := make([]byte, 8)
	binary.BigEndian.PutUint16(u[0:], 41021)
	binary.BigEndian.PutUint16(u[2:], 443)
	if !r.RouteOutbound(ipv6Packet(17, "fd00::2", "2001:db8:1::1", u)) {
		t.Fatal("manual CIDR proxy v6 was refused under block")
	}

	// SVCB (65) under block: NODATA (its ipv6hint would hand back
	// a v6 literal the block then refuses), proxy names included
	// since 3893.
	before = len(back)
	q = udpPacket(tunSrc, "8.8.8.8", 53103, 53, androidDNSQuestion(13, "www.example.org", 65))
	if r.RouteOutbound(q) || len(back) != before+1 {
		t.Fatal("SVCB under block was not answered NODATA in place")
	}
	before = len(back)
	q = udpPacket(tunSrc, "8.8.8.8", 53104, 53, androidDNSQuestion(14, "www.proxy.example", 65))
	if r.RouteOutbound(q) || len(back) != before+1 {
		t.Fatal("manual proxy SVCB was tunnelled instead of NODATA under block")
	}

	// A private resolver and a manual-CIDR resolver do not leak
	// real AAAA under block when the packet reaches the TUN;
	// their A questions stay unsteered as before.
	before = len(back)
	q = udpPacket(tunSrc, "192.168.1.1", 53105, 53, androidDNSQuestion(15, "www.example.org", 28))
	if r.RouteOutbound(q) || len(back) != before+1 {
		t.Fatal("AAAA to a private resolver leaked under block")
	}
	q = udpPacket(tunSrc, "192.168.1.1", 53106, 53, androidDNSQuestion(16, "www.example.org", 1))
	if r.RouteOutbound(q) || dstOf(direct.pkts[len(direct.pkts)-1]) != "192.168.1.1" {
		t.Fatal("A to a private resolver was steered")
	}
}

// A refusal that cannot be written back is counted and logged,
// not silently dropped.
func TestAndroidWriteBackFailureCounted(t *testing.T) {
	r, _, _ := testRouter(androidSplit, true)
	r.writeBack = func([]byte) error { return errFakeNoAnswer }
	q := udpPacket(tunSrc, "8.8.8.8", 53110, 53, androidDNSQuestion(21, "www.example.org", 28))
	r.RouteOutbound(q)
	if got := r.nWriteBackFail.Load(); got != 1 {
		t.Fatalf("nWriteBackFail=%d, want 1", got)
	}
}

// Pure-v6 exit (android.pure-v6): AAAA is retained (NODATA would
// force the dead v4 path), global v6 tunnels even if the config
// still says block, and tunnel DNS is asked of a v6 resolver
// literal over the datagram ask — never packet-form to a v4
// resolver the exit cannot reach.
func TestAndroidPureV6(t *testing.T) {
	r, _, back := testRouter(androidSplit, true) // block in config
	r.pureV6 = true
	q := udpPacket(tunSrc, "223.5.5.5", 53130, 53, androidDNSQuestion(41, "www.example.org", 28))
	if !r.RouteOutbound(q) {
		t.Fatal("pure-v6: AAAA was NODATA'd instead of retained")
	}
	if len(*back) != 0 {
		t.Fatal("pure-v6: AAAA answered locally")
	}
	if !r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41040, 443, tcpSYN)) {
		t.Fatal("pure-v6: global v6 refused under config block")
	}
	// Tunnel DNS ask goes to the v6 resolver literal.
	opener := &fakeOpener{answers: [][]byte{dnsAnswer(42, "www.example.org", 60, "198.51.100.7")}}
	streams := newStreamRouter(&recordingInjector{}, true, false)
	streams.setOpener(opener)
	streams.dnsAskAddr = netip.MustParseAddrPort("[2606:4700:4700::1111]:53")
	var backMu sync.Mutex
	streams.toApps = func(pkt []byte) error {
		if r.RouteInbound(pkt) {
			backMu.Lock()
			*back = append(*back, append([]byte(nil), pkt...))
			backMu.Unlock()
		}
		return nil
	}
	r.streams = streams
	q = udpPacket(tunSrc, "223.5.5.5", 53131, 53, androidDNSQuestion(42, "www.example.org", 1))
	if r.RouteOutbound(q) {
		t.Fatal("pure-v6: tunnel DNS went packet-form")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		backMu.Lock()
		n := len(*back)
		backMu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	backMu.Lock()
	defer backMu.Unlock()
	opener.mu.Lock()
	opened := append([]string(nil), opener.opened...)
	opener.mu.Unlock()
	if len(opened) != 1 || opened[0] != "[2606:4700:4700::1111]:53" {
		t.Fatalf("pure-v6: ask opened %v, want the v6 resolver literal", opened)
	}
	if len(*back) != 1 || srcOf((*back)[0]) != "223.5.5.5" {
		t.Fatalf("pure-v6: answer not delivered with addressed source restored: %d", len(*back))
	}
}

// The official dns key may carry a v6 resolver for the pure-v6
// tunnel DNS; desktop paths keep seeing only the v4 entries.
func TestDNSServersV6Entry(t *testing.T) {
	doc, err := conf.Parse([]byte("dns = [\"1.1.1.1\", \"2606:4700:4700::1111\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	servers, err := dnsServers(doc)
	if err != nil || len(servers) != 2 {
		t.Fatalf("dnsServers with v6 entry = %v, %v", servers, err)
	}
	if got := dnsOrNone(doc); len(got) != 1 || !got[0].Is4() {
		t.Fatalf("dnsOrNone = %v, want only the v4 entry", got)
	}
}
