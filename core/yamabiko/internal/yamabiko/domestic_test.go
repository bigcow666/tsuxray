// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/AFK-in-RL/yamabiko/internal/countries"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// route.domestic names the country whose networks stay outside the tunnel
// and by which the names desk's defaults go; route.china-direct is its older
// form, and a form writes the new one.
func TestTheDomesticCountry(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	base := "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ntun-addr = \"10.9.0.2/24\"\n[route]\n"
	jp, _ := countries.Sample("jp")
	for _, x := range []struct {
		route   string
		home    string
		system  bool   // the resolvers for names that go direct are the machine's own
		subnet  string // the network a probe asks as for
		auto    bool
		written string
	}{
		{"", "cn", false, "101.80.0.0/24", true, `domestic = "cn"`},
		{`domestic = "CN"`, "cn", false, "101.80.0.0/24", true, `domestic = "cn"`},
		{"china-direct = true", "cn", false, "101.80.0.0/24", true, `domestic = "cn"`},
		{"china-direct = false", "none", true, "", false, `domestic = "none"`},
		{`domestic = "none"`, "none", true, "", false, `domestic = "none"`},
		{`domestic = "jp"`, "jp", true, jp.String(), true, `domestic = "jp"`},
	} {
		d := mustDoc(t, base+x.route+"\n")
		if err := validateYamabikoDoc(d); err != nil {
			t.Fatalf("%q: %v", x.route, err)
		}
		home, _ := domesticOf(d)
		if home != x.home || len(domesticCIDRs(d)) != len(countries.CIDRs(x.home)) {
			t.Errorf("%q: home %q with %d networks, want %q with %d", x.route, home, len(domesticCIDRs(d)), x.home, len(countries.CIDRs(x.home)))
		}
		nc, err := parseNamesConfig(d)
		if err != nil {
			t.Fatalf("%q: %v", x.route, err)
		}
		subnet := ""
		if nc.Subnet.IsValid() {
			subnet = nc.Subnet.String()
		}
		if nc.SystemDomestic != x.system || (len(nc.Domestic) == 0) != x.system || subnet != x.subnet || nc.Auto != x.auto {
			t.Errorf("%q: the machine's resolvers %v (%v given), probes as for %q, auto %v; want %v, %q, %v",
				x.route, nc.SystemDomestic, nc.Domestic, subnet, nc.Auto, x.system, x.subnet, x.auto)
		}
		out := composeTOML(fieldsFromDoc(d), "pw")
		if !strings.Contains(out, x.written) || strings.Contains(out, "china-direct") {
			t.Errorf("%q: the form writes\n%s\nwant %s and no china-direct", x.route, out, x.written)
		}
	}
	if len(countries.CIDRs("jp")) == 0 || jp.Bits() != 24 {
		t.Fatal("the table has no jp")
	}
	// What the config says of the names desk stands, whatever the country.
	d := mustDoc(t, base+"domestic = \"jp\"\n[names]\ndomestic = [\"192.0.2.53\"]\nsubnet = \"198.51.100.0/24\"\n")
	if nc, err := parseNamesConfig(d); err != nil || nc.SystemDomestic || len(nc.Domestic) != 1 || nc.Subnet.String() != "198.51.100.0/24" {
		t.Errorf("names.domestic and names.subnet given: %+v, %v", nc, err)
	}
	for _, bad := range []string{`domestic = "xx"`, `domestic = "japan"`, "china-direct = true\ndomestic = \"cn\""} {
		if err := validateYamabikoDoc(mustDoc(t, base+bad+"\n")); err == nil {
			t.Errorf("%q validated", bad)
		}
	}
}

// Where the machine's own resolvers cannot be read, the public ones are
// taken, and a form shows what was taken.
func TestTheResolversOfNoNamedCountry(t *testing.T) {
	got := systemDomestic(0, "")
	if len(got) != len(publicResolvers) || got[0].String() != publicResolvers[0] {
		t.Fatalf("with no interface to read: %v", got)
	}
	if shown := domesticResolversShown("jp"); len(shown) != len(got) || shown[0] != got[0].String() {
		t.Errorf("a form shows %v, the run took %v", shown, got)
	}
	if shown := domesticResolversShown("cn"); len(shown) != 2 || shown[0] != defaultDomesticDNS[0] {
		t.Errorf("for cn a form shows %v", shown)
	}
}

