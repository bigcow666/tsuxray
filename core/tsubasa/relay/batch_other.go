// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build android || (!linux && !windows)

package relay

import "net"

// batchWriter is Linux's and Windows's; elsewhere there is none and datagrams go
// one at a time. Android satisfies the linux build tag but x/net WriteBatch
// has no sendmmsg there (runtime.GOOS != "linux"), so it sent one datagram
// per call through heavier SendMsg marshalling: strictly dearer than a plain
// UDPConn.Write, with no batching gain. Android therefore takes this path.
type batchWriter struct{}

const joinsUnasked = true

const batchingHere = false

func newBatchWriter(packetWire, *joins) *batchWriter { return nil }

func (b *batchWriter) write([][]byte, []*net.UDPAddr, bool) error { return nil }

func (b *batchWriter) by(*joins) {}

func (b *batchWriter) takeRefusal() error { return nil }
func (b *batchWriter) takeLong() int      { return 0 }

func eopOf(_ [][]byte, _ []*net.UDPAddr, i int) int { return i + 1 }
