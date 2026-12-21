// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

// The world these tests run in. 198.18.0.0/15 stands for China: the system
// routes it outside the tunnel. Everything else public is abroad.
var (
	app      = netip.MustParseAddrPort("10.9.0.2:50000") // an application's socket
	resolver = netip.MustParseAddrPort("1.1.1.1:53")     // the resolver it asks
	home1    = "198.18.0.1"
	home2    = "198.18.0.2"
	abroad1  = "203.0.113.1"
	abroad2  = "203.0.113.2"
)

// world records, in the order it happened, every route made and every packet
// the desk wrote towards the applications.
type world struct {
	mu     sync.Mutex
	events []string
	raw    [][]byte // the DNS messages written towards the applications
	setErr error
	gate   chan struct{} // when set, a route is made only once it closes
}

func (w *world) add(e string) {
	w.mu.Lock()
	w.events = append(w.events, e)
	w.mu.Unlock()
}

func (w *world) Set(a netip.Addr, viaTunnel bool) error {
	w.mu.Lock()
	gate := w.gate
	w.mu.Unlock()
	if gate != nil {
		<-gate
	}
	if viaTunnel {
		w.add("route " + a.String() + " tunnel")
	} else {
		w.add("route " + a.String() + " direct")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.setErr
}

func (w *world) Clear(a netip.Addr) error {
	w.add("clear " + a.String())
	return nil
}

// toApp reads a packet the desk wrote and records what it says: who it is
// from, to whom, and the answer in it.
func (w *world) toApp(pkt []byte) error {
	u, ok := parseUDP(pkt)
	if !ok {
		w.add("app: not a UDP packet")
		return nil
	}
	id, q, rcode, _, addrs, ok := parseResponse(u.Payload)
	if !ok {
		w.add("app: not an answer")
		return nil
	}
	var as []string
	for _, a := range addrs {
		as = append(as, a.Addr.String())
	}
	ttl := ""
	if len(addrs) > 0 {
		ttl = fmt.Sprintf(" ttl=%d", addrs[0].TTL)
	}
	w.mu.Lock()
	w.raw = append(w.raw, append([]byte(nil), u.Payload...))
	w.mu.Unlock()
	w.add(fmt.Sprintf("answer %s %s->%s id=%d rcode=%d [%s]%s", q.Name, u.Src, u.Dst, id, rcode, strings.Join(as, " "), ttl))
	return nil
}

func (w *world) snapshot() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.events...)
}

// wait waits until some event has every one of the parts in it.
func (w *world) wait(t *testing.T, parts ...string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range w.snapshot() {
			all := true
			for _, p := range parts {
				if !strings.Contains(e, p) {
					all = false
				}
			}
			if all {
				return e
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("no event with %q; events: %q", parts, w.snapshot())
	return ""
}

// index is where the first event with every part is, or -1.
func (w *world) index(parts ...string) int {
	for i, e := range w.snapshot() {
		all := true
		for _, p := range parts {
			if !strings.Contains(e, p) {
				all = false
			}
		}
		if all {
			return i
		}
	}
	return -1
}

// fakeResolver answers each question with addrs[name]; a name absent fails.
// With hold, it waits for a word on release before it answers.
type fakeResolver struct {
	mu      sync.Mutex
	addrs   map[string][]string
	asked   []string // name, and the subnet when the question carries one
	queries [][]byte
	fail    bool
	release chan struct{}
}

func (f *fakeResolver) Exchange(ctx context.Context, msg []byte) ([]byte, error) {
	_, q, ok := parseQuery(msg)
	if !ok {
		return nil, errors.New("not a query")
	}
	f.mu.Lock()
	entry := q.Name
	if len(msg) > q.end {
		entry += " subnet"
	}
	f.asked = append(f.asked, entry)
	f.queries = append(f.queries, append([]byte(nil), msg...))
	list, known := f.addrs[q.Name]
	fail, release := f.fail, f.release
	f.mu.Unlock()
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if fail || !known {
		return nil, errors.New("no answer")
	}
	return makeAnswer(msg, 60, list...), nil
}

func (f *fakeResolver) askedFor() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.asked...)
}

