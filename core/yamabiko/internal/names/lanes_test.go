// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

// tcpTo is the first packet of a TCP connection to dst.
func tcpTo(dst string) []byte {
	p := make([]byte, 40)
	p[0], p[9] = 0x45, 6
	s, d := app.Addr().As4(), netip.MustParseAddr(dst).As4()
	copy(p[12:], s[:])
	copy(p[16:], d[:])
	p[33] = 0x02
	return p
}

func laneRules(t *testing.T, lines ...string) *Rules {
	t.Helper()
	r := NewRules("work", "play")
	for _, l := range lines {
		if err := r.Add(l, ""); err != nil {
			t.Fatalf("rule %q: %v", l, err)
		}
	}
	return r
}

// A rule that names a lane is a proxy rule by that lane. The question about a
// name it rules is the lane's, and so is a connection to an address the name
// was answered with. A name of no lane answered with the same address does
// not take the address back; another lane's name does, and is counted. When
// the answer has run out the address is no lane's.
func TestANameRuledIntoALaneTakesItsAddressesThere(t *testing.T) {
	lr := laneRules(t, "suffix,work.example,work", "suffix,play.example,PLAY", "suffix,plain.example,proxy")
	r := newRigWith(t, false, func(o *Options) { o.Rules = lr })

	if v, rule := lr.Match("www.work.example"); v != Proxy || rule.Lane != "work" || rule.Text != "suffix,work.example,work" {
		t.Fatalf("the rule: %v %+v", v, rule)
	}
	answered := func(id uint16, name string, addrs ...string) {
		t.Helper()
		q := ask(t, id, name, typeA)
		if !r.desk.RouteOutbound(q) {
			t.Fatalf("the question about %s was held back", name)
		}
		r.desk.RouteInbound(back(t, q, addrs...))
	}

	q := ask(t, 51, "www.work.example", typeA)
	if got := r.desk.Lane(q); got != "work" {
		t.Fatalf("the question about a name of lane work goes by %q", got)
	}
	if got := r.desk.Lane(ask(t, 52, "plain.example", typeA)); got != "" {
		t.Fatalf("the question about a name of no lane goes by %q", got)
	}
	if got := r.desk.Lane(tcpTo(abroad1)); got != "" {
		t.Fatalf("an address nobody was answered with goes by %q", got)
	}

	answered(51, "www.work.example", abroad1)
	if got := r.desk.Lane(tcpTo(abroad1)); got != "work" {
		t.Fatalf("a connection to the address a lane's name was answered with goes by %q", got)
	}
	if got := r.desk.LaneOf(netip.MustParseAddr(abroad2)); got != "" {
		t.Fatalf("another address goes by %q", got)
	}

	answered(53, "plain.example", abroad1) // a name of no lane, on the same address
	if got := r.desk.Lane(tcpTo(abroad1)); got != "work" {
		t.Fatalf("a name of no lane took the address to %q", got)
	}
	if n := r.desk.Snapshot().LaneConflicts; n != 0 {
		t.Fatalf("%d lane conflicts, with one lane", n)
	}

	answered(54, "play.example", abroad1) // another lane's name: the later answer has it
	if got := r.desk.Lane(tcpTo(abroad1)); got != "play" {
		t.Fatalf("after another lane's name was answered with it the address goes by %q", got)
	}
	if n := r.desk.Snapshot().LaneConflicts; n != 1 {
		t.Fatalf("%d lane conflicts, want 1", n)
	}
	var dec Decision
	for _, d := range r.desk.Recent() {
		if d.Name == "play.example" {
			dec = d
		}
	}
	if dec.Verdict != "proxy" || dec.Lane != "play" {
		t.Fatalf("what the panel is told of play.example: %+v", dec)
	}

	r.clock.Add(2 * time.Hour) // past the hour an answer is held
	if got := r.desk.Lane(tcpTo(abroad1)); got != "" {
		t.Fatalf("an answer run out still sends its address by %q", got)
	}
}

// A rule may name only a lane there is, a lane is no word a rule already
// uses, and rules that differ in the lane alone are not the same rules.
func TestRulesNameOnlyLanesThereAre(t *testing.T) {
	if err := NewRules("work").Add("suffix,example.org,play", ""); err == nil || !strings.Contains(err.Error(), "lane") {
		t.Fatalf("a rule naming a lane there is not: %v", err)
	}
	if err := NewRules().Add("suffix,example.org,work", ""); err == nil {
		t.Fatal("a rule naming a lane, with no lanes at all, was read")
	}
	if err := CheckRule("list,names.txt,work", "work"); err != nil {
		t.Fatalf("a list sent by a lane: %v", err)
	}
	if err := CheckRule("list,names.txt,work"); err == nil {
		t.Fatal("a list sent by a lane there is not was let through")
	}
	for _, bad := range []string{"", "proxy", "Direct", "block", "smart", "a b", "x.y", strings.Repeat("a", 33)} {
		if _, err := LaneName(bad); err == nil {
			t.Errorf("%q was taken for a lane's name", bad)
		}
	}
	if name, err := LaneName(" Work_2 "); err != nil || name != "work_2" {
		t.Fatalf("LaneName: %q %v", name, err)
	}
	a, b := laneRules(t, "suffix,example.org,work"), laneRules(t, "suffix,example.org,play")
	if a.Same(b) || !a.Same(laneRules(t, "suffix,example.org,work")) {
		t.Fatal("Same does not tell rules apart by their lanes")
	}
}
