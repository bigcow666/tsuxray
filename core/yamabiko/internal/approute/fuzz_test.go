// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package approute

import "testing"

// FuzzParseIP throws arbitrary bytes at the IP 5-tuple parser (packets read off
// the TUN). It must never panic.
func FuzzParseIP(f *testing.F) {
	f.Add(ipv4(20, 6, "1.2.3.4", "5.6.7.8", 1, 2))
	f.Add(ipv4(24, 17, "10.0.0.1", "8.8.8.8", 53, 53))
	f.Add([]byte{})
	f.Add([]byte{0x45})
	f.Add(make([]byte, 40)) // v6-length, all zero
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseIP(data)
	})
}
