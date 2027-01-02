// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package yamabiko

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/AFK-in-RL/tsubasa/conf"
	"github.com/AFK-in-RL/tsubasa/metrics"
	"github.com/AFK-in-RL/tsubasa/netstack"
	"github.com/AFK-in-RL/tsubasa/relay"
)

// TUN packet/byte counters for the shell's monitor, counted where the
// packets actually cross the adapter (androidPacketIO). They used to be
// read from the StartTunnel flowDevice, which the Android TUN path
// never uses, so the monitor showed zero under full traffic.
var tunCounters struct {
	inPkts, inBytes   atomic.Uint64
	_                 [48]byte // keep the read and write counters off one cache line
	outPkts, outBytes atomic.Uint64
}

// The packet path accumulates locally and flushes in batches of
// tunCountBatch: four atomic adds a packet, read and write goroutines
// contending on one cache line, was hot-path work for a monitor read
// on demand. The read side also flushes when a read times out, and
// the write side is flushed by TunPacketStats under wmu, so a quiet
// adapter's counts are exact, not a batch behind.
const tunCountBatch = 64

// TunPacketStats is the adapter counters: packets/bytes in from the
// applications, packets/bytes back out to them.
func TunPacketStats() (inPkts, inBytes, outPkts, outBytes uint64) {
	if a := tunIO.Load(); a != nil {
		a.flushOutCounts()
	}
	return tunCounters.inPkts.Load(), tunCounters.inBytes.Load(),
		tunCounters.outPkts.Load(), tunCounters.outBytes.Load()
}

// tunIO is the running adapter, for flushing its write counts.
var tunIO atomic.Pointer[androidPacketIO]

var tunRouter atomic.Pointer[androidRouter]

// tunGeneration counts tunnel runs in this process (3913 old-flow
// cleanup). Every flow a run places or ends is tagged with its
// generation; stopping the run (tunnel restart, node switch, manual
// disconnect) clears that whole generation before the adapter
// closes, so applications' pooled sockets die then and there
// instead of being reused stale into the next run. A fresh process
// starts again at one with empty tables, where the routers' orphan
// rule resets the previous process's sockets on their next packet.
// Each Android identity (main/clone, formal/coexist) is its own
// process with its own counter and tables, so generations never
// cross identities.
var tunGeneration atomic.Uint64

// flowClearer is a netstack engine's old-flow clearing (3913).
type flowClearer interface {
	ClearFlows(gen uint64, idleBefore time.Time) (tcp, udp int)
	PendingOut() int
}

// ClearStaleFlows is the screen-wake half of the 3913 cleanup: flows
// idle for at least idle are reset (TCP) or dropped (UDP) in both
// engines and both routers, for every application; recently active
// flows are untouched, so waking the phone never cuts a live
// connection. The shell calls it once per wake after a real screen
// off; nothing polls and nothing is held resident for it. It reports
// the TCP and UDP flows the engines took and the placements the
// routers took out of service.
func ClearStaleFlows(idle time.Duration) (tcp, udp, placed int) {
	r := tunRouter.Load()
	if r == nil {
		return 0, 0, 0
	}
	idleBefore := r.now().Add(-idle)
	if fc, ok := r.direct.(flowClearer); ok {
		t, u := fc.ClearFlows(0, idleBefore)
		tcp, udp = tcp+t, udp+u
	}
	if r.streams != nil {
		if fc, ok := r.streams.engine.(flowClearer); ok {
			t, u := fc.ClearFlows(0, idleBefore)
			tcp, udp = tcp+t, udp+u
		}
		placed += r.streams.clearStaleFlows(idleBefore)
	}
	t, u := r.clearStaleFlows(idleBefore)
	placed += t + u
	log.Printf("yamabiko: 旧流清理(熄屏唤醒, 闲置>=%s): 引擎 tcp %d 已 RST/udp %d, 路由放置 %d 条清出; 活跃流不动",
		idle, tcp, udp, placed)
	return tcp, udp, placed
}

// androidConfigPath is where the application keeps the configuration
// file it handed RunAndroidTun as text, told by SetAndroidConfigPath
// before the run. Only the control socket is named beside it (see
// runControlSock); the handler still gets no config path.
var androidConfigPath atomic.Pointer[string]

// SetAndroidConfigPath tells the core where the application's
// configuration file lives, so the control socket binds beside it
// in the sandbox instead of ".sock" in the working directory.
func SetAndroidConfigPath(path string) {
	androidConfigPath.Store(&path)
}

// TunDropped is the Android router's true dropped-packet count.
func TunDropped() uint64 {
	if r := tunRouter.Load(); r != nil {
		return r.nDrop.Load()
	}
	return 0
}

