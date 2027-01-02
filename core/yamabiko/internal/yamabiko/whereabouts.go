// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/yamabiko/internal/countries"
)

// whereabouts are an exit's.
//
// It is three places: where it is entered, where its machine stands, and where what it sends comes out. Behind a machine at
// the near end of a private line lies that line, which each round trip to a site has to go as well, that of connecting to it too. Of two
// entered at one address, the one 23 ms away had a page's first byte after 103 ms, and the one 47 ms away, at the line's
// other end, after 52.
//
// The way to the machine shows nothing of that. So a page is asked for through the exit that says from where it was: what its
// round trip takes more than the machine's lies behind the machine. The server, of whatever age, need know nothing of it.
type whereabouts struct {
	In       string     `json:"in,omitempty"`   // the country where it is entered, by the address
	Out      string     `json:"out"`            // where it comes out, as sites there see it: the table here has a network where it was registered
	City     string     `json:"city,omitempty"` // the airport near there
	Address  netip.Addr `json:"address"`        // the address that they see
	BehindMS int64      `json:"behind_ms"`      // from the machine to a site near there and back
}

func (w *whereabouts) behind() time.Duration { return time.Duration(w.BehindMS) * time.Millisecond }

// whereKept are those of an exit as they are kept, from run to run too.
type whereKept struct {
	Of  string `json:"of"`     // with whom (whom): another may be called the same
	Far int64  `json:"far_ms"` // how long a new connection by it took then (wayTo)
	whereabouts
}

var (
	wherePage = "https://1.1.1.1/cdn-cgi/trace" // which is answered near every place, but for those in mainland China
	whereTLS  *tls.Config                       // what is trusted there: a test's
	whereWait = 10 * time.Second                // before it is asked again, and twice that before the next time
	whereElse = true                            // whether it is asked where the configuration does not say: not in tests of whole runs
)

const (
	whereTrips = 4 // the shortest of so many round trips counts, after that of connecting
	whereTimes = 3 // how often it is asked where much lies behind a machine, as is so for once with a queue on the way
)

// askWhereElse is whether it is asked where the configuration does not
// say. On Android (the generated config carries android.mode) it is not:
// the probe is a cold tunnel request per exit, competing with the first
// loads, and a single node gains nothing from knowing where it comes out
// (li 2027-01-02). An explicit ask-where always wins, either way.
func askWhereElse(d *conf.Doc) bool {
	return whereElse && !d.Has("android.mode")
}

// asksWhere has it be found out where the exits are, or not (ask-where).
func (l *liveClient) asksWhere(d *conf.Doc) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asks = d.Bool("ask-where", askWhereElse(d))
	for _, r := range l.at {
		l.askLocked(r)
	}
	return nil
}

func (l *liveClient) askLocked(r *liveRun) {
	if l.asks && r != nil && r.where != nil && !r.asked {
		r.asked = true
		go l.findWhere(r)
	}
}

// keepsWhere has it be known what was found out before, from the file at path, and be kept there.
func (l *liveClient) keepsWhere(path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &l.found)
	}
	l.whereFile = path
}

// whom says with whom an exit is, to tell it from another of the name.
func (l *liveClient) whom(exit string) string {
	sum := sha256.Sum256([]byte(l.madeOf(exit).with))
	return hex.EncodeToString(sum[:8])
}

// foundLocked is where an exit is, nil while that is not known.
func (l *liveClient) foundLocked(exit string) *whereKept {
	if k, ok := l.found[exit]; ok && k.Of == l.whom(exit) && l.knows(exit) {
		return &k
	}
	return nil
}

// Where says where the exits are of which it is known.
func (l *liveClient) Where() map[string]whereabouts {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]whereabouts{}
	for exit := range l.found {
		if k := l.foundLocked(exit); k != nil {
			out[exit] = k.whereabouts
		}
	}
	return out
}

// isKnown has an exit be where w says, from now on.
func (l *liveClient) isKnown(r *liveRun, w whereabouts, rtt time.Duration) {
	r.where.Store(&w)
	l.mu.Lock()
	l.found[r.name] = whereKept{l.whom(r.name), (rtt + 2*w.behind()).Milliseconds(), w}
	maps.DeleteFunc(l.found, func(exit string, _ whereKept) bool { return l.foundLocked(exit) == nil })
	b, err := json.Marshal(l.found)
	path := l.whereFile
	l.mu.Unlock()
	if path != "" && err == nil {
		err = writePrivate(path, b)
	}
	if err != nil {
		log.Printf("yamabiko: where the servers come out is not kept for the next start: %v", err)
	}
	sessionNews.Tell()
}

// isAt is where r's exit is, nil while that is not known.
func (r *liveRun) isAt() *whereabouts {
	if r.where == nil {
		return nil
	}
	return r.where.Load()
}

// findWhere asks until it is known where r's exit is.
func (l *liveClient) findWhere(r *liveRun) {
	o, ok := r.t.(streamOpener)
	least := time.Duration(math.MaxInt64)
	for times, wait := 0, whereWait; ok && o.StreamsAvailable() && times < whereTimes; wait = min(2*wait, time.Hour) {
		w, trip, err := askWhere(r.ctx, o)
		if rtt := r.t.Stats().MinRTT; err == nil && rtt > 0 {
			if least = min(least, max(trip-rtt, 0)); w.Out == "CN" {
				least = 0 // the page is far from there
			}
			w.BehindMS = least.Milliseconds()
			if s, ok := r.t.(interface{ Server() netip.Addr }); ok {
				if w.In = countries.Of(s.Server()); s.Server() == w.Address {
					w.In = w.Out
				}
				w.In = strings.ToUpper(w.In)
			}
			l.isKnown(r, w, rtt)
			if times++; least <= felt {
				return
			}
		}
		select {
		case <-r.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// askWhere asks for the page through o. trip is how long one round trip to it takes.
func askWhere(ctx context.Context, o streamOpener) (w whereabouts, trip time.Duration, err error) {
	t := &http.Transport{TLSClientConfig: whereTLS, DialContext: func(_ context.Context, _, addr string) (net.Conn, error) { return o.OpenStream(addr) }}
	defer t.CloseIdleConnections()
	c := http.Client{Transport: t, Timeout: 10 * time.Second}
	for i := range whereTrips + 1 {
		q, err := http.NewRequestWithContext(ctx, http.MethodGet, wherePage, nil)
		if err != nil {
			return w, 0, err
		}
		began := time.Now()
		got, err := c.Do(q)
		if err != nil {
			return w, 0, err
		}
		took := time.Since(began)
		b, err := readLimited(got.Body, 4<<10)
		got.Body.Close()
		if err != nil {
			return w, 0, err
		}
		switch {
		case i == 0: // which had to connect
			for line := range strings.Lines(string(b)) {
				switch k, v, _ := strings.Cut(strings.TrimSpace(line), "="); k {
				case "ip":
					w.Address, _ = netip.ParseAddr(v)
				case "loc":
					w.Out = v
				case "colo":
					w.City = v
				}
			}
			if !w.Address.IsValid() || len(w.Out) != 2 {
				return w, 0, fmt.Errorf("%s says nothing of where it was asked from", wherePage)
			}
		case trip == 0 || took < trip:
			trip = took
		}
	}
	return w, trip, nil
}
