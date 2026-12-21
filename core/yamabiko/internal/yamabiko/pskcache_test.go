// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/yamabiko/internal/subscribe"
)

// countDerivations replaces the key derivation with a cheap stand-in that counts
// its calls, and starts from an empty cache.
func countDerivations(t *testing.T) *int {
	t.Helper()
	calls := 0
	old, oldKeys := deriveKey, derived.keys
	deriveKey = func(pw string) []byte {
		calls++
		return bytes.Repeat([]byte{byte(len(pw))}, crypto.PSKSize)
	}
	derived.keys = make(map[string][]byte)
	t.Cleanup(func() { deriveKey, derived.keys = old, oldKeys })
	return &calls
}

// Deriving a key takes a fraction of a second and 64 MiB by design. Checking a
// config -- done at start and on every save from the panel -- looks at the shape
// of every node and must not derive a key for each of them.
func TestValidatingAConfigDerivesNoKeys(t *testing.T) {
	t.Setenv("TSUBASA_PASSWORD", "")
	calls := countDerivations(t)
	var nodes []string
	for i := 0; i < 50; i++ {
		nodes = append(nodes, fmt.Sprintf(`"tsubasa://password-%d@node%d.example:15300#n%d"`, i, i, i))
	}
	d, err := conf.Parse([]byte("tun-addr = \"10.9.0.2/24\"\nnodes = [" + strings.Join(nodes, ", ") + "]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateYamabikoDoc(d); err != nil {
		t.Fatal(err)
	}
	if *calls != 0 {
		t.Fatalf("validating a config with 50 nodes derived %d keys", *calls)
	}
}

// Each password is derived once, however often its node is built or probed.
func TestAPasswordIsDerivedOnce(t *testing.T) {
	calls := countDerivations(t)
	n := subscribe.Node{Name: "a", Server: "a.example:15300", Password: "one password", Transport: "udp"}
	first := applyNode(relay.Config{}, n, nil)
	second := applyNode(relay.Config{}, n, nil)
	if *calls != 1 || !bytes.Equal(first.Cfg.PSK, second.Cfg.PSK) || len(first.Cfg.PSK) != crypto.PSKSize {
		t.Fatalf("one password, two builds: %d derivations", *calls)
	}
	other := applyNode(relay.Config{}, subscribe.Node{Name: "b", Server: "b.example:15300", Password: "another password!", Transport: "udp"}, nil)
	if *calls != 2 || bytes.Equal(other.Cfg.PSK, first.Cfg.PSK) {
		t.Fatalf("a second password: %d derivations", *calls)
	}
	// A node without a password of its own takes the global key, underived here.
	global := bytes.Repeat([]byte{7}, crypto.PSKSize)
	if got := applyNode(relay.Config{}, subscribe.Node{Name: "c", Server: "c.example:15300", Transport: "udp"}, global); *calls != 2 || !bytes.Equal(got.Cfg.PSK, global) {
		t.Fatalf("a node on the global key: %d derivations, key %x", *calls, got.Cfg.PSK)
	}
}

// And the real thing is what is remembered.
func TestPskForIsDerivePSK(t *testing.T) {
	if !bytes.Equal(pskFor("the real derivation"), crypto.DerivePSK("the real derivation")) {
		t.Fatal("pskFor does not give DerivePSK's key")
	}
}