// RunAndroidTun runs the client on an Android VpnService adapter: fd is
// the established TUN descriptor, carrying raw IP packets both ways, and
// protect is VpnService.protect, run on every socket the core opens —
// the tunnel's wire, the direct engine's dials, the resolver's — so none
// of them rides back into the adapter it serves. It is the desktop TUN
// mode with the adapter, the routes and the DNS handed to it instead of
// made by it: no adapter is opened, no route or setting of the system is
// changed, and the split the desktop leaves to the routing table is
// decided per packet here (androidroute.go).
//
// The configuration is the command's, as text. socks-listen, if set, is
// ignored (the adapter is the inbound); tun-addr may be left out, as
// nothing here configures an adapter with it. android.mode picks the
// split ("split", the default, "global", "direct") and
// android.rules carries manual split rules (suffix|domain|keyword,
// NAME,direct|proxy|block and cidr,RANGE,direct|proxy|block) that
// override the mode. Exits and the active node both work; moving to another
// node is a restart with a new configuration, as in the proxy mode. The
// per-application rules, the names desk, lanes and the LAN gateway are
// the desktop adapter's and do not run here.
//
// ready, when not nil, is called once the tunnel is established and the
// control and metrics listeners, if configured, are up. It returns when
// ctx is done (nil) or when the client cannot start or go on (the
// reason). The descriptor stays the caller's: it is duplicated on entry
// and the duplicate, never the original, is closed on the way out.
// Messages go to the standard logger, as the command's do, with the same
// transport lines the other modes log.
func RunAndroidTun(ctx context.Context, config []byte, fd int, protect func(fd int) bool, ready func()) error {
	if protect == nil {
		return errors.New("android TUN needs a protect callback (VpnService.protect): without it the core's own sockets would ride into its own adapter")
	}
	if fd < 0 {
		return fmt.Errorf("android TUN descriptor %d is not one", fd)
	}
	doc, err := conf.Parse(config)
	if err != nil {
		return err
	}
	if listen := strings.TrimSpace(doc.Str("socks-listen", "")); listen != "" {
		log.Printf("yamabiko: android TUN mode ignores socks-listen %s: the adapter is the inbound", listen)
	}
	if strings.TrimSpace(doc.Str("tun-addr", "")) == "" {
		// prepare wants one; nothing here configures an adapter with it,
		// so the proxy mode's internal default stands in.
		config = append([]byte("tun-addr = \"10.9.0.2/24\"\n"), config...)
		if doc, err = conf.Parse(config); err != nil {
			return err
		}
	}
	mode, err := parseAndroidMode(doc.Str("android.mode", ""))
	if err != nil {
		return err
	}
	// Official simple split: everything tunnels except China/private
	// IP ranges, DNS all resolves via the tunnel — plus the manual
	// android.rules the user typed, which override the mode.
	manual, err := parseManualRules(doc.Strs("android.rules"))
	if err != nil {
		return err
	}
	// Smart DNS fallback (split mode): geosite:cn suffixes the
	// application generated. Absent key or unreadable file means no
	// smart steering, never a failed start: manual rules and the
	// mode still place everything.
	var smart suffixSet
	smartPath := strings.TrimSpace(doc.Str("android.smart-domains", ""))
	if smartPath == "" {
		// Legacy key name: older downloaded cores know it (and ignore
		// the file), so the app writes the smart table path under it
		// and an old core still starts, just without smart DNS.
		smartPath = strings.TrimSpace(doc.Str("android.direct-domains", ""))
	}
	if path := smartPath; path != "" {
		loaded, skipped, lerr := loadSuffixFile(path)
		if lerr != nil {
			log.Printf("yamabiko: smart-domains %s not loaded (%v); smart DNS off", path, lerr)
		} else {
			smart = loaded
			log.Printf("yamabiko: smart-domains %d suffixes loaded (%d skipped)", len(smart), skipped)
		}
	}
	for _, key := range []string{"apps.enabled", "names.enabled", "gateway.enabled"} {
		if doc.Bool(key, false) {
			log.Printf("yamabiko: %s does not run in android TUN mode and is ignored", key)
		}
	}
	if len(doc.Strs("route.rules")) > 0 {
		log.Printf("yamabiko: route.rules does not run in android TUN mode and is ignored (android.mode, route.domestic, route.direct and android.rules are the split here)")
	}

	// Hello/site persistence (official desktop keepHellos/keepSites,
	// wired for Android): learned hello capability and look-site
	// knowledge survive process death, stored beside the config file
	// in the app sandbox. Missing/corrupt files fall back to cold
	// learning inside keepHellos/keepSites, never a failed start.
	if keepAndroidHelloState() {
		log.Printf("yamabiko: hello/site persistence on (servers/sites beside config)")
	} else {
		log.Printf("yamabiko: hello/site persistence off (no config path told)")
	}
	// On the way out (cleanup has stopped the client first), wait for
	// the last asynchronous hello/site save to reach disk.
	defer flushHelloState()
	pre, err := prepareResolving(doc, false, protectedResolve(protect))
	if err != nil {
		return err
	}
	cfg := pre.cfg
	cfg.Logger = relayLogger() // FEC reports + cut judgements (rate-limited, cutlog.go) land in the app log
	control := protectControl(protect)
	cfg.Control = control
	// The control plane's node checks open their sockets as the client
	// opens its own: protected, or they would measure the way through
	// the tunnel. Cleared on the way out; one run at a time is the
	// caller's to keep (mobile does).
	probeControl = control
	defer func() { probeControl = nil }()

	dup, err := dupFd(fd)
	if err != nil {
		return fmt.Errorf("android TUN descriptor: %w", err)
	}
	file := os.NewFile(uintptr(dup), "android-tun")
	mtu := uint32(tunMTU(doc))
	// Owned reads share the tunMux pool (set below): a buffer read
	// here is queued by the mux and returned to the same pool, so
	// no per-packet copy and no pool migration. Sized for the TUN
	// MTU (official 1380 direct) with headroom; a larger configured MTU
	// gets its own size so packets are never truncated.
	readBufSize := int(mtu) + 216
	if readBufSize < muxBufSize {
		readBufSize = muxBufSize
	}
	io := &androidPacketIO{file: file, buf: make([]byte, 65536),
		readBufSize: readBufSize}
	tunIO.Store(io)
	defer tunIO.CompareAndSwap(io, nil)
	ipv6Mode, _ := parseRouteIPv6(doc.Str("route.ipv6", "")) // validated by prepare
	router := newAndroidRouter(mode, ipv6Mode, androidDirectRanges(doc), manual, smart, io.writeBack)
	gen := tunGeneration.Add(1)
	router.gen = gen
	router.pureV6 = doc.Bool("android.pure-v6", false)
	// The effective split, in the log where a diagnosis reads it:
	// mode and route.ipv6 as the core actually runs them, plus
	// the pure-v6 mark that changes DNS and IPv6 handling.
	log.Printf("yamabiko: android.mode=%s route.ipv6=%s android.pure-v6=%v",
		mode, ipv6Mode, router.pureV6)
	if router.pureV6 && ipv6Mode != routeIPv6Tunnel {
		log.Printf("yamabiko: 纯IPv6出口: AAAA保留/IPv6进隧道/隧道DNS问v6解析器 (route.ipv6=%s 未改, 核心内强制tunnel处理; 纯IPv4站需WARP/双栈中转出口, 客户端无完整解)", ipv6Mode)
	}
	if router.pureV6 {
		log.Printf("yamabiko: 出口能力=纯IPv6标记 DNS按能力答复: AAAA/SVCB保留, 隧道名A本地NODATA, 隧道IPv4目的地立即明确拒绝 (无DNS64/NAT64不合成)")
	} else {
		log.Printf("yamabiko: 出口能力=未知(未标记纯IPv6) DNS照常答复; 若IPv4拨号连续失败而IPv6通/AAAA被逼回, 日志会提示打纯IPv6标记")
	}
	// QUIC: official VN only — streams.http3=false (the app
	// default) and the stream router answers a >=1200B QUIC
	// Initial with Version Negotiation. Paste http3=true is the
	// only allow. No ICMP graft, no switch.
	http3 := doc.Bool("streams.http3", false)
	if http3 {
		log.Printf("yamabiko: QUIC 模式=放行 (streams.http3=true, 粘贴)")
	} else {
		log.Printf("yamabiko: QUIC 模式=官方VN拒绝 (http3=false)")
	}
	tunRouter.Store(router)
	defer tunRouter.CompareAndSwap(router, nil)
	// The adapter's own networks (tun-addr, either address whatever host
	// part the node was given): what is for them goes as packets through
	// the tunnel, never direct and never as a stream the exit would dial
	// back into its own adapter network.
	own4, own6 := tunAddrs(doc)
	router.own4 = own4.Masked()
	if own6.IsValid() {
		router.own6 = own6.Masked()
	}
	io.router = router
	out := func(pkt []byte) error {
		router.rewriteInbound(pkt)
		return io.writeBack(pkt)
	}
	directEngine, err := netstack.New(mtu, protectedDialer{control}, out)
	if err != nil {
		file.Close()
		return fmt.Errorf("direct engine: %w", err)
	}
	// Per-connection log (establish/close/refusal, rate-limited in the
	// engine) so a disconnect can be read after the fact; the router
	// names destinations from the DNS answers it has seen.
	directEngine.SetConnLog("direct", router.nameOf)
	directEngine.SetGeneration(gen)
	router.direct = directEngine

	// New TCP connections bound for the tunnel go as streams when the exit
	// takes them, as on the desktop: the stream router sits behind the
	// split router, so it only sees what the split sends to the tunnel,
	// and DNS stays packets for the sniffing above. A stream-transport
	// client carries no streams; the router then passes everything.
	// The stream router always exists: tunnel DNS rides its
	// datagram ask even when streams.tcp/udp keep general flows
	// packet-form (3886). The netstack engine behind it is only
	// built when a flow class actually goes as streams.
	var streamEngine *netstack.Engine
	{
		streams := newStreamRouter(nil, doc.Bool("streams.tcp", true), doc.Bool("streams.udp", false))
		streams.gen = gen
		streams.http3, streams.toApps = http3, out // official VN when false; paste true allows
		streams.onVN = func(dst netip.Addr) { router.logRefusal("VN", dst) }
		if !router.pureV6 {
			// Passive suspected-pure-v6 detector (exitcap.go):
			// an unmarked exit whose v4 dials keep failing
			// while v6 works (or AAAA is forced back to v4)
			// is called out in the log with the mark as the
			// remedy. Nothing is auto-marked.
			streams.onStreamResult = router.observeStreamResult
		}
		if router.pureV6 {
			// Tunnel DNS is asked of a v6 resolver literal: the
			// default, or a v6 entry in the official dns key.
			resolver6 := dnsTunnelResolver6
			if servers, serr := dnsServers(doc); serr == nil {
				for _, a := range servers {
					if a.Is6() {
						resolver6 = a
						break
					}
				}
			}
			streams.dnsAskAddr = netip.AddrPortFrom(resolver6, 53)
			log.Printf("yamabiko: 纯IPv6隧道DNS解析器=%s (datagram问答, 非包形态)", streams.dnsAskAddr)
		}
		if doc.Bool("streams.tcp", true) || doc.Bool("streams.udp", false) {
			streamEngine, err = netstack.New(mtu, streams, out)
			if err != nil {
				directEngine.Close()
				file.Close()
				return fmt.Errorf("stream engine: %w", err)
			}
			streamEngine.SetConnLog("stream", router.nameOf)
			streamEngine.SetGeneration(gen)
			streams.engine = streamEngine
			// The gVisor streamEngine handles every stream flow,
			// as upstream, at the official TUN MTU 1380 as at any other MTU.
			log.Printf("yamabiko: TCP 官方路径 (gVisor streamEngine 处理全部流)")
		}
		streams.own = router.own4
		streams.own6 = router.own6
		router.streams = streams
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go directEngine.Run(ctx)
	if streamEngine != nil {
		go streamEngine.Run(ctx)
	}
	// One reader of the adapter for every client this run will have, as
	// on the desktop: the split and the direct engine work from the
	// first packet, before the tunnel is up, and the auto transport's
	// fall back to TCP is a move to a fresh port, not a second reader.
	mux := newTunMux(io)
	io.readPool = &mux.pool
	muxDone := make(chan error, 1)
	go func() { muxDone <- mux.Run(ctx) }()

	client, err := startAndroidClient(ctx, doc, pre, cfg, mux)
	if err != nil {
		stop()
		<-muxDone
		directEngine.Close()
		if streamEngine != nil {
			streamEngine.Close()
		}
		io.Close()
		return err
	}
	if router.streams != nil {
		if so, ok := client.(streamOpener); ok {
			router.streams.setOpener(so)
			if so.StreamsAvailable() {
				log.Printf("yamabiko: the exit takes streams: new TCP connections end here and the exit opens them")
			}
		}
	}

	// Temporary SOCKS for the app's own updates (excluded from the TUN):
	// opened on demand via the control plane, closed when done.
	updSocks := newUpdateSocks(client, ctx)
	updateSocksHook = updSocks
	defer func() {
		updSocks.closeAll()
		if updateSocksHook == updSocks {
			updateSocksHook = nil
		}
	}()

	cleanup := func() {
		updSocks.closeAll()
		// 3913: clear this run's whole generation while the engines'
		// output pumps still run and the adapter is still open, so
		// the resets reach the applications' pooled sockets before
		// the TUN closes. Cancelling ctx first (the old order) could
		// stop the pumps with resets still queued, leaving pooled
		// sockets alive to be reused stale into the next run — the
		// restart/node-switch half of the stale-pool slowness. The
		// drain wait is bounded and happens only on the way out.
		{
			tcp, udp := directEngine.ClearFlows(gen, time.Time{})
			placed := router.clearGenerationFlows(gen)
			if streamEngine != nil {
				t, u := streamEngine.ClearFlows(gen, time.Time{})
				tcp, udp = tcp+t, udp+u
			}
			if router.streams != nil {
				placed += router.streams.clearGenerationFlows(gen)
			}
			if tcp+udp+placed > 0 {
				deadline := time.Now().Add(200 * time.Millisecond)
				for time.Now().Before(deadline) {
					pending := directEngine.PendingOut()
					if streamEngine != nil {
						pending += streamEngine.PendingOut()
					}
					if pending == 0 {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				log.Printf("yamabiko: 旧流清理(隧道重启/切节点, 代次 %d): 引擎 tcp %d 已 RST/udp %d, 路由放置 %d 条清出",
					gen, tcp, udp, placed)
			}
		}
		stop()
		if w, ok := client.(interface{ Wait() }); ok {
			w.Wait()
		}
		<-muxDone
		directEngine.Close()
		if streamEngine != nil {
			streamEngine.Close()
		}
		io.Close()
		log.Printf("yamabiko: android TUN stopped — %d packets direct, %d tunnelled, %d dropped, %d addresses learned direct, DNS %d direct/%d tunnel",
			router.nDirect.Load(), router.nTunnel.Load(), router.nDrop.Load(), router.nLearned.Load(),
			router.nDNSDirect.Load(), router.nDNSTunnel.Load())
	}
	// Loopback is shared with every application on Android, so both
	// local planes take the app's control-token (when it wrote one) as a
	// Bearer credential; without one they keep the loopback guard alone,
	// as a configuration from before the token expects.
	controlToken := strings.TrimSpace(doc.Str("control-token", ""))
	if addr := strings.TrimSpace(doc.Str("metrics", "")); addr != "" {
		stopMetrics, merr := metrics.ServeWithToken(addr, client.Stats, client.Hops, controlToken)
		if merr != nil {
			cleanup()
			return errors.New("metrics: " + merr.Error())
		}
		defer stopMetrics()
		log.Printf("yamabiko: metrics at http://%s/", addr)
	}
	if addr := strings.TrimSpace(doc.Str("control", "")); addr != "" {
		controlExits := pre.exitNames
		if n := client.ServerCount(); n >= 0 && n < len(controlExits) {
			controlExits = controlExits[:n]
		}
		apps := new(appsRouter) // no per-application engine here; the direct engine is what status reports
		apps.direct.Store(directEngine)
		sockCfgPath := ""
		if p := androidConfigPath.Load(); p != nil {
			sockCfgPath = *p
		}
		stopControl, where, cerr := runControlSock(addr, client, controlExits, "", sockCfgPath, apps, nil, stop, controlToken)
		if cerr != nil {
			cleanup()
			return errors.New("control plane: " + cerr.Error())
		}
		defer stopControl()
		log.Printf("yamabiko: control plane at %s", where)
	}
	home, _ := domesticOf(doc)
	log.Printf("yamabiko: android TUN up — mode=%s mtu=%d domestic=%s manual-rules=%d smart-domains=%d ipv6=%s exits=%v",
		mode, mtu, home, manual.len(), len(smart),
		map[bool]string{true: ipv6Mode, false: "direct"}[mode != androidDirect], pre.exitNames)
	if ready != nil {
		ready()
	}
	select {
	case <-ctx.Done():
		cleanup()
		return nil
	case err := <-muxDone:
		// The adapter failed under us. Put the mux's result back for
		// cleanup's wait, then say why the run ended.
		muxDone <- err
		cleanup()
		if err == nil || errors.Is(err, context.Canceled) {
			return errors.New("the android TUN adapter stopped")
		}
		return err
	}
}

// androidDirectRanges is the split's direct set: the domestic country's
// networks (route.domestic, or its older spelling route.china-direct;
// internal/countries, with the resolvers asked through the tunnel carved
// out, as on the desktop), route.direct, and the private ranges.
func androidDirectRanges(doc *conf.Doc) *ipRanges {
	var prefixes []netip.Prefix
	add := func(cidrs []string) {
		for _, c := range cidrs {
			if p, err := netip.ParsePrefix(strings.TrimSpace(c)); err == nil {
				prefixes = append(prefixes, p)
			}
		}
	}
	add(domesticCIDRs(doc))
	add(doc.Strs("route.direct"))
	add(privateDirect)
	return newIPRanges(prefixes)
}

// startAndroidClient builds and starts the tunnel client on a mux port,
// the way the desktop and proxy modes do: the active node, or the exits
// (through the official chain where via-password is set). Transports are
// the official 312 ones (udp, faketcp, faketcp-auto); a config asking
// for the gone TCP channel (tcp, auto) is read as UDP by prepare, which
// logs it (oldTransport). It returns once the tunnel is established.
func startAndroidClient(ctx context.Context, doc *conf.Doc, pre *prepared, cfg relay.Config, mux *tunMux) (relay.Transport, error) {
	keepalive := doc.Dur("keepalive", 15*time.Second)
	port := mux.Port()
	mux.Activate(port)

	if pre.haveNode {
		nb := pre.activeNodeBuild
		nb.Cfg.Control = cfg.Control // protect, whatever prepare put there
		nb.Cfg.Logger = cfg.Logger   // 3889: node config was built before Logger was set; without this every relay logf (cut judgements) is dropped
		addr, err := protectedResolveFrom(cfg.Control)(nb.Addr)
		if err != nil {
			return nil, fmt.Errorf("node %q address %q: %w", pre.activeNode.Name, nb.Addr, err)
		}
		client := nodeClient(nb, addr, port, keepalive)
		log.Printf("yamabiko: node %q via %s (transport=%s obfs=%v)", pre.activeNode.Name, nb.Addr, pre.activeNode.Transport, nb.Cfg.Obfs)
		if err := client.Start(ctx); err != nil {
			return nil, err
		}
		return client, nil
	}
	if len(pre.addrs) == 0 {
		if len(pre.via) > 0 {
			return nil, errors.New("no exits configured (via-password 需要 exits 写第一台中转地址)")
		}
		return nil, errors.New("no exits configured (set exits=[\"name=host:port\",...] or server=\"host:port\")")
	}
	if w := relay.ObfsWarning(cfg.Obfs || cfg.Look != "", pre.addrs[0].String()); w != "" {
		log.Printf("yamabiko: %s", w)
	}
	if w := relay.PrefixWarning(cfg.Transport, cfg.Obfs, cfg.ObfsPrefix, cfg.Look, pre.addrs[0].String()); w != "" {
		log.Printf("yamabiko: %s", w)
	}
	if len(pre.via) > 0 {
		log.Printf("yamabiko: 官方加密链中转 -> %s (服务器地址是第一台中转)", pre.addrs[0])
	} else if pre.tp == yamabikoTransportFakeTCP || pre.tp == yamabikoTransportFakeTCPAuto {
		log.Printf("yamabiko: transport=%s -> %s", pre.tp, pre.addrs[0])
	}
	client := exitsClient(port, pre.addrs, cfg, keepalive, pre.via)
	if err := client.Start(ctx); err != nil {
		return nil, err
	}
	return client, nil
}

// protectControl is the net.Dialer.Control shape of protect: run on a
// socket before it connects, it hands the socket's descriptor to
// VpnService.protect. A refusal fails the dial: an unprotected socket
// would ride into the adapter and loop, which is worse than not dialling.
func protectControl(protect func(fd int) bool) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var refused bool
		err := c.Control(func(fd uintptr) { refused = !protect(int(fd)) })
		if err != nil {
			return err
		}
		if refused {
			return errors.New("yamabiko: VpnService.protect refused a socket (the VPN is gone?)")
		}
		return nil
	}
}

// protectedDialer dials with protect on every socket: the direct engine's
// way out, bypassing the adapter.
type protectedDialer struct {
	control func(network, address string, c syscall.RawConn) error
}

func (d protectedDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	nd := net.Dialer{Control: d.control}
	return nd.DialContext(ctx, network, addr)
}

// protectedResolve resolves an exit's host:port with protect on the
// resolver's sockets, where the pure Go resolver is the one asking. Where
// the system resolver asks instead (cgo, as gomobile builds), it goes
// through the system's own path, which the VPN does not carry for this
// application; either way the name is not resolved through the tunnel
// that does not exist yet.
func protectedResolve(protect func(fd int) bool) func(addr string) (*net.UDPAddr, error) {
	return protectedResolveFrom(protectControl(protect))
}

func protectedResolveFrom(control func(network, address string, c syscall.RawConn) error) func(addr string) (*net.UDPAddr, error) {
	return func(addr string) (*net.UDPAddr, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 || port > 0xffff {
			return nil, fmt.Errorf("bad port %q", portStr)
		}
		if ip := net.ParseIP(host); ip != nil {
			return &net.UDPAddr{IP: ip, Port: port}, nil
		}
		if strings.Contains(host, ":") {
			// 含冒号只能是 IPv6 字面量, 解析不了就是地址写错
			// (如少一段), 别当域名去 lookup 报 no such host。
			return nil, fmt.Errorf("IPv6 地址不对: %s", host)
		}
		resolver := &net.Resolver{
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				nd := net.Dialer{Control: control, Timeout: 5 * time.Second}
				return nd.DialContext(ctx, network, address)
			},
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ips, err := resolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var v4, v6 net.IP
		for _, ipa := range ips {
			if ip4 := ipa.IP.To4(); ip4 != nil {
				if v4 == nil {
					v4 = ip4
				}
			} else if v6 == nil {
				v6 = ipa.IP
			}
		}
		// 域名双栈: 本机有全局 IPv6 就用解析出的 v6, 没有才 v4;
		// 纯 AAAA 用 v6, 纯 A 用 v4。解析结果直接拨号, 不再当域名。
		if v6 != nil && hasGlobalIPv6() {
			return &net.UDPAddr{IP: v6, Port: port}, nil
		}
		if v4 != nil {
			return &net.UDPAddr{IP: v4, Port: port}, nil
		}
		if v6 != nil {
			return &net.UDPAddr{IP: v6, Port: port}, nil
		}
		return nil, fmt.Errorf("no address for %q", host)
	}
}

// hasGlobalIPv6 reports whether any interface carries a global IPv6
// address (TUN 的 fd09::/fd00:: 是 ULA 不算), so a dual-stack domain
// can use its AAAA result only when the physical network can carry it.
func hasGlobalIPv6() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip != nil && ip.To4() == nil && ip.IsGlobalUnicast() {
				return true
			}
		}
	}
	return false
}

