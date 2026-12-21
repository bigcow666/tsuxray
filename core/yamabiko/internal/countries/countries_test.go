// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package countries

import (
	"net/netip"
	"testing"
)

// The table as built in: every country's networks are valid, in order and
// apart from one another, and its sample is one of its own.
func TestTheTableIsWellFormed(t *testing.T) {
	codes := Codes()
	if len(codes) < 200 {
		t.Fatalf("%d countries in the table", len(codes))
	}
	total := 0
	for _, c := range codes {
		var prev netip.Prefix
		nets := CIDRs(c)
		if len(nets) == 0 {
			t.Fatalf("%s has no networks", c)
		}
		total += len(nets)
		var parsed []netip.Prefix
		for i, s := range nets {
			p, err := netip.ParsePrefix(s)
			if err != nil || !p.Addr().Is4() || p != p.Masked() {
				t.Fatalf("%s: %q is not an IPv4 network", c, s)
			}
			if i > 0 && (!prev.Addr().Less(p.Addr()) || prev.Contains(p.Addr())) {
				t.Fatalf("%s: %v does not come after %v, apart from it", c, p, prev)
			}
			prev = p
			parsed = append(parsed, p)
		}
		if s, ok := Sample(c); ok {
			in := false
			for _, p := range parsed {
				in = in || p.Contains(s.Addr())
			}
			if !in || s.Bits() != 24 {
				t.Fatalf("%s: the sample %v is not a /24 of its networks", c, s)
			}
		}
	}
	if total < 100_000 {
		t.Fatalf("%d networks in all", total)
	}
}

func TestWhoseAnAddressIs(t *testing.T) {
	for _, x := range []struct {
		cc, addr string
		in       bool
	}{
		{"cn", "223.5.5.5", true}, {"CN", "119.29.29.29", true}, {"cn", "8.8.8.8", false},
		{"us", "8.8.8.8", true}, {"jp", "210.130.0.1", true}, {"jp", "223.5.5.5", false},
	} {
		a, in := netip.MustParseAddr(x.addr), false
		for _, s := range CIDRs(x.cc) {
			in = in || netip.MustParsePrefix(s).Contains(a)
		}
		if in != x.in {
			t.Errorf("%s among %s's networks: %v, want %v", x.addr, x.cc, in, x.in)
		}
	}
	if Has("zz-not-a-country") || Has("") || len(CIDRs("xx")) != 0 {
		t.Error("a code that is no country's has networks")
	}
	if _, ok := Sample("xx"); ok {
		t.Error("a code that is no country's has a sample")
	}
}