type rig struct {
	desk     *Desk
	world    *world
	domestic *fakeResolver
	tunnel   *fakeResolver
	clock    *clock
	cancel   context.CancelFunc
	done     chan struct{}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func newRig(t *testing.T, auto bool, ruleLines ...string) *rig {
	t.Helper()
	return newRigWith(t, auto, nil, ruleLines...)
}

// newRigWith is newRig with mut changing the desk's options first.
func newRigWith(t *testing.T, auto bool, mut func(*Options), ruleLines ...string) *rig {
	t.Helper()
	direct, err := NewSet([]string{"198.18.0.0/15"})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{
		world: &world{},
		domestic: &fakeResolver{addrs: map[string][]string{
			"bilibili.com": {home1}, "direct.example": {abroad2}, "mixed.example": {home2},
		}},
		tunnel: &fakeResolver{addrs: map[string][]string{
			"bilibili.com": {home1}, "google.com": {abroad1}, "proxy.example": {home2},
			"direct.example": {abroad2}, "mixed.example": {home2},
		}},
		clock: &clock{now: time.Unix(1_000_000, 0)},
		done:  make(chan struct{}),
	}
	opt := Options{
		Rules:    rules(t, "", ruleLines...),
		Direct:   direct,
		Skip:     func(a netip.Addr) bool { return a == resolver.Addr() },
		Auto:     auto,
		Refuse6:  true,
		Domestic: r.domestic,
		Tunnel:   r.tunnel,
		Subnet:   netip.MustParsePrefix("198.18.7.0/24"),
		Own:      func(port uint16) bool { return port == 40000 },
		Routes:   r.world,
		ToApp:    r.world.toApp,
		Now:      r.clock.Now,
	}
	if mut != nil {
		mut(&opt)
	}
	r.desk = New(opt)
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() { r.desk.Run(ctx); close(r.done) }()
	t.Cleanup(func() { cancel(); <-r.done })
	return r
}

// ask makes the packet an application sends to ask name, from port.
func ask(t *testing.T, id uint16, name string, typ uint16) []byte {
	t.Helper()
	pkt, ok := buildUDP4(app, resolver, query(t, id, name, typ))
	if !ok {
		t.Fatal("buildUDP4")
	}
	return pkt
}

// back makes the packet the tunnel brings back for the question in pkt.
func back(t *testing.T, pkt []byte, addrs ...string) []byte {
	t.Helper()
	u, _ := parseUDP4(pkt)
	out, ok := buildUDP4(u.Dst, u.Src, answerTo(t, u.Payload, 60, addrs...))
	if !ok {
		t.Fatal("buildUDP4")
	}
	return out
}

func TestEverythingElsePassesUntouched(t *testing.T) {
	r := newRig(t, true, "suffix,example,block")
	q := ask(t, 1, "a.example", typeA)
	notDNS := append([]byte(nil), q...)
	notDNS[22], notDNS[23] = 0, 80 // to port 80
	tcp := append([]byte(nil), q...)
	tcp[9] = 6
	own, _ := buildUDP4(netip.MustParseAddrPort("10.9.0.2:40000"), resolver, query(t, 1, "a.example", typeA))
	response := back(t, q, abroad1) // an answer going out: not a question
	chaos, _ := buildUDP4(app, resolver, func() []byte {
		m := query(t, 1, "a.example", typeA)
		m[len(m)-1] = 3 // class CH
		return m
	}())
	for name, pkt := range map[string][]byte{"port 80": notDNS, "TCP": tcp, "own question": own, "a response": response, "class CH": chaos, "junk": []byte{0x45, 1, 2}} {
		before := append([]byte(nil), pkt...)
		if !r.desk.RouteOutbound(pkt) {
			t.Errorf("%s: held back", name)
		}
		if string(before) != string(pkt) {
			t.Errorf("%s: changed", name)
		}
	}
	// An answer to the desk's own question passes, even one that any other
	// application would wait on a route for.
	rp := newRig(t, false, "suffix,proxy.example,proxy")
	ownBack, _ := buildUDP4(resolver, netip.MustParseAddrPort("10.9.0.2:40000"), answerTo(t, query(t, 1, "proxy.example", typeA), 60, home1))
	if !rp.desk.RouteInbound(ownBack) {
		t.Error("an answer to the desk's own question was held back")
	}
	appBack, _ := buildUDP4(resolver, app, answerTo(t, query(t, 1, "proxy.example", typeA), 60, home1))
	if rp.desk.RouteInbound(appBack) {
		t.Error("the same answer to an application was not held: the check above proves nothing")
	}
	time.Sleep(20 * time.Millisecond)
	if ev := r.world.snapshot(); len(ev) != 0 {
		t.Fatalf("events: %q", ev)
	}
	if s := r.desk.Snapshot(); s.Questions != 0 || s.Probes != 0 {
		t.Fatalf("counted: %+v", s)
	}
}

func TestBlockAndIPv6AreAnsweredAtOnce(t *testing.T) {
	r := newRig(t, true, "suffix,ads.example,block")
	if r.desk.RouteOutbound(ask(t, 7, "x.ads.example", typeA)) {
		t.Fatal("a blocked name went on")
	}
	e := r.world.wait(t, "answer x.ads.example")
	if want := "1.1.1.1:53->10.9.0.2:50000 id=7 rcode=3 []"; !strings.Contains(e, want) {
		t.Fatalf("got %q, want it to hold %q", e, want)
	}
	if r.desk.RouteOutbound(ask(t, 8, "google.com", typeAAAA)) {
		t.Fatal("an AAAA question went on while IPv6 is refused")
	}
	if e := r.world.wait(t, "answer google.com"); !strings.Contains(e, "id=8 rcode=0 []") {
		t.Fatalf("AAAA: %q", e)
	}
	if a, b := r.domestic.askedFor(), r.tunnel.askedFor(); len(a)+len(b) != 0 {
		t.Fatalf("resolvers were asked: %v %v", a, b)
	}
	s := r.desk.Snapshot()
	if s.Blocked != 1 || s.Refused6 != 1 || s.Questions != 2 {
		t.Fatalf("stats %+v", s)
	}
	// With IPv6 not refused, AAAA is a question like any other.
	r2 := newRig(t, false)
	r2.desk.opt.Refuse6 = false
	if !r2.desk.RouteOutbound(ask(t, 9, "google.com", typeAAAA)) {
		t.Fatal("AAAA held back while IPv6 is not refused")
	}
}

// A name ruled direct is asked of the domestic resolvers; an address of it the
// system would send through the tunnel gets a route, made before the answer is.
func TestDirectNamesAreAskedAtHomeAndRoutedFirst(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct", "domain,bilibili.com,direct")
	if r.desk.RouteOutbound(ask(t, 21, "direct.example", typeA)) {
		t.Fatal("a direct name went into the tunnel")
	}
	e := r.world.wait(t, "answer direct.example")
	if !strings.Contains(e, "1.1.1.1:53->10.9.0.2:50000 id=21 rcode=0 [203.0.113.2]") {
		t.Fatalf("answer %q", e)
	}
	route, answer := r.world.index("route 203.0.113.2 direct"), r.world.index("answer direct.example")
	if route < 0 || route > answer {
		t.Fatalf("the route came after the answer, or not at all: %q", r.world.snapshot())
	}
	// The domestic resolver was given the application's own question.
	if got := r.domestic.askedFor(); len(got) != 1 || got[0] != "direct.example" {
		t.Fatalf("domestic asked %v", got)
	}
	if got := r.tunnel.askedFor(); len(got) != 0 {
		t.Fatalf("the tunnel was asked %v", got)
	}
	// An address that is direct by itself needs no route.
	r.desk.RouteOutbound(ask(t, 22, "bilibili.com", typeA))
	r.world.wait(t, "answer bilibili.com", "[198.18.0.1]")
	if r.world.index("route 198.18.0.1") >= 0 {
		t.Fatalf("a route for an address already direct: %q", r.world.snapshot())
	}
	if s := r.desk.Snapshot(); s.Direct != 2 || s.RoutesDirect != 1 || s.RoutesTunnel != 0 {
		t.Fatalf("stats %+v", s)
	}
	recent := r.desk.Recent()
	if len(recent) != 2 || recent[0].Name == "" {
		t.Fatalf("recent %+v", recent)
	}
	for _, d := range recent {
		if d.Name == "direct.example" && (d.Verdict != "direct" || d.By != "suffix,direct.example,direct" || d.Asked != "domestic" || d.Routed != "direct" || d.Addrs[0] != abroad2) {
			t.Fatalf("recent: %+v", d)
		}
	}
}

func TestDirectFallsBackToTheTunnelThenFails(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct", "suffix,nowhere.example,direct")
	r.domestic.fail = true
	r.desk.RouteOutbound(ask(t, 31, "direct.example", typeA))
	if e := r.world.wait(t, "answer direct.example"); !strings.Contains(e, "rcode=0 [203.0.113.2]") {
		t.Fatalf("answer %q", e)
	}
	if got := r.tunnel.askedFor(); len(got) != 1 || got[0] != "direct.example" {
		t.Fatalf("the tunnel was asked %v", got)
	}
	// Neither knows it: the application is told the server failed, not
	// left to wait.
	r.desk.RouteOutbound(ask(t, 32, "nowhere.example", typeA))
	if e := r.world.wait(t, "answer nowhere.example"); !strings.Contains(e, "id=32 rcode=2 []") {
		t.Fatalf("answer %q", e)
	}
	if s := r.desk.Snapshot(); s.Failed != 1 {
		t.Fatalf("failed = %d", s.Failed)
	}
}

// A name ruled proxy goes through the tunnel; an answer whose address the
// system would send outside it is held until a route takes it in.
func TestProxyAnswersAreHeldForTheirRoute(t *testing.T) {
	r := newRig(t, false, "suffix,proxy.example,proxy", "suffix,google.com,proxy")
	q := ask(t, 41, "proxy.example", typeA)
	if !r.desk.RouteOutbound(q) {
		t.Fatal("a proxy name was held back")
	}
	if r.desk.RouteInbound(back(t, q, home2, abroad1)) {
		t.Fatal("an answer that needs a route was let through before it")
	}
	r.world.wait(t, "answer proxy.example")
	ev := r.world.snapshot()
	if len(ev) != 2 || ev[0] != "route 198.18.0.2 tunnel" || !strings.Contains(ev[1], "id=41 rcode=0 [198.18.0.2 203.0.113.1]") {
		t.Fatalf("events %q", ev)
	}
	// One whose addresses go the right way by themselves is not held.
	q2 := ask(t, 42, "google.com", typeA)
	r.desk.RouteOutbound(q2)
	if !r.desk.RouteInbound(back(t, q2, abroad1)) {
		t.Fatal("an answer needing no route was held")
	}
	if s := r.desk.Snapshot(); s.Proxy != 2 || s.RoutesTunnel != 1 {
		t.Fatalf("stats %+v", s)
	}
}

// A name no rule names: the question goes on through the tunnel, and a probe
// asks what a client in China would be told. Domestic: the domestic resolver
// answers, the tunnel's answer is dropped, and the next question goes straight
// to the domestic resolver.
func TestAProbeSortsANameDomestic(t *testing.T) {
	r := newRig(t, true)
	r.tunnel.release = make(chan struct{}) // the probe waits for a word
	q1 := ask(t, 51, "bilibili.com", typeA)
	if !r.desk.RouteOutbound(q1) {
		t.Fatal("the first question of an unsorted name was held back")
	}
	// Another application asks the same while the probe is out: one probe.
	other, _ := buildUDP4(netip.MustParseAddrPort("10.9.0.2:50001"), resolver, query(t, 52, "bilibili.com", typeA))
	r.desk.RouteOutbound(other)
	// The tunnel's answer to the first comes back before the probe's.
	if r.desk.RouteInbound(back(t, q1, abroad1)) {
		t.Fatal("the tunnel's answer was let through before the probe sorted the name")
	}
	close(r.tunnel.release)
	r.world.wait(t, "answer bilibili.com", "id=51", "[198.18.0.1]")
	r.world.wait(t, "answer bilibili.com", "id=52", "[198.18.0.1]")
	if got := r.tunnel.askedFor(); len(got) != 1 || got[0] != "bilibili.com subnet" {
		t.Fatalf("the tunnel was asked %v, want one probe with the subnet", got)
	}
	if r.world.index("203.0.113.1") >= 0 {
		t.Fatalf("the tunnel's answer reached the application: %q", r.world.snapshot())
	}
	// The probe's question names the subnet it was given.
	r.tunnel.mu.Lock()
	probeMsg := r.tunnel.queries[0]
	r.tunnel.mu.Unlock()
	if _, pq, _ := parseQuery(probeMsg); !strings.HasSuffix(string(probeMsg[pq.end:]), string([]byte{0, 1, 24, 0, 198, 18, 7})) {
		t.Fatalf("the probe does not ask for 198.18.7.0/24: % x", probeMsg[pq.end:])
	}
	// Late, the second's tunnel answer: dropped, the domestic one has gone.
	if r.desk.RouteInbound(back(t, other, abroad1)) {
		t.Fatal("a tunnel answer for a domestic name was let through")
	}
	// Asked again: straight to the domestic resolver, no probe.
	if r.desk.RouteOutbound(ask(t, 53, "bilibili.com", typeA)) {
		t.Fatal("a domestic name went into the tunnel")
	}
	r.world.wait(t, "answer bilibili.com", "id=53")
	if got := r.tunnel.askedFor(); len(got) != 1 {
		t.Fatalf("probed again: %v", got)
	}
	if v, by := r.desk.Try("WWW.bilibili.com"); v != "domestic" || by != "site" {
		t.Fatalf("Try: another name of the site goes as the site does: %s %s", v, by)
	}
	if v, by := r.desk.Try("bilibili.cn"); v != "" || by != "" {
		t.Fatalf("Try: another site is not sorted: %s %s", v, by)
	}
	if v, by := r.desk.Try("bilibili.com"); v != "domestic" || by != "probe" {
		t.Fatalf("Try: %s %s", v, by)
	}
	if s := r.desk.Snapshot(); s.Probes != 1 || s.Domestic != 3 || s.Foreign != 0 {
		t.Fatalf("stats %+v", s)
	}
	// Six hours on, the sorting has run out: probed again.
	r.clock.Add(classTTL + time.Second)
	r.desk.RouteOutbound(ask(t, 54, "bilibili.com", typeA))
	waitFor(t, func() bool { return len(r.tunnel.askedFor()) == 2 })
}

func TestAProbeSortsANameForeign(t *testing.T) {
	r := newRig(t, true)
	r.tunnel.release = make(chan struct{})
	q1 := ask(t, 61, "google.com", typeA)
	r.desk.RouteOutbound(q1)
	if r.desk.RouteInbound(back(t, q1, abroad1)) {
		t.Fatal("held answer let through early")
	}
	close(r.tunnel.release)
	// Foreign: the tunnel's answer, held, goes to the application as it was.
	r.world.wait(t, "answer google.com", "id=61", "[203.0.113.1]")
	if got := r.domestic.askedFor(); len(got) != 0 {
		t.Fatalf("the domestic resolver was asked about a foreign name: %v", got)
	}
	// From now on it passes without a probe.
	q2 := ask(t, 62, "google.com", typeA)
	if !r.desk.RouteOutbound(q2) || !r.desk.RouteInbound(back(t, q2, abroad1)) {
		t.Fatal("a foreign name was held")
	}
	if got := r.tunnel.askedFor(); len(got) != 1 {
		t.Fatalf("probes: %v", got)
	}
	if s := r.desk.Snapshot(); s.Foreign != 2 || s.Probes != 1 {
		t.Fatalf("stats %+v", s)
	}
}

// A probe that gets no answer sorts nothing: what was held is let go, and the
// name is tried again a minute later, not at every question.
func TestAFailedProbeLetsGoAndWaits(t *testing.T) {
	r := newRig(t, true)
	r.tunnel.fail = true
	q1 := ask(t, 71, "google.com", typeA)
	r.tunnel.release = make(chan struct{})
	r.desk.RouteOutbound(q1)
	if r.desk.RouteInbound(back(t, q1, abroad1)) {
		t.Fatal("held answer let through early")
	}
	close(r.tunnel.release)
	r.world.wait(t, "answer google.com", "id=71", "[203.0.113.1]")
	waitFor(t, func() bool { return r.desk.Snapshot().ProbesFailed == 1 })
	r.desk.RouteOutbound(ask(t, 72, "google.com", typeA))
	time.Sleep(20 * time.Millisecond)
	if got := r.tunnel.askedFor(); len(got) != 1 {
		t.Fatalf("probed again within the minute: %v", got)
	}
	r.clock.Add(classRetry + time.Second)
	r.desk.RouteOutbound(ask(t, 73, "google.com", typeA))
	waitFor(t, func() bool { return len(r.tunnel.askedFor()) == 2 })
}

func TestWithoutAutoOrForOtherTypesThereIsNoProbe(t *testing.T) {
	r := newRig(t, false)
	q := ask(t, 81, "bilibili.com", typeA)
	if !r.desk.RouteOutbound(q) || !r.desk.RouteInbound(back(t, q, home1)) {
		t.Fatal("held without auto")
	}
	r2 := newRig(t, true)
	if !r2.desk.RouteOutbound(ask(t, 82, "bilibili.com", 16)) { // TXT
		t.Fatal("a TXT question was held")
	}
	time.Sleep(20 * time.Millisecond)
	if len(r.tunnel.askedFor())+len(r2.tunnel.askedFor()) != 0 {
		t.Fatal("probed")
	}
}

// A name nothing rules, resolving to an address a direct name also resolves
// to: the address stays in the tunnel, for the name that could not do
// without it.
func TestANameNothingRulesKeepsItsAddressInTheTunnel(t *testing.T) {
	r := newRig(t, false, "domain,direct.example,direct")
	q := ask(t, 91, "cdn-neighbour.example", typeA)
	r.desk.RouteOutbound(q)
	if !r.desk.RouteInbound(back(t, q, abroad2)) {
		t.Fatal("held")
	}
	r.desk.RouteOutbound(ask(t, 92, "direct.example", typeA))
	r.world.wait(t, "answer direct.example", "[203.0.113.2]")
	if r.world.index("route 203.0.113.2") >= 0 {
		t.Fatalf("a direct route for an address held in the tunnel: %q", r.world.snapshot())
	}
	if s := r.desk.Snapshot(); s.Conflicts != 1 {
		t.Fatalf("conflicts = %d", s.Conflicts)
	}
}

func TestRoutesAreTakenOutOnStopAndOnNewRules(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct")
	r.desk.RouteOutbound(ask(t, 101, "direct.example", typeA))
	r.world.wait(t, "answer direct.example")
	r.desk.SetRules(rules(t, "", "suffix,proxy.example,proxy"))
	r.world.wait(t, "clear 203.0.113.2")
	if s := r.desk.Snapshot(); s.RoutesDirect != 0 || s.Rules != 1 {
		t.Fatalf("after new rules: %+v", s)
	}
	// Under the new rules the name is not direct any more.
	if !r.desk.RouteOutbound(ask(t, 102, "direct.example", typeA)) {
		t.Fatal("still direct under rules that do not name it")
	}
	q := ask(t, 103, "proxy.example", typeA)
	r.desk.RouteOutbound(q)
	r.desk.RouteInbound(back(t, q, home2))
	r.world.wait(t, "answer proxy.example")
	r.cancel()
	<-r.done
	if r.world.index("clear 198.18.0.2") < 0 {
		t.Fatalf("the route was left when the desk stopped: %q", r.world.snapshot())
	}
}

// A route that cannot be made is counted, and the answer still goes: the name
// then goes where its address goes, which is how it went before the desk.
func TestARouteThatFailsDoesNotWithholdTheAnswer(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct")
	r.world.setErr = errors.New("no")
	var logged []string
	var lmu sync.Mutex
	r.desk.opt.Logf = func(f string, a ...any) { lmu.Lock(); logged = append(logged, fmt.Sprintf(f, a...)); lmu.Unlock() }
	r.desk.RouteOutbound(ask(t, 111, "direct.example", typeA))
	r.world.wait(t, "answer direct.example", "[203.0.113.2]")
	if s := r.desk.Snapshot(); s.RouteErrors != 1 {
		t.Fatalf("route errors %d", s.RouteErrors)
	}
	lmu.Lock()
	defer lmu.Unlock()
	if len(logged) != 1 || !strings.Contains(logged[0], "203.0.113.2") {
		t.Fatalf("logged %q", logged)
	}
}

// More questions at once than the desk takes on: the rest are told the
// server failed at once, which the system answers by asking again.
func TestOverloadIsSaidAtOnce(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct")
	r.domestic.release = make(chan struct{})
	for i := 0; i < maxWorkers; i++ {
		r.desk.RouteOutbound(ask(t, uint16(1000+i), "direct.example", typeA))
	}
	r.desk.RouteOutbound(ask(t, 2000, "direct.example", typeA))
	if e := r.world.wait(t, "id=2000"); !strings.Contains(e, "rcode=2") {
		t.Fatalf("the one over: %q", e)
	}
	close(r.domestic.release)
	waitFor(t, func() bool { return len(r.world.snapshot()) >= maxWorkers+2 }) // the answers and the one route
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// sitesRig is a rig whose resolvers know a few sites: site.test is served from
// China, except cdn.site.test, for which the domestic resolver gives an
// address abroad and a probe finds it foreign; far.test is served from
// abroad, except img.far.test, which a probe finds at home.
func sitesRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, true)
	for name, a := range map[string]string{
		"www.site.test": home1, "api.site.test": home2, "cdn.site.test": abroad1,
		"img.far.test": home2,
	} {
		r.domestic.addrs[name] = []string{a}
	}
	for name, a := range map[string]string{
		"www.site.test": home1, "api.site.test": home2, "cdn.site.test": abroad2,
		"www.far.test": abroad1, "img.far.test": home2, "www.join.test": home1, "api.join.test": home2,
	} {
		r.tunnel.addrs[name] = []string{a}
	}
	r.domestic.addrs["www.join.test"] = []string{home1}
	r.domestic.addrs["api.join.test"] = []string{home2}
	return r
}

