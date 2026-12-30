// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"net/netip"
	"testing"
	"time"
)

// Flush must not return while a Save it is flushing is still running:
// shutdown (Android TUN stop, desktop run return) relies on it to leave
// the learned hello/site state on disk, not in a goroutine the process
// exit would abandon.
func TestHellosFlushWaitsForSave(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var saved map[string]bool
	h := &Hellos{Save: func(takes map[string]bool) {
		entered <- struct{}{}
		<-release
		saved = takes
	}}
	h.answered("198.51.100.1:443", true)
	<-entered
	flushed := make(chan struct{})
	go func() { h.Flush(); close(flushed) }()
	select {
	case <-flushed:
		t.Fatal("Flush returned while Save was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-flushed:
	case <-time.After(5 * time.Second):
		t.Fatal("Flush did not return after Save finished")
	}
	if !saved["198.51.100.1:443"] {
		t.Fatalf("saved %v, want the learned server", saved)
	}
	// Nothing pending: Flush returns at once, and a nil Hellos is fine.
	h.Flush()
	var none *Hellos
	none.Flush()
}

func TestSitesFlushWaitsForSave(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var saved SitesKnown
	s := &Sites{Save: func(k SitesKnown) {
		entered <- struct{}{}
		<-release
		saved = k
	}}
	s.keep(netip.MustParseAddrPort("198.51.100.1:443"), []uint16{443, 8443})
	<-entered
	flushed := make(chan struct{})
	go func() { s.Flush(); close(flushed) }()
	select {
	case <-flushed:
		t.Fatal("Flush returned while Save was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-flushed:
	case <-time.After(5 * time.Second):
		t.Fatal("Flush did not return after Save finished")
	}
	if got := saved.Ports["198.51.100.1:443"]; len(got) != 2 || got[1] != 8443 {
		t.Fatalf("saved ports %v, want [443 8443]", got)
	}
	s.Flush()
	var none *Sites
	none.Flush()
}
