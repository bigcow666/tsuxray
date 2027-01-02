// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
)

// A phone's panel asks yamabiko by way of the system, which passes that on to the VPN service of the same application
// alone, and knows the application by what it was signed with. Signed by somebody else's tool, it has a VPN that runs
// and that it hears nothing of. But all that a phone sends goes into the adapter, what the panel sends too: so yamabiko
// answers at an address in there as well. No port of the phone is open for it, and who does not say the word that the
// application has given both of its parts is cut off.

// PanelAt is that address: in the other half of what names.StandIns is from, and nobody's.
var PanelAt = netip.MustParseAddrPort("198.18.0.1:80")

// panelDoor is asksFirst with yamabiko itself at PanelAt, for who comes in from there to Accept.
type panelDoor struct {
	asksFirst
	ctx  context.Context
	come chan net.Conn
}

func atPanel(addr string) bool {
	at, err := netip.ParseAddrPort(addr)
	return err == nil && at.Addr() == PanelAt.Addr()
}

func (d panelDoor) Wait(ctx context.Context, network, addr string) error {
	if atPanel(addr) {
		return nil
	}
	return d.asksFirst.Wait(ctx, network, addr)
}

func (d panelDoor) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if !atPanel(addr) {
		return d.asksFirst.DialContext(ctx, network, addr)
	}
	if network != "tcp" || addr != PanelAt.String() {
		return nil, errors.New("nobody is there")
	}
	here, there := net.Pipe()
	select {
	case d.come <- there:
		return here, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d panelDoor) Accept() (net.Conn, error) {
	select {
	case c := <-d.come:
		return c, nil
	case <-d.ctx.Done():
		return nil, http.ErrServerClosed
	}
}

func (d panelDoor) Close() error   { return nil }
func (d panelDoor) Addr() net.Addr { return net.TCPAddrFromAddrPort(PanelAt) }

// panelOnly has h answer who says word, and keys be given what is sent to /keys.
func panelOnly(word string, keys func([]byte) error, h http.Handler) http.Handler {
	want := sha256.Sum256([]byte("Bearer " + word))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if said := sha256.Sum256([]byte(r.Header.Get("Authorization"))); subtle.ConstantTimeCompare(said[:], want[:]) == 0 {
			panic(http.ErrAbortHandler) // not a word
		}
		if r.URL.Path != "/keys" {
			h.ServeHTTP(w, r)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err == nil {
			err = keys(b)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	})
}