func (f *fakeResolver) gate() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.release = make(chan struct{})
	return f.release
}

func (f *fakeResolver) open() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.release = nil
}

// Once a site is sorted domestic, its other names are answered at home at
// once, with no probe of their own to wait for.
func TestASiteSortedDomesticAnswersItsNamesAtOnce(t *testing.T) {
	r := sitesRig(t)
	r.desk.RouteOutbound(ask(t, 1, "www.site.test", typeA))
	r.world.wait(t, "answer www.site.test", "[198.18.0.1]")
	probes := len(r.tunnel.askedFor())

	r.tunnel.gate() // a probe now would wait, and so would its answer
	if r.desk.RouteOutbound(ask(t, 2, "api.site.test", typeA)) {
		t.Fatal("a name of a domestic site went into the tunnel")
	}
	r.world.wait(t, "answer api.site.test", "id=2", "[198.18.0.2]")
	if got := len(r.tunnel.askedFor()); got != probes {
		t.Fatalf("api.site.test waited on a probe: the tunnel was asked %d times, %d before", got, probes)
	}
	if v, by := r.desk.Try("api.site.test"); v != "domestic" || by != "site" {
		t.Fatalf("Try: %s %s", v, by)
	}
	s := r.desk.Snapshot()
	if s.BySite != 1 || s.Rechecked != 0 {
		t.Fatalf("stats %+v", s)
	}
}

