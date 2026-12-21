// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"
)

func cacheRig(t *testing.T) *rig {
	t.Helper()
	return newRigWith(t, false, func(o *Options) { o.ServeStale = time.Hour },
		"suffix,proxy.example,proxy", "suffix,google.com,proxy")
}

// noEvent fails if, after a moment for the desk's queue to run, an event has
// every one of parts.
func noEvent(t *testing.T, w *world, parts ...string) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	if i := w.index(parts...); i >= 0 {
		t.Fatalf("event %q; events %q", w.snapshot()[i], w.snapshot())
	}
}

// An answer the tunnel brought is given again at once while it holds, its TTL
// less the time kept; in its last tenth the question goes on as well, and
// what comes back renews it without reaching the application.
func TestKeptAnswersAreGivenAgainAndRenewed(t *testing.T) {
	r := cacheRig(t)
	q1 := ask(t, 1, "google.com", typeA)
	if !r.desk.RouteOutbound(q1) || !r.desk.RouteInbound(back(t, q1, abroad1)) {
		t.Fatal("the first question and its answer did not go as without a cache")
	}

	r.clock.Add(10 * time.Second)
	if r.desk.RouteOutbound(ask(t, 2, "google.com", typeA)) {
		t.Fatal("a question with an answer kept went on through the tunnel")
	}
	if e := r.world.wait(t, "answer google.com", "id=2 "); !strings.HasSuffix(e, "[203.0.113.1] ttl=50") {
		t.Fatalf("answer from the cache %q", e)
	}

	r.clock.Add(45 * time.Second) // 55 s: in the last tenth of 60
	q3 := ask(t, 3, "google.com", typeA)
	if !r.desk.RouteOutbound(q3) {
		t.Fatal("an answer due for renewal was not renewed")
	}
	if e := r.world.wait(t, "answer google.com", "id=3 "); !strings.HasSuffix(e, "[203.0.113.1] ttl=5") {
		t.Fatalf("answer from the cache %q", e)
	}
	if r.desk.RouteInbound(back(t, q3, abroad2)) {
		t.Fatal("the renewal reached the application, which had its answer")
	}

	r.clock.Add(time.Second)
	if r.desk.RouteOutbound(ask(t, 4, "google.com", typeA)) {
		t.Fatal("a question with a renewed answer went on through the tunnel")
	}
	if e := r.world.wait(t, "answer google.com", "id=4 "); !strings.HasSuffix(e, "[203.0.113.2] ttl=59") {
		t.Fatalf("answer from the renewed cache %q", e)
	}
	if s := r.desk.Snapshot(); s.Cached != 3 || s.Stale != 0 || s.Renewed != 1 {
		t.Fatalf("stats %+v", s)
	}
}

// Run out, an answer is still given at once for an hour, saying it holds 30
// seconds, while one question renews it; past that hour it is not.
func TestStaleAnswersAreGivenWhileRenewed(t *testing.T) {
	r := cacheRig(t)
	q1 := ask(t, 1, "google.com", typeA)
	r.desk.RouteOutbound(q1)
	r.desk.RouteInbound(back(t, q1, abroad1))

	r.clock.Add(60*time.Second + 100*time.Second)
	q2 := ask(t, 2, "google.com", typeA)
	if !r.desk.RouteOutbound(q2) {
		t.Fatal("a stale answer was given without renewing it")
	}
	if e := r.world.wait(t, "answer google.com", "id=2 "); !strings.HasSuffix(e, "[203.0.113.1] ttl=30") {
		t.Fatalf("stale answer %q", e)
	}
	// Asked again before the renewal is back: answered, not asked twice.
	if r.desk.RouteOutbound(ask(t, 3, "google.com", typeA)) {
		t.Fatal("a second renewal went out while the first was")
	}
	r.world.wait(t, "answer google.com", "id=3 ", "ttl=30")
	if r.desk.RouteInbound(back(t, q2, abroad1)) {
		t.Fatal("the renewal reached the application")
	}

	r.clock.Add(60*time.Second + time.Hour) // the renewed answer, past its hour
	if !r.desk.RouteOutbound(ask(t, 4, "google.com", typeA)) {
		t.Fatal("an answer past its hour stopped the question")
	}
	noEvent(t, r.world, "id=4 ")
	if s := r.desk.Snapshot(); s.Stale != 2 || s.Renewed != 1 {
		t.Fatalf("stats %+v", s)
	}
}

