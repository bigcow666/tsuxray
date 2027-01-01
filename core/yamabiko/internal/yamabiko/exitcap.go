// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"errors"
	"log"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/AFK-in-RL/yamabiko/internal/names"
)

// Exit address-family capability (3887 Part C, Martha's
// wrong-convergence second half). Forcing a pure-v6 exit back
// to IPv4 is the wrong convergence: AAAA is retained, the local
// DNS layer answers by what the exit can actually dial, and a
// v4-only destination on a pure-v6 exit fails explicitly —
// without DNS64+NAT64 there is no complete client-side answer
// for it, and none is assumed here (no synthesis, no well-known
// NAT64 prefix guessed).
//
// Capability knowledge is still the manual mark
// (android.pure-v6 / x-pure-v6=1) plus route.ipv6; there is no
// active probe stream. What is added is passive evidence: an
// unmarked exit whose v4 stream dials keep failing while v6
// dials succeed (or while AAAA is being forced back to v4) is
// called out in the log as suspected pure-v6, with the mark as
// the remedy, instead of silently forcing v4 forever. Nothing
// is auto-marked and no route changes by itself.
type exitCapability int

const (
	// exitCapUnknown: unmarked, IPv6 blocked or direct. The
	// exit is presumed v4-capable (today's behaviour); the
	// passive detector below watches for evidence otherwise.
	exitCapUnknown exitCapability = iota
	// exitCapV6Tunnel: unmarked, route.ipv6=tunnel. Both
	// families are answered and tunnelled; a pure-v6 exit in
	// this state keeps its AAAA but its v4 dials fail, which
	// the detector reports.
	exitCapV6Tunnel
	// exitCapPureV6: marked pure-v6 exit, no IPv4 egress.
	// AAAA/SVCB retained, tunnel DNS asked of a v6 resolver
	// (3886), A for tunnel-placed names answered NODATA
	// locally, and tunnel-placed v4 destinations refused at
	// once and explicitly.
	exitCapPureV6
)

func (r *androidRouter) exitCapability() exitCapability {
	switch {
	case r.pureV6:
		return exitCapPureV6
	case r.ipv6 == routeIPv6Tunnel:
		return exitCapV6Tunnel
	default:
		return exitCapUnknown
	}
}

// dnsNoDataForExit says whether the local DNS layer answers
// this question NODATA because of the exit's capability. Only
// one case: an A question for a tunnel-placed name on a marked
// pure-v6 exit. The answer would name an address the exit
// cannot dial; handing it out only buys a fake local SYN-ACK
// and a late reset. NODATA (with the SOA negative cache the
// AAAA path already uses) fails the v4 leg at once and lets
// Happy Eyeballs settle on AAAA; a v4-only name then fails at
// DNS, explicitly, which is the truth without DNS64/NAT64.
//
// Kept passing, deliberately:
//   - AAAA/SVCB on a pure-v6 exit: retained (3886). An SVCB
//     ipv4hint may still send a v4 attempt; it is refused
//     explicitly at connect time below.
//   - A for manual-direct and smart-direct names: placed
//     direct, reached by the phone's own v4 egress.
//   - A for an unruled name in split mode: its answer may
//     classify direct by address range; a proxy-placed result
//     is refused explicitly at connect time below.
//   - A asked of a private or manually ruled resolver: that
//     resolver's placement is the user's own (LAN names).
//   - Everything on an unknown or v6-tunnel exit: A passes,
//     AAAA follows route.ipv6 as before.
func dnsNoDataForExit(cap exitCapability, mode androidMode, verdict names.Verdict, smartDirect bool, qtype uint16, resolverRuled bool) bool {
	if cap != exitCapPureV6 || qtype != 1 || resolverRuled {
		return false
	}
	if verdict == names.Proxy {
		return true
	}
	return verdict == names.None && !smartDirect && mode == androidGlobal
}

// exitCapDNSHandled answers a steered UDP DNS question in
// place when dnsNoDataForExit says so, and reports handled.
func (r *androidRouter) exitCapDNSHandled(pkt, payload []byte, dst netip.Addr, verdict names.Verdict, smartDirect bool, qtype uint16) bool {
	if qtype != 1 || r.exitCapability() != exitCapPureV6 {
		return false // the common path pays no rule scan
	}
	resolverRuled := privateRanges.contains(dst) || r.manual.cidrVerdict(dst) != names.None
	if !dnsNoDataForExit(r.exitCapability(), r.mode, verdict, smartDirect, qtype, resolverRuled) {
		return false
	}
	r.nDrop.Add(1)
	reply := dnsNoDataReply(pkt, payload)
	if reply == nil || r.writeBack == nil || r.writeBack(reply) != nil {
		r.nWriteBackFail.Add(1)
		r.exitCapLog("A查询NODATA写回失败(问的解析器", dst)
		return true
	}
	r.exitCapLog("A查询本地NODATA(问的解析器", dst)
	return true
}

