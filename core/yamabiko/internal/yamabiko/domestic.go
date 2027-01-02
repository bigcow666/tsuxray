// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/netcfg"
	"github.com/AFK-in-RL/yamabiko/internal/countries"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// route.domestic names the country that is home: its networks (internal/
// countries) stay outside the tunnel, and what the names desk takes for
// domestic goes by it. "none" is no country. Not given, it is "cn", as the
// key it takes the place of had it: route.china-direct, still read, where
// true is "cn" and false "none".
const (
	domesticDefault = "cn"
	domesticNone    = "none"
)

func domesticOf(d *conf.Doc) (string, error) {
	v := strings.ToLower(strings.TrimSpace(d.Str("route.domestic", "")))
	if d.Has("route.china-direct") {
		if v != "" {
			return "", errors.New("route.china-direct is the older way to write route.domestic: give one of the two")
		}
		if d.Bool("route.china-direct", true) {
			return "cn", nil
		}
		return domesticNone, nil
	}
	switch {
	case v == "":
		return domesticDefault, nil
	case v == domesticNone, countries.Has(v):
		return v, nil
	}
	return "", fmt.Errorf("route.domestic is a country's code, as \"cn\" or \"jp\", or \"none\": the table has no %q", v)
}

// domesticCIDRs is the networks route.domestic keeps outside the tunnel, less
// the resolvers that are asked through it. A country may hold one of those
// (8.8.8.8 is registered in the United States): its questions would leave
// beside the tunnel, in the clear and unseen by the names desk.
func domesticCIDRs(d *conf.Doc) []string {
	home, _ := domesticOf(d) // validated at startup
	return cidrsOf(without(prefixesOf(countries.CIDRs(home)), alone(throughResolvers(d))))
}

// homeNets is what an address has to be in for its name to be a domestic one: the home country's networks,
// and the config's own that go direct.
func homeNets(d *conf.Doc) []string { return append(domesticCIDRs(d), d.Strs("route.direct")...) }

// outsideNets is what of those the system sends outside the tunnel: all, but where the rules have the
// country's come in (homeComesIn).
func outsideNets(d *conf.Doc) []string {
	if homeComesIn(d) {
		return d.Strs("route.direct")
	}
	return homeNets(d)
}

// throughResolvers are the resolvers that are asked through the tunnel.
func throughResolvers(d *conf.Doc) []netip.Addr {
	through := dnsOrNone(d)
	if nc, err := parseNamesConfig(d); err == nil {
		through = append(through, resolverAddrs(nc.Probe)...)
	}
	return through
}

// besides are the IPv4 networks p is cut into to leave q out, which is in it.
func besides(p, q netip.Prefix) []netip.Prefix {
	var out []netip.Prefix
	for p = p.Masked(); p.Bits() < q.Bits(); {
		lo := netip.PrefixFrom(p.Addr(), p.Bits()+1)
		b := lo.Addr().As4()
		binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])|1<<(32-lo.Bits()))
		hi := netip.PrefixFrom(netip.AddrFrom4(b), lo.Bits())
		if lo.Contains(q.Addr()) {
			out, p = append(out, hi), lo
		} else {
			out, p = append(out, lo), hi
		}
	}
	return out
}

// publicResolvers answer for the names that go direct where the system's own
// resolvers cannot be read: asked outside the tunnel, they answer as for here.
var publicResolvers = []string{"1.1.1.1", "8.8.8.8"}

// systemDomestic is the resolvers a run took for names.domestic where the
// config gives none and the country is not one with resolvers named here:
// those of the machine's own network. The form shows them (domesticTaken).
func systemDomestic(physIndex int, physName string) []names.Server {
	out := machineResolvers(physIndex, physName)
	domesticTaken.Store(&out)
	return plainResolvers(out)
}

// domesticNow is systemDomestic by the way out that the machine has at the
// time: one that has joined another network asks that one's resolvers.
func domesticNow(list []names.Server, out func() (iface, gateway string)) func() []names.Server {
	var mu sync.Mutex
	by, via := out()
	return func() []names.Server {
		mu.Lock()
		defer mu.Unlock()
		if iface, gw := out(); iface != "" && (iface != by || gw != via) {
			index, _ := strconv.Atoi(iface) // Windows goes by it, the others by the name
			by, via, list = iface, gw, systemDomestic(max(index, 1), iface)
		}
		return list
	}
}

// nearOf is names.Options.Near for a machine whose own network has asks for its resolvers. Those of them that are on a home network are
// asked for a name that the internet is not to have, for one on the internet knows no more of it than another; and otherwise for no more than
// what is under the suffix that this network says is its own, and does not exist: whoever runs it may have it say google.com. Another
// network that it is in and does not go out by, that of a VPN beside this say, is asked for whatever does not exist.
func nearOf(asks func() []names.Server, outside func(ctx context.Context, network, address string) (net.Conn, error)) func(name string, absent bool) names.Resolver {
	return func(name string, absent bool) names.Resolver {
		kept, itself := names.Kept(name), false
		if !kept && !absent {
			return nil
		}
		var others []netip.Addr
		for _, n := range netcfg.Networks() {
			if own := names.Under(name, n.Suffix); !n.Out && (own || absent) {
				others = append(others, n.Resolvers...)
			} else if n.Out && own {
				itself = true
			}
		}
		switch {
		case len(others) > 0:
			return &names.Upstream{Servers: plainResolvers(others), Dial: new(net.Dialer).DialContext}
		case kept || itself:
			return &names.Upstream{Current: func() []names.Server {
				return slices.DeleteFunc(slices.Clone(asks()), func(s names.Server) bool {
					return !itself && !s.Addr.Addr().IsPrivate() && !s.Addr.Addr().IsLinkLocalUnicast()
				})
			}, Dial: outside}
		}
		return nil
	}
}

// machineResolvers is the resolvers of the machine's own network or, where
// they cannot be read, the public ones.
func machineResolvers(physIndex int, physName string) []netip.Addr {
	out := netcfg.SystemResolvers(physIndex, physName)
	if physIndex <= 0 || len(out) == 0 {
		out = nil
		for _, s := range publicResolvers {
			out = append(out, netip.MustParseAddr(s))
		}
	}
	return out
}

var domesticTaken atomic.Pointer[[]netip.Addr]

// domesticResolversShown is what a form shows for names.domestic left out.
func domesticResolversShown(home string) []string {
	if home == "cn" {
		return append([]string{}, defaultDomesticDNS...)
	}
	out := []string{}
	if taken := domesticTaken.Load(); taken != nil {
		for _, a := range *taken {
			out = append(out, a.String())
		}
	}
	return out
}