// androidPacketIO is the adapter as a relay.PacketIO: raw IP packets on
// the duplicated descriptor, the split router applied on the way out and
// the DNS sniffing on the way in. ReadPacket waits at most a second, as
// the PacketIO contract asks, and a failed read is reported as no packet
// after a pause rather than an error: the relay loops treat an error as
// a dead session or spin on it, and a descriptor the system has taken
// back is the run's end, which the context already says.
type androidPacketIO struct {
	file   *os.File
	router *androidRouter
	buf    []byte
	closed atomic.Bool

	// readPool is the tunMux pool, shared so an owned buffer read
	// here returns to the pool the mux recycles from. Nil until
	// the mux exists (and in tests): owned reads then allocate.
	readPool    *sync.Pool
	readBufSize int
	wmu         sync.Mutex
	// Monitor counts not yet flushed (see tunCounters): in* is the
	// reader's own, out* is under wmu.
	inLocalPkts, inLocalBytes   uint64
	outLocalPkts, outLocalBytes uint64
	panics                      atomic.Uint64 // recovered packet-path panics, for log throttling

	// Deadlines are armed at most once a second, not once a packet:
	// setting one is a clock read and a poller timer moved, and at
	// packet rate that was measurable. The semantics stay: a read
	// still waits at most about a second (the armed deadline is at
	// most a second old, so it can only fire early, and the loop
	// above treats that as its once-a-second check), and a write
	// gives up on a wedged adapter within 250ms (3880): the old
	// ten-second deadline held wmu — every engine's output — for
	// its whole span, which is the single-image >10s tail at
	// MTU 9000. A dropped segment is retransmitted by the stack
	// in about a fifth of a second; a draining queue never waits,
	// so batch throughput is unchanged.
	rdMu    sync.Mutex
	rdArmed time.Time // when the read deadline was last set
	wdArmed time.Time // when the write deadline was last set (under wmu)
}