// A name of a domestic site whose domestic answer has no address in China is
// checked by a probe of its own; found foreign, it is asked through the
// tunnel, and the domestic answer never reaches the application.
func TestADomesticAnswerWithNothingInChinaIsChecked(t *testing.T) {
	r := sitesRig(t)
	r.desk.RouteOutbound(ask(t, 1, "www.site.test", typeA))
	r.world.wait(t, "answer www.site.test")
	r.desk.RouteOutbound(ask(t, 3, "cdn.site.test", typeA))
	e := r.world.wait(t, "answer cdn.site.test", "id=3")
	if !strings.Contains(e, "[203.0.113.2]") {
		t.Fatalf("got %q, want the tunnel's answer 203.0.113.2", e)
	}
	if r.world.index("203.0.113.1") >= 0 {
		t.Fatalf("the domestic answer reached the application: %q", r.world.snapshot())
	}
	s := r.desk.Snapshot()
	if s.Rechecked != 1 || s.Corrected != 1 {
		t.Fatalf("stats %+v", s)
	}
	// From now on the name itself is sorted: foreign, so it goes on.
	if !r.desk.RouteOutbound(ask(t, 4, "cdn.site.test", typeA)) {
		t.Fatal("a name found foreign was still answered at home")
	}
	for _, d := range r.desk.Recent() {
		if d.Name == "cdn.site.test" && (d.Verdict != "foreign" || d.Asked != "tunnel" || d.Note == "") {
			t.Fatalf("recent: %+v", d)
		}
	}
}

