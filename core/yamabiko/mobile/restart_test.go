// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"context"
	"testing"
	"time"
)

// B (3887): closing and reopening at once must not fail with
// "running already". While the old run is still ending (cancelled,
// cleaning up), a new start waits for it to finish and then runs,
// instead of erroring and leaving the reopen to a rebuild cycle.
// A start while a run is genuinely going (not stopping) still
// errors, as before.
func TestLaunchWaitsForStoppingRun(t *testing.T) {
	block := func(ctx context.Context, ready func(string)) error {
		ready("")
		<-ctx.Done()
		time.Sleep(200 * time.Millisecond) // cleanup, as a run ending does
		return nil
	}
	if err := launch(true, "ended", block); err != nil {
		t.Fatalf("first launch: %v", err)
	}
	// Genuinely running, not stopping: still an error.
	if err := launch(true, "ended", block); err == nil {
		StopTun()
		t.Fatal("second launch while running succeeded, want error")
	}
	go StopTun()
	// Give StopTun a moment to mark the run stopping; the launch
	// below must then wait out the cleanup, not fail.
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	if err := launch(true, "ended", block); err != nil {
		t.Fatalf("reopen while old run stopping: %v", err)
	}
	if took := time.Since(start); took < 100*time.Millisecond {
		t.Fatalf("reopen returned in %v, before the old run had ended", took)
	}
	StopTun()
	if TunRunning() {
		t.Fatal("run still going after StopTun")
	}
}
