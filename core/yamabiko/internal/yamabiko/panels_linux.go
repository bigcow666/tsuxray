// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func original(at string) string { return at }

// movedFrom waits until what is at a place is moved or deleted, and says where it is then ("": nowhere, or in the trash).
func movedFrom(at string) (to string, err error) {
	fd, err := unix.Open(at, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", err
	}
	defer unix.Close(fd)
	doorbell, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return "", err
	}
	defer unix.Close(doorbell)
	for _, one := range []string{at, filepath.Dir(at)} { // a file is not told that its folder moves
		if _, err := unix.InotifyAddWatch(doorbell, one, unix.IN_MOVE_SELF|unix.IN_DELETE_SELF|unix.IN_ATTRIB); err != nil {
			return "", err
		}
	}
	for buf := make([]byte, 4<<10); ; {
		var is unix.Stat_t
		if err := unix.Fstat(fd, &is); err != nil || is.Nlink == 0 {
			return "", err
		}
		if to, err = os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd)); err != nil || inTrash(to) || missing(to) {
			return "", err
		}
		if to != at {
			return to, nil
		}
		if _, err := unix.Read(doorbell, buf); err != nil && err != unix.EINTR {
			return "", err
		}
	}
}
