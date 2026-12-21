// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build windows

package yamabiko

import (
	"net"
	"net/netip"
	"testing"

	"github.com/AFK-in-RL/tsubasa/netcfg"
)

// On a machine with two ways out, the interface the routes prefer stands in
// for the tunnel's adapter: a socket opened through wireControl leaves by the
// other one, where a plain socket leaves by the adapter. (A machine running
// another VPN's adapter is such a machine.)
func TestWireControlBindsOutside(t *testing.T) {
	const dst = "203.0.113.9:443"
	first := netcfg.InterfaceOutside("no-such-adapter", dst)
	if first == 0 {
		t.Skip("no route to a public address")
	}
	adapter, err := net.InterfaceByIndex(first)
	if err != nil {
		t.Fatal(err)
	}
	second := netcfg.InterfaceOutside(adapter.Name, dst)
	if second == 0 {
		t.Skipf("only one way out here (%s)", adapter.Name)
	}
	server := &net.UDPAddr{IP: net.IPv4(203, 0, 113, 9), Port: 443}
	local := func(d net.Dialer) netip.Addr {
		c, err := d.Dial("udp", server.String())
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer c.Close()
		a, _ := netip.AddrFromSlice(c.LocalAddr().(*net.UDPAddr).IP)
		return a.Unmap()
	}
	plain := local(net.Dialer{})
	bound := local(net.Dialer{Control: wireControl(adapter.Name)})
	if !onInterface(adapter.Name, plain) {
		t.Skipf("a plain socket leaves from %v, which is not on %s: the table read here is not what the system goes by", plain, adapter.Name)
	}
	if onInterface(adapter.Name, bound) {
		t.Fatalf("a socket opened through wireControl still leaves from %v, on %s", bound, adapter.Name)
	}
	out, _ := net.InterfaceByIndex(second)
	if out != nil && !onInterface(out.Name, bound) {
		t.Errorf("bound to interface %s, the socket leaves from %v, which is not on it", out.Name, bound)
	}
	if err := wireOutside(wireControl(adapter.Name), server, adapter.Name); err != nil {
		t.Errorf("wireOutside on a bound socket: %v", err)
	}
	if err := wireOutside(nil, server, adapter.Name); err == nil {
		t.Error("wireOutside did not see a plain socket leaving by the adapter")
	}
	t.Logf("plain: from %s; through wireControl: from %s (#%d)", adapter.Name, out.Name, second)
}
