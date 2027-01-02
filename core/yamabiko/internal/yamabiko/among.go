// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/link"
	"github.com/AFK-in-RL/yamabiko/internal/approute"
	"github.com/AFK-in-RL/yamabiko/internal/countries"
	"github.com/AFK-in-RL/yamabiko/internal/flows"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// A lane may be set to several exits, and then goes by the one of them that answers and is the nearest.
// Each has a client all the while, held by a lane of its own that no rule can name (spare): so the way to
// it is known, by what its session measures anyway, and nothing is waited for when the lane goes there.
//
// Or it does not go as one: "by:site" among them has each site, and "by:connection" each connection, be dealt to the exit by
// which it is through first (deal). That is the same choice, with what there is to carry in it: of nothing it is the nearest.

// laneExits are the exits that a lane is set to. One is written as itself, in a form too.
type laneExits []string

func (e laneExits) MarshalJSON() ([]byte, error) {
	if len(e) == 1 {
		return json.Marshal(e[0])
	}
	return json.Marshal([]string(e))
}

func (e *laneExits) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*e = laneExits{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(e))
}

// inPrefix begins what stands for all exits that come out in a country, among a lane's and as the last word of a rule: country:jp.
const inPrefix = "country:"

// inCountry is that country's code, "" for the name of an exit.
func inCountry(exit string) string {
	if cc, ok := strings.CutPrefix(strings.ToLower(exit), inPrefix); ok {
		return strings.ToUpper(cc)
	}
	return ""
}

// How a lane goes is said by words among its exits.
const (
	bySite       = "by:site"
	byConnection = "by:connection"
	goesLast     = "goes:last" // what goes by it has what all else leaves (relay.Client.Last)
)

// words is the exits that a lane is set to, and what the words among them say: by what they are dealt out, "" for a lane that goes as
// one, and whether it goes last.
func (e laneExits) words() (exits laneExits, by string, last bool) {
	exits = slices.DeleteFunc(slices.Clone(e), func(w string) bool {
		switch w {
		case bySite, byConnection:
			by = w
		case goesLast:
			last = true
		default:
			return false
		}
		return true
	})
	return exits, by, last
}

// checkCountry says what is wrong with an exit of a lane that is a country.
func checkCountry(d *conf.Doc, exit string) error {
	switch cc := inCountry(exit); {
	case cc == "":
		return nil
	case !countries.Has(cc):
		return fmt.Errorf("%q: there is no such country; its code has two letters, as in %sjp", exit, inPrefix)
	case !d.Bool("ask-where", askWhereElse(d)):
		return fmt.Errorf("%q needs ask-where: nobody knows else where a server comes out", exit)
	}
	return nil
}

// ofCountry is how many exits have clients at once for a lane by country: the nearest that come out there, as they were
// last, and at least one, while there is one, of which it is not known.
const ofCountry = 4

// thoseLocked is the exits that a lane is set to, with those of a country in its place.
func (l *liveClient) thoseLocked(set laneExits) (exits []string) {
	add := func(more ...string) {
		for _, exit := range more {
			if !slices.Contains(exits, exit) {
				exits = append(exits, exit)
			}
		}
	}
	for _, exit := range set {
		cc := inCountry(exit)
		if cc == "" {
			add(exit)
			continue
		}
		var there, unknown []string
		far := map[string]int64{}
		all, _ := l.all()
		for _, exit := range all {
			if k := l.foundLocked(exit); k == nil {
				unknown = append(unknown, exit)
			} else if k.Out == cc {
				there, far[exit] = append(there, exit), k.Far
			}
		}
		slices.SortStableFunc(there, func(a, b string) int { return cmp.Compare(far[a], far[b]) })
		slices.SortStableFunc(unknown, func(a, b string) int { return l.silent[a].Compare(l.silent[b]) }) // who did not answer has another go before it
		there = there[:min(len(there), ofCountry-min(len(unknown), 1))]
		add(there...)
		add(unknown[:min(len(unknown), ofCountry-len(there))]...)
	}
	return exits
}

