// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package appengine

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/AFK-in-RL/yamabiko/internal/approute"
	"github.com/AFK-in-RL/yamabiko/internal/procmatch"
)

// fakeMatcher maps a source port to a process, so tests can drive classification.
type fakeMatcher struct{ byPort map[uint16]procmatch.Process }

func (f fakeMatcher) Lookup(_ netip.Addr, port uint16, _ procmatch.Proto) (procmatch.Process, bool) {
	p, ok := f.byPort[port]
	return p, ok
}
func (fakeMatcher) All() []procmatch.Flow { return nil }
func (fakeMatcher) Refresh() error        { return nil }

// pkt builds a 40-byte IPv4 TCP/UDP packet (room for a TCP header).
func pkt(proto byte, src, dst string, sport, dport uint16) []byte {
	p := make([]byte, 40)
	p[0] = 0x45
	p[2], p[3] = byte(len(p)>>8), byte(len(p))
	p[9] = proto
	copy(p[12:16], netip.MustParseAddr(src).AsSlice())
	copy(p[16:20], netip.MustParseAddr(dst).AsSlice())
	p[20], p[21] = byte(sport>>8), byte(sport)
	p[22], p[23] = byte(dport>>8), byte(dport)
	if proto == 6 {
		p[32] = 5 << 4 // 20-byte TCP header
	} else if proto == 17 {
		udpLen := len(p) - 20
		p[24], p[25] = byte(udpLen>>8), byte(udpLen)
	}
	return p
}

func addr(b []byte) netip.Addr { return netip.AddrFrom4([4]byte{b[0], b[1], b[2], b[3]}) }
func port(b []byte) uint16     { return uint16(b[0])<<8 | uint16(b[1]) }

// recorder captures the last packet sent to each sink.
type recorder struct{ tunnel, direct, app [][]byte }

func (r *recorder) sinks() Sinks {
	return Sinks{
		ToTunnel: func(p []byte) error { r.tunnel = append(r.tunnel, clone(p)); return nil },
		ToDirect: func(p []byte) error { r.direct = append(r.direct, clone(p)); return nil },
		ToApp:    func(p []byte) error { r.app = append(r.app, clone(p)); return nil },
	}
}
func clone(p []byte) []byte { return append([]byte(nil), p...) }

const (
	localIP  = "192.168.1.228"
	resolver = "1.1.1.1"
)

func newEngine(rec *recorder) *Engine {
	m := fakeMatcher{byPort: map[uint16]procmatch.Process{
		52000: {Name: "cs2.exe"},     // -> direct
		51000: {Name: "chrome.exe"},  // -> smart
		53000: {Name: "firefox.exe"}, // -> proxy (default)
	}}
	pol := approute.NewPolicy([]string{"cs2.exe"}, []string{"chrome.exe"}, nil)
	r := approute.NewRouter(pol, m)
	return New(r, netip.MustParseAddr(localIP), netip.MustParseAddr(resolver), rec.sinks())
}

func TestDirectBucketSNAT(t *testing.T) {
	rec := &recorder{}
	e := newEngine(rec)

	out := pkt(6, "10.9.0.2", "203.0.113.9", 52000, 443) // cs2 -> direct
	if b, err := e.Outbound(out); b != approute.Direct || err != nil {
		t.Fatalf("Outbound bucket=%v err=%v, want direct/nil", b, err)
	}
	if len(rec.direct) != 1 || len(rec.tunnel) != 0 {
		t.Fatalf("direct flow went to wrong sink: direct=%d tunnel=%d", len(rec.direct), len(rec.tunnel))
	}
	got := rec.direct[0]
	if addr(got[12:16]) != netip.MustParseAddr(localIP) {
		t.Errorf("direct src = %v, want SNAT to %s", addr(got[12:16]), localIP)
	}
	natPort := port(got[20:])

	// Reply on the physical NIC must translate back to the app and go up.
	reply := pkt(6, "203.0.113.9", localIP, 443, natPort)
	if err := e.FromPhysical(reply); err != nil {
		t.Fatalf("FromPhysical err=%v", err)
	}
	if len(rec.app) != 1 {
		t.Fatalf("direct reply not delivered to app (got %d)", len(rec.app))
	}
	if addr(rec.app[0][16:20]) != netip.MustParseAddr("10.9.0.2") || port(rec.app[0][22:]) != 52000 {
		t.Errorf("reply not restored to app: dst=%v:%d", addr(rec.app[0][16:20]), port(rec.app[0][22:]))
	}
	// An untracked physical packet is dropped, not delivered.
	if err := e.FromPhysical(pkt(6, "8.8.8.8", localIP, 443, 12345)); err != nil || len(rec.app) != 1 {
		t.Errorf("untracked physical packet should drop; app=%d err=%v", len(rec.app), err)
	}
}

