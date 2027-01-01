// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"encoding/binary"
	"errors"
	"log"
	"net/netip"
	"testing"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// 3887 Part C (Martha wrong-convergence, second half): DNS answers
// follow the exit's address-family capability, an unmarked exit
// that looks pure-v6 is called out instead of silently forcing
// v4, and a v4-only destination on a marked pure-v6 exit fails
// at once and explicitly instead of a late reset behind a local
// SYN-ACK. No DNS64/NAT64 is assumed anywhere below.

// On a marked pure-v6 exit an A answer for a tunnel-placed name
// hands the application an address the exit cannot dial: the
// local DNS layer answers NODATA for it (explicit, cacheable),
// while AAAA is retained and direct-placed names keep their A
// (the phone's own v4 egress can reach those).
func TestExitCapPureV6DNSByCapability(t *testing.T) {
	// Global mode: every unruled name is tunnel-placed.
	r, _, back := testRouter(androidGlobal, true)
	r.pureV6 = true
	q := udpPacket(tunSrc, "8.8.8.8", 53200, 53, androidDNSQuestion(51, "www.example.org", 1))
	if r.RouteOutbound(q) {
		t.Fatal("pure-v6 global: A question tunnelled, want local NODATA (exit has no v4 egress)")
	}
	if len(*back) != 1 {
		t.Fatalf("pure-v6 global: %d packets back, want one NODATA answer", len(*back))
	}
	msg := (*back)[0][28:]
	if binary.BigEndian.Uint16(msg[6:]) != 0 {
		t.Fatalf("pure-v6 global: A NODATA carries %d answers", binary.BigEndian.Uint16(msg[6:]))
	}
	// AAAA on the same exit is retained, never NODATA'd.
	q = udpPacket(tunSrc, "8.8.8.8", 53201, 53, androidDNSQuestion(52, "www.example.org", 28))
	if !r.RouteOutbound(q) {
		t.Fatal("pure-v6 global: AAAA not retained")
	}

	// Split mode: a manual proxy name's A is tunnel-only, so it
	// is NODATA; manual direct and smart-direct names keep A.
	manual, err := parseManualRules([]string{
		"suffix,proxy.example,proxy", "suffix,baidu.com,direct"})
	if err != nil {
		t.Fatal(err)
	}
	r2, direct2, back2 := testRouter(androidSplit, true)
	r2.manual = manual
	r2.pureV6 = true
	r2.dnsRetryAfter = time.Hour // no retransmit timer racing the test harness
	q = udpPacket(tunSrc, "8.8.8.8", 53202, 53, androidDNSQuestion(53, "www.proxy.example", 1))
	if r2.RouteOutbound(q) || len(*back2) != 1 {
		t.Fatal("pure-v6 split: manual proxy A not answered NODATA in place")
	}
	q = udpPacket(tunSrc, "8.8.8.8", 53203, 53, androidDNSQuestion(54, "www.baidu.com", 1))
	if r2.RouteOutbound(q) || len(*back2) != 1 {
		t.Fatal("pure-v6 split: manual direct A was NODATA'd or tunnelled")
	}
	if len(direct2.pkts) == 0 || dstOf(direct2.pkts[len(direct2.pkts)-1]) != "223.5.5.5" {
		t.Fatal("pure-v6 split: manual direct A not asked of the domestic resolver")
	}
	q = udpPacket(tunSrc, "8.8.8.8", 53204, 53, androidDNSQuestion(55, "www.example.cn", 1))
	if r2.RouteOutbound(q) || len(*back2) != 1 {
		t.Fatal("pure-v6 split: smart-direct A was NODATA'd or tunnelled")
	}
	// Split unruled A still asks through the tunnel: its answer
	// may classify direct (China range), and a proxy-placed
	// result is refused explicitly at connect time (below).
	q = udpPacket(tunSrc, "8.8.8.8", 53205, 53, androidDNSQuestion(56, "www.example.org", 1))
	if !r2.RouteOutbound(q) {
		t.Fatal("pure-v6 split: unruled A not asked through the tunnel")
	}

	// Unmarked (capability unknown) and tunnel-mode exits keep
	// today's answers: A passes, AAAA follows route.ipv6.
	r3, _, back3 := testRouter(androidGlobal, true)
	q = udpPacket(tunSrc, "8.8.8.8", 53206, 53, androidDNSQuestion(57, "www.example.org", 1))
	if !r3.RouteOutbound(q) || len(*back3) != 0 {
		t.Fatal("unmarked global: A answer changed")
	}
}

