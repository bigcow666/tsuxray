// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import "testing"

// Regression lock for the 3877 deviation: renew-flows defaults OFF in
// this build (official default is on) because flow-cut false positives
// on a lossy line throttled batch loads on device (3875 vs 3876).
// An explicit value in the node must always win.
func TestRenewFlowsDefaultOffExplicitWins(t *testing.T) {
	base := "password = \"pw\"\nexits = [\"tokyo=127.0.0.1:15300\"]\ntun-addr = \"10.9.0.2/24\"\n"
	for _, c := range []struct {
		name  string
		extra string
		want  bool // want NoRenew
	}{
		{"absent defaults off", "", true},
		{"explicit true re-enables official", "renew-flows = true\n", false},
		{"explicit false stays off", "renew-flows = false\n", true},
	} {
		p, err := prepare(mustDoc(t, base+c.extra), false)
		if err != nil {
			t.Fatalf("%s: prepare: %v", c.name, err)
		}
		if p.cfg.NoRenew != c.want {
			t.Errorf("%s: NoRenew = %v, want %v", c.name, p.cfg.NoRenew, c.want)
		}
	}
}

// li 2027-01-02: ask-where defaults OFF on Android (generated config
// carries android.mode) so the cold probe does not compete with first
// loads; an explicit value always wins; off Android the official
// default stands.
func TestAskWhereAndroidDefaultOffExplicitWins(t *testing.T) {
	for _, c := range []struct {
		name, doc string
		want      bool
	}{
		{"android absent defaults off", "[android]\nmode = \"split\"\n", false},
		{"android explicit true wins", "ask-where = true\n[android]\nmode = \"split\"\n", true},
		{"android explicit false stays off", "ask-where = false\n[android]\nmode = \"split\"\n", false},
		{"desktop absent keeps official", "", true},
		{"desktop explicit false wins", "ask-where = false\n", false},
	} {
		d := mustDoc(t, c.doc)
		if got := d.Bool("ask-where", askWhereElse(d)); got != c.want {
			t.Errorf("%s: ask-where = %v, want %v", c.name, got, c.want)
		}
	}
}