// A name of a foreign site goes on at once, and gets a probe of its own that
// nobody waits on; found at home, it is answered at home the next time.
func TestASiteSortedForeignLearnsItsExceptions(t *testing.T) {
	r := sitesRig(t)
	q := ask(t, 1, "www.far.test", typeA)
	r.desk.RouteOutbound(q)
	waitFor(t, func() bool { return r.desk.Snapshot().Foreign == 1 })
	q2 := ask(t, 2, "img.far.test", typeA)
	if !r.desk.RouteOutbound(q2) {
		t.Fatal("a name of a foreign site was held")
	}
	if !r.desk.RouteInbound(back(t, q2, abroad1)) {
		t.Fatal("its answer was held")
	}
	waitFor(t, func() bool {
		v, by := r.desk.Try("img.far.test")
		return v == "domestic" && by == "probe"
	})
	if r.desk.RouteOutbound(ask(t, 5, "img.far.test", typeA)) {
		t.Fatal("found at home, still sent into the tunnel")
	}
	r.world.wait(t, "answer img.far.test", "id=5", "[198.18.0.2]")
	if v, by := r.desk.Try("other.far.test"); v != "foreign" || by != "site" {
		t.Fatalf("the site itself stays foreign: %s %s", v, by)
	}
}

// Names of one site asked while its first probe is out wait on that probe,
// not one each.
func TestNamesOfASiteShareItsFirstProbe(t *testing.T) {
	r := sitesRig(t)
	release := r.tunnel.gate()
	q1, q2 := ask(t, 1, "www.join.test", typeA), ask(t, 2, "api.join.test", typeA)
	r.desk.RouteOutbound(q1)
	r.desk.RouteOutbound(q2)
	if r.desk.RouteInbound(back(t, q2, abroad1)) {
		t.Fatal("the second name's tunnel answer was let through before the probe")
	}
	close(release)
	r.world.wait(t, "answer www.join.test", "id=1", "[198.18.0.1]")
	r.world.wait(t, "answer api.join.test", "id=2", "[198.18.0.2]")
	if got := r.tunnel.askedFor(); len(got) != 1 || got[0] != "www.join.test subnet" {
		t.Fatalf("probes %v, want the one of www.join.test", got)
	}
	if r.world.index("203.0.113.1") >= 0 {
		t.Fatalf("a tunnel answer reached the application: %q", r.world.snapshot())
	}
	if s := r.desk.Snapshot(); s.Probes != 1 || s.BySite != 1 || s.Domestic != 2 {
		t.Fatalf("stats %+v", s)
	}
	// The first name's tunnel answer, late: dropped, it was answered at home.
	if r.desk.RouteInbound(back(t, q1, abroad1)) {
		t.Fatal("a late tunnel answer to a question answered at home was let through")
	}
	// A tunnel answer to a question nobody held is not dropped for the name
	// being domestic: someone is waiting for it.
	stray, _ := buildUDP4(netip.MustParseAddrPort("10.9.0.2:50999"), resolver, query(t, 77, "www.join.test", typeA))
	if !r.desk.RouteInbound(back(t, stray, home1)) {
		t.Fatal("an answer to a question nobody held was dropped")
	}
}

