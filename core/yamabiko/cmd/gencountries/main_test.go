// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package main

import (
	"fmt"
	"testing"
)

func at(a, b, c, d uint32) uint32 { return a<<24 | b<<16 | c<<8 | d }

// Registrations that touch are joined, and a run is cut into the fewest
// aligned networks.
func TestNetworksJoinWhatTouches(t *testing.T) {
	got := fmt.Sprint(networks([]registration{
		{at(10, 0, 2, 0), 256, ""}, {at(10, 0, 0, 0), 256, ""}, {at(10, 0, 1, 0), 256, ""}, // 10.0.0.0 - 10.0.2.255
		{at(10, 0, 8, 0), 1024, ""}, {at(10, 0, 9, 0), 256, ""}, // one inside another
		{at(192, 0, 2, 128), 64, ""},
	}))
	if want := "[10.0.0.0/23 10.0.2.0/24 10.0.8.0/22 192.0.2.128/26]"; got != want {
		t.Fatalf("networks: %s, want %s", got, want)
	}
}

// The sample is the largest registration since 2000, the latest of equals;
// with none since 2000, the largest at all.
func TestTheSampleIsALargeRecentRegistration(t *testing.T) {
	for _, x := range []struct {
		regs []registration
		want uint32
	}{
		{[]registration{{at(6, 0, 0, 0), 1 << 24, "19940201"}, {at(73, 0, 0, 0), 1 << 21, "20050419"}, {at(98, 0, 0, 0), 1 << 20, "20080101"}}, at(73, 0, 0, 0)},
		{[]registration{{at(73, 0, 0, 0), 1 << 20, "20050419"}, {at(98, 0, 0, 0), 1 << 20, "20080101"}}, at(98, 0, 0, 0)},
		{[]registration{{at(6, 0, 0, 0), 1 << 16, "19940201"}, {at(7, 0, 0, 0), 1 << 24, "19950101"}}, at(7, 0, 0, 0)},
		{[]registration{{at(203, 0, 113, 64), 64, "20100101"}}, at(203, 0, 113, 0)},
		{nil, 0},
	} {
		if got := sample(x.regs); got != x.want {
			t.Errorf("sample of %v: %08x, want %08x", x.regs, got, x.want)
		}
	}
}
