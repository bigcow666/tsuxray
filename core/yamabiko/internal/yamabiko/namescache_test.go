// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/AFK-in-RL/yamabiko/internal/names"
)

func TestCacheSealsAndOpensOnlyUnderItsKey(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := []byte(`{"names":"www.bilibili.com"}`)
	sealed, err := sealCache(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("bilibili")) {
		t.Fatal("a name is in the sealed file in clear")
	}
	if got, err := openCache(key, sealed); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("open: %q %v", got, err)
	}
	other := bytes.Repeat([]byte{8}, 32)
	if _, err := openCache(other, sealed); err == nil {
		t.Fatal("opened under another key")
	}
	for i := len(cacheMagic); i < len(sealed); i += 7 {
		bent := append([]byte(nil), sealed...)
		bent[i] ^= 1
		if _, err := openCache(key, bent); err == nil {
			t.Fatalf("opened with byte %d altered", i)
		}
	}
	if _, err := openCache(key, []byte("YNC")); err == nil {
		t.Fatal("opened something too short to be a cache")
	}
	again, _ := sealCache(key, plain)
	if bytes.Equal(again, sealed) {
		t.Fatal("two seals of the same thing are the same: the nonce is not fresh")
	}
}

func TestCacheKeyIsMadeOnceAndGuarded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "names-ybk0.key")
	k1, err := cacheKey(path)
	if err != nil || len(k1) != 32 {
		t.Fatalf("first: %d bytes, %v", len(k1), err)
	}
	k2, err := cacheKey(path)
	if err != nil || !bytes.Equal(k1, k2) {
		t.Fatalf("read again: a different key (%v)", err)
	}
	onDisk, _ := os.ReadFile(path)
	if runtime.GOOS == "windows" {
		if bytes.Contains(onDisk, k1) {
			t.Fatal("the key is on disk as it is: DPAPI did not seal it")
		}
	} else {
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("key file mode %v (%v), want 0600", st.Mode().Perm(), err)
		}
		if st, err := os.Stat(filepath.Dir(path)); err != nil || st.Mode().Perm() != 0o700 {
			t.Fatalf("key directory mode %v (%v), want 0700", st.Mode().Perm(), err)
		}
	}
	// A key file that cannot be read is replaced, not trusted.
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
			t.Fatal(err)
		}
		k3, err := cacheKey(path)
		if err != nil || bytes.Equal(k3, k1) || len(k3) != 32 {
			t.Fatalf("after damage: %v, same as before %v", err, bytes.Equal(k3, k1))
		}
	}
}

func deskWith(t *testing.T, m names.Memory) *names.Desk {
	t.Helper()
	d := names.New(names.Options{})
	if m.Names != nil || m.Sites != nil {
		d.Recall(m)
	}
	return d
}

