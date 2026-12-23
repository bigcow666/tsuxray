// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package obfs

import (
	"bytes"
	"testing"
)

// WrapInto/UnwrapInPlace must keep the wire form Wrap/Unwrap have, in
// both modes, so a 310.29 peer reads them unchanged.
func TestWrapIntoUnwrapInPlace(t *testing.T) {
	for _, mode := range []Mode{ModePlain, ModeTLS} {
		a := New([]byte("pw"), mode)
		b := New([]byte("pw"), ModePlain) // unwrap is mode-agnostic
		for _, size := range []int{0, 28, 1200} {
			pkt := make([]byte, size)
			for i := range pkt {
				pkt[i] = byte(i * 3)
			}
			wire := a.Wrap(pkt)
			if back, err := b.UnwrapInPlace(append([]byte(nil), wire...)); err != nil || !bytes.Equal(back, pkt) {
				t.Fatalf("mode %v size %d: Wrap/UnwrapInPlace: %v", mode, size, err)
			}
			wire2 := a.WrapInto([]byte("XX"), pkt)
			if len(wire2) != 2+len(wire) {
				t.Fatalf("mode %v size %d: WrapInto len %d want %d", mode, size, len(wire2), 2+len(wire))
			}
			if mode == ModeTLS && !bytes.Equal(wire2[2:5], []byte{0x17, 0x03, 0x03}) {
				t.Fatalf("TLS prefix lost: % x", wire2[2:5])
			}
			if back, err := b.Unwrap(append([]byte(nil), wire2[2:]...)); err != nil || !bytes.Equal(back, pkt) {
				t.Fatalf("mode %v size %d: WrapInto/Unwrap: %v", mode, size, err)
			}
		}
	}
	// Nonces never repeat across the batched draw's refills.
	a := New([]byte("pw"), ModePlain)
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		w := a.Wrap([]byte("x"))
		nonce := string(w[prefixLen : prefixLen+nonceLen])
		if seen[nonce] {
			t.Fatalf("nonce repeated at %d", i)
		}
		seen[nonce] = true
	}
}
