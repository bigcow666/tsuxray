// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build unix

package local

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func mask(m int) int { return syscall.Umask(m) }

// Nobody else can come by the socket before it is given to who may.
func TestTheFileIsNobodysAtFirst(t *testing.T) {
	defer mask(mask(0))
	path := filepath.Join(short(t), "a.sock")
	ln, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if fi, err := os.Lstat(path); err != nil || fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("made as %v, %v", fi.Mode(), err)
	}
	if was := mask(0); was != 0 {
		t.Fatalf("what is made after it is made with a mask of %o", was)
	}
}

func owner(fi os.FileInfo) (uid, gid int) {
	st := fi.Sys().(*syscall.Stat_t)
	return int(st.Uid), int(st.Gid)
}