func TestSmartBucketDNSSteer(t *testing.T) {
	rec := &recorder{}
	e := newEngine(rec)

	// chrome DNS query to a China resolver -> steered to the overseas resolver.
	dns := pkt(17, "10.9.0.2", "223.5.5.5", 51000, 53)
	if b, _ := e.Outbound(dns); b != approute.Smart {
		t.Fatalf("dns bucket = %v, want smart", b)
	}
	if len(rec.tunnel) != 1 {
		t.Fatalf("smart flow should go to tunnel (got %d)", len(rec.tunnel))
	}
	if addr(rec.tunnel[0][16:20]) != netip.MustParseAddr(resolver) {
		t.Errorf("DNS dst = %v, want steered to %s", addr(rec.tunnel[0][16:20]), resolver)
	}

	// A steered reply from the resolver, back through the tunnel, is restored.
	reply := pkt(17, resolver, "10.9.0.2", 53, 51000)
	if err := e.FromTunnel(reply); err != nil {
		t.Fatalf("FromTunnel err=%v", err)
	}
	if len(rec.app) != 1 || addr(rec.app[0][12:16]) != netip.MustParseAddr("223.5.5.5") {
		t.Errorf("DNS reply src not restored: %v", addr(rec.app[0][12:16]))
	}

	// chrome non-DNS traffic still tunnels, unchanged dst.
	web := pkt(6, "10.9.0.2", "93.184.216.34", 51000, 443)
	e.Outbound(web)
	last := rec.tunnel[len(rec.tunnel)-1]
	if addr(last[16:20]) != netip.MustParseAddr("93.184.216.34") {
		t.Errorf("smart non-DNS dst changed: %v", addr(last[16:20]))
	}
}

func TestProxyBucketDefault(t *testing.T) {
	rec := &recorder{}
	e := newEngine(rec)

	// firefox is in the proxy list; an unknown app is also default-proxy.
	for _, p := range [][]byte{
		pkt(6, "10.9.0.2", "1.2.3.4", 53000, 443), // firefox -> proxy
		pkt(6, "10.9.0.2", "1.2.3.4", 40000, 443), // unknown -> default proxy
	} {
		if b, _ := e.Outbound(p); b != approute.Proxy {
			t.Errorf("bucket = %v, want proxy", b)
		}
	}
	if len(rec.tunnel) != 2 || len(rec.direct) != 0 {
		t.Errorf("proxy flows: tunnel=%d direct=%d, want 2/0", len(rec.tunnel), len(rec.direct))
	}
}

func TestDirectFallbackWithoutPhysical(t *testing.T) {
	// No ToDirect sink and no local IP: direct flows must fall back to tunnel.
	rec := &recorder{}
	m := fakeMatcher{byPort: map[uint16]procmatch.Process{52000: {Name: "cs2.exe"}}}
	r := approute.NewRouter(approute.NewPolicy([]string{"cs2.exe"}, nil, nil), m)
	sinks := rec.sinks()
	sinks.ToDirect = nil
	e := New(r, netip.Addr{}, netip.Addr{}, sinks) // no localIP, no resolver

	if b, _ := e.Outbound(pkt(6, "10.9.0.2", "203.0.113.9", 52000, 443)); b != approute.Direct {
		t.Error("bucket should still classify as direct")
	}
	if len(rec.tunnel) != 1 || len(rec.direct) != 0 {
		t.Errorf("direct should fall back to tunnel: tunnel=%d direct=%d", len(rec.tunnel), len(rec.direct))
	}
}