// A v4 destination placed in the tunnel on a marked pure-v6
// exit cannot be dialled by the exit. It is refused here, at
// the SYN / first datagram, with an explicit reset/unreachable
// — never handed to the stream engine to fake a local SYN-ACK
// and reset late. Direct-placed v4 (split ranges, manual
// direct) and private destinations are untouched.
func TestExitCapPureV6V4FailsFastExplicit(t *testing.T) {
	r, direct, back := testRouter(androidSplit, true)
	r.pureV6 = true
	// Proxy-placed v4 SYN: immediate RST back, not tunnelled.
	syn := tcpPacket(tunSrc, "198.51.100.7", 41050, 443, tcpSYN)
	if r.RouteOutbound(syn) {
		t.Fatal("pure-v6: v4 SYN tunnelled to an exit with no v4 egress")
	}
	if len(*back) != 1 {
		t.Fatalf("pure-v6: %d packets back, want one immediate RST", len(*back))
	}
	rst := (*back)[0]
	if rst[9] != 6 || rst[33]&(tcpRST|tcpACK) != tcpRST|tcpACK {
		t.Fatalf("pure-v6: reply is not RST|ACK (proto=%d flags=%#x)", rst[9], rst[33])
	}
	if srcOf(rst) != "198.51.100.7" {
		t.Fatalf("pure-v6: RST source %s, want the destination", srcOf(rst))
	}
	// A retransmitted SYN is refused again, not let through by
	// the flow table placement.
	if r.RouteOutbound(tcpPacket(tunSrc, "198.51.100.7", 41050, 443, tcpSYN)) {
		t.Fatal("pure-v6: retransmitted v4 SYN tunnelled")
	}
	if len(*back) != 2 {
		t.Fatalf("pure-v6: retransmit got %d replies total, want 2", len(*back))
	}
	// Proxy-placed v4 UDP: explicit ICMP unreachable, not a
	// blackhole packet into the tunnel. UDP/443 is exempt:
	// QUIC stays the official VN's business downstream.
	u := udpPacket(tunSrc, "198.51.100.7", 41051, 8443, []byte{0xc0, 0, 0, 1})
	if r.RouteOutbound(u) {
		t.Fatal("pure-v6: v4 UDP tunnelled to an exit with no v4 egress")
	}
	if len(*back) != 3 || (*back)[2][9] != 1 {
		t.Fatalf("pure-v6: v4 UDP reply missing or not ICMP (%d back)", len(*back))
	}
	if !r.RouteOutbound(udpPacket(tunSrc, "198.51.100.7", 41055, 443, make([]byte, 1200))) {
		t.Fatal("pure-v6: v4 QUIC not left to the official VN downstream")
	}
	if len(*back) != 3 {
		t.Fatal("pure-v6: v4 QUIC answered here instead of VN downstream")
	}
	// Direct-placed v4 (split range stands in for China list)
	// still goes direct: the phone's v4 egress reaches it.
	if r.RouteOutbound(tcpPacket(tunSrc, "203.0.113.9", 41052, 443, tcpSYN)) {
		t.Fatal("pure-v6: direct-range v4 SYN tunnelled")
	}
	if len(direct.pkts) == 0 || dstOf(direct.pkts[len(direct.pkts)-1]) != "203.0.113.9" {
		t.Fatal("pure-v6: direct-range v4 SYN not injected direct")
	}
	if len(*back) != 3 {
		t.Fatal("pure-v6: direct-range v4 SYN was refused")
	}
	// A private v4 destination a manual rule proxies is left
	// to try: a pure-v6-WAN server may still reach its own LAN.
	manual, err := parseManualRules([]string{"cidr,192.168.7.0/24,proxy"})
	if err != nil {
		t.Fatal(err)
	}
	r.manual = manual
	if !r.RouteOutbound(tcpPacket(tunSrc, "192.168.7.9", 41053, 443, tcpSYN)) {
		t.Fatal("pure-v6: manual-proxy private v4 SYN refused instead of tried")
	}
	// Unmarked exit: v4 SYN tunnels exactly as before.
	r2, _, back2 := testRouter(androidSplit, true)
	if !r2.RouteOutbound(tcpPacket(tunSrc, "198.51.100.7", 41054, 443, tcpSYN)) {
		t.Fatal("unmarked: v4 SYN no longer tunnels")
	}
	if len(*back2) != 0 {
		t.Fatal("unmarked: v4 SYN refused")
	}
}

// The DNS-by-capability policy table, all three capabilities:
// only a marked pure-v6 exit NODATAs tunnel-placed A; unknown
// and v6-tunnel exits answer as before.
func TestExitCapDNSPolicyTable(t *testing.T) {
	cases := []struct {
		cap          exitCapability
		mode         androidMode
		verdict      names.Verdict
		smartDirect  bool
		qtype        uint16
		resolverRule bool
		want         bool
	}{
		{exitCapPureV6, androidGlobal, names.None, false, 1, false, true},
		{exitCapPureV6, androidSplit, names.Proxy, false, 1, false, true},
		{exitCapPureV6, androidDirect, names.Proxy, false, 1, false, true},
		{exitCapPureV6, androidSplit, names.None, false, 1, false, false},
		{exitCapPureV6, androidSplit, names.None, true, 1, false, false},
		{exitCapPureV6, androidGlobal, names.Direct, false, 1, false, false},
		{exitCapPureV6, androidGlobal, names.None, false, 1, true, false},
		{exitCapPureV6, androidGlobal, names.None, false, 28, false, false},
		{exitCapPureV6, androidGlobal, names.None, false, 65, false, false},
		{exitCapUnknown, androidGlobal, names.None, false, 1, false, false},
		{exitCapV6Tunnel, androidGlobal, names.None, false, 1, false, false},
	}
	for i, c := range cases {
		if got := dnsNoDataForExit(c.cap, c.mode, c.verdict, c.smartDirect, c.qtype, c.resolverRule); got != c.want {
			t.Errorf("case %d: dnsNoDataForExit=%v, want %v", i, got, c.want)
		}
	}
}

