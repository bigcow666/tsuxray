// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"github.com/AFK-in-RL/tsubasa/conf"
	"testing"
)

func TestSocksAddressSurvivesGUIRoundTrip(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	doc, err := conf.Parse([]byte("password = pw\nserver = 127.0.0.1:15300\nsocks-listen = 127.0.0.1:1080\n"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err = conf.Parse([]byte(composeTOML(fieldsFromDoc(doc), "pw")))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateYamabikoDoc(doc); err != nil {
		t.Fatal(err)
	}
	if pfx, six := tunAddrs(doc); pfx.String() != "10.9.0.2/24" || six.IsValid() {
		t.Fatalf("GUI round trip changed SOCKS address: %s, %v", pfx, six)
	}
}
