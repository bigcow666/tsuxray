// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package local

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// program answers GET /look and POST /again, which anybody may have, and /do, which is for who
// may write the configuration.
func program() http.Handler {
	h := http.NewServeMux()
	for _, what := range []string{"GET /look", "/do", "POST /again"} {
		h.HandleFunc(what, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.URL.Path) })
	}
	return Guard(h, "GET /look", "POST /again")
}

// serve has it answer at addr, and gives a client of that and where it is.
func serve(t *testing.T, addr, config string) (*http.Client, string) {
	t.Helper()
	ln, where, err := Listen(addr, config)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: program()}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close() })
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, ln.Addr().Network(), ln.Addr().String())
	}}}, where
}

// a directory whose path is short enough for a socket's
func short(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "l")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// By a socket file all of it is had. At an address and port it is what was named, by the method it
// was named with, and nothing else, however that is written. A page of a site has nothing by either.
func TestWhoMayAskForWhat(t *testing.T) {
	file, _ := serve(t, "unix:"+filepath.Join(short(t), "a.sock"), "")
	port, _ := serve(t, "127.0.0.1:0", "")
	page, own := map[string]string{"Origin": "https://site.example"}, map[string]string{"Origin": "http://localhost:9301", "Sec-Fetch-Site": "same-origin"}
	for _, tc := range []struct {
		method, path, host string
		says               map[string]string
		byFile, atPort     int
	}{
		{"GET", "/look", "localhost", nil, 200, 200},
		{"GET", "/look", "127.0.0.1:9301", own, 200, 200},
		{"GET", "/look", "LOCALHOST:9301", nil, 200, 200},
		{"GET", "/look", "[::1]:9301", nil, 200, 200},
		{"POST", "/again", "localhost", nil, 200, 200},
		{"GET", "/do", "localhost", nil, 200, 403},
		{"POST", "/do", "localhost", own, 200, 403},
		{"POST", "/look", "localhost", nil, 405, 403},
		{"GET", "/again", "localhost", nil, 405, 403},
		{"GET", "/", "localhost", nil, 404, 403},
		{"GET", "/look/", "localhost", nil, 404, 403},
		{"GET", "/look/../do", "localhost", nil, 200, 403},
		{"GET", "/look%2f..%2fdo", "localhost", nil, 404, 403},
		{"GET", "//do", "localhost", nil, 200, 403},
		// A page: by what a browser says of it, and by the name that led here.
		{"GET", "/look", "localhost", page, 403, 403},
		{"POST", "/do", "localhost", page, 403, 403},
		{"GET", "/look", "localhost", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, 403},
		{"GET", "/look", "localhost", map[string]string{"Origin": "null"}, 403, 403},
		{"GET", "/look", "localhost", map[string]string{"Origin": "file://localhost"}, 403, 403},
		{"GET", "/look", "localhost", map[string]string{"Origin": "http://site.example@localhost"}, 403, 403},
		{"GET", "/look", "site.example:9301", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200, 403},
		{"GET", "/look", "localhost.site.example", nil, 200, 403},
		{"GET", "/look", "192.0.2.1:9301", nil, 200, 403},
	} {
		for by, c := range map[*http.Client]int{file: tc.byFile, port: tc.atPort} {
			r, err := http.NewRequest(tc.method, "http://localhost"+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Host = tc.host
			for k, v := range tc.says {
				r.Header.Set(k, v)
			}
			got, err := by.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			got.Body.Close()
			if got.StatusCode != c {
				t.Errorf("%s %s of %s, %v, by the file %v: %d, want %d", tc.method, tc.path, tc.host, tc.says, by == file, got.StatusCode, c)
			}
		}
	}
}

// An address that others can reach is still for this machine alone.
func TestNobodyFromOutside(t *testing.T) {
	for from, want := range map[string]int{"127.0.0.1:5000": 200, "[::1]:5000": 200, "203.0.113.7:5000": 403, "": 403} {
		r := httptest.NewRequest("GET", "http://localhost/look", nil)
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		program().ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("from %q: %d, want %d", from, w.Code, want)
		}
	}
}

// A socket that a run left behind is replaced. One that somebody answers at, and a file that is
// none, stay as they are, and a path too long is said.
func TestTheFileItself(t *testing.T) {
	path := filepath.Join(short(t), "a.sock")
	ln, where, err := Listen("unix:"+path, "")
	if err != nil || where != "unix:"+path {
		t.Fatal(where, err)
	}
	if _, _, err := Listen("unix:"+path, ""); err == nil || !strings.Contains(err.Error(), "another program answers") {
		t.Fatalf("where one answers: %v", err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if ln, _, err = Listen("unix:"+path, ""); err != nil {
		t.Fatalf("over one that was left: %v", err)
	}
	ln.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("after the end the file is there: %v", err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Listen("unix:"+path, ""); err == nil || !strings.Contains(err.Error(), "not a socket") {
		t.Fatalf("over a file: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "mine" {
		t.Fatalf("the file that was there: %q", b)
	}
	if _, _, err := Listen("unix:"+strings.Repeat("d", MaxPath+1), ""); err == nil || !strings.Contains(err.Error(), "a shorter one") {
		t.Fatalf("a path too long: %v", err)
	}
}

// The socket is for who may write the configuration, whatever the program was started with.
func TestTheFileIsForWhoMayWriteTheConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it has the permissions of the directory it is in")
	}
	defer mask(mask(0))
	for _, c := range []struct{ config, socket os.FileMode }{{0, 0o600}, {0o600, 0o600}, {0o644, 0o600}, {0o664, 0o660}} {
		dir := short(t)
		config := filepath.Join(dir, "a.toml")
		if c.config != 0 {
			if err := os.WriteFile(config, nil, c.config); err != nil {
				t.Fatal(err)
			}
		}
		if os.Geteuid() == 0 && c.config != 0 {
			if err := os.Chown(config, 65534, 65534); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, "a.sock")
		ln, _, err := Listen("unix:"+path, config)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Lstat(path)
		if err != nil || fi.Mode().Perm() != c.socket {
			t.Errorf("of a config %v: %v, %v; want %v", c.config, fi.Mode().Perm(), err, c.socket)
		}
		if os.Geteuid() == 0 && c.config != 0 {
			want := 0
			if c.socket == 0o660 {
				want = 65534
			}
			if uid, gid := owner(fi); uid != 65534 || gid != want {
				t.Errorf("of a config %v that is 65534's: %d:%d's", c.config, uid, gid)
			}
		}
		ln.Close()
	}
	// One that is root's to write a program run as anybody has for itself, and need not give away.
	path := filepath.Join(short(t), "a.sock")
	ln, _, err := Listen("unix:"+path, "/etc/passwd")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if fi, err := os.Lstat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("of a config that is root's: %v, %v", fi.Mode().Perm(), err)
	}
}