// An unmarked exit that looks pure-v6 is called out in the log
// with the mark as the remedy, instead of silently forcing v4
// forever. Strong form: distinct v4 dials fail, v6 dials
// succeed, no v4 success. Weak form (block mode, v6 refused
// locally so it never succeeds): more v4 failures while AAAA
// is forced back. A single v4 success clears the evidence,
// and a marked exit never warns.
func TestExitCapSuspectedPureV6Warning(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	fail := errors.New("dial failed")
	addr := func(s string) netip.Addr { return netip.MustParseAddr(s) }

	r, _, _ := testRouter(androidSplit, true)
	// Two distinct v4 failures + a v6 success: not yet.
	r.observeStreamResult(addr("198.51.100.1"), fail)
	r.observeStreamResult(addr("198.51.100.2"), fail)
	r.observeStreamResult(addr("2001:db8::1"), nil)
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("warned below threshold")
	}
	// Third distinct v4 failure: warn, naming the mark.
	r.observeStreamResult(addr("198.51.100.3"), fail)
	if !bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) ||
		!bytes.Contains(buf.Bytes(), []byte("x-pure-v6=1")) {
		t.Fatalf("strong morphology did not warn with the remedy: %q", buf.String())
	}
	// Latched: more failures do not re-warn inside the interval.
	n := buf.Len()
	r.observeStreamResult(addr("198.51.100.4"), fail)
	if buf.Len() != n {
		t.Fatal("warning repeated inside the latch interval")
	}

	// A v4 success clears the evidence: the same failures
	// afterwards start from zero.
	r2, _, _ := testRouter(androidSplit, true)
	buf.Reset()
	r2.observeStreamResult(addr("198.51.100.1"), fail)
	r2.observeStreamResult(addr("198.51.100.2"), fail)
	r2.observeStreamResult(addr("198.51.100.9"), nil) // v4 egress proven
	r2.observeStreamResult(addr("198.51.100.3"), fail)
	r2.observeStreamResult(addr("2001:db8::1"), nil)
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("warned after a v4 success cleared the evidence")
	}

	// Weak form: five distinct v4 failures, no success of
	// either family, AAAA forced back three times.
	r3, _, _ := testRouter(androidSplit, true)
	buf.Reset()
	for i := 0; i < 3; i++ {
		r3.noteAAAAForced()
	}
	for _, d := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4"} {
		r3.observeStreamResult(addr(d), fail)
	}
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("weak morphology warned below threshold")
	}
	r3.observeStreamResult(addr("198.51.100.5"), fail)
	if !bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("weak morphology did not warn")
	}

	// Lane-closed errors say nothing about the exit.
	r4, _, _ := testRouter(androidSplit, true)
	buf.Reset()
	for _, d := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3"} {
		r4.observeStreamResult(addr(d), errLaneClosed)
	}
	r4.observeStreamResult(addr("2001:db8::1"), nil)
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("lane-closed errors counted as exit evidence")
	}

	// Marked exit: never warns (the remedy is already applied).
	r5, _, _ := testRouter(androidSplit, true)
	r5.pureV6 = true
	buf.Reset()
	for _, d := range []string{"198.51.100.1", "198.51.100.2", "198.51.100.3"} {
		r5.observeStreamResult(addr(d), fail)
	}
	r5.observeStreamResult(addr("2001:db8::1"), nil)
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("marked pure-v6 exit warned to mark itself")
	}

	// Evidence expires with the window.
	r6, _, _ := testRouter(androidSplit, true)
	base := time.Now()
	r6.now = func() time.Time { return base }
	buf.Reset()
	r6.observeStreamResult(addr("198.51.100.1"), fail)
	r6.observeStreamResult(addr("198.51.100.2"), fail)
	r6.now = func() time.Time { return base.Add(exitCapWindow + time.Minute) }
	r6.observeStreamResult(addr("198.51.100.3"), fail)
	r6.observeStreamResult(addr("2001:db8::1"), nil)
	if bytes.Contains(buf.Bytes(), []byte("疑似纯IPv6出口未标记")) {
		t.Fatal("stale evidence outside the window warned")
	}
}
