// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"cmp"
	"slices"
	"sync/atomic"
	"time"
)

var adsPaused atomic.Int64

// PauseAds has no advert blocked until then, by any rules.
func PauseAds(until time.Time) { adsPaused.Store(until.UnixMilli()) }

// AdsPaused is until when none is, or was.
func AdsPaused() time.Time { return time.UnixMilli(adsPaused.Load()) }

// Adverts is what the lists of adverts have blocked since midnight, or since the start if that was later.
type Adverts struct {
	Since time.Time `json:"since"`
	Total int       `json:"total"`
	Most  []Advert  `json:"most"`
}

// Advert is what one entry of a list has blocked.
type Advert struct {
	Entry string `json:"entry"`
	List  string `json:"list"`
	Name  string `json:"name"` // the last that was asked for
	Count int    `json:"count"`
}

const (
	advertsKept  = 4096
	advertsShown = 50
)

// Advert counts that a connection to name was blocked, if it was for a list of adverts.
func (d *Desk) Advert(name string) {
	_, rule := d.rules.Load().Match(name)
	d.advert(name, rule)
}

func (d *Desk) advert(name string, rule *Rule) {
	if rule == nil || rule.Ad == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.todayLocked()
	d.ads.Total++
	a := d.adsBy[rule.Ad]
	if a == nil {
		if len(d.adsBy) >= advertsKept {
			return
		}
		a = &Advert{Entry: rule.Ad}
		d.adsBy[rule.Ad] = a
	}
	a.List, a.Name, a.Count = rule.AdList, name, a.Count+1
}

// todayLocked begins to count anew with each day.
func (d *Desk) todayLocked() {
	y, m, day := d.opt().Now().Local().Date()
	if midnight := time.Date(y, m, day, 0, 0, 0, 0, time.Local); d.ads.Since.Before(midnight) {
		d.ads, d.adsBy = Adverts{Since: midnight}, map[string]*Advert{}
	}
}

// Adverts are those counted, the most first.
func (d *Desk) Adverts() Adverts {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.todayLocked()
	out := d.ads
	out.Most = make([]Advert, 0, len(d.adsBy))
	for _, a := range d.adsBy {
		out.Most = append(out.Most, *a)
	}
	slices.SortFunc(out.Most, func(a, b Advert) int { return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Entry, b.Entry)) })
	out.Most = out.Most[:min(len(out.Most), advertsShown)]
	return out
}

// AdLists are the lists of adverts that the rules go by.
func (d *Desk) AdLists() []*Ads { return d.rules.Load().Ads }