// countIn records one packet read from the adapter (reader goroutine).
func (a *androidPacketIO) countIn(n int) {
	a.inLocalPkts++
	a.inLocalBytes += uint64(n)
	if a.inLocalPkts >= tunCountBatch {
		a.flushInCounts()
	}
}

func (a *androidPacketIO) flushInCounts() {
	if a.inLocalPkts == 0 {
		return
	}
	tunCounters.inPkts.Add(a.inLocalPkts)
	tunCounters.inBytes.Add(a.inLocalBytes)
	a.inLocalPkts, a.inLocalBytes = 0, 0
}

// countOut records one packet written to the adapter (under wmu).
func (a *androidPacketIO) countOut(n int) {
	a.outLocalPkts++
	a.outLocalBytes += uint64(n)
	if a.outLocalPkts >= tunCountBatch {
		a.flushOutCountsLocked()
	}
}

func (a *androidPacketIO) flushOutCountsLocked() {
	if a.outLocalPkts == 0 {
		return
	}
	tunCounters.outPkts.Add(a.outLocalPkts)
	tunCounters.outBytes.Add(a.outLocalBytes)
	a.outLocalPkts, a.outLocalBytes = 0, 0
}

func (a *androidPacketIO) flushOutCounts() {
	a.wmu.Lock()
	a.flushOutCountsLocked()
	a.wmu.Unlock()
}

