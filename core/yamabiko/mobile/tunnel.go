// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package mobile

import (
	"context"
	"os"
	"sync/atomic"
	"syscall"

	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/sys/unix"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/memory"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/yamabiko/internal/yamabiko"
)

// The adapter mode behind the calls a phone's VPN service makes. The system
// owns the adapter: the service tells the system what the adapter is to have
// (StartTunnel returns it), gives this package each packet the system reads
// from the adapter (InputPacket), and is given each packet for the adapter
// (PacketFlow.WritePacket). It is the same code the command runs with an
// adapter of its own: yamabiko.RunTunnel.
//
// One tunnel runs at a time, and not beside the proxy of Start.

// PacketFlow is the system's adapter, as the VPN service holds it.
type PacketFlow interface {
	// WritePacket gives the system one IP packet for the applications. The
	// bytes are valid during the call alone: an implementation that keeps
	// them copies them.
	WritePacket(packet []byte)
	// ChangeSettings says that the adapter is to be given these from now on, in place of
	// what StartTunnel returned: an exit was chosen where there was none, or none in its
	// place, or without one the machines of the owner's network are others. It is to
	// return soon.
	ChangeSettings(settings string)
	// MemoryLeft is how many more bytes the system lets this process have, 0 where it does not say.
	// It is asked often, and is to return at once.
	MemoryLeft() int64
}

// Limit Go parallelism: the data plane is a few hot goroutines;
// more Ps only add scheduler contention on a phone (2130 measured
// 49.2% at GOMAXPROCS=2 vs 75%+ unlimited in the full shell).
// Retained from the device-verified fast baseline (3872/3876);
// removing it in 3874/3875 coincided with felt regression.
func init() { runtime.GOMAXPROCS(2) }

var tunnel struct {
	sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	in      chan *[]byte
	run     *yamabiko.Tunnel
	dev     *flowDevice
	lastErr string
	word    string // LetAsk
}

// flowDevice is the adapter as yamabiko.RunTunnel reads and writes it.
// With a TUN fd attached (AttachTunFd) packets move straight between the
// kernel and pooled buffers: no per-packet callback, copy or queue. Before
// attachment, writes queue briefly and reads wait, as the adapter is
// established from StartTunnel's settings.
type flowDevice struct {
	in   chan *[]byte // the skid buffer of what the system hands over, each from packets
	last *[]byte      // what ReadPacket gave, its caller's until it reads again
	flow PacketFlow
	wait *time.Timer

	mu     sync.Mutex
	file   *os.File
	rawFd  int
	queued [][]byte
	closed bool
	attach chan struct{}
	pool   sync.Pool
	// idle diagnostics: how the fd wait behaved
	readEagain   atomic.Uint64
	pollCalls    atomic.Uint64
	pollTimeouts atomic.Uint64
	pollErrs     atomic.Uint64
	pollBadRev   atomic.Uint64
	writeEagain  atomic.Uint64
	inPkts       atomic.Uint64
	inBytes      atomic.Uint64
	outPkts      atomic.Uint64
	outByts      atomic.Uint64
	dropped      atomic.Uint64
}

const tunBufSize = 9216 // generous headroom over the 1380 TUN MTU; matches the mux pool

func (d *flowDevice) getBuf() *[]byte {
	if bp, ok := d.pool.Get().(*[]byte); ok {
		return bp
	}
	b := make([]byte, tunBufSize)
	return &b
}

func (d *flowDevice) ReadPacket() ([]byte, error) {
	bp, err := d.ReadPacketOwned()
	if err != nil {
		return nil, err
	}
	pkt := append([]byte(nil), (*bp)...)
	d.pool.Put(bp)
	return pkt, nil
}

