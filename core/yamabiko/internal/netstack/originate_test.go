// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package netstack

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/checksum"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
)

// TestOriginatorDialEmitsSYN checks that DialContext to an IP target makes the
// stack emit a SYN toward that target on the wire (the tunnel) — i.e. the SOCKS
// outbound originates real IP packets the exit would NAT out.
func TestOriginatorDialEmitsSYN(t *testing.T) {
	txCh := make(chan []byte, 32)
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{},
		func(b []byte) error { txCh <- append([]byte(nil), b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go o.Run(ctx)

	go func() {
		c, derr := o.DialContext(ctx, "tcp", "93.184.216.34:443")
		if derr == nil && c != nil {
			_ = c.Close()
		}
	}()

	want := tcpip.AddrFromSlice(net.ParseIP("93.184.216.34").To4())
	deadline := time.After(3 * time.Second)
	for {
		select {
		case pkt := <-txCh:
			if len(pkt) < 20 || pkt[0]>>4 != 4 {
				continue
			}
			ip := header.IPv4(pkt)
			if ip.Protocol() != uint8(header.TCPProtocolNumber) {
				continue
			}
			tcp := header.TCP(ip.Payload())
			if !tcp.Flags().Contains(header.TCPFlagSyn) {
				continue
			}
			if ip.DestinationAddress() != want {
				t.Errorf("SYN dst = %v, want 93.184.216.34", ip.DestinationAddress())
			}
			if tcp.DestinationPort() != 443 {
				t.Errorf("SYN dport = %d, want 443", tcp.DestinationPort())
			}
			if ip.SourceAddress() != tcpip.AddrFromSlice(net.ParseIP("10.0.0.2").To4()) {
				t.Errorf("SYN src = %v, want 10.0.0.2 (the assigned local addr)", ip.SourceAddress())
			}
			return // success
		case <-deadline:
			t.Fatal("originator emitted no SYN toward the target")
		}
	}
}

func TestNewOriginatorRejectsInvalidMTU(t *testing.T) {
	if _, err := NewOriginator(0, netip.MustParseAddr("10.0.0.2"), netip.Addr{}, func([]byte) error { return nil }); err == nil {
		t.Fatal("NewOriginator should reject mtu=0")
	}
}

func TestNewOriginatorRejectsInvalidDependencies(t *testing.T) {
	out := func([]byte) error { return nil }
	if _, err := NewOriginator(1500, netip.IPv4Unspecified(), netip.Addr{}, out); err == nil {
		t.Fatal("NewOriginator accepted an unspecified local address")
	}
	if _, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("2001:db8::53"), out); err == nil {
		t.Fatal("NewOriginator accepted an unsupported IPv6 DNS resolver")
	}
	if _, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{}, nil); err == nil {
		t.Fatal("NewOriginator accepted a nil output callback")
	}
}

func TestOriginatorRejectsOutOfRangePort(t *testing.T) {
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{}, func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if _, err := o.DialContext(context.Background(), "tcp", "93.184.216.34:70000"); err == nil {
		t.Fatal("expected out-of-range port error")
	}
	if _, err := o.DialContext(context.Background(), "tcp", ":443"); err == nil {
		t.Fatal("empty target host was accepted")
	}
}

func TestOriginatorRejectsUnsupportedNetwork(t *testing.T) {
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{}, func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if _, err := o.DialContext(context.Background(), "unix", "93.184.216.34:443"); err == nil {
		t.Fatal("unsupported target network was accepted")
	}
}

