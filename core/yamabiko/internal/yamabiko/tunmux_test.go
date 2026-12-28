// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

// ownedFakeIO hands over its buffers like the Android TUN.
type ownedFakeIO struct {
	pkts  [][]byte
	owned []*[]byte
}

func (f *ownedFakeIO) ReadPacket() ([]byte, error) { return nil, relay.ErrNoPacket }
func (f *ownedFakeIO) WritePacket([]byte) error    { return nil }
func (f *ownedFakeIO) Close() error                { return nil }
func (f *ownedFakeIO) ReadPacketOwned() (*[]byte, error) {
	if len(f.pkts) == 0 {
		time.Sleep(time.Millisecond)
		return nil, relay.ErrNoPacket
	}
	b := append([]byte(nil), f.pkts[0]...)
	f.pkts = f.pkts[1:]
	bp := &b
	f.owned = append(f.owned, bp)
	return bp, nil
}

// 3856 Part A: with an owned reader the mux queues the very
// buffer it was handed (zero copy), and a SYN does not pay the
// mux sweep.
func TestTunMuxOwnedZeroCopyAndSynSkipsSweep(t *testing.T) {
	syn := tcpPacket(tunSrc, "198.51.100.9", 40000, 443, tcpSYN)
	io := &ownedFakeIO{pkts: [][]byte{syn}}
	m := newTunMux(io)
	m.lastSweep = time.Now().Add(-muxSweepEvery - time.Second)
	port := m.Port()
	m.Activate(port)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	pkt, err := port.ReadPacket()
	if err != nil {
		t.Fatal(err)
	}
	if len(io.owned) != 1 || &pkt[0] != &(*io.owned[0])[0] {
		t.Fatal("mux copied the owned buffer instead of queueing it")
	}
	m.mu.Lock()
	swept := m.lastSweep
	m.mu.Unlock()
	if time.Since(swept) < muxSweepEvery {
		t.Fatal("SYN paid the mux sweep")
	}
	// A non-SYN packet runs the deferred sweep.
	ack := tcpPacket(tunSrc, "198.51.100.9", 40000, 443, tcpACK)
	m.portFor(ack, time.Now())
	m.mu.Lock()
	swept = m.lastSweep
	m.mu.Unlock()
	if time.Since(swept) >= muxSweepEvery {
		t.Fatal("non-SYN packet did not run the deferred sweep")
	}
}
