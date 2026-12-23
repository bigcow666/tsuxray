package relay

import (
	"net"
	"testing"
)

// A changed way out is believed on the second consecutive look at the same
// new address; a look back at the session's own, a third address, or a look
// that could not be taken cancels the candidate; a silent session does not
// wait for confirmation.
func TestWayOutConfirmNeedsTwoLooks(t *testing.T) {
	was := net.IPv4(192, 0, 2, 1)
	now := net.IPv4(192, 0, 2, 2)
	third := net.IPv4(192, 0, 2, 3)
	var w wayOutConfirm
	if w.step(was, was, false) {
		t.Fatal("same way out made a new session")
	}
	if w.step(was, now, false) {
		t.Fatal("one look at a new way out made a new session")
	}
	if !w.step(was, now, false) {
		t.Fatal("two consecutive looks at the new way out made no session")
	}
	if w.step(was, now, false) {
		t.Fatal("a spent confirmation fired again on one look")
	}
	if w.step(was, was, false) || w.step(was, now, false) {
		t.Fatal("candidate survived a look back at the old way out")
	}
	if !w.step(was, now, false) {
		t.Fatal("two looks after the cancel made no session")
	}
	if w.step(was, now, false) || w.step(was, third, false) || w.step(was, now, false) {
		t.Fatal("alternating addresses confirmed")
	}
	if !w.step(was, now, false) {
		t.Fatal("two consecutive looks after alternating made no session")
	}
	if w.step(was, now, false) || w.step(was, nil, false) || w.step(was, now, false) {
		t.Fatal("candidate survived a failed look")
	}
	if !w.step(was, third, true) {
		t.Fatal("silent session waited for way-out confirmation")
	}
	if w.step(was, was, true) {
		t.Fatal("silent session on its own way out remade by the watcher")
	}
}
