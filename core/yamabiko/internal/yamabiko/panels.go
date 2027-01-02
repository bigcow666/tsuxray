// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build darwin || linux

package yamabiko

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
)

// A service goes with its panel. Who is done with an application puts it into the trash, and thinks of no service: that ran on, started with the
// system, and had the network in its hands with nothing to show it.
//
// A panel says where it is whenever it is opened (POST /panel), and there it is watched. One that is moved is followed, and where one is replaced,
// as by an update, there is another soon. When there has been none for a while the service is taken away.
type panels struct {
	file string                                 // has those that there are, a line each, or noPanel
	wait time.Duration                          // for another to come
	look time.Duration                          // between two looks at a place that may not be watched
	eye  func(at string) (to string, err error) // movedFrom
	at   map[string]bool                        // where they are, and whether there is an eye on it
	said chan string
	left chan move
}

// move is what became of one: where it is now, or "" if that is nowhere, or in the trash.
type move struct {
	from, to string
	err      error // it is not known
}

// noPanel is what the file says while the last one has gone and the service has not. (One with nothing in it, as a power cut leaves, says nothing.)
const noPanel = "none"

var panelsFile = filepath.Join(serviceData, "panels")

func newPanels(file string) *panels {
	return &panels{file: file, wait: 10 * time.Second, look: time.Minute, eye: movedFrom, at: map[string]bool{}, said: make(chan string), left: make(chan move)}
}

// gone waits until there is no panel left, and says so, or for the end of ctx. Where none has ever said where it is, as with a service that was made
// without one, there is nothing to wait for.
func (p *panels) gone(ctx context.Context) bool {
	var settled <-chan time.Time
	was, _ := os.ReadFile(p.file)
	for at := range strings.SplitSeq(string(was), "\n") {
		switch at {
		case "":
		case noPanel: // the system went down in between
			settled = time.After(p.wait)
		default:
			p.watch(ctx, at)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case at := <-p.said:
			p.watch(ctx, original(at))
		case m := <-p.left:
			if p.at[m.from] = false; m.err != nil {
				if !errors.Is(m.err, fs.ErrNotExist) {
					log.Printf("yamabiko: the panel at %s is not watched: %v", m.from, m.err)
				}
				continue
			}
			if m.to != "" {
				p.watch(ctx, m.to)
			}
			settled = time.After(p.wait)
		case <-settled:
			settled = nil
			maps.DeleteFunc(p.at, func(at string, _ bool) bool { return missing(at) })
			if len(p.at) == 0 {
				return true
			}
			for at := range p.at {
				p.watch(ctx, at)
			}
		}
		p.save()
	}
}

// watch has an eye on a place, if there is none on it yet.
func (p *panels) watch(ctx context.Context, at string) {
	if p.at[at] {
		return
	}
	p.at[at] = true
	go func() {
		to, err := p.eye(at)
		for errors.Is(err, fs.ErrPermission) { // a Mac lets no service watch the downloads, say, and may let it ask whether one is there
			if time.Sleep(p.look); missing(at) {
				if to, err = "/Applications/"+filepath.Base(at), nil; missing(to) { // where it would have been put
					to = ""
				}
			}
		}
		select {
		case p.left <- move{at, to, err}:
		case <-ctx.Done():
		}
	}()
}

func (p *panels) save() {
	there := slices.DeleteFunc(slices.Sorted(maps.Keys(p.at)), missing)
	if len(there) == 0 {
		there = []string{noPanel}
	}
	if err := conf.Replace(p.file, []byte(strings.Join(there, "\n")), 0o600); err != nil {
		log.Printf("yamabiko: %v", err)
	}
}

func missing(at string) bool {
	_, err := os.Lstat(at)
	return errors.Is(err, fs.ErrNotExist)
}

// inTrash says whether a path leads into the trash, of a Mac (.Trash, .Trashes) or of a Linux desktop (Trash, .Trash-1000).
func inTrash(path string) bool {
	return slices.ContainsFunc(strings.Split(path, "/"), func(in string) bool { return in == "Trash" || strings.HasPrefix(in, ".Trash") })
}
