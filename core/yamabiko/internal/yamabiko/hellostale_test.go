// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// B (3887): persisted hello/site state older than the stale limit
// is dropped before it is loaded on Android, so a verdict learned
// on another network or an older server weeks ago cannot block a
// cold connect today. The official mobile client carries no such
// state at all; this keeps the persistence we added from becoming
// a liability. Desktop keepHellos/keepSites are untouched.
func TestStaleHelloStateFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	fresh := filepath.Join(dir, "servers")
	if err := os.WriteFile(fresh, []byte("198.51.100.1:443\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if staleHelloStateFile(fresh, now) {
		t.Fatal("fresh state file called stale")
	}

	old := filepath.Join(dir, "sites")
	if err := os.WriteFile(old, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := now.Add(-helloStateStaleAfter - time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if !staleHelloStateFile(old, now) {
		t.Fatal("state file older than the limit not called stale")
	}

	if staleHelloStateFile(filepath.Join(dir, "missing"), now) {
		t.Fatal("missing state file called stale")
	}
}