// What holds for a name sorted by its site holds as well for one that waited
// on its site's first probe: a domestic answer with nothing in China is
// checked, a foreign name gets a probe of its own, and only answers about the
// name held are held.
func TestNamesThatWaitedOnTheirSiteAreTreatedAlike(t *testing.T) {
	r := sitesRig(t)
	r.domestic.addrs["www.mix.test"] = []string{home1}
	r.domestic.addrs["cdn.mix.test"] = []string{abroad1} // not served from China, or a wrong answer
	r.tunnel.addrs["www.mix.test"] = []string{home1}
	r.tunnel.addrs["cdn.mix.test"] = []string{abroad2}
	release := r.tunnel.gate()
	r.desk.RouteOutbound(ask(t, 1, "www.mix.test", typeA))
	r.desk.RouteOutbound(ask(t, 2, "cdn.mix.test", typeA))
	// An answer about another name that happens to come to the same socket
	// with the same ID is not taken for the held one.
	other, _ := buildUDP4(app, resolver, query(t, 2, "elsewhere.mix.test", typeA))
	if !r.desk.RouteInbound(back(t, other, abroad1)) {
		t.Fatal("an answer about another name was held as if it were the one waiting")
	}
	close(release)
	r.tunnel.open()
	r.world.wait(t, "answer www.mix.test", "id=1", "[198.18.0.1]")
	if e := r.world.wait(t, "answer cdn.mix.test", "id=2"); !strings.Contains(e, "[203.0.113.2]") {
		t.Fatalf("got %q: the domestic answer with nothing in China went unchecked", e)
	}
	if s := r.desk.Snapshot(); s.Rechecked != 1 || s.Corrected != 1 {
		t.Fatalf("stats %+v", s)
	}

	// A foreign site: a name that waited on it gets a probe of its own.
	r.tunnel.addrs["www.away.test"] = []string{abroad1}
	r.tunnel.addrs["img.away.test"] = []string{home2}
	r.domestic.addrs["img.away.test"] = []string{home2}
	release = r.tunnel.gate()
	r.desk.RouteOutbound(ask(t, 3, "www.away.test", typeA))
	r.desk.RouteOutbound(ask(t, 4, "img.away.test", typeA))
	close(release)
	r.tunnel.open()
	waitFor(t, func() bool {
		v, by := r.desk.Try("img.away.test")
		return v == "domestic" && by == "probe"
	})
}

