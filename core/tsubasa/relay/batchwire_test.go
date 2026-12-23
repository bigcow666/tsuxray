// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"bytes"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/internal/mimic"
)

// udpPair is two connected UDP sockets on loopback.
func udpPair(t *testing.T) (a, b *net.UDPConn) {
	t.Helper()
	port := func() int {
		l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.LocalAddr().(*net.UDPAddr).Port
	}
	pa, pb := port(), port()
	var err error
	a, err = net.DialUDP("udp4",
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: pa},
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: pb})
	if err != nil {
		t.Fatal(err)
	}
	b, err = net.DialUDP("udp4",
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: pb},
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: pa})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(); b.Close() })
	return a, b
}

func sealedPkt(path byte, seq int, size int) []byte {
	p := make([]byte, size)
	p[0] = 0x00
	p[1] = 0x00
	p[2] = 0x00
	p[3] = 0x01 // session id nonzero: a data packet
	p[4] = path
	for i := 12; i < size; i++ {
		p[i] = byte(seq)
	}
	p[11] = byte(seq)
	return p
}

// A batch send and a batch read over loopback deliver the same
// datagrams, in order, as one-at-a-time did; segmented and not.
func TestBatchWireLoopback(t *testing.T) {
	for _, segment := range []bool{false, true} {
		a, b := udpPair(t)
		psk := []byte("pw")
		tx := &shapedWire{c: a, s: mimic.NewDataShaper(psk, true), bs: &batchState{}}
		rx := &shapedWire{c: b, s: mimic.NewDataShaper(psk, false), bs: &batchState{}}
		var pkts [][]byte
		for i := 0; i < 40; i++ {
			size := 64 + i*37
			if i%3 == 0 {
				size = 1200 // full-size: segmented runs when allowed
			}
			pkts = append(pkts, sealedPkt(1, i, size))
		}
		if err := tx.writeBatch(pkts, segment); err != nil {
			t.Fatalf("segment=%v writeBatch: %v", segment, err)
		}
		_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
		var got [][]byte
		for len(got) < len(pkts) {
			var bufs [recvBatchMax][]byte
			var out [recvBatchMax][]byte
			var src [recvBatchMax]int
			bps := make([]*[]byte, recvBatchMax)
			for i := range bufs {
				bps[i] = multiReadPool.Get().(*[]byte)
				bufs[i] = *bps[i]
			}
			n, err := rx.readBatch(bufs[:], out[:], src[:])
			if err != nil {
				t.Fatalf("segment=%v readBatch after %d: %v", segment, len(got), err)
			}
			for i := 0; i < n; i++ {
				got = append(got, append([]byte(nil), out[i]...))
			}
			for _, bp := range bps {
				multiReadPool.Put(bp)
			}
		}
		for i := range pkts {
			if !bytes.Equal(got[i], pkts[i]) {
				t.Fatalf("segment=%v packet %d differs (len %d vs %d)", segment, i, len(got[i]), len(pkts[i]))
			}
		}
	}
}

// multiWire.writeBatch groups by path, keeps order within a path, and
// passes the segment flag through (the loss gate is the caller's:
// PacketLoss < segmentMaxLoss in sendStreamBatch).
type fakeBatchWire struct {
	name    string
	got     [][]byte
	segment []bool
}

func (f *fakeBatchWire) Read(p []byte) (int, error)         { return 0, net.ErrClosed }
func (f *fakeBatchWire) Write(p []byte) (int, error)        { f.got = append(f.got, p); return len(p), nil }
func (f *fakeBatchWire) SetReadDeadline(time.Time) error    { return nil }
func (f *fakeBatchWire) Close() error                       { return nil }
func (f *fakeBatchWire) writeBatch(pkts [][]byte, segment bool) error {
	f.got = append(f.got, pkts...)
	f.segment = append(f.segment, segment)
	return nil
}

func TestMultiWireWriteBatchGrouping(t *testing.T) {
	w0 := &fakeBatchWire{name: "0"}
	w1 := &fakeBatchWire{name: "1"}
	w2 := &fakeBatchWire{name: "2"}
	m := newMultiWire(w0, []wireConn{w1, w2})
	defer m.Close()
	var pkts [][]byte
	for i, path := range []byte{2, 0, 1, 2, 1, 0, 9, 2} { // 9: no wire, path 0
		pkts = append(pkts, sealedPkt(path, i, 64))
	}
	if err := m.writeBatch(pkts, false); err != nil {
		t.Fatal(err)
	}
	want := map[*fakeBatchWire][]int{w0: {1, 5, 6}, w1: {2, 4}, w2: {0, 3, 7}}
	for w, seqs := range want {
		if len(w.got) != len(seqs) {
			t.Fatalf("wire %s got %d packets, want %d", w.name, len(w.got), len(seqs))
		}
		for i, seq := range seqs {
			if int(w.got[i][11]) != seq {
				t.Fatalf("wire %s packet %d is seq %d, want %d", w.name, i, w.got[i][11], seq)
			}
		}
		if len(w.segment) != 1 || w.segment[0] {
			t.Fatalf("wire %s segment flags %v, want [false]", w.name, w.segment)
		}
	}
	if err := m.writeBatch(pkts[:1], true); err != nil {
		t.Fatal(err)
	}
	if !w2.segment[len(w2.segment)-1] {
		t.Fatal("segment=true not passed through")
	}
	fmt.Println("grouping ok")
}
