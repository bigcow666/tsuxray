// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build linux

package yamabiko

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// dupFd duplicates the caller's descriptor (close-on-exec), so the run
// owns the copy it reads, writes and closes, and the original — Java's
// ParcelFileDescriptor — is never closed under its owner. Android builds
// carry the linux tag, so this is the Android path too.
//
// The duplicate is made non-blocking, which os.NewFile requires before
// it will put a descriptor in the runtime poller and honour read
// deadlines on it; without that, a read with nothing to read blocks
// past the run's end and stopping hangs. O_NONBLOCK is a property of
// the open file description the duplicate shares with the original, so
// the original becomes non-blocking too: the application does not read
// or write the descriptor while the core has it, and closes it after.
func dupFd(fd int) (int, error) {
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if err := unix.SetNonblock(dup, true); err != nil {
		unix.Close(dup)
		return -1, err
	}
	return dup, nil
}

// writevFile gathers hdr+payload into one packet on the TUN fd.
// The iovec is built on the stack and the syscall made directly:
// unix.Writev of a [][]byte literal allocated the slice and its
// iovec array for every segment of a download. Semantics are
// Writev's: one call, its error as it comes (a full TUN queue's
// EAGAIN drops the packet; retransmission repairs it), the count
// unexamined -- a TUN packet goes whole or not at all.
func writevFile(f interface{ Fd() uintptr }, hdr, payload []byte) error {
	var iovs [2]unix.Iovec
	iovs[0].Base = unsafe.SliceData(hdr)
	iovs[0].Len = uint64(len(hdr))
	iovs[1].Base = unsafe.SliceData(payload)
	iovs[1].Len = uint64(len(payload))
	_, _, errno := syscall.Syscall(unix.SYS_WRITEV, f.Fd(),
		uintptr(unsafe.Pointer(&iovs[0])), 2)
	runtime.KeepAlive(hdr)
	runtime.KeepAlive(payload)
	if errno != 0 {
		return errno
	}
	return nil
}
