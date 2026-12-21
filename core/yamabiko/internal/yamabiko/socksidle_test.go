// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"context"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/tsubasa/sizing"
	"github.com/AFK-in-RL/yamabiko/internal/netstack"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *lockedBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *lockedBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// SOCKS mode over the stream transport: a proxy with nothing to send must keep its
// session. The originator used to report an idle second with an error of its own,
// which the stream client took for a failed application side, so every idle second
// ended the session and dialled TCP, TLS and the handshake afresh.
func TestIdleSocksProxyKeepsItsStreamSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := relay.Config{PSK: crypto.DerivePSK("idle socks stream test key, long"), MaxWire: 1452, Policy: sizing.Auto}

	sink, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = relay.NewStreamServer(ln, sink.LocalAddr().(*net.UDPAddr), cfg).Run(ctx) }()

	ns, err := netstack.NewOriginator(1380, netip.MustParseAddr("10.9.0.2"), netip.MustParseAddr("1.1.1.1"),
		func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer ns.Close()
	var logs lockedBuffer
	ccfg := cfg
	ccfg.Logger = log.New(&logs, "", 0)
	sc := relay.NewStreamPacketClient(&originatorApp{ns: ns, q: make(chan []byte, 1)},
		relay.StreamDialer(ln.Addr().String(), nil), ccfg)
	if err := sc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second) // three of the originator's idle periods
	if n := strings.Count(logs.String(), "stream reconnected"); n != 0 {
		t.Fatalf("an idle proxy re-dialled its stream %d times in 3s:\n%s", n, logs.String())
	}
}