// A network that holds a resolver asked through the tunnel is cut around it:
// everything else of the network stays, and only that address goes.
func TestResolversAskedThroughTheTunnelAreNotDomestic(t *testing.T) {
	got := carve([]string{"192.0.2.0/24", "8.0.0.0/9", "198.51.100.0/24"}, []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("8.8.4.4"), netip.MustParseAddr("203.0.113.1")})
	var nets []netip.Prefix
	var size uint64
	for _, s := range got {
		p := netip.MustParsePrefix(s)
		nets = append(nets, p)
		size += 1 << (32 - p.Bits())
	}
	in := func(s string) bool {
		for _, p := range nets {
			if p.Contains(netip.MustParseAddr(s)) {
				return true
			}
		}
		return false
	}
	if size != 256+(1<<23)-2+256 || in("8.8.8.8") || in("8.8.4.4") || !in("8.8.8.9") || !in("8.8.8.7") || !in("8.8.4.5") || !in("8.0.0.0") || !in("8.127.255.255") || !in("192.0.2.9") {
		t.Fatalf("carved to %d addresses in %d networks: %v", size, len(nets), got)
	}

	t.Setenv("TSUBASA_PASSWORD", "")
	base := "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ntun-addr = \"10.9.0.2/24\"\n"
	holds := func(cfg, addr string) bool {
		set, err := names.NewSet(domesticCIDRs(mustDoc(t, base+cfg)))
		if err != nil {
			t.Fatal(err)
		}
		return set.Contains(netip.MustParseAddr(addr))
	}
	for _, x := range []struct {
		cfg, addr string
		domestic  bool
	}{
		{"[route]\ndomestic = \"us\"\n", "8.8.8.8", false},                                                      // the adapter's resolver and the probes'
		{"[route]\ndomestic = \"us\"\n", "8.8.4.4", false},                                                      // the probes'
		{"[route]\ndomestic = \"us\"\n", "8.8.8.9", true},                                                       // its neighbour
		{"dns = [\"9.9.9.9\"]\n[route]\ndomestic = \"us\"\n[names]\nprobe = [\"9.9.9.10\"]\n", "8.8.8.8", true}, // asked of nobody now
		{"dns = [\"9.9.9.9\"]\n[route]\ndomestic = \"us\"\n[names]\nprobe = [\"9.9.9.10\"]\n", "9.9.9.9", false},
		{"[route]\ndomestic = \"au\"\n", "1.1.1.1", false},                                                       // the adapter's resolver, and where the smart applications ask
		{"dns = [\"9.9.9.9\"]\n[route]\ndomestic = \"au\"\n[names]\nprobe = [\"9.9.9.10\"]\n", "1.1.1.1", false}, // where the smart applications ask, alone
		{"dns = [\"9.9.9.9\"]\n[route]\ndomestic = \"au\"\n[names]\nprobe = [\"9.9.9.10\"]\n[apps]\nsmart-dns = \"9.9.9.11\"\n", "1.1.1.1", true},
		{"[route]\ndomestic = \"cn\"\n", "223.5.5.5", true}, // asked outside the tunnel: stays
	} {
		if got := holds(x.cfg, x.addr); got != x.domestic {
			t.Errorf("%q: %s among the domestic networks: %v, want %v", x.cfg, x.addr, got, x.domestic)
		}
	}
	if a, b := len(domesticCIDRs(mustDoc(t, base))), len(countries.CIDRs("cn")); a != b {
		t.Errorf("cn's networks: %d kept outside, of %d", a, b)
	}
}

// The names desk's line at start says what is probed, or why nothing is.
func TestWhatTheNamesDeskSaysOfProbing(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	base := "password = \"pw\"\nserver = \"127.0.0.1:15300\"\ntun-addr = \"10.9.0.2/24\"\n"
	for cfg, want := range map[string]string{
		"":                               "probes ask [8.8.8.8 8.8.4.4] as for 101.80.0.0/24",
		"[route]\ndomestic = \"none\"\n": "nothing is probed (no country is home, and names.subnet names no network)",
		"[names]\nauto = false\n":        "nothing is probed (names.auto is off)",
		"[route]\ndomestic = \"none\"\n[names]\nsubnet = \"198.51.100.0/24\"\n": "probes ask [8.8.8.8 8.8.4.4] as for 198.51.100.0/24",
	} {
		nc, err := parseNamesConfig(mustDoc(t, base+cfg))
		if err != nil || nc.probing() != want {
			t.Errorf("%q: %q, %v; want %q", cfg, nc.probing(), err, want)
		}
	}
}
