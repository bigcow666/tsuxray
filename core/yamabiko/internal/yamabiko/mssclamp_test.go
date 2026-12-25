// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/binary"
	"testing"
)

// synWithMSS builds an IPv4/IPv6 TCP SYN carrying MSS, WS and SACK
// options, with a correct TCP checksum, for clampMSS tests.
func synWithMSS(v6 bool, flags byte, mss uint16) []byte {
	opts := []byte{2, 4, byte(mss >> 8), byte(mss), 1, 3, 3, 7, 4, 2, 1, 1}
	tcp := make([]byte, 20+len(opts))
	binary.BigEndian.PutUint16(tcp[0:], 41000)
	binary.BigEndian.PutUint16(tcp[2:], 443)
	binary.BigEndian.PutUint32(tcp[4:], 0x11223344)
	tcp[12] = byte((20 + len(opts)) / 4 << 4)
	tcp[13] = flags
	binary.BigEndian.PutUint16(tcp[14:], 65535)
	copy(tcp[20:], opts)
	var pkt []byte
	if v6 {
		pkt = ipv6Packet(6, "fd09::2", "2001:db8::1", tcp)
	} else {
		pkt = ipv4Packet(6, "10.9.0.2", "198.51.100.9", tcp)
	}
	// Correct TCP checksum over pseudo-header + segment.
	off := 20
	if v6 {
		off = 40
	}
	seg := pkt[off:]
	var sum uint32
	if v6 {
		for i := 8; i < 40; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(pkt[i:]))
		}
		sum += uint32(len(seg)) + 6
	} else {
		for i := 12; i < 20; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(pkt[i:]))
		}
		sum += uint32(len(seg)) + 6
	}
	for i := 0; i+1 < len(seg); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(seg[i:]))
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	binary.BigEndian.PutUint16(seg[16:], ^uint16(sum))
	return pkt
}

func mssOf(pkt []byte) (uint16, bool) {
	off := 20
	if pkt[0]>>4 == 6 {
		off = 40
	}
	opts := pkt[off+20:]
	for i := 0; i < len(opts); {
		switch opts[i] {
		case 0:
			return 0, false
		case 1:
			i++
		default:
			if opts[i] == 2 && opts[i+1] == 4 {
				return binary.BigEndian.Uint16(opts[i+2:]), true
			}
			i += int(opts[i+1])
		}
	}
	return 0, false
}

func tcpChecksumOK(pkt []byte) bool {
	off := 20
	v6 := pkt[0]>>4 == 6
	if v6 {
		off = 40
	}
	seg := pkt[off:]
	var sum uint32
	if v6 {
		for i := 8; i < 40; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(pkt[i:]))
		}
	} else {
		for i := 12; i < 20; i += 2 {
			sum += uint32(binary.BigEndian.Uint16(pkt[i:]))
		}
	}
	sum += uint32(len(seg)) + 6
	for i := 0; i+1 < len(seg); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(seg[i:]))
	}
	if len(seg)%2 == 1 {
		sum += uint32(seg[len(seg)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return sum == 0xffff
}

func TestClampMSS(t *testing.T) {
	// IPv4 SYN with the aggressive 8960 MSS clamps to 1340 and the
	// checksum stays correct.
	pkt := synWithMSS(false, tcpSYN, 8960)
	if !tcpChecksumOK(pkt) {
		t.Fatal("builder checksum wrong")
	}
	clampMSS(pkt)
	if mss, ok := mssOf(pkt); !ok || mss != packetModeMTU-40 {
		t.Fatalf("v4 MSS = %d,%v want %d", mss, ok, packetModeMTU-40)
	}
	if !tcpChecksumOK(pkt) {
		t.Fatal("v4 checksum broken by clamp")
	}
	// SYN-ACK (inbound packet mode) clamps the same way.
	pkt = synWithMSS(false, tcpSYN|tcpACK, 8960)
	clampMSS(pkt)
	if mss, _ := mssOf(pkt); mss != packetModeMTU-40 || !tcpChecksumOK(pkt) {
		t.Fatalf("syn-ack MSS = %d checksum ok=%v", mss, tcpChecksumOK(pkt))
	}
	// IPv6 clamps to 1320.
	pkt = synWithMSS(true, tcpSYN, 8940)
	clampMSS(pkt)
	if mss, _ := mssOf(pkt); mss != packetModeMTU-60 || !tcpChecksumOK(pkt) {
		t.Fatalf("v6 MSS = %d checksum ok=%v", mss, tcpChecksumOK(pkt))
	}
	// Already-small MSS and non-SYN packets are untouched.
	pkt = synWithMSS(false, tcpSYN, 1200)
	before := append([]byte(nil), pkt...)
	clampMSS(pkt)
	if string(pkt) != string(before) {
		t.Fatal("small MSS modified")
	}
	pkt = synWithMSS(false, tcpACK, 8960)
	before = append([]byte(nil), pkt...)
	clampMSS(pkt)
	if string(pkt) != string(before) {
		t.Fatal("non-SYN modified")
	}
	// Malformed / short / non-TCP input does not panic or change.
	for _, bad := range [][]byte{nil, {}, {0x45}, udpPacket("10.9.0.2", "198.51.100.9", 1, 2, []byte("x"))} {
		clampMSS(bad)
	}
}