// guardPacketRecover logs a panic recovered in the packet path
// (router, engines' Inject, DNS sniffing): these run on relay
// goroutines where an unrecovered panic kills the whole core process
// silently. The packet is dropped, the run goes on, and the panic is
// logged — first one in full, then every thousandth, so a packet that
// panics every time cannot flood the log.
func (a *androidPacketIO) guardPacketRecover(where string, r any) {
	if n := a.panics.Add(1); n == 1 || n%1000 == 0 {
		log.Printf("yamabiko: android TUN %s panic 已兜底 (第 %d 次): %v", where, n, r)
	}
}

// armReadDeadline sets the one-second read deadline if it was not set
// within the last second. ReadPacket is called from more than one
// goroutine (tunMux ports share the adapter), so the stamp is locked;
// the lock is held for a clock read, not across the read.
func (a *androidPacketIO) armReadDeadline() {
	now := time.Now()
	a.rdMu.Lock()
	if now.Sub(a.rdArmed) >= time.Second {
		a.rdArmed = now
		_ = a.file.SetReadDeadline(now.Add(time.Second))
	}
	a.rdMu.Unlock()
}

func (a *androidPacketIO) ReadPacket() (pkt []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			a.guardPacketRecover("read", r)
			pkt, err = nil, relay.ErrNoPacket
		}
	}()
	start := time.Now()
	for {
		if a.closed.Load() {
			time.Sleep(100 * time.Millisecond)
			return nil, relay.ErrNoPacket
		}
		a.armReadDeadline()
		n, err := a.file.Read(a.buf)
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				a.flushInCounts()
				return nil, relay.ErrNoPacket
			}
			if !a.closed.Load() {
				log.Printf("yamabiko: android TUN read: %v", err)
				time.Sleep(100 * time.Millisecond)
			}
			return nil, relay.ErrNoPacket
		}
		if n == 0 {
			continue
		}
		pkt := a.buf[:n]
		a.countIn(n)
		if a.router.RouteOutbound(pkt) {
			return pkt, nil
		}
		// Dealt with here (direct, refused, dropped): read the next,
		// but hand the loop its context check once a second even under
		// a flood of direct packets.
		if time.Since(start) >= time.Second {
			return nil, relay.ErrNoPacket
		}
	}
}