func TestDirectNetstackMode(t *testing.T) {
	// No localIP => nat is nil (netstack mode): direct packets are handed to
	// ToDirect RAW (the stack does the addressing), not SNAT'd.
	var got [][]byte
	m := fakeMatcher{byPort: map[uint16]procmatch.Process{52000: {Name: "cs2.exe"}}}
	r := approute.NewRouter(approute.NewPolicy([]string{"cs2.exe"}, nil, nil), m)
	e := New(r, netip.Addr{}, netip.Addr{}, Sinks{
		ToDirect: func(p []byte) error { got = append(got, clone(p)); return nil },
	})

	out := pkt(6, "10.9.0.2", "203.0.113.9", 52000, 443)
	if fwd := e.RouteOutbound(out); fwd {
		t.Error("direct should be handled out-of-band (forward=false)")
	}
	if len(got) != 1 {
		t.Fatalf("ToDirect got %d packets, want 1", len(got))
	}
	if addr(got[0][12:16]) != netip.MustParseAddr("10.9.0.2") {
		t.Errorf("netstack mode must inject raw (src unchanged), got %v", addr(got[0][12:16]))
	}
}

func TestRouteOutboundRestoresOriginalPacketOnDirectError(t *testing.T) {
	m := fakeMatcher{byPort: map[uint16]procmatch.Process{52000: {Name: "cs2.exe"}}}
	r := approute.NewRouter(approute.NewPolicy([]string{"cs2.exe"}, nil, nil), m)
	e := New(r, netip.MustParseAddr(localIP), netip.Addr{}, Sinks{
		ToDirect: func([]byte) error { return errors.New("direct path down") },
	})

	out := pkt(6, "10.9.0.2", "203.0.113.9", 52000, 443)
	if fwd := e.RouteOutbound(out); !fwd {
		t.Fatal("direct send failure should fall back to tunnel")
	}
	if got := addr(out[12:16]); got != netip.MustParseAddr("10.9.0.2") {
		t.Fatalf("fallback packet src = %v, want original app source", got)
	}
	if got := port(out[20:]); got != 52000 {
		t.Fatalf("fallback packet source port = %d, want original app port", got)
	}
}

func TestSnapshotCounts(t *testing.T) {
	rec := &recorder{}
	e := newEngine(rec)
	e.Outbound(pkt(6, "10.9.0.2", "203.0.113.9", 52000, 443)) // direct
	e.Outbound(pkt(17, "10.9.0.2", "223.5.5.5", 51000, 53))   // smart + steered
	e.Outbound(pkt(6, "10.9.0.2", "1.2.3.4", 53000, 443))     // proxy

	s := e.Snapshot()
	if s.Direct != 1 || s.Smart != 1 || s.Proxy != 1 || s.DNSSteered != 1 {
		t.Errorf("counts = %+v, want 1/1/1 + 1 steered", s)
	}
	if s.DirectFlows != 1 {
		t.Errorf("DirectFlows = %d, want 1", s.DirectFlows)
	}
}

func TestNilRouterFallsBackToProxy(t *testing.T) {
	rec := &recorder{}
	e := New(nil, netip.Addr{}, netip.Addr{}, rec.sinks())
	b, err := e.Outbound(pkt(6, "10.9.0.2", "1.1.1.1", 50000, 443))
	if err != nil || b != approute.Proxy || len(rec.tunnel) != 1 {
		t.Fatalf("nil router fallback: bucket=%v err=%v tunnel=%d", b, err, len(rec.tunnel))
	}
}