// A route is counted from when it is queued; an answer for the same address
// arriving before it is made waits behind it, as the first one does.
func TestAnAnswerWaitsForARouteStillBeingMade(t *testing.T) {
	r := newRig(t, false, "suffix,proxy.example,proxy")
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(open) // registered after the rig's: runs first, so a failed test does not leave Run stuck on the gate
	r.world.mu.Lock()
	r.world.gate = gate
	r.world.mu.Unlock()
	q1 := ask(t, 1, "a.proxy.example", typeA)
	if r.desk.RouteInbound(back(t, q1, home2)) {
		t.Fatal("the first answer went before its route")
	}
	// The same address for another name, while the route is still being made.
	q2 := ask(t, 2, "b.proxy.example", typeA)
	if r.desk.RouteInbound(back(t, q2, home2)) {
		t.Fatal("the second answer went before the route its address needs was made")
	}
	time.Sleep(20 * time.Millisecond)
	if ev := r.world.snapshot(); len(ev) != 0 {
		t.Fatalf("delivered while the route was being made: %q", ev)
	}
	open()
	r.world.wait(t, "answer b.proxy.example")
	ev := r.world.snapshot()
	if len(ev) != 3 || ev[0] != "route 198.18.0.2 tunnel" {
		t.Fatalf("events %q: the route must come first", ev)
	}
	// With nothing queued, an answer needing no route goes at once again.
	q3 := ask(t, 3, "c.proxy.example", typeA)
	if !r.desk.RouteInbound(back(t, q3, home2)) {
		t.Fatal("held with no route queued")
	}
}

// Rules the same as those in force change nothing: saving other settings does
// not take out the routes connections are using.
func TestTheSameRulesAgainDisturbNothing(t *testing.T) {
	r := newRig(t, false, "suffix,direct.example,direct")
	r.desk.RouteOutbound(ask(t, 1, "direct.example", typeA))
	r.world.wait(t, "answer direct.example")
	if r.desk.SetRules(rules(t, "", "suffix,direct.example,direct")) {
		t.Fatal("the same rules reported as new")
	}
	time.Sleep(20 * time.Millisecond)
	if r.world.index("clear") >= 0 {
		t.Fatalf("the same rules took out a route: %q", r.world.snapshot())
	}
	if !r.desk.SetRules(rules(t, "", "suffix,direct.example,proxy")) {
		t.Fatal("other rules reported as the same")
	}
	r.world.wait(t, "clear 203.0.113.2")
	a, b := rules(t, "", "keyword,x,block", "suffix,y.example,direct"), rules(t, "", "suffix,y.example,direct", "keyword,x,block")
	if a.Same(b) {
		t.Fatal("rules in another order read as the same")
	}
}

// A question retransmitted while its probe is out is held once, and every
// copy of the tunnel's answer is dropped when the name is answered at home.
func TestARetransmittedQuestionGetsTheHomeAnswerOnly(t *testing.T) {
	r := newRig(t, true)
	release := r.tunnel.gate()
	q := ask(t, 9, "bilibili.com", typeA)
	r.desk.RouteOutbound(q)
	if r.desk.RouteInbound(back(t, q, abroad1)) {
		t.Fatal("the first tunnel answer went through")
	}
	r.desk.RouteOutbound(q) // the system asks again
	close(release)
	r.world.wait(t, "answer bilibili.com", "[198.18.0.1]")
	for i := 0; i < 2; i++ {
		if r.desk.RouteInbound(back(t, q, abroad1)) {
			t.Fatalf("copy %d of the tunnel answer went through after the home one", i+1)
		}
	}
	if r.world.index("203.0.113.1") >= 0 {
		t.Fatalf("a tunnel answer reached the application: %q", r.world.snapshot())
	}
	// A settled question does not swallow an answer about another name.
	other, _ := buildUDP4(app, resolver, query(t, 9, "google.com", typeA))
	if !r.desk.RouteInbound(back(t, other, abroad1)) {
		t.Fatal("an answer about another name was dropped as settled")
	}
}