// amongLocked is what a lane that is set is to go by, and what the lanes that hold its spares are, in lanes; and
// l.among is as it is for it.
func (l *liveClient) amongLocked(lane string, lanes map[string]string) {
	set := l.set[lane]
	delete(l.among, lane)
	if lanes[lane] = set[0]; len(set) == 1 && inCountry(set[0]) == "" {
		return
	}
	exits := l.thoseLocked(set)
	if l.among[lane] = exits; slices.Contains(exits, l.want[lane]) && l.fitsLocked(lane, l.want[lane]) {
		lanes[lane] = l.want[lane]
	}
	for _, exit := range exits {
		lanes[spare(lane, exit)] = exit
	}
}

// setIn has a lane go by those that come out in a country (inPrefix), from now on.
func (l *liveClient) setIn(lane, country string) error {
	l.mu.Lock()
	if l.set[lane] == nil || !l.asks {
		defer l.mu.Unlock()
		if !l.asks {
			return errUnknownTarget
		}
		return errUnknownLane
	}
	delete(l.by, lane)
	if l.set[lane] = (laneExits{country}); !l.choosing {
		l.choosing = true
		go l.arbiter()
	}
	l.mu.Unlock()
	l.choose()
	return nil
}

// renewLocked has a lane by country go by those that are known to come out there by now, and by none until one is.
// another is whether it is so otherwise than it was.
func (l *liveClient) renewLocked(lane string) (another bool) {
	was, lanes := l.among[lane], map[string]string{}
	l.amongLocked(lane, lanes)
	if r := l.at[lane]; r != nil && !l.fitsLocked(lane, r.name) {
		delete(l.at, lane)
		l.releaseLocked(r)
		another = true
	}
	for _, exit := range was {
		if s := spare(lane, exit); lanes[s] == "" {
			delete(l.want, s)
			another = true
		}
	}
	for lane, exit := range lanes {
		if l.want[lane] != exit {
			l.want[lane], another = exit, true
		}
	}
	return another
}

// fitsLocked says whether a lane may go by an exit: by one that it is set to, or that comes out in a country that it is.
func (l *liveClient) fitsLocked(lane, exit string) bool {
	return slices.ContainsFunc(l.set[lane], func(e string) bool {
		cc := inCountry(e)
		if cc == "" {
			return e == exit
		}
		k := l.foundLocked(exit)
		return k != nil && k.Out == cc
	})
}

const spareOf = "\x00"

func spare(lane, exit string) string { return lane + spareOf + exit }
func isSpare(lane string) bool       { return strings.Contains(lane, spareOf) }

// felt is what a way has to be shorter by for a lane to leave another for it: a site that is gone on
// with sees another address then, which is not worth what nobody can tell.
const felt = 10 * time.Millisecond

// pageAsks is how many questions a page asks one after another. A site that is gone on with is weighed by a page, which asks those and has the
// bytes behind the last: it may ask who is there when it sees another address, and keeps its exit for what nobody can tell of all that. (Of one
// question, a megabyte that came 20 ms sooner was enough: 23 sites changed their exit 79 times in eleven hours.)
const pageAsks = 10

// chooseEvery is how often the ways are compared, at most.
var chooseEvery = time.Second

// wayTo is how far an exit is, and what it has to do.
type wayTo struct {
	exit string
	// how long a new connection by it takes to its first byte, from a site as near to where it comes out as any; none: it is not known yet
	rtt, varies time.Duration
	least       time.Duration // the same at the best of the last seconds
	cut         bool          // the network cuts each flow there after a few datagrams (relay.FlowsCut)
	carries     float64       // bytes a second that its line does, as its server has found
	busy        float64       // and that this machine has go there now;
	before      float64       // of that what goes before what is to go there,
	takes, at   float64       // and what it shares with, and how many connections those are, as if all took alike
}

