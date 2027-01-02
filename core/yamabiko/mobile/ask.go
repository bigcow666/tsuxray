// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/yamabiko"
)

// LetAsk has the tunnels that are started from now on be asked by way of the tunnel itself as well (Ask), by who says
// word: the application gives its VPN service one that nobody else has. "" ends that.
func LetAsk(word string) {
	tunnel.Lock()
	defer tunnel.Unlock()
	tunnel.word = word
}

// asking is what is asked now, for as long as anybody waits for it.
var asking struct {
	sync.Mutex
	of  context.Context
	end context.CancelFunc
}

var panel = &http.Client{Transport: &http.Transport{
	DialContext:     (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}).DialContext,
	IdleConnTimeout: 5 * time.Second,
}}

// Ask asks a tunnel that another process runs what TunnelControl asks one of this, and by way of that tunnel: the system
// lets an application ask its VPN service nothing where it takes the two for somebody's else, by what they were signed
// with. word is what the tunnel was started with (LetAsk); keys, if any, are what DeriveKeys returned, and are taken
// before the rest. It returns nil if nobody answers.
func Ask(word, method, target, body, keys string) *Answer {
	asking.Lock()
	if asking.of == nil {
		asking.of, asking.end = context.WithCancel(context.Background())
	}
	of := asking.of
	asking.Unlock()
	if keys != "" {
		if a := askPanel(of, word, "POST", "/keys", keys); a == nil || a.Status != http.StatusOK {
			return a
		}
	}
	return askPanel(of, word, method, target, body)
}

func askPanel(ctx context.Context, word, method, target, body string) *Answer {
	r, err := http.NewRequestWithContext(ctx, method, "http://"+yamabiko.PanelAt.String()+target, strings.NewReader(body))
	if err != nil {
		return nil
	}
	r.Header.Set("Authorization", "Bearer "+word)
	said, err := panel.Do(r)
	if err != nil {
		return nil
	}
	defer said.Body.Close()
	b, err := io.ReadAll(said.Body)
	if err != nil {
		return nil
	}
	return &Answer{said.StatusCode, b}
}

// Forget has nobody wait any more for what Ask has asked: each that is under way returns nil.
func Forget() {
	asking.Lock()
	defer asking.Unlock()
	if asking.end != nil {
		asking.end()
		asking.of, asking.end = nil, nil
	}
	panel.CloseIdleConnections()
}