// refusePureV6V4 refuses a tunnel-placed IPv4 packet on a
// marked pure-v6 exit, at the SYN or first datagram, with an
// explicit reset/unreachable and a log line naming the cause.
// The alternative — handing it to the stream engine — fakes a
// local SYN-ACK, wins Happy Eyeballs against the working v6
// leg, and resets late when the exit's v4 dial fails: a
// v4-only site looks connected-then-broken instead of plainly
// unreachable, and a dual-stack site pays the detour.
//
// Private destinations and the adapter's own tunnel network
// are left to try: a pure-v6-WAN server may still reach its
// own LAN, and the tunnel subnet is the far end itself.
// Direct-placed traffic never reaches here (RouteOutbound
// places it first), so split/direct v4 keeps working.
func (r *androidRouter) refusePureV6V4(pkt []byte, dst netip.Addr) bool {
	if !r.pureV6 || privateRanges.contains(dst) {
		return false
	}
	if r.own4.IsValid() && r.own4.Contains(dst) {
		return false
	}
	r.nDrop.Add(1)
	if reply := reset4(pkt); reply != nil {
		// TCP: a reset is not bucket-limited, as with the
		// orphan and manual-block refusals.
		if r.writeBack == nil || r.writeBack(reply) != nil {
			r.nWriteBackFail.Add(1)
			r.exitCapLog("v4重置写回失败", dst)
			return true
		}
		r.exitCapLog("v4重置", dst)
		return true
	}
	if _, dstPort, _, ok := udpPayload(pkt); ok {
		if dstPort.Port() == 443 {
			// QUIC stays the official VN's business downstream
			// (no ICMP graft for QUIC): VN forces the TCP
			// fallback, whose v4 SYN is refused above at once.
			return false
		}
		reply, bucketDropped := r.refuse4(pkt)
		if bucketDropped {
			r.nRefuseBucketDropped.Add(1)
			r.exitCapLog("v4拒绝限速桶已空", dst)
			return true
		}
		if reply == nil || r.writeBack == nil || r.writeBack(reply) != nil {
			r.nWriteBackFail.Add(1)
			r.exitCapLog("v4不可达写回失败", dst)
			return true
		}
		r.exitCapLog("v4不可达", dst)
		return true
	}
	r.exitCapLog("v4丢弃", dst)
	return true
}

// exitCapState is the passive suspected-pure-v6 detector plus
// the pure-v6 refusal log aggregation. Its own mutex: the
// stream-result hook runs on dial goroutines, not packets.
type exitCapState struct {
	mu          sync.Mutex
	windowStart time.Time
	v4FailDst   map[netip.Addr]bool // distinct v4 destinations whose stream dial failed
	v4Fails     int
	v4OK        int
	v6OK        int
	aaaaForced  int // AAAA/SVCB answered NODATA under IPv6 block
	lastWarn    time.Time
	refuseLogAt time.Time
	refuseHeld  int
}

const (
	exitCapWindow     = 10 * time.Minute // evidence window for the detector
	exitCapWarnEvery  = 30 * time.Minute // at most one suspected-pure-v6 line per this
	exitCapMaxFailDst = 128              // bound on the distinct-destination set
)

// observeStreamResult is the stream router's dial-outcome hook
// (wired in androidtun only while the exit is unmarked). A v4
// success proves v4 egress at that moment and clears the
// evidence; lane-closed/no-streams errors say nothing about
// the exit and are ignored.
func (r *androidRouter) observeStreamResult(dst netip.Addr, err error) {
	if r.pureV6 {
		return
	}
	if err != nil && (errors.Is(err, errLaneClosed) || errors.Is(err, relay.ErrNoStreams)) {
		return
	}
	now := r.now()
	s := &r.exitCap
	s.mu.Lock()
	s.rollWindowLocked(now)
	switch {
	case err == nil && dst.Is4():
		s.v4OK++
		s.v4FailDst = nil
		s.v4Fails = 0
		s.aaaaForced = 0
	case err == nil && dst.Is6():
		s.v6OK++
	case err != nil && dst.Is4():
		s.v4Fails++
		if s.v4FailDst == nil {
			s.v4FailDst = make(map[netip.Addr]bool)
		}
		if len(s.v4FailDst) < exitCapMaxFailDst {
			s.v4FailDst[dst] = true
		}
	default:
		s.mu.Unlock()
		return // a v6 failure alone proves nothing about v4 egress
	}
	warn, line := s.suspectedLocked(now)
	s.mu.Unlock()
	if warn {
		log.Print(line)
	}
}

