// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AFK-in-RL/tsubasa/relay"
)

// Cold state (3869): a first run with no learned hello/site files
// beside the config starts clean, what it learns is written, and a
// warm run (process killed, files kept) knows it without relearning.
// Clearing the files is cold again. This is the local simulation of
// the next-day state; it does not measure first-packet time.
func TestColdHelloSiteStateFirstVsWarm(t *testing.T) {
	dir := t.TempDir()
	servers := filepath.Join(dir, "servers")
	sitesPath := filepath.Join(dir, "sites")

	// Cold: nothing learned yet, Take falls back to the link's word.
	var cold relay.Hellos
	keepHellos(&cold, servers)
	if cold.Take("198.51.100.1:443", true) != true || cold.Take("198.51.100.1:443", false) != false {
		t.Fatal("cold hellos should defer to the link")
	}
	var coldSites relay.Sites
	keepSites(&coldSites, sitesPath) // no file: must not fail

	// Learn and persist, as a run would through the Save callbacks.
	cold.Save(map[string]bool{"198.51.100.1:443": false, "198.51.100.2:443": true})
	if _, err := os.Stat(servers); err != nil {
		t.Fatalf("servers file not written: %v", err)
	}

	// Warm: a fresh process state over the same files knows both.
	var warm relay.Hellos
	keepHellos(&warm, servers)
	if warm.Take("198.51.100.1:443", true) != false {
		t.Fatal("warm hellos lost the learned refusal")
	}
	if warm.Take("198.51.100.2:443", false) != true {
		t.Fatal("warm hellos lost the learned acceptance")
	}

	// Cleared (reinstall): cold again.
	if err := os.Remove(servers); err != nil {
		t.Fatal(err)
	}
	var again relay.Hellos
	keepHellos(&again, servers)
	if again.Take("198.51.100.1:443", true) != true {
		t.Fatal("cleared state should be cold again")
	}
}