// No more probes out at once than the desk takes on: past that, a question
// goes as it would without the desk.
func TestProbesAreCapped(t *testing.T) {
	r := newRig(t, true)
	release := r.tunnel.gate()
	for i := 0; i < maxWorkers; i++ {
		r.desk.RouteOutbound(ask(t, uint16(i), fmt.Sprintf("s%d.example", i), typeA))
	}
	waitFor(t, func() bool { return len(r.tunnel.askedFor()) == maxWorkers })
	if !r.desk.RouteOutbound(ask(t, 999, "one-more.example", typeA)) {
		t.Fatal("held past the cap")
	}
	time.Sleep(20 * time.Millisecond)
	if got := len(r.tunnel.askedFor()); got != maxWorkers {
		t.Fatalf("%d probes, more than %d", got, maxWorkers)
	}
	close(release)
}

// A name of a foreign site whose own probe failed a moment ago is not probed
// again at every question.
func TestAFailedConfirmWaitsLikeAnyProbe(t *testing.T) {
	r := sitesRig(t)
	r.desk.RouteOutbound(ask(t, 1, "www.far.test", typeA))
	waitFor(t, func() bool { return r.desk.Snapshot().Foreign == 1 })
	r.tunnel.mu.Lock()
	r.tunnel.fail = true
	r.tunnel.mu.Unlock()
	r.desk.RouteOutbound(ask(t, 2, "x.far.test", typeA))
	waitFor(t, func() bool { return r.desk.Snapshot().ProbesFailed == 1 })
	n := len(r.tunnel.askedFor())
	for i := 0; i < 5; i++ {
		r.desk.RouteOutbound(ask(t, uint16(3+i), "x.far.test", typeA))
	}
	time.Sleep(20 * time.Millisecond)
	if got := len(r.tunnel.askedFor()); got != n {
		t.Fatalf("probed %d more times within the minute", got-n)
	}
}

// A retransmission while the probe is out does not throw away the answer
// already held for the question: found foreign, that answer goes at once.
func TestARetransmissionKeepsTheAnswerHeld(t *testing.T) {
	r := newRig(t, true)
	release := r.tunnel.gate()
	q := ask(t, 11, "google.com", typeA)
	r.desk.RouteOutbound(q)
	if r.desk.RouteInbound(back(t, q, abroad1)) {
		t.Fatal("held answer let through early")
	}
	r.desk.RouteOutbound(q) // the system asks again; its answer has not come
	close(release)
	r.world.wait(t, "answer google.com", "id=11", "[203.0.113.1]")
}

// What the probes found is handed over and taken back: a desk given it sorts
// those names and sites without probing, until they would have run out.
func TestWhatProbesFoundSurvivesARestart(t *testing.T) {
	r := sitesRig(t)
	r.desk.RouteOutbound(ask(t, 1, "www.site.test", typeA))
	r.world.wait(t, "answer www.site.test")
	r.desk.RouteOutbound(ask(t, 2, "www.far.test", typeA))
	waitFor(t, func() bool { return r.desk.Snapshot().Foreign == 1 })
	m, learned := r.desk.Remember()
	if len(m.Names) != 2 || len(m.Sites) != 2 || learned != 4 {
		t.Fatalf("remembered %+v, learned %d", m, learned)
	}

	r2 := sitesRig(t)
	r2.clock.mu.Lock()
	r2.clock.now = r.clock.Now().Add(time.Hour)
	r2.clock.mu.Unlock()
	if took := r2.desk.Recall(m); took != 4 {
		t.Fatalf("took %d of 4", took)
	}
	if v, by := r2.desk.Try("api.site.test"); v != "domestic" || by != "site" {
		t.Fatalf("after a restart: %s %s", v, by)
	}
	r2.desk.RouteOutbound(ask(t, 3, "api.site.test", typeA))
	r2.world.wait(t, "answer api.site.test", "[198.18.0.2]")
	if got := r2.tunnel.askedFor(); len(got) != 0 {
		t.Fatalf("probed after a restart: %v", got)
	}
	if _, learned2 := r2.desk.Remember(); learned2 != 0 {
		t.Fatalf("recalling counts as learning: %d", learned2)
	}

	// What has run out is not taken back, nor what the desk has newer.
	r3 := sitesRig(t)
	r3.clock.mu.Lock()
	r3.clock.now = r.clock.Now().Add(classTTL + time.Minute)
	r3.clock.mu.Unlock()
	if took := r3.desk.Recall(m); took != 0 {
		t.Fatalf("took %d entries that had run out", took)
	}
	// A clock set back does not stretch an entry past six hours from now.
	r4 := sitesRig(t)
	r4.clock.mu.Lock()
	r4.clock.now = r.clock.Now().Add(-48 * time.Hour)
	r4.clock.mu.Unlock()
	r4.desk.Recall(m)
	m4, _ := r4.desk.Remember()
	for _, e := range append(m4.Names, m4.Sites...) {
		if e.Until.After(r4.clock.Now().Add(classTTL)) {
			t.Fatalf("%s holds until %v, past six hours from now", e.Key, e.Until)
		}
	}
}