func TestOriginatorDNSFallbackUsesTCP(t *testing.T) {
	txCh := make(chan []byte, 32)
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("1.1.1.1"),
		func(b []byte) error { txCh <- append([]byte(nil), b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go o.Run(ctx)
	dialDone := make(chan struct{})
	go func() {
		defer close(dialDone)
		c, err := o.dialDNS(ctx, "tcp", "ignored:53")
		if err == nil && c != nil {
			_ = c.Close()
		}
	}()

	for {
		select {
		case pkt := <-txCh:
			if len(pkt) < 20 || pkt[0]>>4 != 4 {
				continue
			}
			ip := header.IPv4(pkt)
			if ip.Protocol() != uint8(header.TCPProtocolNumber) {
				continue
			}
			tcp := header.TCP(ip.Payload())
			if tcp.Flags().Contains(header.TCPFlagSyn) {
				if ip.DestinationAddress() != tcpip.AddrFromSlice(net.ParseIP("1.1.1.1").To4()) || tcp.DestinationPort() != 53 {
					t.Fatalf("DNS TCP SYN went to %v:%d", ip.DestinationAddress(), tcp.DestinationPort())
				}
				cancel()
				<-dialDone
				return
			}
		case <-ctx.Done():
			t.Fatal("originator emitted no TCP DNS SYN")
		}
	}
}

func TestOriginatorDNSRejectsUnknownNetwork(t *testing.T) {
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("1.1.1.1"), func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if _, err := o.dialDNS(context.Background(), "unix", "ignored"); err == nil {
		t.Fatal("unsupported DNS network was accepted")
	}
}

// A UDP "connection" through the stack: what is written leaves as one UDP
// packet to the target, and a packet back to its port is read.
func TestOriginatorUDPRoundTrip(t *testing.T) {
	txCh := make(chan []byte, 32)
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{},
		func(b []byte) error { txCh <- append([]byte(nil), b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go o.Run(ctx)
	c, err := o.DialContext(ctx, "udp", "93.184.216.34:4500")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	var out header.IPv4
	deadline := time.After(3 * time.Second)
	for out == nil {
		select {
		case pkt := <-txCh:
			if len(pkt) >= 20 && pkt[0]>>4 == 4 && header.IPv4(pkt).Protocol() == uint8(header.UDPProtocolNumber) {
				out = header.IPv4(pkt)
			}
		case <-deadline:
			t.Fatal("no UDP packet left the stack")
		}
	}
	udp := header.UDP(out.Payload())
	if out.DestinationAddress() != tcpip.AddrFromSlice(net.ParseIP("93.184.216.34").To4()) || udp.DestinationPort() != 4500 || string(udp.Payload()) != "ping" {
		t.Fatalf("sent %v:%d %q", out.DestinationAddress(), udp.DestinationPort(), udp.Payload())
	}
	// The answer, from the target to the port the datagram came from.
	payload := []byte("pong")
	reply := make([]byte, header.IPv4MinimumSize+header.UDPMinimumSize+len(payload))
	ip := header.IPv4(reply)
	ip.Encode(&header.IPv4Fields{TotalLength: uint16(len(reply)), TTL: 64, Protocol: uint8(header.UDPProtocolNumber),
		SrcAddr: out.DestinationAddress(), DstAddr: out.SourceAddress()})
	ip.SetChecksum(^ip.CalculateChecksum())
	u := header.UDP(reply[header.IPv4MinimumSize:])
	u.Encode(&header.UDPFields{SrcPort: 4500, DstPort: udp.SourcePort(), Length: uint16(header.UDPMinimumSize + len(payload))})
	copy(u.Payload(), payload)
	xsum := header.PseudoHeaderChecksum(header.UDPProtocolNumber, ip.SourceAddress(), ip.DestinationAddress(), uint16(len(u)))
	u.SetChecksum(^u.CalculateChecksum(checksum.Checksum(payload, xsum)))
	o.Inject(reply)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64)
	n, err := c.Read(buf)
	if err != nil || string(buf[:n]) != "pong" {
		t.Fatalf("read %q, %v", buf[:n], err)
	}
}

// With an IPv6 address the stack reaches IPv6 targets from it: a TCP dial
// sends its SYN, and a UDP socket's datagram leaves and its answer is read.
// Without one such a target is refused.
func TestOriginatorReachesIPv6FromItsIPv6Address(t *testing.T) {
	txCh := make(chan []byte, 32)
	o, err := NewOriginator(1500, netip.MustParseAddr("10.0.0.2"), netip.Addr{},
		func(b []byte) error { txCh <- append([]byte(nil), b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go o.Run(ctx)
	for _, network := range []string{"tcp", "udp"} {
		soon, stop := context.WithTimeout(ctx, time.Second)
		_, err := o.DialContext(soon, network, "[2001:db8::5]:4500")
		waited := soon.Err() != nil
		if stop(); err == nil || waited {
			t.Fatalf("%s to an IPv6 target from a stack with no IPv6 address: %v (waited out: %v)", network, err, waited)
		}
	}
	own, far := netip.MustParseAddr("fd09::2"), netip.MustParseAddr("2001:db8::5")
	if err := o.AddAddress(own); err != nil {
		t.Fatal(err)
	}
	ownAddr, farAddr := tcpip.AddrFromSlice(own.AsSlice()), tcpip.AddrFromSlice(far.AsSlice())
	// next is the first packet of proto the stack sends to far.
	next := func(proto tcpip.TransportProtocolNumber) header.IPv6 {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case pkt := <-txCh:
				if len(pkt) < header.IPv6MinimumSize || pkt[0]>>4 != 6 {
					continue
				}
				if ip := header.IPv6(pkt); ip.NextHeader() == uint8(proto) && ip.DestinationAddress() == farAddr {
					if ip.SourceAddress() != ownAddr {
						t.Fatalf("sent from %v, want %v", ip.SourceAddress(), own)
					}
					return ip
				}
			case <-deadline:
				t.Fatalf("no packet of protocol %d left the stack for %v", proto, far)
			}
		}
	}

	go func() {
		if c, err := o.DialContext(ctx, "tcp6", "[2001:db8::5]:443"); err == nil {
			c.Close()
		}
	}()
	if syn := header.TCP(next(header.TCPProtocolNumber).Payload()); !syn.Flags().Contains(header.TCPFlagSyn) || syn.DestinationPort() != 443 {
		t.Fatalf("the first TCP segment has flags %v for port %d", syn.Flags(), syn.DestinationPort())
	}

	c, err := o.DialContext(ctx, "udp6", "[2001:db8::5]:4500")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	sent := header.UDP(next(header.UDPProtocolNumber).Payload())
	if sent.DestinationPort() != 4500 || string(sent.Payload()) != "ping" {
		t.Fatalf("sent to port %d: %q", sent.DestinationPort(), sent.Payload())
	}
	payload := []byte("pong")
	reply := make([]byte, header.IPv6MinimumSize+header.UDPMinimumSize+len(payload))
	header.IPv6(reply).Encode(&header.IPv6Fields{PayloadLength: uint16(header.UDPMinimumSize + len(payload)),
		TransportProtocol: header.UDPProtocolNumber, HopLimit: 64, SrcAddr: farAddr, DstAddr: ownAddr})
	u := header.UDP(reply[header.IPv6MinimumSize:])
	u.Encode(&header.UDPFields{SrcPort: 4500, DstPort: sent.SourcePort(), Length: uint16(header.UDPMinimumSize + len(payload))})
	copy(u.Payload(), payload)
	xsum := header.PseudoHeaderChecksum(header.UDPProtocolNumber, farAddr, ownAddr, uint16(len(u)))
	u.SetChecksum(^u.CalculateChecksum(checksum.Checksum(payload, xsum)))
	o.Inject(reply)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64)
	if n, err := c.Read(buf); err != nil || string(buf[:n]) != "pong" {
		t.Fatalf("read %q, %v", buf[:n], err)
	}
}