// through is how long until one more that brings size bytes is through there.
func (w wayTo) through(size float64) time.Duration {
	if size == 0 {
		return w.rtt
	}
	room := max(w.carries-w.before, w.carries/16) // as the streams have it (stream.Conn.OpenLast)
	return w.rtt + time.Duration(size/max(room-w.takes, room/(1+w.at))*float64(time.Second))
}

// idle is how far it is without the queue that this machine makes there, which is of all on the line in as far as that fills it.
func (w wayTo) idle() time.Duration {
	return w.rtt - time.Duration(float64(w.rtt-w.least)*min(w.busy/w.carries, 1))
}

// wayOf is that of the exit r runs for. answers is false while nothing gets through to it.
func (r *liveRun) wayOf() (w wayTo, answers bool) {
	w.exit = r.name
	p, ok := r.t.(interface{ Paths() []link.PathStat })
	if !ok {
		w.rtt = r.t.Stats().LastRTT
		return w, true
	}
	for _, x := range p.Paths() {
		if x.Dead {
			continue
		}
		rtt := cmp.Or(x.SRTT, x.MinRTT)
		if answers = true; rtt > 0 && (w.rtt == 0 || rtt < w.rtt) {
			w.rtt, w.varies, w.least = rtt, x.RTTVar, min(rtt, cmp.Or(x.MinRTT, rtt))
		}
	}
	if f := r.isAt(); f != nil && w.rtt > 0 {
		behind := 2 * f.behind() // to connect to the site, and to ask it
		w.rtt, w.least = w.rtt+behind, w.least+behind
	}
	if c, ok := r.t.(interface{ Carries() float64 }); ok {
		w.carries = c.Carries()
	}
	if f, ok := r.t.(interface{ FlowsCut() bool }); ok && answers {
		w.cut = f.FlowsCut()
	}
	return w, answers
}

// nearest is the exit by which what brings size bytes goes, which goes by now's: of those that answer the one by which it is through
// first, but for one that is so by no more than worth, what either varies by, or a third of the time that the bytes take. One whose flows
// are cut is farther than any.
func nearest(now string, of []wayTo, size float64, worth time.Duration) string {
	at := slices.IndexFunc(of, func(w wayTo) bool { return w.exit == now })
	best := -1
	for i, w := range of {
		if w.rtt > 0 && (best < 0 || w.cut == of[best].cut && w.through(size) < of[best].through(size) || !w.cut && of[best].cut) {
			best = i
		}
	}
	switch {
	case at < 0 && best < 0 && len(of) > 0:
		return of[0].exit
	case best < 0, at >= 0 && (of[best].cut || !of[at].cut) && (of[at].rtt == 0 ||
		of[at].through(size)-of[best].through(size) <= max(worth, of[at].varies+of[best].varies, (of[at].through(size)-of[at].rtt)/3)):
		return now
	}
	return of[best].exit
}

