// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/AFK-in-RL/tsubasa/relay"
)

// hellos is which servers take a browser's hello, for all the clients and checks of this process.
var hellos relay.Hellos

// sites is what is known of the names those ask for, and of the servers' ports, likewise.
var sites relay.Sites

// keepSites is keepHellos of that.
func keepSites(s *relay.Sites, path string) {
	var k relay.SitesKnown
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &k) == nil {
		s.Know(k)
	}
	s.Save = func(k relay.SitesKnown) {
		b, err := json.Marshal(k)
		if err == nil {
			err = writePrivate(path, b)
		}
		if err != nil {
			log.Printf("yamabiko: which sites' names are cut off is not kept for the next start: %v", err)
		}
	}
}

// keepHellos has h know what the last run did, from the file at path, and leave it to the next: a server a line, those that
// do not take one behind a "!".
func keepHellos(h *relay.Hellos, path string) {
	if b, err := os.ReadFile(path); err == nil {
		takes := map[string]bool{}
		for _, s := range strings.Fields(string(b)) {
			server, not := strings.CutPrefix(s, "!")
			takes[server] = !not
		}
		h.Know(takes)
	}
	h.Save = func(takes map[string]bool) {
		var lines []string
		for _, server := range slices.Sorted(maps.Keys(takes)) {
			if !takes[server] {
				server = "!" + server
			}
			lines = append(lines, server+"\n")
		}
		if err := writePrivate(path, []byte(strings.Join(lines, ""))); err != nil {
			log.Printf("yamabiko: which servers take a browser's hello is not kept for the next start: %v", err)
		}
	}
}

var helloState struct {
	sync.Mutex
	kept bool
}

// keepAndroidHelloState persists hellos/sites beside the app config
// file, once per process: re-calling keep* on in-process restarts
// would roll memory back to file state and race Save reassignment.
func keepAndroidHelloState() bool {
	p := androidConfigPath.Load()
	if p == nil || *p == "" {
		return false
	}
	helloState.Lock()
	defer helloState.Unlock()
	if !helloState.kept {
		dir := filepath.Dir(*p)
		keepHellos(&hellos, filepath.Join(dir, "servers"))
		keepSites(&sites, filepath.Join(dir, "sites"))
		helloState.kept = true
	}
	return true
}

// flushHelloState waits for the asynchronous hello/site saves to land
// (each writePrivate is fsynced and atomic). Callers stopping a run --
// Android TUN return, desktop run return -- defer it so the last thing
// learned is on disk for the next start, not abandoned with the process.
func flushHelloState() {
	hellos.Flush()
	sites.Flush()
}
