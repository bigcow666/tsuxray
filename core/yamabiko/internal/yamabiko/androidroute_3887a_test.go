// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

// 3887 part A: Happy Eyeballs convergence, proxy-name AAAA/SVCB
// serial-wait removal, DNS flight penetration. Red first against
// the 3886 tree, then green.

import (
	"encoding/binary"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

func tcp6DataPacket(src, dst string, sport, dport uint16, flags byte, payload []byte) []byte {
	t := make([]byte, 20+len(payload))
	binary.BigEndian.PutUint16(t[0:], sport)
	binary.BigEndian.PutUint16(t[2:], dport)
	t[12] = 5 << 4
	t[13] = flags
	copy(t[20:], payload)
	return ipv6Packet(6, src, dst, t)
}

type lockedPkts struct {
	mu   sync.Mutex
	pkts [][]byte
}

func (l *lockedPkts) add(pkt []byte) {
	l.mu.Lock()
	l.pkts = append(l.pkts, append([]byte(nil), pkt...))
	l.mu.Unlock()
}
func (l *lockedPkts) len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pkts)
}
func (l *lockedPkts) at(i int) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pkts[i]
}

type lockedInjector struct{ lockedPkts }

func (l *lockedInjector) Inject(pkt []byte)                       { l.add(pkt) }
func (l *lockedInjector) Has(netip.AddrPort, netip.AddrPort) bool { return false }

func proxyRouter3887(t *testing.T) (*androidRouter, *lockedInjector, *lockedPkts) {
	t.Helper()
	manual, err := parseManualRules([]string{"suffix,proxy.example,proxy", "cidr,2001:db8:1::/48,proxy"})
	if err != nil {
		t.Fatal(err)
	}
	engine := &lockedInjector{}
	back := &lockedPkts{}
	r := newAndroidRouter(androidSplit, routeIPv6Block,
		newIPRanges([]netip.Prefix{netip.MustParsePrefix("192.168.0.0/16")}), manual, nil,
		func(pkt []byte) error { back.add(pkt); return nil })
	r.direct = &recordingInjector{}
	streams := newStreamRouter(engine, true, false)
	streams.setOpener(&fakeOpener{})
	r.streams = streams
	return r, engine, back
}

// learnProxyV6 used to learn 2001:db8::9 from a retained
// manual proxy AAAA; 3893 closed that retention under block,
// so the HE gate is exercised through the fixture's explicit
// manual CIDR proxy range (2001:db8:1::/48) instead, which
// still tunnels under block. Kept as a no-op seam so the
// gate test below reads as before.
func learnProxyV6(t *testing.T, r *androidRouter) {
	t.Helper()
}

// An unproven v6 candidate must not win Happy Eyeballs by local
// SYN-ACK: its SYN is held briefly so a v4 candidate started a
// stagger later commits first. Once tunnel v6 data has been seen
// (egress proven) there is no hold; a v6 address whose stream
// reset with no data is refused at once instead of re-paying the
// dial timeout.
func TestAndroidHEUnprovenV6Held(t *testing.T) {
	r, engine, back := proxyRouter3887(t)
	learnProxyV6(t, r)

	if r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8:1::9", 41020, 443, tcpSYN)) {
		t.Fatal("unproven v6 SYN went packet-form")
	}
	if engine.len() != 0 {
		t.Fatal("unproven v6 SYN reached the stream engine at once (local SYN-ACK wins HE)")
	}
	// A retransmitted SYN of the held flow must not slip past.
	r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8:1::9", 41020, 443, tcpSYN))
	if engine.len() != 0 {
		t.Fatal("held flow retransmit slipped past the hold")
	}
	deadline := time.Now().Add(3 * time.Second)
	for engine.len() == 0 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if engine.len() != 1 {
		t.Fatalf("held SYN never released: engine pkts=%d", engine.len())
	}

	// Data back over tunnel v6 proves the egress: no more hold.
	r.RouteInbound(tcp6DataPacket("2001:db8:1::9", "fd00::2", 443, 41020, tcpACK|0x08, []byte("x")))
	if r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8:1::9", 41021, 443, tcpSYN)) {
		t.Fatal("proven v6 SYN went packet-form")
	}
	if engine.len() != 2 {
		t.Fatalf("proven v6 SYN was held: engine pkts=%d, want 2", engine.len())
	}

	// A reset with no data marks the address bad: the next SYN is
	// refused in place (RST back), not held and re-dialled.
	r2, engine2, back2 := proxyRouter3887(t)
	learnProxyV6(t, r2)
	r2.RouteOutbound(tcp6Packet("fd00::2", "2001:db8:1::9", 41030, 443, tcpSYN))
	deadline = time.Now().Add(3 * time.Second)
	for engine2.len() == 0 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if engine2.len() != 1 {
		t.Fatalf("held SYN never released (bad-mark setup): %d", engine2.len())
	}
	r2.RouteInbound(tcp6Packet("2001:db8:1::9", "fd00::2", 443, 41030, tcpRST|tcpACK))
	before := back2.len()
	if r2.RouteOutbound(tcp6Packet("fd00::2", "2001:db8:1::9", 41031, 443, tcpSYN)) {
		t.Fatal("bad v6 SYN went packet-form")
	}
	if engine2.len() != 1 {
		t.Fatal("bad v6 SYN was re-dialled instead of refused at once")
	}
	if back2.len() != before+1 {
		t.Fatal("bad v6 SYN got no immediate RST refusal")
	}
	_ = back
}