// choose has each lane that is set to several exits go by the nearest.
func (l *liveClient) choose() {
	l.mu.Lock()
	another := false
	for lane, set := range l.set {
		if slices.ContainsFunc(set, func(e string) bool { return inCountry(e) != "" }) {
			another = l.renewLocked(lane) || another // it may be known by now where one more is
		}
	}
	if another {
		l.reconcileLocked()
	}
	runs := map[string][]*liveRun{}
	for lane, exits := range l.among {
		for _, exit := range exits {
			if r := l.at[spare(lane, exit)]; r != nil && l.fitsLocked(lane, exit) {
				runs[lane] = append(runs[lane], r)
			}
		}
	}
	l.mu.Unlock()
	ways := map[string][]wayTo{}
	for lane, rs := range runs { // outside the lock: these ask the clients
		for _, r := range rs {
			if w, answers := r.wayOf(); answers {
				ways[lane] = append(ways[lane], w)
			}
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	moved := false
	for lane, exits := range l.among {
		now := l.want[lane]
		if l.at[lane] == nil {
			now = "" // it is set to one that has not answered yet
		}
		if exit := nearest(now, ways[lane], 0, felt); slices.Contains(exits, exit) && l.fitsLocked(lane, exit) && l.want[lane] != exit { // somebody may have chosen meanwhile
			l.want[lane], moved = exit, true
		}
	}
	if moved {
		l.reconcileLocked()
	}
}

const (
	siteStays  = time.Hour   // so long after it was last gone to a site still has its exit
	siteRests  = time.Minute // and so long, at the most, one of which much comes has it whatever else goes there
	lineStands = time.Hour   // so long after a line was last half full it is known what it carries
	sitesKept  = 4096
	unmeasured = 12.5e6  // bytes a second: what a line is taken to carry while no server has said that of any
	unseen     = 1 << 20 // bytes: what a connection is taken to bring before any has shown it
)

// lineSeen is what this end has seen of an exit's line.
type lineSeen struct {
	full time.Time // when it was last half full, or first looked at
	at   time.Time // when it was last looked at,
	came uint64    // and how much had come by it then
	most float64   // the most that did from one look to the next, in bytes a second: it carries that at the least. Its server says nothing until it was full
}

const lineLook = 100 * time.Millisecond // from one look to the next at the least

// look takes how much has come by the line, in bytes.
func (s *lineSeen) look(came uint64, now time.Time) {
	if d := now.Sub(s.at); d >= lineLook {
		if came > s.came { // it is less where the session is another
			s.most = max(s.most, float64(came-s.came)/d.Seconds())
		}
		s.at, s.came = now, came
	}
}

// siteKnown is what the scoreboard has of a site on a lane that is dealt out.
type siteKnown struct {
	exit    string // by which it went last, and when that was
	used    time.Time
	weighed time.Time     // when that was last chosen for it, or found to be the best still,
	rests   time.Duration // and for how long it stands
	last    [5]float64    // how much its last connections have brought, in bytes, of n
	n       int
}

// coming is how many connections have been dealt to an exit that do not show in what goes there yet, those that go last by themselves.
type coming struct {
	n, last float64
	at      time.Time
}

func (c coming) by(now time.Time) coming {
	left := flows.Left(now.Sub(c.at))
	return coming{c.n * left, c.last * left, now}
}

// deal is the lane that k goes by, which begins now and is for name, if that is known: the lane itself if that goes as one, and if it
// is dealt out the spare that holds the exit by which it is through first. How much is to come is known by what came of the site
// before. A site keeps its exit, for it may know its visitor by the address. The queue that this machine makes there is no reason to
// leave it. What else goes there is. If much comes of it that is looked at again after a second, by when more is known of the lines,
// and then after twice as long each time.
func (l *liveClient) deal(lane string, k flowKey, name string) string {
	l.mu.Lock()
	by, brings, lasts, runs := l.by[lane], cmp.Or(l.typical[lane], unseen), l.last, []*liveRun(nil)
	if by != "" {
		for _, exit := range l.among[lane] {
			if r := l.at[spare(lane, exit)]; r != nil && l.fitsLocked(lane, exit) {
				runs = append(runs, r)
			}
		}
	}
	l.mu.Unlock()
	if len(runs) < 2 {
		return lane
	}
	to := names.Site(name)
	if to == "" && l.view != nil {
		_, to = l.view.name(k.Dst.Addr())
	}
	to = cmp.Or(to, k.Dst.Addr().Unmap().String())
	of, most := l.board(runs, lane, to, brings, by == bySite, lasts)
	if len(of) == 0 {
		return lane
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	s := l.siteLocked(lane, to, now)
	if n := min(s.n, len(s.last)); n > 0 {
		last := s.last
		slices.Sort(last[:n])
		brings = last[(n-1)/2]
	} else if by == byConnection {
		brings = max(brings, of[0].carries) // a second of the line: it is for what brings much that a lane is dealt out so
	}
	brings = max(brings, most)
	was, at := s.exit, slices.IndexFunc(of, func(w wayTo) bool { return w.exit == s.exit })
	if by == byConnection || now.Sub(s.used) > siteStays || at < 0 {
		was = ""
	}
	exit, much := was, was == "" || brings/of[at].carries >= felt.Seconds()
	if was == "" {
		s.weighed, s.rests = time.Time{}, time.Second/2
	}
	if !much || now.Sub(s.weighed) >= s.rests || of[at].cut {
		for i := range of {
			w, c := &of[i], l.coming[of[i].exit].by(now)
			if was != "" {
				w.rtt, w.varies = pageAsks*w.idle(), pageAsks*w.varies
			}
			if lasts[lane] {
				c.n += c.last
			}
			w.takes += c.n * w.carries / (1 + w.at)
			w.at += c.n
		}
		if exit = nearest(was, of, brings, pageAsks*felt); much {
			s.weighed, s.rests = now, min(2*s.rests, siteRests)
		}
	}
	s.exit, s.used = exit, now
	if i := slices.IndexFunc(of, func(w wayTo) bool { return w.exit == exit }); i >= 0 {
		c, n := l.coming[exit].by(now), min(brings/of[i].carries, 1)
		if lasts[lane] {
			c.last += n
		} else {
			c.n += n
		}
		l.coming[exit] = c
	}
	if l.at[spare(lane, exit)] == nil {
		return lane
	}
	return spare(lane, exit)
}

// board is the ways to the exits that rs run for, with what goes by each now, as it is to what goes by a lane: what goes last is not
// in its way, unless it does so itself, and then all else goes before it; and of a site that goes as one the rest goes with it. And it
// is the most that a connection to a site of the lane has brought which is under way, if that is more than they bring on the whole.
func (l *liveClient) board(rs []*liveRun, lane, to string, brings float64, asOne bool, last map[string]bool) (of []wayTo, most float64) {
	var came []uint64
	for _, r := range rs {
		if w, answers := r.wayOf(); answers {
			of, came = append(of, w), append(came, r.t.Stats().BytesDown)
		}
	}
	squares, wide, now := make([]float64, len(of)), 0.0, time.Now()
	if l.view != nil {
		l.view.book.Each(func(f *flows.Flow) {
			its := f.Way.Lane == lane && cmp.Or(names.Site(f.Host), f.Dst.Addr().Unmap().String()) == to
			if _, down, _ := f.Amounts(); its && float64(down) > brings {
				most = max(most, float64(down))
			}
			if i := slices.IndexFunc(of, func(w wayTo) bool { return w.exit == f.Way.Exit }); i >= 0 {
				r := f.Rate(now)
				if of[i].busy += r; its && asOne {
					return
				} else if last[lane] == last[f.Way.Lane] {
					of[i].takes, squares[i] = of[i].takes+r, squares[i]+r*r
				} else if last[lane] {
					of[i].before += r
				}
			}
		})
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, w := range of {
		s := l.lines[w.exit]
		if s == nil {
			s = &lineSeen{full: now}
			l.lines[w.exit] = s
		}
		if s.look(came[i], now); w.busy*2 >= w.carries {
			s.full = now
		} else if now.Sub(s.full) > lineStands {
			of[i].carries = 0
		}
		wide = max(wide, w.carries)
	}
	for i := range of {
		w := &of[i]
		if w.carries == 0 { // it is to be tried, and then it is known
			w.carries = max(cmp.Or(2*wide, unmeasured), l.lines[w.exit].most)
		}
		w.carries = max(w.carries, w.busy)
		if w.takes > 0 {
			w.at = w.takes * w.takes / squares[i]
		}
	}
	return of, most
}

// siteLocked is what is known of a site on a lane.
func (l *liveClient) siteLocked(lane, to string, now time.Time) *siteKnown {
	at := lane + spareOf + to
	if s := l.sites[at]; s != nil {
		return s
	}
	if len(l.sites) >= sitesKept {
		if maps.DeleteFunc(l.sites, func(_ string, s *siteKnown) bool { return now.Sub(s.used) > siteStays }); len(l.sites) >= sitesKept {
			clear(l.sites)
		}
	}
	l.sites[at] = &siteKnown{}
	return l.sites[at]
}

// brought takes a connection that is over for what it says of its site.
func (l *liveClient) brought(f *flows.Flow) {
	_, down, _ := f.Amounts()
	host, w := f.To()
	l.mu.Lock()
	defer l.mu.Unlock()
	lane := w.Lane
	if l.by[lane] == "" || down == 0 {
		return
	}
	brings := cmp.Or(l.typical[lane], unseen)
	l.typical[lane] = brings + (float64(down)-brings)/32
	now := time.Now()
	s := l.siteLocked(lane, cmp.Or(names.Site(host), f.Dst.Addr().Unmap().String()), now)
	s.last[s.n%len(s.last)], s.used = float64(down), now
	s.n++
}

// exitsFar is the scoreboard of the exits: how far those are that answer, by the lanes that they have and by their names
// in small letters; and until when one is waited for that has had no time to answer.
type exitsFar struct {
	at    map[string]wayTo
	until map[string]time.Time
}

// firstAnswer is how long an exit has to answer for the first time before it is taken not to.
const firstAnswer = 5 * time.Second

// of is how far that is which has a way, and whether it answers, if that is known (approute.Lines.Exits).
func (e *exitsFar) of(way string) (rtt time.Duration, up, known bool) {
	if e == nil {
		return 0, false, false // there is none yet
	}
	if way == approute.Proxy {
		way = defaultLane
	}
	to, up := e.at[way]
	return to.rtt, up, up || !time.Now().Before(e.until[way])
}

// first is until when the first of those is waited for that are; zero: none is.
func (e *exitsFar) first() (until time.Time) {
	for _, t := range e.until {
		if time.Now().Before(t) && (until.IsZero() || t.Before(until)) {
			until = t
		}
	}
	return until
}

func (l *liveClient) far() *exitsFar {
	l.mu.Lock()
	at := maps.Clone(l.at)
	far, lanes := &exitsFar{map[string]wayTo{}, map[string]time.Time{}}, map[string]wayTo{}
	for lane, exit := range l.want {
		if st := l.starting[exit]; at[lane] == nil && st != nil && st.err == nil {
			until := st.since.Add(l.first)
			far.until[lane], far.until[strings.ToLower(exit)] = until, until
		}
	}
	l.mu.Unlock()
	for lane, r := range at {
		if to, answers := r.wayOf(); answers {
			lanes[lane], far.at[strings.ToLower(r.name)] = to, to
		}
	}
	maps.Copy(far.at, lanes) // a lane's name has the first say
	return far
}

// weigh tells the rules how far the exits are, if any goes by that, and says until when one is waited for.
func (l *liveClient) weigh() (until time.Time) {
	routing := l.routing.Load()
	if routing == nil || !routing.weighs || routing.apps == nil {
		return until
	}
	far := l.far()
	routing.apps.exitsAre(far)
	return far.first()
}

// arbiter chooses again as the ways change, while there is anything to choose.
func (l *liveClient) arbiter() {
	every := chooseEvery
	for l.ctx.Err() == nil {
		next := sessionNews.Next()
		l.choose()
		pause, late := every, (<-chan time.Time)(nil)
		if until := l.weigh(); !until.IsZero() {
			pause, late = 50*time.Millisecond, time.After(time.Until(until)) // something may wait for that
		}
		l.mu.Lock()
		if routing := l.routing.Load(); len(l.among) == 0 && (routing == nil || !routing.weighs) {
			l.choosing = false
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		select {
		case <-l.ctx.Done():
			return
		case <-time.After(pause):
		}
		select {
		case <-l.ctx.Done():
		case <-next:
		case <-late:
		}
	}
}

// unspareLocked has a lane be set to the one that it goes by, and no more.
func (l *liveClient) unspareLocked(lane string) {
	for _, exit := range l.among[lane] {
		delete(l.want, spare(lane, exit))
	}
	delete(l.among, lane)
	l.reconcileLocked()
}
