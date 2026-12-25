package relay

import (
	"bytes"
	"testing"
	"time"
)

type fakeWire struct{ ch chan []byte }

func (f *fakeWire) Read(p []byte) (int, error) {
	b, ok := <-f.ch
	if !ok {
		return 0, errClosedFake
	}
	return copy(p, b), nil
}
func (f *fakeWire) Write(p []byte) (int, error)     { return len(p), nil }
func (f *fakeWire) Close() error                    { return nil }
func (f *fakeWire) SetReadDeadline(time.Time) error { return nil }

var errClosedFake = &fakeErr{}

type fakeErr struct{}

func (*fakeErr) Error() string { return "closed" }

func TestTryReadOwnedDrainsQueued(t *testing.T) {
	w1 := &fakeWire{ch: make(chan []byte, 64)}
	w2 := &fakeWire{ch: make(chan []byte, 64)}
	m := newMultiWire(w1, nil)
	defer m.Close()
	if _, _, ok := m.tryReadOwned(); ok {
		t.Fatal("tryReadOwned before fan-out should report none")
	}
	m.set(1, w2) // fan out
	for i := 0; i < 10; i++ {
		w1.ch <- []byte{byte(i), 1, 2, 3}
	}
	deadline := time.Now().Add(2 * time.Second)
	got := 0
	for got < 10 && time.Now().Before(deadline) {
		if pkt, release, ok := m.tryReadOwned(); ok {
			if len(pkt) != 4 || !bytes.Equal(pkt[1:], []byte{1, 2, 3}) {
				t.Fatalf("bad packet %v", pkt)
			}
			multiReadPool.Put(release)
			got++
		} else {
			time.Sleep(time.Millisecond)
		}
	}
	if got != 10 {
		t.Fatalf("drained %d/10", got)
	}
	if _, _, ok := m.tryReadOwned(); ok {
		t.Fatal("tryReadOwned on empty queue should report none")
	}
}

func TestReadOwnedHandsOverBuffer(t *testing.T) {
	w1 := &fakeWire{ch: make(chan []byte, 64)}
	w2 := &fakeWire{ch: make(chan []byte, 64)}
	m := newMultiWire(w1, nil)
	defer m.Close()
	m.set(1, w2)
	payload := []byte("owned-datagram-payload")
	w1.ch <- payload
	pkt, release, err := m.readOwned()
	if err != nil {
		t.Fatalf("readOwned err=%v", err)
	}
	if !bytes.Equal(pkt, payload) {
		t.Fatalf("owned buffer %q, want %q", pkt, payload)
	}
	pkt[0] ^= 0xff // in-place decode scribbles; release recycles
	multiReadPool.Put(release)
}

func TestDropPathClosesAndForgets(t *testing.T) {
	w1 := &fakeWire{ch: make(chan []byte, 64)}
	w2 := &fakeWire{ch: make(chan []byte, 64)}
	m := newMultiWire(w1, nil)
	defer m.Close()
	m.set(1, w2)
	if m.paths[1].Load() == nil {
		t.Fatal("path 1 wire not set")
	}
	m.dropPath(1)
	if m.paths[1].Load() != nil {
		t.Fatal("dropPath did not forget path 1")
	}
	m.dropPath(0) // carrying path never dropped
	if m.paths[0].Load() == nil {
		t.Fatal("dropPath(0) dropped the carrying wire")
	}
	m.dropPath(1) // already gone: no panic
}
