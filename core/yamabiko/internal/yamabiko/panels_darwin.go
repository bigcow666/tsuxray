// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// original is where an application is that runs from a place that macOS has made for it, as with one that was opened where it was downloaded to: what is
// mounted there is the application (App Translocation).
func original(at string) string {
	var is unix.Statfs_t
	if unix.Statfs(at, &is) != nil || unix.ByteSliceToString(is.Fstypename[:]) != "nullfs" {
		return at
	}
	from := unix.ByteSliceToString(is.Mntfromname[:])
	if in, ok := strings.CutPrefix(at, unix.ByteSliceToString(is.Mntonname[:])+"/d/"+filepath.Base(from)); ok {
		return from + in
	}
	return at
}

// movedFrom waits until what is at a place is moved or deleted, and says where it is then ("": nowhere, or in the trash).
func movedFrom(at string) (to string, err error) {
	fd, err := unix.Open(at, unix.O_EVTONLY|unix.O_CLOEXEC, 0) // which keeps no volume from being ejected
	if err != nil {
		return "", err
	}
	defer unix.Close(fd)
	q, err := unix.Kqueue()
	if err != nil {
		return "", err
	}
	defer unix.Close(q)
	on, doorbell := make([]unix.Kevent_t, 1), make([]unix.Kevent_t, 1)
	unix.SetKevent(&on[0], fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR)
	on[0].Fflags = unix.NOTE_DELETE | unix.NOTE_RENAME | unix.NOTE_REVOKE
	for n := 0; n == 0; {
		if n, err = unix.Kevent(q, on, doorbell, nil); err != nil && err != unix.EINTR {
			return "", err
		}
	}
	if doorbell[0].Fflags&unix.NOTE_REVOKE != 0 {
		return "", syscall.ENXIO // its volume is gone, and may come back
	}
	if doorbell[0].Fflags&unix.NOTE_DELETE != 0 {
		return "", nil
	}
	path := make([]byte, unix.PathMax)
	if err := unix.FcntlFstore(uintptr(fd), unix.F_GETPATH, (*unix.Fstore_t)(unsafe.Pointer(&path[0]))); err != nil {
		return "", nil
	}
	if to = unix.ByteSliceToString(path); inTrash(to) {
		return "", nil
	}
	return to, nil
}
