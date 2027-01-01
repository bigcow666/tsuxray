// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

// 3893: single-variable discrimination for dual-instance
// slowness. Back on the 3891 baseline (3892 dnsask dropped),
// only the 3886 AAAA/SVCB retention for manual proxy names
// under route.ipv6=block is closed: the question is answered
// NODATA locally again and a learned v6 address no longer
// tunnels, so one name raises one (v4) leg into the tunnel
// instead of two. A marked pure-v6 exit keeps its AAAA and
// its v6 tunnel (v4 is the dead path there); route.ipv6
// direct/tunnel and an explicit manual CIDR proxy range are
// unchanged. Red first against the 3891 tree, then green.

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/names"
)

func proxyRouter3893(t *testing.T) (*androidRouter, *[][]byte) {
	t.Helper()
	manual, err := parseManualRules([]string{"suffix,proxy.example,proxy", "cidr,2001:db8:1::/48,proxy"})
	if err != nil {
		t.Fatal(err)
	}
	var back [][]byte
	r := newAndroidRouter(androidSplit, routeIPv6Block,
		newIPRanges([]netip.Prefix{netip.MustParsePrefix("192.168.0.0/16")}), manual, nil,
		func(pkt []byte) error { back = append(back, append([]byte(nil), pkt...)); return nil })
	r.direct = &recordingInjector{}
	return r, &back
}

// seedLearnedProxyV6 plants a learned proxy v6 address as a
// asked AAAA answer would have left it, without
// asking the question this build no longer forwards.
func seedLearnedProxyV6(r *androidRouter) {
	r.learned[netip.MustParseAddr("2001:db8::9")] =
		learnedEntry{names.Proxy, r.now().Add(time.Hour)}
}

func TestAndroid3893ProxyAAAAAndSVCBNoDataUnderBlock(t *testing.T) {
	r, back := proxyRouter3893(t)
	for _, tc := range []struct {
		qtype uint16
		sport uint16
	}{{28, 53301}, {65, 53302}} {
		before := len(*back)
		q := udpPacket(tunSrc, "8.8.8.8", tc.sport, 53,
			androidDNSQuestion(tc.sport, "www.proxy.example", tc.qtype))
		if r.RouteOutbound(q) {
			t.Fatalf("qtype %d: manual proxy question tunnelled under block (AAAA retention still on)", tc.qtype)
		}
		if len(*back) != before+1 {
			t.Fatalf("qtype %d: no local NODATA answer (back=%d)", tc.qtype, len(*back))
		}
		msg := (*back)[len(*back)-1][28:]
		if an := binary.BigEndian.Uint16(msg[6:]); an != 0 {
			t.Fatalf("qtype %d: NODATA answer count=%d, want 0", tc.qtype, an)
		}
	}
	// The v4 leg is untouched: a proxy A question still tunnels.
	q := udpPacket(tunSrc, "8.8.8.8", 53303, 53, androidDNSQuestion(3, "www.proxy.example", 1))
	if !r.RouteOutbound(q) || dstOf(q) != "1.1.1.1" {
		t.Fatal("manual proxy A question no longer tunnelled")
	}
}

func TestAndroid3893LearnedV6NotTunnelledUnderBlock(t *testing.T) {
	r, back := proxyRouter3893(t)
	seedLearnedProxyV6(r)
	before := len(*back)
	if r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41120, 443, tcpSYN)) {
		t.Fatal("learned proxy v6 SYN tunnelled under block")
	}
	if len(*back) != before+1 {
		t.Fatal("learned proxy v6 SYN got no prompt refusal")
	}
	u := make([]byte, 8)
	binary.BigEndian.PutUint16(u[0:], 41121)
	binary.BigEndian.PutUint16(u[2:], 443)
	if r.RouteOutbound(ipv6Packet(17, "fd00::2", "2001:db8::9", u)) {
		t.Fatal("learned proxy v6 UDP tunnelled under block")
	}
	// An explicit manual CIDR proxy range is the user's own
	// address rule, not a learned address: unchanged.
	if !r.RouteOutbound(ipv6Packet(17, "fd00::2", "2001:db8:1::1", u)) {
		t.Fatal("manual CIDR proxy v6 refused under block (explicit rule changed)")
	}
}

func TestAndroid3893PureV6KeepsAAAAAndV6Tunnel(t *testing.T) {
	r, back := proxyRouter3893(t) // block in config
	r.pureV6 = true
	for _, qtype := range []uint16{28, 65} {
		q := udpPacket(tunSrc, "8.8.8.8", 53311, 53,
			androidDNSQuestion(11, "www.proxy.example", qtype))
		if !r.RouteOutbound(q) {
			t.Fatalf("pure-v6 qtype %d: manual proxy question NODATA'd instead of retained", qtype)
		}
	}
	if len(*back) != 0 {
		t.Fatal("pure-v6: AAAA/SVCB answered locally")
	}
	seedLearnedProxyV6(r)
	if !r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41130, 443, tcpSYN)) {
		t.Fatal("pure-v6: learned v6 refused under config block")
	}
}

func TestAndroid3893NonBlockModesUnchanged(t *testing.T) {
	// route.ipv6=tunnel: proxy AAAA retained, learned v6 tunnels.
	r, _ := proxyRouter3893(t)
	r.ipv6 = routeIPv6Tunnel
	q := udpPacket(tunSrc, "8.8.8.8", 53321, 53, androidDNSQuestion(21, "www.proxy.example", 28))
	if !r.RouteOutbound(q) {
		t.Fatal("ipv6=tunnel: manual proxy AAAA NODATA'd")
	}
	seedLearnedProxyV6(r)
	if !r.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41140, 443, tcpSYN)) {
		t.Fatal("ipv6=tunnel: learned v6 refused")
	}
	// route.ipv6=direct: a manual proxy name's learned v6
	// still tunnels (the manual rule outranks the family
	// placement), as before 3893.
	r2, _ := proxyRouter3893(t)
	r2.ipv6 = routeIPv6Direct
	seedLearnedProxyV6(r2)
	if !r2.RouteOutbound(tcp6Packet("fd00::2", "2001:db8::9", 41141, 443, tcpSYN)) {
		t.Fatal("ipv6=direct: learned proxy v6 no longer tunnels")
	}
}