// The answer given carries the question as it was asked: a client that
// varies the letter case of its names (DNS 0x20) checks that it does.
func TestAKeptAnswerTakesTheQuestionAsAsked(t *testing.T) {
	r := cacheRig(t)
	q1 := ask(t, 1, "google.com", typeA)
	r.desk.RouteOutbound(q1)
	r.desk.RouteInbound(back(t, q1, abroad1))
	asked := query(t, 7, "GoOgLe.CoM", typeA)
	if r.desk.RouteOutbound(ask(t, 7, "GoOgLe.CoM", typeA)) {
		t.Fatal("not answered from the cache")
	}
	r.world.wait(t, "answer google.com", "id=7 ")
	r.world.mu.Lock()
	got := r.world.raw[len(r.world.raw)-1]
	r.world.mu.Unlock()
	_, q, _ := parseQuery(asked)
	if !bytes.Equal(got[dnsHeader:q.end], asked[dnsHeader:q.end]) {
		t.Fatalf("question %q, asked %q", got[dnsHeader:q.end], asked[dnsHeader:q.end])
	}
}

// What is not kept: an answer with no records, one that says it holds no
// time, and anything once the rules change.
func TestWhatIsNotKept(t *testing.T) {
	r := cacheRig(t)
	for i, ans := range [][]byte{
		back(t, ask(t, 1, "google.com", typeA)),                         // no records
		withTTL(t, back(t, ask(t, 2, "google.com", typeA), abroad1), 0), // holds no time
	} {
		q := ask(t, uint16(10+i), "google.com", typeA)
		r.desk.RouteOutbound(ask(t, uint16(1+i), "google.com", typeA))
		r.desk.RouteInbound(ans)
		if !r.desk.RouteOutbound(q) {
			t.Fatalf("answer %d was kept", i)
		}
		noEvent(t, r.world, "answer google.com", "id="+strconv.Itoa(10+i)+" ")
	}
	q := ask(t, 20, "google.com", typeA)
	r.desk.RouteOutbound(q)
	r.desk.RouteInbound(back(t, q, abroad1))
	if r.desk.RouteOutbound(ask(t, 21, "google.com", typeA)) {
		t.Fatal("a full answer was not kept")
	}
	r.desk.SetRules(rules(t, "", "suffix,google.com,proxy", "suffix,other.example,direct"))
	if !r.desk.RouteOutbound(ask(t, 22, "google.com", typeA)) {
		t.Fatal("an answer kept under the old rules was given under the new")
	}
}

// withTTL sets every record's TTL in the answer pkt carries to ttl.
func withTTL(t *testing.T, pkt []byte, ttl uint32) []byte {
	t.Helper()
	u, _ := parseUDP4(pkt)
	_, q, _, _, _, ok := parseResponse(u.Payload)
	if !ok {
		t.Fatal("not an answer")
	}
	offs, _, ok := keptTTLs(u.Payload, q.end)
	if !ok {
		t.Fatal("no records")
	}
	msg := append([]byte(nil), u.Payload...)
	for _, off := range offs {
		msg[off], msg[off+1], msg[off+2], msg[off+3] = byte(ttl>>24), byte(ttl>>16), byte(ttl>>8), byte(ttl)
	}
	out, ok := buildUDP4(u.Src, u.Dst, msg)
	if !ok {
		t.Fatal("buildUDP4")
	}
	return out
}
