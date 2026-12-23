// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mimic

import (
	"bytes"
	"testing"
)

// WrapInto/UnwrapInPlace must produce and accept exactly the bytes
// Wrap/Unwrap do: a 310.29 peer at the other end sees no difference.
func TestDataShaperWrapIntoUnwrapInPlace(t *testing.T) {
	psk := []byte("test-password")
	client := NewDataShaper(psk, true)
	server := NewDataShaper(psk, false)
	for _, size := range []int{28, 100, 1200, 1400} {
		pkt := make([]byte, size)
		for i := range pkt {
			pkt[i] = byte(i * 7)
		}
		pkt[4] = 2 // path 2
		// Old path: Wrap then Unwrap.
		wire := client.Wrap(pkt)
		back, err := server.Unwrap(append([]byte(nil), wire...))
		if err != nil || !bytes.Equal(back, pkt) {
			t.Fatalf("size %d: Wrap/Unwrap round trip: %v", size, err)
		}
		// New path: WrapInto a reused buffer with a prefix, unwrap in place.
		dst := append([]byte("XX"), make([]byte, 0, size+64)...)
		wire2 := client.WrapInto(dst, pkt)
		if len(wire2) != 2+len(wire) {
			t.Fatalf("size %d: WrapInto len %d, Wrap len %d", size, len(wire2), len(wire))
		}
		// Same layout: first byte form, conn ID, masked header, sealed body.
		if wire2[2]&0xc0 != 0x40 || !bytes.Equal(wire2[3:11], wire[1:9]) ||
			!bytes.Equal(wire2[2+DataOverheadClient+12:], wire[DataOverheadClient+12:]) {
			t.Fatalf("size %d: WrapInto wire form differs from Wrap", size)
		}
		back2, err := server.UnwrapInPlace(append([]byte(nil), wire2[2:]...))
		if err != nil || !bytes.Equal(back2, pkt) {
			t.Fatalf("size %d: WrapInto/UnwrapInPlace round trip: %v", size, err)
		}
		// Cross: old Wrap accepted by UnwrapInPlace, new by Unwrap.
		if back3, err := server.UnwrapInPlace(append([]byte(nil), wire...)); err != nil || !bytes.Equal(back3, pkt) {
			t.Fatalf("size %d: Wrap/UnwrapInPlace: %v", size, err)
		}
		if back4, err := server.Unwrap(append([]byte(nil), wire2[2:]...)); err != nil || !bytes.Equal(back4, pkt) {
			t.Fatalf("size %d: WrapInto/Unwrap: %v", size, err)
		}
		// Server to client (no conn ID).
		swire := server.WrapInto(nil, pkt)
		if back5, err := client.UnwrapInPlace(append([]byte(nil), swire...)); err != nil || !bytes.Equal(back5, pkt) {
			t.Fatalf("size %d: server WrapInto/client UnwrapInPlace: %v", size, err)
		}
	}
	// Strays still refused in place.
	if _, err := server.UnwrapInPlace([]byte{0x00, 1, 2, 3}); err != ErrNotData {
		t.Fatalf("short stray: %v", err)
	}
	// The batched random draw never repeats a block: first bytes vary.
	seen := map[byte]int{}
	pkt := make([]byte, 64)
	for i := 0; i < 512; i++ {
		seen[client.Wrap(pkt)[0]]++
	}
	if len(seen) < 20 {
		t.Fatalf("first byte barely varies: %d distinct in 512", len(seen))
	}
}

func TestRecordShaperWrapIntoUnwrapInPlace(t *testing.T) {
	psk := []byte("test-password")
	a := NewRecordShaper(psk)
	b := NewRecordShaper(psk)
	pkt := make([]byte, 300)
	for i := range pkt {
		pkt[i] = byte(i)
	}
	wire := a.Wrap(pkt)
	if back, err := b.UnwrapInPlace(append([]byte(nil), wire...)); err != nil || !bytes.Equal(back, pkt) {
		t.Fatalf("Wrap/UnwrapInPlace: %v", err)
	}
	wire2 := a.WrapInto([]byte("XX"), pkt)
	if !bytes.Equal(wire2[2:], wire) {
		t.Fatal("RecordShaper WrapInto bytes differ from Wrap (no random in it)")
	}
	if back, err := b.Unwrap(append([]byte(nil), wire2[2:]...)); err != nil || !bytes.Equal(back, pkt) {
		t.Fatalf("WrapInto/Unwrap: %v", err)
	}
}