// getOwned takes a read buffer from the shared pool, sized to
// readBufSize (pool buffers are muxBufSize; a larger MTU resizes).
func (a *androidPacketIO) getOwned() *[]byte {
	if a.readPool != nil {
		bp := a.readPool.Get().(*[]byte)
		if cap(*bp) < a.readBufSize {
			b := make([]byte, a.readBufSize)
			return &b
		}
		*bp = (*bp)[:cap(*bp)]
		return bp
	}
	b := make([]byte, a.readBufSize)
	return &b
}

func (a *androidPacketIO) putOwned(bp *[]byte) {
	if a.readPool != nil && cap(*bp) == muxBufSize {
		*bp = (*bp)[:cap(*bp)]
		a.readPool.Put(bp)
	}
}

// ReadPacketOwned is ReadPacket handing over the buffer: when the
// router passes the packet to the tunnel, ownership moves to the
// tunMux queue with no copy; packets dealt with here (direct,
// refused, dropped) return the buffer at once. The router consumes
// synchronously (engines copy on Inject), as the shared a.buf
// reuse in ReadPacket already relied on.
func (a *androidPacketIO) ReadPacketOwned() (owned *[]byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			a.guardPacketRecover("read-owned", r)
			if owned != nil {
				a.putOwned(owned)
			}
			owned, err = nil, relay.ErrNoPacket
		}
	}()
	start := time.Now()
	for {
		if a.closed.Load() {
			time.Sleep(100 * time.Millisecond)
			return nil, relay.ErrNoPacket
		}
		a.armReadDeadline()
		bp := a.getOwned()
		n, rerr := a.file.Read(*bp)
		if rerr != nil {
			a.putOwned(bp)
			if errors.Is(rerr, os.ErrDeadlineExceeded) {
				a.flushInCounts()
				return nil, relay.ErrNoPacket
			}
			if !a.closed.Load() {
				log.Printf("yamabiko: android TUN read: %v", rerr)
				time.Sleep(100 * time.Millisecond)
			}
			return nil, relay.ErrNoPacket
		}
		if n == 0 {
			a.putOwned(bp)
			continue
		}
		*bp = (*bp)[:n]
		a.countIn(n)
		if a.router.RouteOutbound(*bp) {
			return bp, nil
		}
		a.putOwned(bp)
		if time.Since(start) >= time.Second {
			return nil, relay.ErrNoPacket
		}
	}
}

