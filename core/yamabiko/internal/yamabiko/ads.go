// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// adLevels are the lists of each level of [ads].
var adLevels = map[string][]string{
	adsOff:     nil,
	"standard": {hagezi + "light-onlydomains.txt", adsAsking},
	"ultra": {
		hagezi + "pro-onlydomains.txt",
		"https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt",
		"https://raw.githubusercontent.com/privacy-protection-tools/anti-AD/master/anti-ad-domains.txt",
		adsAsking,
	},
}

const (
	adsOff = "off"
	hagezi = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/wildcard/"
	// adsAsking has the names of a company that asks readers, for many sites, to turn the blocking off.
	adsAsking = "https://raw.githubusercontent.com/easylist/easylist/master/easyprivacy/easyprivacy_trackingservers_admiral.txt"
)

//go:embed ads.txt
var adsOwn string

// adLists are the lists that d wants, none if no adverts are to be blocked.
func adLists(d *conf.Doc) ([]string, error) {
	level := d.Str("ads.level", adsOff)
	lists, ok := adLevels[level]
	if !ok {
		return nil, fmt.Errorf("ads.level is off, standard or ultra, not %q", level)
	}
	for _, list := range d.Strs("ads.lists") {
		if strings.Contains(list, "://") && !strings.HasPrefix(list, "https://") {
			return nil, fmt.Errorf("ads.lists: %s is neither an https address nor a file", list)
		}
	}
	if level == adsOff {
		return nil, nil
	}
	return append(slices.Clone(lists), d.Strs("ads.lists")...), nil
}

// adsKept is the compiled copy of a list in dir, "" for none, and since when it is up to date. Its name has a sum of what is in it:
// what is mapped cannot be written over everywhere.
func adsKept(dir, list string) (path string, at time.Time) {
	all, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("ads-%08x-????????", crc32.ChecksumIEEE([]byte(list)))))
	for _, p := range all {
		if fi, err := os.Stat(p); err == nil && fi.ModTime().After(at) {
			path, at = p, fi.ModTime()
		}
	}
	return path, at
}

func fetchedDir(cfgPath string) string { return filepath.Join(filepath.Dir(cfgPath), "fetched") }

// readAds has r know the adverts, by the lists that have come. Without files it only says what is wrong with d.
func readAds(d *conf.Doc, cfgPath string, files bool, r *names.Rules) error {
	lists, err := adLists(d)
	if len(lists) == 0 || !files {
		return err
	}
	own, err := names.AdsIn("yamabiko", strings.NewReader(adsOwn))
	if err != nil {
		return err
	}
	r.Ads, r.Allow = []*names.Ads{own}, map[string]bool{}
	for _, list := range lists {
		if path, _ := adsKept(fetchedDir(cfgPath), list); path != "" {
			if a, err := names.OpenAds(list, path); err == nil {
				r.Ads = append(r.Ads, a)
			}
		}
	}
	for _, name := range d.Strs("ads.allow") {
		r.Allow[strings.Trim(strings.ToLower(strings.TrimSpace(name)), "*.")] = true
	}
	return nil
}

// ads has each list of [ads] compiled again where its copy is older than every, or than the file that it is.
func (k *listKeeper) ads(ctx context.Context, d *conf.Doc, every time.Duration, inUse map[string]bool) (changed, failed bool) {
	lists, _ := adLists(d) // validated
	for _, list := range lists {
		path, at := adsKept(fetchedDir(k.cfgPath), list)
		old := every > 0 && time.Since(at) >= every
		if !strings.HasPrefix(list, "https://") {
			fi, err := os.Stat(filepath.Join(filepath.Dir(k.cfgPath), list))
			old = err != nil || fi.ModTime().After(at)
		}
		if path == "" || old {
			now, err := k.compile(ctx, list)
			note := ""
			if err != nil {
				failed, note = true, err.Error()
			} else {
				changed, path = changed || now != path, now
			}
			adsProblems.Store(list, note)
			if note != k.said[list] && note != "" {
				log.Printf("yamabiko: ads: %s is not fetched (%s); its last copy is used, if there is one", list, note)
			}
			k.said[list] = note
		}
		inUse[filepath.Base(path)] = true
	}
	return changed, failed
}

// adsProblems is why a list has not come, by what it is called.
var adsProblems sync.Map

// adsReport is what the control interface says of adverts: the level, until when none is blocked, what was today, and the lists.
func adsReport(d *conf.Doc, cfgPath string, desk *names.Desk) map[string]any {
	type list struct {
		List    string `json:"list"`
		Names   int    `json:"names"`
		At      int64  `json:"at_ms"` // since when it is up to date; 0: it has not come yet
		Problem string `json:"problem,omitempty"`
	}
	lists := []list{}
	said, _ := adLists(d)
	for _, l := range said {
		one := list{List: l}
		for _, a := range desk.AdLists() {
			if a.List == l {
				one.Names = a.Len()
			}
		}
		if path, at := adsKept(fetchedDir(cfgPath), l); path != "" {
			one.At = at.UnixMilli()
		}
		if why, ok := adsProblems.Load(l); ok {
			one.Problem = why.(string)
		}
		lists = append(lists, one)
	}
	today, until := desk.Adverts(), int64(0)
	if t := names.AdsPaused(); t.After(time.Now()) {
		until = t.UnixMilli()
	}
	return map[string]any{"level": d.Str("ads.level", adsOff), "paused_ms": until, "from_ms": today.Since.UnixMilli(), "total": today.Total, "most": today.Most, "lists": lists}
}

// compile reads list as it comes, and keeps nothing of its text.
func (k *listKeeper) compile(ctx context.Context, list string) (path string, err error) {
	var text io.ReadCloser
	if strings.HasPrefix(list, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, list, nil)
		if err != nil {
			return "", err
		}
		resp, err := k.client.Do(req)
		if err != nil {
			return "", err
		}
		text = http.MaxBytesReader(nil, resp.Body, maxListBody)
		if resp.StatusCode != http.StatusOK {
			text.Close()
			return "", fmt.Errorf("the answer was %s", resp.Status)
		}
	} else if text, err = os.Open(filepath.Join(filepath.Dir(k.cfgPath), list)); err != nil {
		return "", err
	}
	defer text.Close()
	dir := fetchedDir(k.cfgPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".ads-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	sum := crc32.NewIEEE()
	n, err := names.CompileAds(io.MultiWriter(f, sum), text)
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	path = filepath.Join(dir, fmt.Sprintf("ads-%08x-%08x", crc32.ChecksumIEEE([]byte(list)), sum.Sum32()))
	if now := time.Now(); os.Chtimes(path, now, now) == nil {
		return path, nil // as it was
	}
	log.Printf("yamabiko: ads: %d names from %s", n, list)
	return path, os.Rename(f.Name(), path)
}
