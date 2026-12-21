// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/AFK-in-RL/yamabiko/internal/subscribe"
)

// The form is given a node behind a chain with the chain's password among its
// fields, and what comes back from it keeps it: the same link where nothing
// changed, and a link that still names the chain where something did. A form
// that dropped it would turn the node into one that is not behind a chain,
// at an address that is a relay's.
func TestTheFormKeepsANodesChain(t *testing.T) {
	link := "tsubasa://own@relay.example:15300?obfs=tls&via=chain#home"
	specs := nodeSpecs([]string{link})
	if specs == nil {
		t.Fatal("the link was not taken apart")
	}
	sent, err := json.Marshal(specs)
	if err != nil || !strings.Contains(string(sent), `"via":"chain"`) {
		t.Fatalf("what the form is given: %s (%v)", sent, err)
	}
	var back []subscribe.Node
	if err := json.Unmarshal(sent, &back); err != nil {
		t.Fatal(err)
	}
	if got := nodeLinks(back, []string{link}, nil); !slices.Equal(got, []string{link}) {
		t.Fatalf("an unchanged node came back as %v", got)
	}
	back[0].Name = "renamed"
	got := nodeLinks(back, []string{link}, nil)
	if len(got) != 1 {
		t.Fatalf("a renamed node came back as %v", got)
	}
	if n, err := subscribe.ParseURI(got[0]); err != nil || n.Via != "chain" || n.Name != "renamed" || n.Password != "own" {
		t.Fatalf("a renamed node's link %q reads as %+v (%v)", got[0], n, err)
	}
}