// ReadPacketOwned hands the caller a pooled buffer holding one packet;
// ownership moves with it (the mux returns it to its own same-size pool).
func (d *flowDevice) ReadPacketOwned() (*[]byte, error) {
	for {
		d.mu.Lock()
		f, rawFd, closed := d.file, d.rawFd, d.closed
		d.mu.Unlock()
		if closed {
			return nil, relay.ErrNoPacket
		}
		if f != nil {
			bp := d.getBuf()
			var n int
			for {
				var err error
				n, err = f.Read((*bp)[:cap(*bp)])
				if err == nil {
					break
				}
				if errors.Is(err, syscall.EAGAIN) {
					// Poller not engaged for this fd kind: wait in
					// poll, waking on the shared second phase to
					// notice Close.
					d.readEagain.Add(1)
					d.mu.Lock()
					closed = d.closed
					d.mu.Unlock()
					if closed {
						d.pool.Put(bp)
						return nil, relay.ErrNoPacket
					}
					ms := int(time.Until(time.Now().Truncate(time.Second).Add(time.Second)) / time.Millisecond)
					if ms < 1 {
						ms = 1
					}
					d.pollCalls.Add(1)
					fds := []unix.PollFd{{Fd: int32(rawFd), Events: unix.POLLIN}}
					nr, perr := unix.Poll(fds, ms)
					switch {
					case perr != nil:
						// Poll itself failed: retrying at once
						// would spin a core. Back off; a packet
						// waits at most this long, and only
						// while the fd is broken this way.
						d.pollErrs.Add(1)
						time.Sleep(20 * time.Millisecond)
					case nr == 0:
						d.pollTimeouts.Add(1)
					case fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 && fds[0].Revents&unix.POLLIN == 0:
						// Ready only with an error: read would
						// EAGAIN and poll return at once, for
						// ever. Back off the same way.
						d.pollBadRev.Add(1)
						time.Sleep(20 * time.Millisecond)
					}
					continue
				}
				d.pool.Put(bp)
				d.mu.Lock()
				closed = d.closed
				d.mu.Unlock()
				if closed {
					return nil, relay.ErrNoPacket
				}
				return nil, err
			}
			if n == 0 {
				// A zero read retried at once spins; wait as for
				// EAGAIN instead.
				d.readEagain.Add(1)
				d.pollCalls.Add(1)
				fds := []unix.PollFd{{Fd: int32(rawFd), Events: unix.POLLIN}}
				if nr, perr := unix.Poll(fds, 1000); perr != nil {
					d.pollErrs.Add(1)
					time.Sleep(20 * time.Millisecond)
				} else if nr == 0 {
					d.pollTimeouts.Add(1)
				}
				d.pool.Put(bp)
				continue
			}
			*bp = (*bp)[:n]
			d.inPkts.Add(1)
			d.inBytes.Add(uint64(n))
			return bp, nil
		}
		// No fd yet: wait for attachment or an InputPacket, waking on the
		// shared whole-second phase like the other one-second loops.
		select {
		case p := <-d.in:
			bp := d.getBuf()
			*bp = append((*bp)[:0], (*p)...)
			d.inPkts.Add(1)
			d.inBytes.Add(uint64(len(*p)))
			packets.Put(p)
			return bp, nil
		default:
		}
		d.wait.Reset(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
		select {
		case p := <-d.in:
			d.wait.Stop()
			bp := d.getBuf()
			*bp = append((*bp)[:0], (*p)...)
			d.inPkts.Add(1)
			d.inBytes.Add(uint64(len(*p)))
			packets.Put(p)
			return bp, nil
		case <-d.attach:
			d.wait.Stop()
		case <-d.wait.C:
			return nil, relay.ErrNoPacket
		}
	}
}

func (d *flowDevice) WritePacket(pkt []byte) error {
	d.mu.Lock()
	f, rawFd, closed := d.file, d.rawFd, d.closed
	if f == nil && !closed {
		if d.flow != nil {
			d.mu.Unlock()
			d.flow.WritePacket(pkt)
			d.outPkts.Add(1)
			d.outByts.Add(uint64(len(pkt)))
			return nil
		}
		if len(d.queued) < 512 {
			d.queued = append(d.queued, append([]byte(nil), pkt...))
		} else {
			d.dropped.Add(1)
		}
		d.mu.Unlock()
		return nil
	}
	d.mu.Unlock()
	if closed || f == nil {
		d.dropped.Add(1)
		return nil
	}
	for {
		_, err := f.Write(pkt)
		if err == nil {
			break
		}
		if errors.Is(err, syscall.EAGAIN) {
			d.writeEagain.Add(1)
			d.pollCalls.Add(1)
			fds := []unix.PollFd{{Fd: int32(rawFd), Events: unix.POLLOUT}}
			if nr, perr := unix.Poll(fds, 1000); perr != nil {
				d.pollErrs.Add(1)
				time.Sleep(20 * time.Millisecond)
			} else if nr == 0 {
				d.pollTimeouts.Add(1)
			} else if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 && fds[0].Revents&unix.POLLOUT == 0 {
				d.pollBadRev.Add(1)
				time.Sleep(20 * time.Millisecond)
			}
			d.mu.Lock()
			closed = d.closed
			d.mu.Unlock()
			if closed {
				d.dropped.Add(1)
				return nil
			}
			continue
		}
		return err
	}
	d.outPkts.Add(1)
	d.outByts.Add(uint64(len(pkt)))
	return nil
}

func (d *flowDevice) Close() error {
	d.mu.Lock()
	d.closed = true
	f := d.file
	d.file = nil
	d.mu.Unlock()
	if f != nil {
		return f.Close()
	}
	return nil
}

// attachFd takes ownership of fd (the caller must not close it), flushes
// anything queued before the adapter existed, and wakes the reader.
func (d *flowDevice) attachFd(fd int) error {
	// Nonblocking so Go's poller owns the wait: Close then unblocks a
	// parked read, and a full TUN queue parks the writer instead of
	// spinning or dropping.
	if err := syscall.SetNonblock(fd, true); err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "tun")
	if f == nil {
		return errors.New("bad tun fd")
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		_ = f.Close()
		return errors.New("tunnel is stopping")
	}
	old := d.file
	d.file = f
	d.rawFd = fd
	queued := d.queued
	d.queued = nil
	d.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	for _, pkt := range queued {
		_ = d.WritePacket(pkt)
	}
	select {
	case d.attach <- struct{}{}:
	default:
	}
	return nil
}

