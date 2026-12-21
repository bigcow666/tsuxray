// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package procmatch

import (
	"net/netip"
	"testing"
)

func TestParseProcNetIPv4(t *testing.T) {
	data := "  sl  local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode\n" +
		"   0: 0100007F:C738 08080808:01BB 01 00000000:00000000 00:00000000 00000000 1000 0 424242 1\n"
	rows := parseProcNet(data, TCP)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	row := rows[0]
	if row.local != netip.MustParseAddrPort("127.0.0.1:51000") ||
		row.remote != netip.MustParseAddrPort("8.8.8.8:443") || row.inode != 424242 {
		t.Fatalf("row = %+v", row)
	}
}

func TestParseProcNetIPv6(t *testing.T) {
	data := "0: 00000000000000000000000001000000:D204 00000000000000000000000000000000:0000 07 00000000:00000000 00:00000000 00000000 1000 0 99\n"
	rows := parseProcNet(data, UDP)
	if len(rows) != 1 || rows[0].local != netip.MustParseAddrPort("[::1]:53764") || rows[0].inode != 99 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestParseProcEndpointRejectsMalformed(t *testing.T) {
	for _, raw := range []string{"", "bad", "0100007F:xyz", "00:0001"} {
		if _, ok := parseProcEndpoint(raw); ok {
			t.Fatalf("accepted %q", raw)
		}
	}
}

// A dual-stack socket's IPv4 flow is listed in the IPv6 tables with IPv4-mapped
// addresses; kept mapped, they never equalled the IPv4 source of the packets the
// router looks up, so the flow fell to the default bucket whatever its app.
func TestParseProcNetUnmapsIPv4MappedAddresses(t *testing.T) {
	data := "0: 0000000000000000FFFF00000200090A:1F90 0000000000000000FFFF000008080808:01BB 01 00000000:00000000 00:00000000 00000000 1000 0 77\n"
	rows := parseProcNet(data, TCP)
	if len(rows) != 1 || rows[0].local != netip.MustParseAddrPort("10.9.0.2:8080") ||
		rows[0].remote != netip.MustParseAddrPort("8.8.8.8:443") {
		t.Fatalf("rows = %+v", rows)
	}
}
