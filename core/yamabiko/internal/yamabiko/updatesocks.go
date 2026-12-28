// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"

	"github.com/AFK-in-RL/yamabiko/internal/socks"
)

// updateSocks is a temporary SOCKS5 inbound for the app's own update
// traffic (core list/download, app update check, geodata) in Android
// TUN mode. The app itself is excluded from the TUN (loop prevention),
// so its direct GitHub requests bypass the tunnel and hit the wall;
// while an update runs it asks the control plane to open this inbound
// (POST /update-socks/start), uses it as a SOCKS proxy, and closes it
// when done (POST /update-socks/stop). Reference-counted so concurrent
// updates share one listener; the last stop closes it. It listens on
// loopback only, on an ephemeral port, and dials through the tunnel
// streams (the exit opens the connection).
type updateSocks struct {
	dialer socks.Dialer
	// runCtx is the Android TUN run's context (3855): the
	// listener's life is tied to the run, not to
	// context.Background() at control registration, so a run
	// ending closes it even if a reference leaked.
	runCtx context.Context

	mu     sync.Mutex
	ln     net.Listener
	cancel context.CancelFunc
	refs   int
	// leases: client nonces holding a reference. A start whose
	// success response is lost can be released by nonce
	// (stop?lease=) without touching other holders, and a
	// retried start with the same nonce does not double-count
	// (3855 reference-leak fix).
	leases map[string]bool
}

// errNoStreamDialer is the fallback when the session carries no streams
// (TCP packet transport): the SOCKS dial fails fast and the app falls
// back to its direct/mirror routes.
type errDialer struct{ err error }

func (d errDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, d.err
}

func newUpdateSocks(client any, runCtx context.Context) *updateSocks {
	d := streamDialer{fallback: errDialer{
		errors.New("yamabiko: update socks needs tunnel streams (TCP transport carries none)")}}
	if so, ok := client.(streamOpener); ok {
		d.streams = so
	}
	if do, ok := client.(datagramOpener); ok {
		d.udp = do
	}
	if runCtx == nil {
		runCtx = context.Background()
	}
	return &updateSocks{dialer: d, runCtx: runCtx, leases: make(map[string]bool)}
}

// start opens the listener on first use and returns its port.
func (u *updateSocks) start(ctx context.Context) (int, error) {
	return u.startLease("")
}

// startLease is start under a client nonce: the same nonce
// starting twice holds one reference, and stopLease(nonce)
// releases exactly that one. Empty nonce: a plain reference.
func (u *updateSocks) startLease(lease string) (int, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.leases == nil {
		u.leases = make(map[string]bool)
	}
	if lease != "" && u.leases[lease] && u.ln != nil {
		return u.ln.Addr().(*net.TCPAddr).Port, nil
	}
	if u.ln != nil {
		u.refs++
		if lease != "" {
			u.leases[lease] = true
		}
		return u.ln.Addr().(*net.TCPAddr).Port, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	parent := u.runCtx
	if parent == nil {
		parent = context.Background()
	}
	runCtx, cancel := context.WithCancel(parent)
	u.ln, u.cancel, u.refs = ln, cancel, 1
	if lease != "" {
		u.leases[lease] = true
	}
	srv := socks.NewServer(ln, u.dialer)
	go func() { _ = srv.Run(runCtx) }()
	port := ln.Addr().(*net.TCPAddr).Port
	log.Printf("yamabiko: update socks temporary inbound on 127.0.0.1:%d (app updates via tunnel)", port)
	return port, nil
}

// stopLease releases the reference lease holds, if any; an
// unknown lease releases nothing (a start that never landed
// must not close another holder's listener).
func (u *updateSocks) stopLease(lease string) {
	if lease == "" {
		u.stop()
		return
	}
	u.mu.Lock()
	held := u.leases[lease]
	if held {
		delete(u.leases, lease)
	}
	u.mu.Unlock()
	if held {
		u.stop()
	}
}

// stop drops one reference; the last one closes the listener.
func (u *updateSocks) stop() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.refs > 0 {
		u.refs--
	}
	if u.refs == 0 && u.ln != nil {
		u.cancel()
		_ = u.ln.Close()
		log.Printf("yamabiko: update socks temporary inbound closed")
		u.ln, u.cancel = nil, nil
		u.leases = make(map[string]bool)
	}
}

// closeAll tears the listener down regardless of references (run end).
func (u *updateSocks) closeAll() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ln != nil {
		u.cancel()
		_ = u.ln.Close()
		u.ln, u.cancel, u.refs = nil, nil, 0
		u.leases = make(map[string]bool)
	}
}

// updateSocksHook is set by RunAndroidTun for the control plane to
// register /update-socks/*; nil elsewhere (desktop/proxy modes already
// have their own SOCKS inbound or the TUN carries the app).
var updateSocksHook *updateSocks

func registerUpdateSocks(mux *http.ServeMux) {
	u := updateSocksHook
	if u == nil {
		return
	}
	mux.HandleFunc("/update-socks/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		port, err := u.startLease(r.URL.Query().Get("lease"))
		if err != nil {
			http.Error(w, fmt.Sprintf("update socks: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"port": port})
	})
	mux.HandleFunc("/update-socks/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		u.stopLease(r.URL.Query().Get("lease"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
}
