// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// names.serve-stale: an hour unless set; 0 keeps no answers; anything else
// that is not a duration of 0 or more is refused at startup.
func TestNamesServeStaleSetting(t *testing.T) {
	for _, c := range []struct {
		line string
		want time.Duration
		err  bool
	}{
		{"", time.Hour, false},
		{"serve-stale = \"10m\"", 10 * time.Minute, false},
		{"serve-stale = \"0s\"", 0, false},
		{"serve-stale = \"-1m\"", 0, true},
		{"serve-stale = \"soon\"", 0, true},
	} {
		nc, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\n"+c.line+"\n"))
		if c.err {
			if err == nil || !strings.Contains(err.Error(), "names.serve-stale") {
				t.Errorf("%q: error %v", c.line, err)
			}
			continue
		}
		if err != nil || nc.ServeStale != c.want {
			t.Errorf("%q: %v, %v; want %v", c.line, nc.ServeStale, err, c.want)
		}
	}
}

// names.domestic and names.probe take an IPv4 address, asked over UDP, or an
// https address, asked as DNS over HTTPS. Only the first list's may be at a
// name: a probe's would have to be looked up outside the tunnel.
func TestResolversByAddressAndByHTTPS(t *testing.T) {
	show := func(list []names.Server) string {
		var out []string
		for _, r := range list {
			out = append(out, r.Addr.String()+" "+r.URL)
		}
		return strings.Join(out, ", ")
	}
	for _, c := range []struct {
		lines           string
		domestic, probe string
	}{
		{"", "223.5.5.5:53 , 119.29.29.29:53 ", "8.8.8.8:53 , 8.8.4.4:53 "},
		{`domestic = ["https://223.5.5.5/dns-query", " 119.29.29.29 "]`, "223.5.5.5:443 https://223.5.5.5/dns-query, 119.29.29.29:53 ", "8.8.8.8:53 , 8.8.4.4:53 "},
		{`domestic = ["https://dns.example/dns-query"]`, "invalid AddrPort https://dns.example/dns-query", "8.8.8.8:53 , 8.8.4.4:53 "},
		{`domestic = ["https://203.0.113.1:8443/q?x=1"]`, "203.0.113.1:8443 https://203.0.113.1:8443/q?x=1", "8.8.8.8:53 , 8.8.4.4:53 "},
		{`probe = ["https://8.8.8.8/dns-query", "8.8.4.4"]`, "223.5.5.5:53 , 119.29.29.29:53 ", "8.8.8.8:443 https://8.8.8.8/dns-query, 8.8.4.4:53 "},
	} {
		nc, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\n"+c.lines+"\n"))
		if err != nil || show(nc.Domestic) != c.domestic || show(nc.Probe) != c.probe {
			t.Errorf("%q: domestic %q, probe %q, %v", c.lines, show(nc.Domestic), show(nc.Probe), err)
		}
	}
	for _, c := range []struct{ lines, says string }{
		{`probe = ["https://dns.example/dns-query"]`, "names.probe: the host of"},
		{`domestic = ["http://223.5.5.5/dns-query"]`, "names.domestic"},
		{`domestic = ["tls://223.5.5.5"]`, "names.domestic"},
		{`domestic = ["https://[2001:db8::1]/dns-query"]`, "IPv6"},
		{`domestic = ["https://223.5.5.5:0/dns-query"]`, "no port"},
		{`domestic = ["https://223.5.5.5:99999/dns-query"]`, "names.domestic"},
		{`domestic = ["https://user@223.5.5.5/dns-query"]`, "names.domestic"},
		{`domestic = ["https://223.5.5.5/dns-query#x"]`, "names.domestic"},
		{`domestic = ["https:///dns-query"]`, "names.domestic"},
		{`domestic = ["dns.example"]`, "names.domestic takes"},
		{`domestic = ["2001:db8::1"]`, "names.domestic takes"},
		{`probe = ["8.8.8.8:53"]`, "names.probe takes"},
	} {
		if _, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\n"+c.lines+"\n")); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%q: error %v, want one that says %q", c.lines, err, c.says)
		}
	}

	at := func(s string) names.Server { return names.Server{Addr: netip.MustParseAddrPort(s)} }
	got := resolverAddrs([]names.Server{at("192.0.2.1:53"), {URL: "https://dns.example/q"}}, []names.Server{{Addr: netip.MustParseAddrPort("192.0.2.2:443"), URL: "https://192.0.2.2/q"}})
	if len(got) != 2 || got[0].String() != "192.0.2.1" || got[1].String() != "192.0.2.2" {
		t.Errorf("resolverAddrs: %v", got)
	}

	// A probe's resolver asked over HTTPS is no more domestic than one asked
	// over UDP: its connection goes through the tunnel.
	t.Setenv("TSUBASA_PASSWORD", "")
	set, err := names.NewSet(domesticCIDRs(mustDoc(t, "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ntun-addr = \"10.9.0.2/24\"\ndns = [\"9.9.9.9\"]\n[route]\ndomestic = \"us\"\n[names]\nprobe = [\"https://8.8.4.4/dns-query\"]\n")))
	if err != nil {
		t.Fatal(err)
	}
	if set.Contains(netip.MustParseAddr("8.8.4.4")) || !set.Contains(netip.MustParseAddr("8.8.4.5")) || !set.Contains(netip.MustParseAddr("8.8.8.8")) {
		t.Errorf("of the United States' networks: 8.8.4.4 %v (asked through the tunnel), 8.8.4.5 %v, 8.8.8.8 %v (asked of nobody)",
			set.Contains(netip.MustParseAddr("8.8.4.4")), set.Contains(netip.MustParseAddr("8.8.4.5")), set.Contains(netip.MustParseAddr("8.8.8.8")))
	}
}

// A domestic resolver over HTTPS whose host is a name: the name is asked of
// the machine's own network's resolvers, through the dial the domestic
// questions go by. With no such resolver, nobody is set up to be asked.
func TestWhereADomesticHTTPSResolverIsIsAskedOutside(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() { // answers every question: 203.0.113.80
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			resp := append([]byte(nil), buf[:n]...)
			resp[2] |= 0x80
			binary.BigEndian.PutUint16(resp[6:], 1)
			resp = append(resp, 0xC0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 203, 0, 113, 80)
			_, _ = pc.WriteTo(resp, from)
		}
	}()
	var mu sync.Mutex
	var asked []string
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		mu.Lock()
		asked = append(asked, network+" "+address)
		mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, "udp4", pc.LocalAddr().String())
	}
	named, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\ndomestic = [\"223.5.5.5\", \"https://dns.example/dns-query\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	up := domesticUpstream(deskParts{cfg: named, domesticDial: dial})
	if up.Lookup == nil || len(up.Servers) != 2 || up.Servers[1].URL != "https://dns.example/dns-query" {
		t.Fatalf("Lookup set: %v, servers %v", up.Lookup != nil, up.Servers)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := up.Lookup(ctx, "dns.example")
	if err != nil || len(got) != 1 || got[0].String() != "203.0.113.80" {
		t.Fatalf("Lookup: %v, %v", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	// No interface to read (index 0): the public resolvers, the first of them first.
	if len(asked) == 0 || asked[0] != "udp4 "+publicResolvers[0]+":53" {
		t.Fatalf("asked through the domestic dial: %v", asked)
	}

	byAddr, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\ndomestic = [\"https://223.5.5.5/dns-query\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if up := domesticUpstream(deskParts{cfg: byAddr, domesticDial: dial}); up.Lookup != nil {
		t.Fatal("a lookup was set up with no name to look up")
	}
}
