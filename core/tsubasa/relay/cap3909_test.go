// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net/netip"
	"slices"
	"testing"
	"time"
)

// 3909 graft guards over official 314.72: li's segmented paths cap, and
// knock wired at the official default but inert while renew-flows is off
// (the 3877 device-proven default), even with a learned cut rule on file.
func TestCapPaths3909(t *testing.T) {
	for paths, want := range map[int]int{0: 3, 1: 3, 2: 4, 3: 6, 4: 6, 8: 6} {
		if got := capPaths(paths); got != want {
			t.Errorf("capPaths(%d) = %d, want %d", paths, got, want)
		}
	}
}

func TestKnockInertWithoutRenew3909(t *testing.T) {
	sites := &Sites{known: SitesKnown{Far: map[string]Far{
		"k": {Cuts: []int{20, 21, 19, 20}, At: time.Now()},
	}}}
	base := Config{
		Knock: true, knocks: true, Sites: sites, kind: "k",
		LookName: "www.example.org",
		to:       netip.MustParseAddrPort("198.51.100.1:443"),
	}
	off := base
	off.NoRenew = true // the TsuXray default: renew-flows absent
	k := off.knows(0)
	if slices.Contains(k.on, byServer) || slices.Contains(k.fresh, byServer) {
		t.Errorf("knock offered without renew-flows: on=%v fresh=%v", k.on, k.fresh)
	}
	on := base // a node that explicitly sets renew-flows=true
	k = on.knows(0)
	if !slices.Contains(k.on, byServer) && !slices.Contains(k.fresh, byServer) {
		t.Errorf("knock not offered with renew-flows and a cut rule: on=%v fresh=%v cut=%d rule=%v", k.on, k.fresh, k.cut, k.rule)
	}
}