// StartTunnel runs the tunnel a configuration describes (yamabiko's own TOML
// for the adapter mode: tun-addr and no socks-listen) over flow, and returns
// once the tunnel is up, with what the system's adapter is to be given, as
// JSON: {"address", "prefix", "mtu", "dns": [...], "outside": [...], "ipv6"},
// and "address6" and "prefix6" where the config has IPv6 carried.
// outside lists the IPv4 networks to keep outside the adapter. Where there is no exit
// (exits = []), "inside" lists all that is to come in: the other machines of the owner's
// network and what is behind them; and dns is to be asked for names that end in one of
// "names" alone. stateDir is a directory of the application's own where what the names
// desk's probes found, the copies of the lists named by address and what this phone has of
// the network are kept between runs; empty keeps nothing, and fetches no list.
//
// The network is seen to by TunnelControl, as from the panel: GET /mesh, POST /mesh/join,
// GET /at/NAME/... (docs/how-it-works.md).
//
// It returns an error, and leaves nothing running, if the configuration is
// wrong, if a tunnel is running already, or if the tunnel has not come up
// within twenty seconds.
func StartTunnel(config, stateDir string, flow PacketFlow) (string, error) {
	// flow may be nil when the caller attaches a TUN fd instead.
	tunnel.Lock()
	if tunnel.cancel != nil {
		tunnel.Unlock()
		return "", errors.New("a tunnel is running already: stop it first")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	in := make(chan *[]byte, 512)
	tunnel.cancel, tunnel.done, tunnel.in, tunnel.run, tunnel.lastErr = cancel, done, in, nil, ""
	word := tunnel.word
	tunnel.Unlock()

	wait := time.NewTimer(time.Hour)
	wait.Stop()
	dev := &flowDevice{in: in, flow: flow, wait: wait, attach: make(chan struct{}, 1)}
	tunnel.Lock()
	if tunnel.done == done {
		tunnel.dev = dev
	}
	tunnel.Unlock()
	last := leaveWord(stateDir)
	// The memory watch is the phone VPN's (flow reports what the system
	// leaves it). With no flow the caller attaches a TUN fd instead and
	// sets its own limit (SetMemoryLimit); do not impose the untold cap.
	stopWatching := func() {}
	if flow != nil {
		stopWatching = watchMemory(flow.MemoryLeft, last.tell)
	}
	type up struct {
		settings yamabiko.TunnelSettings
		run      *yamabiko.Tunnel
	}
	ready := make(chan up, 1)
	failed := make(chan error, 1)
	go func() {
		err := yamabiko.RunTunnel(ctx, []byte(config), dev, yamabiko.TunnelOptions{StateDir: stateDir, Changed: func(s yamabiko.TunnelSettings) {
			if flow != nil {
				if b, err := json.Marshal(s); err == nil {
					flow.ChangeSettings(string(b))
				}
			}
		}, Word: word, Keys: func(keys []byte) error { return PrimeKeys(string(keys)) }}, func(s yamabiko.TunnelSettings, t *yamabiko.Tunnel) { ready <- up{s, t} })
		tunnel.Lock()
		if tunnel.done == done { // not stopped and started again meanwhile
			tunnel.cancel, tunnel.in, tunnel.run, tunnel.dev = nil, nil, nil, nil
			if err != nil {
				tunnel.lastErr = err.Error()
			}
		}
		tunnel.Unlock()
		stopWatching()
		last.ended()
		failed <- err
		close(done)
	}()

	select {
	case u := <-ready:
		tunnel.Lock()
		if tunnel.done == done {
			tunnel.run = u.run
		}
		tunnel.Unlock()
		b, err := json.Marshal(u.settings)
		if err != nil {
			cancel()
			<-done
			return "", err
		}
		return string(b), nil
	case err := <-failed:
		if err == nil {
			err = errors.New("the tunnel ended before it was up")
		}
		return "", err
	case <-time.After(startWait):
		cancel()
		<-done
		return "", errors.New("the tunnel did not come up in " + startWait.String())
	}
}

// InputPacket takes one IP packet the system read from the adapter. With no
// tunnel running, or one that is not keeping up, the packet is dropped.
func InputPacket(packet []byte) {
	if len(packet) == 0 {
		return
	}
	tunnel.Lock()
	in := tunnel.in
	tunnel.Unlock()
	if in == nil || len(packet) > brief && !memory.Take(len(packet)) {
		return
	}
	b := packets.Get().(*[]byte)
	*b = append((*b)[:0], packet...) // the caller's bytes are its own again after the call
	select {
	case in <- b:
	default:
		packets.Put(b)
	}
}

const brief = 256 // an acknowledgement, say, that lets go of more than it takes

// packets is room for those of the applications.
var packets = sync.Pool{New: func() any { b := make([]byte, 0, 1600); return &b }}

// StopTunnel ends the tunnel and returns when it has ended. It does nothing
// when none is running.
func StopTunnel() {
	tunnel.Lock()
	cancel, done, dev := tunnel.cancel, tunnel.done, tunnel.dev
	tunnel.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if dev != nil {
		_ = dev.Close() // unblocks a read parked on the TUN fd
	}
	<-done
}

// StartTunnelFd is StartTunnel for a caller that will attach the TUN fd
// with AttachTunFd once the adapter is established from the settings.
func StartTunnelFd(config, stateDir string) (string, error) {
	return StartTunnel(config, stateDir, nil)
}

// AttachTunFd hands the established TUN fd to the running tunnel. Ownership
// moves: the caller must not close it. Packets then move directly between
// the kernel and the core, with no per-packet callback or copy.
func AttachTunFd(fd int) error {
	tunnel.Lock()
	dev := tunnel.dev
	tunnel.Unlock()
	if dev == nil {
		return errors.New("no tunnel running")
	}
	return dev.attachFd(fd)
}

// PacketStats reports TUN packet/byte counters as JSON, for the shell's
// monitor: {"in_packets","in_bytes","out_packets","out_bytes","dropped"}.
func PacketStats() string {
	tunnel.Lock()
	dev := tunnel.dev
	tunnel.Unlock()
	var inP, inB, outP, outB, drop uint64
	if dev != nil {
		inP, inB = dev.inPkts.Load(), dev.inBytes.Load()
		outP, outB, drop = dev.outPkts.Load(), dev.outByts.Load(), dev.dropped.Load()
	}
	// The Android TUN path (StartTun) crosses androidPacketIO, not the
	// flowDevice above: its counters are the ones that move there.
	aInP, aInB, aOutP, aOutB := yamabiko.TunPacketStats()
	inP, inB, outP, outB = inP+aInP, inB+aInB, outP+aOutP, outB+aOutB
	drop += yamabiko.TunDropped()
	out := map[string]uint64{
		"in_packets": inP, "in_bytes": inB,
		"out_packets": outP, "out_bytes": outB, "dropped": drop,
	}
	if dev != nil {
		out["fd_read_eagain"] = dev.readEagain.Load()
		out["fd_poll_calls"] = dev.pollCalls.Load()
		out["fd_poll_timeouts"] = dev.pollTimeouts.Load()
		out["fd_poll_errs"] = dev.pollErrs.Load()
		out["fd_poll_badrevents"] = dev.pollBadRev.Load()
		out["fd_write_eagain"] = dev.writeEagain.Load()
	}
	for k, v := range relay.IdleCounters() {
		out[k] = v
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	out["goroutines"] = uint64(runtime.NumGoroutine())
	out["gc_cycles"] = uint64(ms.NumGC)
	out["heap_alloc"] = ms.HeapAlloc
	out["total_alloc"] = ms.TotalAlloc
	b, _ := json.Marshal(out)
	return string(b)
}

// TunnelRunning reports whether a tunnel is running.
func TunnelRunning() bool {
	tunnel.Lock()
	defer tunnel.Unlock()
	return tunnel.cancel != nil
}

// TunnelLastError says why the tunnel last ended by itself, or nothing if it
// has not.
func TunnelLastError() string {
	tunnel.Lock()
	defer tunnel.Unlock()
	return tunnel.lastErr
}

// TunnelControl asks the running tunnel about itself, or tells it to change,
// as a local program asks yamabiko's control address: method and target are
// those of the request ("GET", "/status"; "POST", "/switch?exit=NAME";
// "POST", "/switch?exit=NAME&lane=LANE"; "GET", "/names"), body its body. No
// port is opened for this. With no tunnel running the status is 503.
func TunnelControl(method, target, body string) *Answer {
	tunnel.Lock()
	run := tunnel.run
	tunnel.Unlock()
	if run == nil {
		return &Answer{503, []byte("no tunnel is running")}
	}
	return answerOf(run, method, target, body)
}

// Answer is what was answered: the HTTP status, and the body.
type Answer struct {
	Status int
	Body   []byte
}

func answerOf(of *yamabiko.Tunnel, method, target, body string) *Answer {
	status, answer := of.Control(method, target, []byte(body))
	return &Answer{status, answer}
}

var settings struct {
	sync.Mutex
	path string
	of   *yamabiko.Tunnel
}

// Settings asks about the configuration that the application keeps in the file at path, or has it
// changed, as TunnelControl asks a tunnel: "/config", "/config/fields" (what a form has), "/subscription",
// "/nodes" (each server tried), "/switch?exit=NAME" and "&lane=LANE" (what is chosen for the next start),
// and "/qr". It is answered in the calling process, with a tunnel running in another or none: it derives
// the keys of the passwords, which a VPN service has not the memory for. One that runs is given what has
// changed by TunnelControl("POST", "/take", the configuration), and the keys before that (PrimeKeys); what
// that says is what of it waits for the next start, as "settings" of "/status" does.
func Settings(path, method, target, body string) *Answer {
	settings.Lock()
	if settings.of == nil || settings.path != path {
		settings.path, settings.of = path, yamabiko.Settings(path)
	}
	of := settings.of
	settings.Unlock()
	return answerOf(of, method, target, body)
}

// FirstConfig is a configuration made from what a person has pasted: the links of
// servers, the address of a subscription, which is fetched, or nothing, for a phone that
// goes out by no exit until one is chosen. home is the country whose networks stay
// outside the tunnel, as its two letters.
func FirstConfig(pasted, home string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), startWait)
	defer cancel()
	return yamabiko.FirstConfig(ctx, pasted, home, "")
}