func TestNamesCacheKeepsWhatProbesFound(t *testing.T) {
	dir := t.TempDir()
	c := &namesCache{data: filepath.Join(dir, "names-ybk0.cache"), keyPath: filepath.Join(dir, "names-ybk0.key"), fingerprint: "fp1"}
	until := time.Now().Add(time.Hour)
	a := deskWith(t, names.Memory{
		Names: []names.Sorted{{Key: "www.bilibili.com", Domestic: true, Until: until}},
		Sites: []names.Sorted{{Key: "bilibili.com", Domestic: true, Until: until}, {Key: "github.com", Until: until}},
	})
	// Nothing new learned since the start: nothing written.
	if err := c.save(a, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.data); !os.IsNotExist(err) {
		t.Fatalf("written with nothing new: %v", err)
	}
	if err := c.save(a, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(c.data)
	if bytes.Contains(raw, []byte("bilibili")) || bytes.Contains(raw, []byte("github")) {
		t.Fatal("a name is in the cache file in clear")
	}

	b := names.New(names.Options{})
	c2 := &namesCache{data: c.data, keyPath: c.keyPath, fingerprint: "fp1"}
	n, err := c2.load(b)
	if err != nil || n != 3 {
		t.Fatalf("load: %d entries, %v", n, err)
	}
	if v, by := b.Try("api.bilibili.com"); v != "domestic" || by != "site" {
		t.Fatalf("after load: %s %s", v, by)
	}
	if v, _ := b.Try("docs.github.com"); v != "foreign" {
		t.Fatalf("after load, a foreign site: %s", v)
	}

	// Made under other probe settings or another China set: not used.
	c3 := &namesCache{data: c.data, keyPath: c.keyPath, fingerprint: "fp2"}
	fresh := names.New(names.Options{})
	if n, err := c3.load(fresh); err == nil || n != 0 {
		t.Fatalf("a cache of another fingerprint was used: %d, %v", n, err)
	}
	if v, _ := fresh.Try("www.bilibili.com"); v != "" {
		t.Fatalf("its findings leaked in: %s", v)
	}
	// No file: nothing, and no complaint.
	c4 := &namesCache{data: filepath.Join(dir, "none.cache"), keyPath: c.keyPath, fingerprint: "fp1"}
	if n, err := c4.load(names.New(names.Options{})); n != 0 || err != nil {
		t.Fatalf("no file: %d, %v", n, err)
	}
}

func TestCacheFingerprintFollowsWhatFindingsDependOn(t *testing.T) {
	nc, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	base := cacheFingerprint(nc, []string{"198.18.0.0/15", "1.0.1.0/24"})
	if base != cacheFingerprint(nc, []string{"1.0.1.0/24", "198.18.0.0/15"}) {
		t.Fatal("the order of the China set changed the fingerprint")
	}
	if base == cacheFingerprint(nc, []string{"198.18.0.0/15"}) {
		t.Fatal("another China set, the same fingerprint")
	}
	other := nc
	other.Subnet = netipPrefix(t, "101.81.0.0/24")
	if base == cacheFingerprint(other, []string{"198.18.0.0/15", "1.0.1.0/24"}) {
		t.Fatal("another probe subnet, the same fingerprint")
	}
	other = nc
	other.Probe = nc.Probe[:1]
	if base == cacheFingerprint(other, []string{"198.18.0.0/15", "1.0.1.0/24"}) {
		t.Fatal("other probe resolvers, the same fingerprint")
	}
	if !nc.Remember {
		t.Fatal("names.remember is on unless turned off")
	}
}

func netipPrefix(t *testing.T, s string) netip.Prefix {
	t.Helper()
	p, err := netip.ParsePrefix(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// With names.remember on, a run takes back what the last kept; turned off,
// what was kept is removed.
func TestNamesRememberOnAndOff(t *testing.T) {
	dir := t.TempDir()
	data, key := filepath.Join(dir, "n.cache"), filepath.Join(dir, "n.key")
	nc, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	first := deskWith(t, names.Memory{Sites: []names.Sorted{{Key: "bilibili.com", Domestic: true, Until: time.Now().Add(time.Hour)}}})
	c := openNamesCache(first, nc, []string{"198.18.0.0/15"}, data, key)
	if c == nil {
		t.Fatal("no cache with names.remember on")
	}
	if err := c.save(first, true); err != nil {
		t.Fatal(err)
	}
	second := names.New(names.Options{})
	if openNamesCache(second, nc, []string{"198.18.0.0/15"}, data, key) == nil {
		t.Fatal("no cache the second time")
	}
	if v, _ := second.Try("www.bilibili.com"); v != "domestic" {
		t.Fatalf("the second run did not take back what the first kept: %q", v)
	}
	off, err := parseNamesConfig(mustDoc(t, "password = \"pw\"\n[names]\nremember = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	third := names.New(names.Options{})
	if openNamesCache(third, off, []string{"198.18.0.0/15"}, data, key) != nil {
		t.Fatal("a cache with names.remember off")
	}
	if v, _ := third.Try("www.bilibili.com"); v != "" {
		t.Fatalf("with names.remember off, the kept findings were used: %q", v)
	}
	for _, p := range []string{data, key} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still there with names.remember off", p)
		}
	}
}
