// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// A list named by its address is fetched into a copy beside the config and the
// desk given its names; the copy is left alone while it is fresh, fetched
// again when it is old, and kept when what comes back is no list.
func TestListsAtAnAddressAreFetchedAndKept(t *testing.T) {
	var body atomic.Pointer[any] // what the address gives: a string, or an int for a status
	give := func(v any) { body.Store(&v) }
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		switch b := (*body.Load()).(type) {
		case int: // with a word for a body, as a refusal may have: it is not a list of one name
			w.WriteHeader(b)
			_, _ = w.Write([]byte("denied\n"))
		case string:
			_, _ = w.Write([]byte(b))
		}
	}))
	defer srv.Close()
	at := srv.URL + "/sets/ads.txt"

	dir := t.TempDir()
	cfg := filepath.Join(dir, "yamabiko.toml")
	local := filepath.Join(dir, "local.txt")
	for path, text := range map[string]string{
		cfg:   "[route]\nrules = [\"list," + at + ",block\", \"list,local.txt,direct\"]\n",
		local: "home.example\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(local, long, long); err != nil { // a file of the user's is never fetched, however old
		t.Fatal(err)
	}
	desk := names.New(names.Options{})
	k := &listKeeper{cfgPath: cfg, desk: desk, client: srv.Client(), said: map[string]string{}}
	said := k.said
	look := func() { k.look(context.Background()) }
	// The routes of the lists' networks, stood in for.
	routes := &fakeRanges{}
	listRoutes.Store(&listRouting{routes: routes})
	defer listRoutes.Store(nil)
	way := func(name string) string { v, _ := desk.Try(name); return v }
	copyOf := func() (string, time.Time) {
		t.Helper()
		found, _ := filepath.Glob(filepath.Join(dir, "fetched", "*"))
		if len(found) != 1 {
			t.Fatalf("copies kept: %v", found)
		}
		b, err := os.ReadFile(found[0])
		fi, err2 := os.Stat(found[0])
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		return string(b), fi.ModTime()
	}
	old := func() {
		t.Helper()
		found, _ := filepath.Glob(filepath.Join(dir, "fetched", "*"))
		then := time.Now().Add(-listsEvery - time.Minute)
		if err := os.Chtimes(found[0], then, then); err != nil {
			t.Fatal(err)
		}
	}

	// Nothing kept yet, and the address does not answer: no names, said once.
	give(http.StatusServiceUnavailable)
	look()
	look()
	if asked.Load() != 2 || way("x.ads.example") != "" || !strings.Contains(said[at], "it has no names until it is") {
		t.Fatalf("asked %d times, ads.example goes %q, said %q", asked.Load(), way("x.ads.example"), said[at])
	}
	// It answers: the copy is kept as it came and the desk has its names.
	const first = "ads.example\nDOMAIN-KEYWORD,adserv\nIP-CIDR,192.0.2.0/24\n"
	give(first)
	look()
	if got, _ := copyOf(); got != first {
		t.Fatalf("the copy is %q", got)
	}
	if way("x.ads.example") != "block" || way("adserver.example") != "block" || way("home.example") != "direct" {
		t.Fatalf("after the fetch: %q %q %q", way("x.ads.example"), way("adserver.example"), way("home.example"))
	}
	if !strings.Contains(said[at], "1 names, 1 keywords, 1 networks, 0 lines of other kinds") || len(said) != 1 {
		t.Fatalf("said %q", said)
	}
	// Its network is refused there, so it has a route into the tunnel.
	if routes.outside != "" || routes.inside != "192.0.2.0/24" {
		t.Fatalf("routes: outside %q, inside %q", routes.outside, routes.inside)
	}
	// Fresh, it is not asked for again.
	n := asked.Load()
	look()
	if asked.Load() != n {
		t.Fatal("a fresh copy was fetched again")
	}
	// Old and the same: asked for, and counted fresh from now.
	old()
	look()
	if _, when := copyOf(); asked.Load() != n+1 || time.Since(when) > time.Minute {
		t.Fatalf("an old copy: asked %d more times, dated %v", asked.Load()-n, when)
	}
	// Old, and what comes back is no list, or no answer: the copy stays and
	// its names with it.
	for _, bad := range []any{"<html><body>Sign in to continue</body></html>\n", "IP-CIDR6,2001:db8::/32\n", http.StatusNotFound} {
		old()
		give(bad)
		look()
		if got, _ := copyOf(); got != first || way("x.ads.example") != "block" || !strings.Contains(said[at], "the copy it has is used") {
			t.Fatalf("after %v: copy %q, ads.example goes %q, said %q", bad, got, way("x.ads.example"), said[at])
		}
	}
	// Old, and another list comes back: the copy, the desk's names and the
	// routes are the new one's.
	give("other.example\n198.51.100.0/24\n")
	look()
	if got, _ := copyOf(); got != "other.example\n198.51.100.0/24\n" || way("x.ads.example") != "" || way("other.example") != "block" {
		t.Fatalf("after a new list: copy %q, ads.example goes %q, other.example goes %q", got, way("x.ads.example"), way("other.example"))
	}
	if routes.inside != "198.51.100.0/24" {
		t.Fatalf("routes after a new list: inside %q", routes.inside)
	}

	// route.refresh is how old a copy may grow: an hour, and one two hours
	// old is fetched; none, and a copy is fetched once and never again.
	rewrite := func(refresh string) {
		t.Helper()
		text := "[route]\nrules = [\"list," + at + ",block\", \"list,local.txt,direct\"]\n" + refresh
		if err := os.WriteFile(cfg, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	age := func(by time.Duration) {
		t.Helper()
		found, _ := filepath.Glob(filepath.Join(dir, "fetched", "*"))
		then := time.Now().Add(-by)
		if err := os.Chtimes(found[0], then, then); err != nil {
			t.Fatal(err)
		}
	}
	rewrite("refresh = \"1h\"\n")
	age(2 * time.Hour)
	n = asked.Load()
	if every, failed := k.look(context.Background()); every != time.Hour || failed || asked.Load() != n+1 {
		t.Fatalf("with an hour allowed: looked for %v, failed %v, asked %d more times", every, failed, asked.Load()-n)
	}
	rewrite("refresh = \"0s\"\n")
	age(1000 * time.Hour)
	if every, _ := k.look(context.Background()); every != 0 || asked.Load() != n+1 {
		t.Fatalf("with no age: looked for %v, asked %d more times", every, asked.Load()-n-1)
	}
	// A fetch that fails is said to have failed, for the keeper to come back sooner.
	age(1000 * time.Hour)
	rewrite("")
	give(http.StatusBadGateway)
	if _, failed := k.look(context.Background()); !failed {
		t.Fatal("a fetch that failed was not said to have")
	}
	give("other.example\n198.51.100.0/24\n")

	// A copy of a list no rule names any more is removed, and nothing else
	// that lies beside the copies.
	strays := []string{"deadbeef", "list-backup01", "notes.txt", "x-abc"} // none is named as a copy is: a name, a dash, eight hex digits
	for _, name := range strays {
		if err := os.WriteFile(filepath.Join(dir, "fetched", name), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(cfg, []byte("[route]\nrules = [\"list,local.txt,direct\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	look()
	var left []string
	found, _ := filepath.Glob(filepath.Join(dir, "fetched", "*"))
	for _, f := range found {
		left = append(left, filepath.Base(f))
	}
	if !slices.Equal(left, strays) {
		t.Fatalf("left beside the copies: %v, want %v", left, strays)
	}
	// And while a rule names it, a copy stays through a look.
	rewrite("")
	give("other.example\n")
	look()
	look()
	if copies, _ := filepath.Glob(filepath.Join(dir, "fetched", "ads.txt-*")); len(copies) != 1 {
		t.Fatalf("the copy of a list a rule names: %v", copies)
	}
}

func TestTheKeeperLooksAgainSoonerAfterAFetchThatFailed(t *testing.T) {
	for _, c := range []struct {
		every      time.Duration
		failed     bool
		retry      time.Duration
		wait, next time.Duration
	}{
		{24 * time.Hour, false, time.Minute, time.Hour, time.Minute},
		{10 * time.Minute, false, time.Minute, 10 * time.Minute, time.Minute},
		{10 * time.Second, false, time.Minute, time.Minute, time.Minute},
		{0, false, 8 * time.Minute, time.Hour, time.Minute}, // fetched once: still looked at, for a list not fetched yet
		{24 * time.Hour, true, time.Minute, time.Minute, 2 * time.Minute},
		{24 * time.Hour, true, 32 * time.Minute, 32 * time.Minute, time.Hour},
		{10 * time.Minute, true, time.Hour, 10 * time.Minute, time.Hour},
	} {
		if wait, next := listsPause(c.every, c.failed, c.retry); wait != c.wait || next != c.next {
			t.Errorf("every %v, failed %v, retry %v: waits %v then retries after %v; want %v and %v", c.every, c.failed, c.retry, wait, next, c.wait, c.next)
		}
	}
}

// fakeRanges is a set of routes that remembers what it was last given.
type fakeRanges struct{ outside, inside string }

func (f *fakeRanges) Set(outside, inside []netip.Prefix) (int, error) {
	text := func(ps []netip.Prefix) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.String())
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	f.outside, f.inside = text(outside), text(inside)
	return 0, nil
}

func (f *fakeRanges) Len() int { return strings.Count(f.outside+" "+f.inside, "/") }

// An address goes by the narrowest network that names it, of a rule written
// out or of a list: by the list's lane, by the exit in use, or to the lane
// that is never open where the list blocks it.
func TestAddressesGoByTheListsNetworks(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"media.txt": "IP-CIDR,203.0.113.0/24\nIP-CIDR,198.51.100.0/24\nIP-CIDR,192.0.2.128/25\n",
		"ads.txt":   "IP-CIDR,203.0.113.64/26\n192.0.2.7\n",
		"plain.txt": "IP-CIDR,203.0.113.128/25\n",
		"home.txt":  "IP-CIDR,10.20.0.0/16\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rules := names.NewRules("media", "work")
	for _, line := range []string{"list,media.txt,media", "list,ads.txt,block", "list,plain.txt,proxy", "list,home.txt,direct"} {
		if err := rules.Add(line, dir); err != nil {
			t.Fatal(err)
		}
	}
	routing := &laneRouting{desk: names.New(names.Options{Rules: rules}), nets: []laneNet{
		{netip.MustParsePrefix("203.0.113.0/25"), "work"},  // narrower than the media list's /24
		{netip.MustParsePrefix("198.51.100.0/24"), "work"}, // as wide as the media list's: written out, it stands
		{netip.MustParsePrefix("10.0.0.0/8"), "work"},
	}}
	for addr, want := range map[string]string{
		"203.0.113.200": "",          // the proxy list's /25, inside the media list's /24: the exit in use
		"203.0.113.70":  blockedLane, // the ads list's /26, the narrowest of three
		"203.0.113.10":  "work",      // the rule's /25
		"198.51.100.9":  "work",
		"192.0.2.7":     blockedLane,
		"192.0.2.8":     "",
		"192.0.2.200":   "media",
		"10.20.3.4":     "", // the direct list's /16 inside the rule's /8: not the lane's, and here all the same
		"10.99.0.1":     "work",
	} {
		if got := routing.ofAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s goes by %q, want %q", addr, got, want)
		}
		a := netip.MustParseAddr(addr).As4()
		pkt := append([]byte{0x45, 0, 0, 20, 0, 0, 0, 0, 64, 17, 0, 0, 10, 9, 0, 2}, a[:]...)
		if got := routing.ofPacket(pkt); got != want {
			t.Errorf("a packet for %s goes by %q, want %q", addr, got, want)
		}
	}
	// Without the desk there are no lists: the rules written out alone.
	if got := (&laneRouting{nets: routing.nets}).ofAddr(netip.MustParseAddr("203.0.113.70")); got != "work" {
		t.Errorf("without the desk: %q", got)
	}
	// The name is a lane's that no config can have.
	if _, err := names.LaneName(blockedLane); err == nil {
		t.Fatal("a config may name a lane as the lane of the blocked is named")
	}
}

// A resolver that is asked through the tunnel is left out of the routes a
// direct list makes, by every network of the list that holds it: its
// questions would leave beside the tunnel.
func TestADirectListsRoutesLeaveTheTunnelsResolversOut(t *testing.T) {
	resolver := netip.MustParseAddr("192.0.2.53")
	nets := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("192.0.0.0/16")}
	cut := without(nets, []netip.Addr{resolver, netip.MustParseAddr("2001:db8::53"), netip.MustParseAddr("198.51.100.1")})
	if len(cut) != 8+1+16 {
		t.Fatalf("%d networks: %v", len(cut), cut)
	}
	holds := func(a string) (n int) {
		for _, p := range cut {
			if p.Contains(netip.MustParseAddr(a)) {
				n++
			}
		}
		return n
	}
	for a, want := range map[string]int{"192.0.2.53": 0, "192.0.2.52": 2, "192.0.2.54": 2, "192.0.2.0": 2, "192.0.2.255": 2, "192.0.3.1": 1, "192.0.255.255": 1, "203.0.113.7": 1} {
		if got := holds(a); got != want {
			t.Errorf("%s is in %d of the networks, want %d", a, got, want)
		}
	}
	if got := without(nets, nil); !slices.Equal(got, nets) {
		t.Errorf("with no resolver: %v", got)
	}

	// As the routes are set: the direct list's network without the resolver,
	// the blocking list's with it.
	dir := t.TempDir()
	for name, text := range map[string]string{"near.txt": "192.0.2.0/24\n", "ads.txt": "192.0.2.0/26\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rules := names.NewRules()
	for _, line := range []string{"list,near.txt,direct", "list,ads.txt,block"} {
		if err := rules.Add(line, dir); err != nil {
			t.Fatal(err)
		}
	}
	routes := &fakeRanges{}
	listRoutes.Store(&listRouting{routes: routes, through: []netip.Addr{resolver}})
	defer listRoutes.Store(nil)
	routeLists(names.New(names.Options{Rules: rules}))
	if routes.outside != "192.0.2.0/27 192.0.2.128/25 192.0.2.32/28 192.0.2.48/30 192.0.2.52/32 192.0.2.54/31 192.0.2.56/29 192.0.2.64/26" || routes.inside != "192.0.2.0/26" {
		t.Fatalf("routes: outside %q, inside %q", routes.outside, routes.inside)
	}
}
