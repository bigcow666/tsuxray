// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build windows

package procmatch

import (
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"testing"
)

func TestWindowsMatcherDisambiguatesSamePortByLocalIP(t *testing.T) {
	first := Flow{Proto: TCP, LocalIP: netip.MustParseAddr("192.0.2.10"), LocalPort: 5000, Process: Process{PID: 10}}
	second := Flow{Proto: TCP, LocalIP: netip.MustParseAddr("198.51.100.20"), LocalPort: 5000, Process: Process{PID: 20}}
	m := &winMatcher{
		flows:    []Flow{first, second},
		byKey:    map[uint32][]int{key(TCP, 5000): {0, 1}},
		exeCache: map[uint32]Process{10: first.Process, 20: second.Process},
	}
	got, ok := m.lookupOnce(second.LocalIP, 5000, TCP)
	if !ok || got.PID != 20 {
		t.Fatalf("lookup = %+v, ok=%v; want PID 20", got, ok)
	}
}

func TestWindowsTableParsersBoundClaimedRowsToBuffer(t *testing.T) {
	tcp := make([]byte, 4+24)
	udp := make([]byte, 4+12)
	binary.LittleEndian.PutUint32(tcp, ^uint32(0))
	binary.LittleEndian.PutUint32(udp, ^uint32(0))
	if got := len(parseTCPTable(tcp)); got != 1 {
		t.Fatalf("parseTCPTable returned %d rows, want 1 available row", got)
	}
	if got := len(parseUDPTable(udp)); got != 1 {
		t.Fatalf("parseUDPTable returned %d rows, want 1 available row", got)
	}
}

func TestWindowsMatcherFallsBackToWildcardBinding(t *testing.T) {
	flow := Flow{Proto: UDP, LocalIP: netip.IPv4Unspecified(), LocalPort: 5353, Process: Process{PID: 30}}
	m := &winMatcher{
		flows:    []Flow{flow},
		byKey:    map[uint32][]int{key(UDP, 5353): {0}},
		exeCache: map[uint32]Process{30: flow.Process},
	}
	got, ok := m.lookupOnce(netip.MustParseAddr("10.0.0.4"), 5353, UDP)
	if !ok || got.PID != 30 {
		t.Fatalf("lookup = %+v, ok=%v; want wildcard PID 30", got, ok)
	}
}

// The system's own tables: a TCP connection and a UDP socket of this test's
// over IPv6 are found as this process's. (On the loopback: no other address
// is this machine's on every machine.)
func TestWindowsMatcherFindsIPv6SocketsInTheSystemsTables(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 on this machine: %v", err)
	}
	defer ln.Close()
	c, err := net.Dial("tcp6", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	u, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	m := New()
	if err := m.Refresh(); err != nil {
		t.Fatal(err)
	}
	loop := netip.MustParseAddr("::1")
	for _, s := range []struct {
		proto Proto
		port  int
	}{{TCP, c.LocalAddr().(*net.TCPAddr).Port}, {UDP, u.LocalAddr().(*net.UDPAddr).Port}} {
		got, ok := m.Lookup(loop, uint16(s.port), s.proto)
		if !ok || got.PID != uint32(os.Getpid()) {
			t.Errorf("%v [::1]:%d is %+v (found %v), want this process, %d", s.proto, s.port, got, ok, os.Getpid())
		}
	}
}

// A socket bound to every address answers for its own family alone. (One
// that takes both families is in both of the system's tables.)
func TestWindowsMatcherKeepsTheFamiliesApart(t *testing.T) {
	v4 := Flow{Proto: UDP, LocalIP: netip.IPv4Unspecified(), LocalPort: 5000, Process: Process{PID: 4}}
	v6 := Flow{Proto: UDP, LocalIP: netip.IPv6Unspecified(), LocalPort: 5000, Process: Process{PID: 6}}
	rig := func(flows ...Flow) *winMatcher {
		m := &winMatcher{flows: flows, byKey: map[uint32][]int{}, exeCache: map[uint32]Process{4: v4.Process, 6: v6.Process}}
		for i := range flows {
			m.byKey[key(UDP, 5000)] = append(m.byKey[key(UDP, 5000)], i)
		}
		return m
	}
	a4, a6 := netip.MustParseAddr("192.0.2.4"), netip.MustParseAddr("2001:db8::6")
	for _, c := range []struct {
		m    *winMatcher
		from netip.Addr
		pid  uint32 // 0: nobody's
	}{{rig(v4, v6), a4, 4}, {rig(v6, v4), a4, 4}, {rig(v4, v6), a6, 6}, {rig(v6, v4), a6, 6}, {rig(v6), a4, 0}, {rig(v4), a6, 0}} {
		got, ok := c.m.lookupOnce(c.from, 5000, UDP)
		if ok != (c.pid != 0) || got.PID != c.pid {
			t.Errorf("a packet from %v among %d sockets is %+v (found %v), want PID %d", c.from, len(c.m.flows), got, ok, c.pid)
		}
	}
}

// The IPv6 tables' rows, read at the offsets the system writes them at.
func TestWindowsIPv6TableParsers(t *testing.T) {
	local, remote := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8::2")
	tcp := make([]byte, 4+56)
	binary.LittleEndian.PutUint32(tcp, 1)
	l, r := local.As16(), remote.As16()
	copy(tcp[4:], l[:])
	binary.BigEndian.PutUint16(tcp[4+20:], 50123)
	copy(tcp[4+24:], r[:])
	binary.BigEndian.PutUint16(tcp[4+44:], 443)
	binary.LittleEndian.PutUint32(tcp[4+52:], 777)
	want := Flow{Proto: TCP, LocalIP: local, LocalPort: 50123, RemoteIP: remote, RemotePort: 443, Process: Process{PID: 777}}
	if got := parseTCP6Table(tcp); len(got) != 1 || got[0] != want {
		t.Fatalf("parseTCP6Table = %+v, want %+v", got, want)
	}
	udp := make([]byte, 4+28)
	binary.LittleEndian.PutUint32(udp, ^uint32(0)) // more rows claimed than are there
	copy(udp[4:], l[:])
	binary.BigEndian.PutUint16(udp[4+20:], 5353)
	binary.LittleEndian.PutUint32(udp[4+24:], 888)
	if got := parseUDP6Table(udp); len(got) != 1 || got[0] != (Flow{Proto: UDP, LocalIP: local, LocalPort: 5353, Process: Process{PID: 888}}) {
		t.Fatalf("parseUDP6Table = %+v", got)
	}
}