// noteAAAAForced counts an AAAA/SVCB question answered NODATA
// under IPv6 block (called from logRefusal, which only runs
// for a refusal actually sent): the forced-back-to-v4 half of
// the suspected-pure-v6 morphology.
func (r *androidRouter) noteAAAAForced() {
	if r.pureV6 {
		return
	}
	now := r.now()
	s := &r.exitCap
	s.mu.Lock()
	s.rollWindowLocked(now)
	s.aaaaForced++
	warn, line := s.suspectedLocked(now)
	s.mu.Unlock()
	if warn {
		log.Print(line)
	}
}

func (s *exitCapState) rollWindowLocked(now time.Time) {
	if s.windowStart.IsZero() || now.Sub(s.windowStart) >= exitCapWindow {
		s.windowStart = now
		s.v4FailDst = nil
		s.v4Fails, s.v4OK, s.v6OK, s.aaaaForced = 0, 0, 0, 0
	}
}

// suspectedLocked judges the morphology, at most one warning
// per exitCapWarnEvery. Strong form: several distinct v4
// destinations fail to dial, no v4 dial succeeds, and v6
// dials do — the exit reaches v6 but not v4. Weak form (the
// unmarked block-mode case, where v6 is refused locally and
// never gets to succeed): more distinct v4 failures, still no
// v4 success, while AAAA is being forced back to the failing
// family. Either way the remedy is the user's to apply —
// mark the node pure-v6, or give the server a v4 egress — so
// the line says suspected and changes nothing by itself.
func (s *exitCapState) suspectedLocked(now time.Time) (bool, string) {
	distinct := len(s.v4FailDst)
	strong := distinct >= 3 && s.v4OK == 0 && s.v6OK >= 1
	weak := distinct >= 5 && s.v4OK == 0 && s.v6OK == 0 && s.aaaaForced >= 3
	if !strong && !weak {
		return false, ""
	}
	if !s.lastWarn.IsZero() && now.Sub(s.lastWarn) < exitCapWarnEvery {
		return false, ""
	}
	s.lastWarn = now
	return true, "[conn] 疑似纯IPv6出口未标记: IPv4目的地拨号连续失败" +
		" (不同目的地 " + strconv.Itoa(distinct) + " 个, 失败 " + strconv.Itoa(s.v4Fails) + " 次, IPv4成功 0 次" +
		", IPv6成功 " + strconv.Itoa(s.v6OK) + " 次, AAAA被逼回IPv4 " + strconv.Itoa(s.aaaaForced) + " 次)" +
		" 原因可能是服务端只有IPv6无IPv4出口: 请给节点打纯IPv6标记" +
		" (节点设置「纯 IPv6 服务端」或链接参 x-pure-v6=1), 标记后AAAA保留/隧道DNS问v6解析器/纯IPv4站明确失败;" +
		" 或给服务端套WARP/中转双栈出口补IPv4。未自动改档位/未自动标记"
}

// exitCapLog logs a pure-v6 explicit refusal without flooding:
// the first of a burst at once, the rest as one aggregate
// count per thirty seconds, mirroring logRefusal.
func (r *androidRouter) exitCapLog(kind string, dst netip.Addr) {
	now := r.now()
	s := &r.exitCap
	s.mu.Lock()
	if now.Sub(s.refuseLogAt) < 30*time.Second && !s.refuseLogAt.IsZero() {
		s.refuseHeld++
		s.mu.Unlock()
		return
	}
	held := s.refuseHeld
	s.refuseHeld = 0
	s.refuseLogAt = now
	s.mu.Unlock()
	if held > 0 {
		log.Printf("[conn] 纯IPv6出口拒绝聚合: 期间另 %d 次 (IPv4目的地无出口, 明确失败不假通)", held)
	}
	log.Printf("[conn] 纯IPv6出口%s %s 原因=服务端无IPv4出口, 纯IPv4目的地需WARP/中转双栈出口/提供商NAT64 (无DNS64/NAT64不合成, 明确失败不靠迟到重置假通)", kind, dst)
}