func (a *androidPacketIO) WritePacket(pkt []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			a.guardPacketRecover("write", r)
			err = nil // drop the packet, keep the run
		}
	}()
	if !a.router.RouteInbound(pkt) {
		return nil
	}
	return a.writeBack(pkt)
}

// writeBack writes one packet to the adapter, whoever produced it: the
// tunnel, the direct or stream engine, or an IPv6 refusal. One writer at
// a time, one Write a packet, and a deadline so a wedged adapter drops
// packets instead of wedging the engines with it.
func (a *androidPacketIO) writeBack(pkt []byte) (err error) {
	// Also the engines' output path (their Run goroutines) and the
	// router's refusals: a panic here must not kill those goroutines.
	defer func() {
		if r := recover(); r != nil {
			a.guardPacketRecover("writeBack", r)
			err = nil
		}
	}()
	a.wmu.Lock()
	defer a.wmu.Unlock()
	if a.closed.Load() {
		return os.ErrClosed
	}
	if now := time.Now(); now.Sub(a.wdArmed) >= 150*time.Millisecond {
		a.wdArmed = now
		_ = a.file.SetWriteDeadline(now.Add(250 * time.Millisecond))
	}
	_, err = a.file.Write(pkt)
	if err == nil {
		a.countOut(len(pkt))
	}
	return err
}

// Close closes the duplicate descriptor, never the caller's original.
func (a *androidPacketIO) Close() error {
	a.closed.Store(true)
	return a.file.Close()
}

var _ relay.PacketIO = (*androidPacketIO)(nil)