// Pure-v6 exit, integrated 3887A+C: the mirror image. Part A
// held a tunnel-bound v4 SYN briefly so the v6 candidate commits
// first; part C refuses it explicitly at once instead, which
// settles Happy Eyeballs on v6 faster than any hold and never
// fakes a local SYN-ACK. The refusal runs first, so the v4 SYN
// is reset in place and never reaches the stream engine, while
// v6 itself is never held.
func TestAndroidHEPureV6HoldsV4(t *testing.T) {
	r, engine, back := proxyRouter3887(t)
	r.pureV6 = true
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.9", 41040, 443, tcpSYN)) {
		t.Fatal("pure-v6 v4 SYN went packet-form")
	}
	if engine.len() != 0 {
		t.Fatal("pure-v6: dead-path v4 SYN reached stream engine at once")
	}
	if back.len() != 1 {
		t.Fatalf("pure-v6: v4 SYN got no immediate RST refusal: back=%d", back.len())
	}
	if r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41041, 443, tcpSYN)) {
		t.Fatal("pure-v6 v6 SYN went packet-form")
	}
	if engine.len() != 1 {
		t.Fatalf("pure-v6: v6 SYN was held: engine pkts=%d, want 1", engine.len())
	}
	// No held v4 SYN is released later either: refused is final.
	time.Sleep(500 * time.Millisecond)
	if engine.len() != 1 {
		t.Fatalf("pure-v6: refused v4 SYN reached engine later: %d", engine.len())
	}
}

// qtypeOpener answers datagram asks by question type, counting
// asks per type, so ask/cache behaviour is observable.
type qtypeOpener struct {
	mu    sync.Mutex
	asks  map[uint16]int
	ttl   uint32
	delay time.Duration
}

func (o *qtypeOpener) StreamsAvailable() bool { return true }
func (o *qtypeOpener) OpenStream(string) (net.Conn, error) {
	return nil, errFakeNoAnswer
}
func (o *qtypeOpener) DatagramsAvailable() bool { return true }
func (o *qtypeOpener) OpenUDP(string) (relay.DatagramFlow, error) {
	return &qtypeFlow{o: o}, nil
}
func (o *qtypeOpener) count(qtype uint16) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.asks[qtype]
}

type qtypeFlow struct {
	o *qtypeOpener
	q []byte
}

func (f *qtypeFlow) SendDatagram(p []byte) error {
	f.q = append([]byte(nil), p...)
	return nil
}
func (f *qtypeFlow) ReadDatagram() ([]byte, error) {
	if f.o.delay > 0 {
		time.Sleep(f.o.delay)
	}
	id, name, qtype, ok := parseDNSQuery(f.q)
	if !ok {
		return nil, errFakeNoAnswer
	}
	f.o.mu.Lock()
	if f.o.asks == nil {
		f.o.asks = make(map[uint16]int)
	}
	f.o.asks[qtype]++
	f.o.mu.Unlock()
	switch qtype {
	case 1:
		return dnsAnswer(id, name, f.o.ttl, "198.51.100.7"), nil
	case 28:
		return dnsAnswer6(id, name, f.o.ttl, "2001:db8::9"), nil
	case 65:
		msg := androidDNSQuestion(id, name, 65)
		binary.BigEndian.PutUint16(msg[2:], 0x8180)
		binary.BigEndian.PutUint16(msg[6:], 1)
		msg = append(msg, 0xC0, 0x0C)
		msg = binary.BigEndian.AppendUint16(msg, 65)
		msg = binary.BigEndian.AppendUint16(msg, 1)
		msg = binary.BigEndian.AppendUint32(msg, f.o.ttl)
		msg = binary.BigEndian.AppendUint16(msg, 3) // priority 1, root target
		msg = binary.BigEndian.AppendUint16(msg, 1)
		msg = append(msg, 0)
		return msg, nil
	}
	return nil, errFakeNoAnswer
}
func (f *qtypeFlow) SetReadDeadline(time.Time) error { return nil }
func (f *qtypeFlow) Close() error                    { return nil }

