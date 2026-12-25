// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build linux || android

package relay

import (
	"encoding/binary"
	"errors"
	"net"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// sendmmsg/recvmmsg on a connected UDP socket, for the client's batch
// paths. x/net's WriteBatch is a stub on Android (its socket package is
// linux-only), so the system calls are made directly. The socket is
// Go's, non-blocking under the netpoller: sends go MSG_DONTWAIT and a
// would-block remainder falls back to ordinary writes, which wait as
// they always did; a receive batch's first datagram is an ordinary
// read (deadline and poller honoured) and recvmmsg only drains what is
// already there. Nothing waits longer, and nothing is reordered within
// the socket, against sending and reading one at a time.

// errBatchWouldBlock: the socket would block; what was not sent is the
// caller's to send the ordinary way.
var errBatchWouldBlock = errors.New("relay: batch send would block")

// mmsgScratch is the reusable message/iovec/control storage of one
// batch sender. One goroutine at a time (batchState's mutex).
type mmsgScratch struct {
	msgs []unix.Mmsghdr
	iovs []unix.Iovec
	oob  []byte
	span []int // datagrams each message carries (a segmented run: several)
}

// sendBatchUDP sends bufs on c in as few sendmmsg calls as it takes,
// segmented runs (UDP GSO) only if segment. It returns how many
// datagrams went; on errBatchWouldBlock the rest are unsent and no
// other error is implied. Any other error may leave the count short.
func (s *mmsgScratch) sendBatchUDP(c *net.UDPConn, bufs [][]byte, segment bool) (int, error) {
	s.msgs = s.msgs[:0]
	s.iovs = s.iovs[:0]
	s.oob = s.oob[:0]
	s.span = s.span[:0]
	space := unix.CmsgSpace(2)
	for i := 0; i < len(bufs); {
		j := i + 1
		if segment && len(bufs[i]) >= clientGsoMinSize {
			// A run, as batch_linux.go cuts them for the server: one
			// size but for a shorter last, short, full-size only.
			size, total := len(bufs[i]), len(bufs[i])
			for j < len(bufs) && j-i < clientGsoMaxSegments &&
				len(bufs[j]) <= size && len(bufs[j]) >= clientGsoMinSize && total+len(bufs[j]) <= clientGsoMaxBytes {
				total += len(bufs[j])
				j++
				if len(bufs[j-1]) < size {
					break // a shorter one ends a run
				}
			}
		}
		iovAt := len(s.iovs)
		for _, b := range bufs[i:j] {
			var iov unix.Iovec
			if len(b) > 0 {
				iov.Base = &b[0]
				iov.SetLen(len(b))
			}
			s.iovs = append(s.iovs, iov)
		}
		var m unix.Mmsghdr
		m.Hdr.Iov = &s.iovs[iovAt]
		m.Hdr.SetIovlen(j - i)
		if j-i > 1 {
			start := len(s.oob)
			s.oob = append(s.oob, make([]byte, space)...)
			putSegmentSizeMmsg(s.oob[start:], len(bufs[i]))
			m.Hdr.Control = &s.oob[start]
			m.Hdr.SetControllen(space)
		}
		s.msgs = append(s.msgs, m)
		s.span = append(s.span, j-i)
		i = j
	}
	// Iovec and control pointers were taken into slices that grew after
	// them: repoint every message at the final storage.
	iovAt, oobAt := 0, 0
	for k := range s.msgs {
		s.msgs[k].Hdr.Iov = &s.iovs[iovAt]
		iovAt += s.span[k]
		if s.span[k] > 1 {
			s.msgs[k].Hdr.Control = &s.oob[oobAt]
			oobAt += space
		}
	}
	sent := 0
	msgs := s.msgs
	span := s.span
	var opErr error
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	cerr := raw.Control(func(fd uintptr) {
		for len(msgs) > 0 {
			n, _, errno := unix.Syscall6(unix.SYS_SENDMMSG, fd,
				uintptr(unsafe.Pointer(&msgs[0])), uintptr(len(msgs)),
				uintptr(unix.MSG_DONTWAIT), 0, 0)
			if errno == unix.EINTR {
				continue
			}
			if int(n) > 0 {
				for _, k := range span[:n] {
					sent += k
				}
				msgs, span = msgs[n:], span[n:]
			}
			if errno != 0 {
				if errno == unix.EAGAIN || errno == unix.EWOULDBLOCK {
					opErr = errBatchWouldBlock
				} else {
					opErr = errno
				}
				return
			}
			if n == 0 {
				opErr = errBatchWouldBlock
				return
			}
		}
	})
	if cerr != nil {
		return sent, cerr
	}
	return sent, opErr
}

// recvScratch is one wire reader's reusable recvmmsg storage.
type recvScratch struct {
	msgs [recvBatchMax]unix.Mmsghdr
	iovs [recvBatchMax]unix.Iovec
	raw  syscall.RawConn // cached: SyscallConn a drain was a lookup a batch
}

// recvBatchUDP drains up to len(bufs) datagrams already waiting on c
// into bufs[0:] with one recvmmsg, returning their lengths in lens.
// It never waits: nothing waiting is (0, nil).
func (s *recvScratch) recvBatchUDP(c *net.UDPConn, bufs [][]byte, lens []int) (int, error) {
	if len(bufs) == 0 {
		return 0, nil
	}
	msgs := s.msgs[:len(bufs)]
	iovs := s.iovs[:len(bufs)]
	clear(msgs)
	clear(iovs)
	for i, b := range bufs {
		if len(b) > 0 {
			iovs[i].Base = &b[0]
			iovs[i].SetLen(len(b))
		}
		msgs[i].Hdr.Iov = &iovs[i]
		msgs[i].Hdr.SetIovlen(1)
	}
	if s.raw == nil {
		raw, err := c.SyscallConn()
		if err != nil {
			return 0, err
		}
		s.raw = raw
	}
	got := 0
	var opErr error
	cerr := s.raw.Control(func(fd uintptr) {
		for {
			n, _, errno := unix.Syscall6(unix.SYS_RECVMMSG, fd,
				uintptr(unsafe.Pointer(&msgs[0])), uintptr(len(msgs)),
				uintptr(unix.MSG_DONTWAIT), 0, 0)
			if errno == unix.EINTR {
				continue
			}
			if int(n) > 0 {
				got = int(n)
				for i := 0; i < got; i++ {
					lens[i] = int(msgs[i].Len)
				}
			}
			if errno != 0 && errno != unix.EAGAIN && errno != unix.EWOULDBLOCK {
				opErr = errno
			}
			return
		}
	})
	if cerr != nil {
		return got, cerr
	}
	return got, opErr
}

// putSegmentSizeMmsg writes a UDP_SEGMENT control message for segments of
// size bytes into c, which holds CmsgSpace(2). (batch_linux.go has the
// server's; that file is linux-only and Android needs this one.)
func putSegmentSizeMmsg(c []byte, size int) {
	h := (*unix.Cmsghdr)(unsafe.Pointer(&c[0]))
	h.Level = unix.SOL_UDP
	h.Type = unix.UDP_SEGMENT
	h.SetLen(unix.CmsgLen(2))
	binary.NativeEndian.PutUint16(c[unix.CmsgLen(0):], uint16(size))
}

// gsoRefusedErr says whether a send failed for want of segmentation.
func gsoRefusedErr(err error) bool {
	return errors.Is(err, unix.EIO) || errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EMSGSIZE)
}
