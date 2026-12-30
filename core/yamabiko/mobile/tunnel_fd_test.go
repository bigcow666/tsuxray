package mobile

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
)

func TestFlowDeviceFdDirect(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	dev := &flowDevice{in: make(chan *[]byte, 1), wait: time.NewTimer(time.Hour), attach: make(chan struct{}, 1)}
	dev.wait.Stop()
	// Write before attach queues; attach flushes in order.
	early := []byte{0x45, 1, 2, 3}
	if err := dev.WritePacket(early); err != nil {
		t.Fatal(err)
	}
	if err := dev.attachFd(int(w.Fd())); err != nil {
		t.Fatal(err)
	}
	// dev now owns w; queued packet arrives on r.
	buf := make([]byte, 64)
	n, err := r.Read(buf)
	if err != nil || !bytes.Equal(buf[:n], early) {
		t.Fatalf("queued flush: n=%d err=%v %v", n, err, buf[:n])
	}
	// Direct write, no copy queue.
	pkt := bytes.Repeat([]byte{0xAB}, 9000)
	if err := dev.WritePacket(pkt); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 0, 9000)
	for len(got) < 9000 {
		n, err = r.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, buf[:n]...)
	}
	if !bytes.Equal(got, pkt) {
		t.Fatal("9000B write corrupted")
	}
	if dev.outPkts.Load() != 2 || dev.outByts.Load() != 9004 {
		t.Fatalf("stats out=%d/%d", dev.outPkts.Load(), dev.outByts.Load())
	}
	_ = r.Close()
}

func TestFlowDeviceFdReadOwnedAndCloseUnblocks(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	dev := &flowDevice{in: make(chan *[]byte, 1), wait: time.NewTimer(time.Hour), attach: make(chan struct{}, 1)}
	dev.wait.Stop()
	if err := dev.attachFd(int(r.Fd())); err != nil {
		t.Fatal(err)
	}
	pkt := bytes.Repeat([]byte{0x5A}, 9000)
	go func() { _, _ = w.Write(pkt) }()
	bp, err := dev.ReadPacketOwned()
	if err != nil {
		t.Fatal(err)
	}
	// Pipe may split; accumulate via further reads if short.
	got := append([]byte(nil), (*bp)...)
	for len(got) < 9000 {
		bp2, err := dev.ReadPacketOwned()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, (*bp2)...)
	}
	if !bytes.Equal(got, pkt) {
		t.Fatal("owned read corrupted")
	}
	// Close unblocks a parked read.
	done := make(chan error, 1)
	go func() {
		_, err := dev.ReadPacketOwned()
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	_ = dev.Close()
	select {
	case err := <-done:
		if err != relay.ErrNoPacket {
			t.Fatalf("close read err=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read not unblocked by close")
	}
	_ = w.Close()
}
