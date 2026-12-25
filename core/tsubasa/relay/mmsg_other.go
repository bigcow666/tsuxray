// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build !linux && !android

package relay

import (
	"errors"
	"net"
)

// No sendmmsg/recvmmsg here: batch paths fall back to one datagram at
// a time, as they always went.
var errBatchWouldBlock = errors.New("relay: batch send would block")

type mmsgScratch struct{}

func (s *mmsgScratch) sendBatchUDP(c *net.UDPConn, bufs [][]byte, segment bool) (int, error) {
	return 0, errBatchWouldBlock
}

type recvScratch struct{}

func (s *recvScratch) recvBatchUDP(c *net.UDPConn, bufs [][]byte, lens []int) (int, error) {
	return 0, nil
}

func gsoRefusedErr(error) bool { return false }