// DeriveKeys derives the key of every password a configuration names and
// returns them as JSON, each password with its key in base64. A derivation
// takes 64 MiB, more than a VPN service may use: the application derives the
// keys and hands them to its service, which gives them to PrimeKeys before
// StartTunnel.
func DeriveKeys(config string) (string, error) {
	keys, err := yamabiko.DeriveKeys([]byte(config))
	if err != nil {
		return "", err
	}
	out := make(map[string]string, len(keys))
	for password, key := range keys {
		out[password] = base64.StdEncoding.EncodeToString(key)
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// PrimeKeys takes what DeriveKeys returned in another process: the passwords
// in it are not derived again in this one.
func PrimeKeys(keys string) error {
	var in map[string]string
	if err := json.Unmarshal([]byte(keys), &in); err != nil {
		return errors.New("the keys are not what DeriveKeys returns: " + err.Error())
	}
	out := make(map[string][]byte, len(in))
	for password, enc := range in {
		key, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			return errors.New("a key is not in base64")
		}
		out[password] = key
	}
	return yamabiko.PrimeKeys(out)
}

// SetMemoryLimit tells the Go runtime how much memory this process is to keep
// within, in megabytes: it then collects sooner as that is neared. A VPN
// service is stopped by the system when it passes its allowance, so it gives a
// figure some way under that. Zero or less sets no limit.
func SetMemoryLimit(megabytes int) {
	if megabytes <= 0 {
		debug.SetMemoryLimit(1<<63 - 1)
		return
	}
	debug.SetMemoryLimit(int64(megabytes) << 20)
}

// StackSummary samples every goroutine's stack once and counts, per
// goroutine, its state and first non-runtime frame. On-demand idle
// diagnostics for the shell monitor: a spinning loop shows up runnable
// in the same frame sample after sample. Wakes nothing by itself.
func StackSummary() string {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	frames := map[string]uint64{}
	states := map[string]uint64{}
	var goroutines uint64
	for _, block := range strings.Split(string(buf[:n]), "\n\n") {
		lines := strings.Split(block, "\n")
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "goroutine ") {
			continue
		}
		goroutines++
		state := ""
		if i := strings.Index(lines[0], "["); i >= 0 {
			if j := strings.Index(lines[0][i:], "]"); j > 0 {
				state = lines[0][i+1 : i+j]
			}
		}
		if comma := strings.Index(state, ","); comma >= 0 {
			state = state[:comma]
		}
		states[state]++
		frame := "?"
		for _, line := range lines[1:] {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "created by ") {
				continue
			}
			if strings.Contains(line, "(") && !strings.HasPrefix(line, "/") {
				fn := line[:strings.Index(line, "(")]
				if strings.HasPrefix(fn, "runtime.") || strings.HasPrefix(fn, "internal/") {
					continue
				}
				frame = fn
				break
			}
		}
		frames[state+" "+frame]++
	}
	b, _ := json.Marshal(map[string]any{
		"goroutines": goroutines, "states": states, "frames": frames,
	})
	return string(b)
}