// A manual proxy name asked serially (A, then AAAA, then SVCB):
// since 3894 the first question no longer prefetches its
// siblings in parallel, so each serial follower asks over the
// tunnel for itself exactly once; a repeat ask of a type
// actually asked is answered from the cache in place.
func TestAndroidProxyNameSerialDNSNoPrefetch(t *testing.T) {
	r, _, back := proxyRouter3887(t)
	// Under block the AAAA/SVCB followers are NODATA'd before
	// the cache since 3893; the cache serving path remains
	// for route.ipv6=tunnel (and pure-v6/direct), so exercise
	// it there.
	r.ipv6 = routeIPv6Tunnel
	opener := &qtypeOpener{ttl: 300}
	r.streams.setOpener(opener)
	r.streams.toApps = func(pkt []byte) error {
		if r.RouteInbound(pkt) {
			back.add(pkt)
		}
		return nil
	}
	q := func(id uint16, qtype uint16, sport uint16) []byte {
		return udpPacket(tunSrc, "8.8.8.8", sport, 53, androidDNSQuestion(id, "www.proxy.example", qtype))
	}
	r.RouteOutbound(q(1, 1, 53200)) // A first, as a serial resolver asks
	time.Sleep(400 * time.Millisecond)
	if opener.count(1) != 1 || opener.count(28) != 0 || opener.count(65) != 0 {
		t.Fatalf("siblings prefetched: A asks=%d AAAA asks=%d SVCB asks=%d, want 1/0/0",
			opener.count(1), opener.count(28), opener.count(65))
	}
	// Serial AAAA asks for itself: one tunnel ask, answer back.
	before := back.len()
	r.RouteOutbound(q(2, 28, 53201))
	deadline := time.Now().Add(3 * time.Second)
	for back.len() == before && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if opener.count(28) != 1 {
		t.Fatalf("serial AAAA tunnel asks=%d, want its own 1", opener.count(28))
	}
	if back.len() != before+1 {
		t.Fatal("serial AAAA answer not delivered")
	}
	// Repeat AAAA: answered in place from the actually-asked
	// cache, no second tunnel ask, asker's ID kept.
	time.Sleep(50 * time.Millisecond)
	before = back.len()
	r.RouteOutbound(q(5, 28, 53205))
	if opener.count(28) != 1 {
		t.Fatalf("repeat AAAA paid a second tunnel ask: %d", opener.count(28))
	}
	if back.len() != before+1 {
		t.Fatal("repeat AAAA not answered in place from cache")
	}
	msg := back.at(back.len() - 1)[28:]
	if binary.BigEndian.Uint16(msg) != 5 {
		t.Fatalf("cached AAAA answer id=%d, want the asker's 5", binary.BigEndian.Uint16(msg))
	}
	if _, _, addrs, ok := parseDNSResponse(msg); !ok || len(addrs) != 1 || addrs[0].addr.String() != "2001:db8::9" {
		t.Fatalf("cached AAAA answer wrong: %v %v", addrs, ok)
	}
	// Serial SVCB likewise asks for itself once.
	before = back.len()
	r.RouteOutbound(q(3, 65, 53202))
	deadline = time.Now().Add(3 * time.Second)
	for back.len() == before && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if opener.count(65) != 1 {
		t.Fatalf("serial SVCB tunnel asks=%d, want its own 1", opener.count(65))
	}
	if back.len() != before+1 {
		t.Fatal("serial SVCB answer not delivered")
	}
}

// When the first ask and its 400ms retransmit both fail, the
// application's own retransmit must penetrate the flight instead
// of being coalesced away until the 2s TTL.
func TestAndroidDNSFlightPenetration(t *testing.T) {
	r, _, _ := testRouter(androidSplit, true)
	direct := &dnsCountInjector{}
	r.direct = direct
	r.dnsRetryAfter = 30 * time.Millisecond
	q := func() []byte {
		return udpPacket(tunSrc, "1.1.1.1", 53000, 53, androidDNSQuestion(0x4242, "www.baidu.com", 1))
	}
	r.RouteOutbound(q())
	if direct.count() != 1 {
		t.Fatalf("injects=%d, want 1", direct.count())
	}
	// Duplicate before the retransmit: still coalesced.
	r.RouteOutbound(q())
	if direct.count() != 1 {
		t.Fatalf("early duplicate forwarded: %d", direct.count())
	}
	// The single retransmit fires; no answer ever comes.
	deadline := time.Now().Add(3 * time.Second)
	for direct.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if direct.count() != 2 {
		t.Fatalf("retransmit did not fire: %d", direct.count())
	}
	// Well past retransmit + one more retry interval with no
	// answer (both asks lost): the app retransmit penetrates.
	time.Sleep(80 * time.Millisecond)
	r.RouteOutbound(q())
	if direct.count() != 3 {
		t.Fatalf("app retransmit coalesced into dead flight: injects=%d, want 3", direct.count())
	}
}
