// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"net"
	"strings"
	"syscall"
	"testing"
)

// A socket that would leave from an address of the tunnel's adapter is
// refused, and one that leaves from any other interface is not. The loopback
// interface stands in for the adapter: a socket to 127.0.0.1 leaves from it.
func TestWireOutside(t *testing.T) {
	loopback, other := "", ""
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		addrs, _ := ifc.Addrs()
		has := false
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(net.IPv4(127, 0, 0, 1)) {
				has = true
			}
		}
		switch {
		case has:
			loopback = ifc.Name
		case other == "":
			other = ifc.Name
		}
	}
	if loopback == "" {
		t.Skip("no interface with 127.0.0.1")
	}
	server := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}
	err := wireOutside(nil, server, loopback)
	if err == nil || !strings.Contains(err.Error(), "leads into the tunnel itself") || !strings.Contains(err.Error(), loopback) {
		t.Errorf("a socket leaving from the adapter's own address: %v", err)
	}
	if other != "" {
		if err := wireOutside(nil, server, other); err != nil {
			t.Errorf("a socket leaving from another interface than %s: %v", other, err)
		}
	}
	if err := wireOutside(nil, server, "no-such-interface"); err != nil {
		t.Errorf("an adapter that is not there: %v", err)
	}
	// The check opens its socket as the client opens its own: through control.
	called := 0
	control := func(network, address string, _ syscall.RawConn) error {
		called++
		if address != "127.0.0.1:9" {
			t.Errorf("control was given %q", address)
		}
		return nil
	}
	_ = wireOutside(control, server, loopback)
	if called != 1 {
		t.Errorf("control ran %d times", called)
	}
}
