// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package netstack

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// Connection logging, opt-in per engine (SetConnLog): the Android TUN run
// turns it on for both its engines so a disconnect can be read after the
// fact — which destination, how long, how many bytes each way, and who
// ended it (the application, the far end, an idle reap, a refusal).
// Desktop runs leave it off and log nothing per connection.
//
// Volume is bounded here, before the lines reach the application's log:
// normal establishes and long/normal closes share a small per-second
// allowance, abnormal ends (reset, refusal, dial failure, error) get a
// larger one, and short normal closes are only counted. Whatever is
// held back is reported as one aggregate line, so a reconnect storm
// reads as a count with samples, not as thousands of lines pushing the
// cause out of the log.
type connLogger struct {
	name   string // engine label: "direct" / "stream"
	nameOf func(ip string) string

	mu            sync.Mutex
	windowStart   time.Time
	normalInWin   int
	priorityInWin int
	heldNormal    int
	heldPriority  int
	heldShort     int // short normal closes, aggregated
	heldDNS       int // DNS establishes/closes, aggregated apart
	// Held short closes' first-byte timing (3890): the slowest
	// one names the tail the aggregate would otherwise hide.
	heldFirstMax time.Duration
	heldFirstN   int
	lastSummary  time.Time
}

const (
	connNormalPerSecond   = 3
	connPriorityPerSecond = 5
	connSummaryEvery      = 10 * time.Second
	// A close is worth its own line when the flow actually lived: this
	// much active span (first to last byte) or this many bytes. Shorter
	// normal closes are aggregated. Abnormal ends always qualify.
	connLongActive = 30 * time.Second
	connLongBytes  = 256 << 10
	// A short normal close whose first downlink byte took this
	// long gets its own line (3890 diagnostic): aggregated, a
	// sticker-sized flow's wait left no trace in the log.
	connSlowFirstByte = time.Second
)

// SetConnLog turns per-connection logging on for this engine. name labels
// the engine in each line ("direct", "stream"); nameOf, when non-nil,
// resolves a destination IP to a name the router learned from DNS, for
// lines that would otherwise carry only an address.
func (e *Engine) SetConnLog(name string, nameOf func(ip string) string) {
	e.connLog.Store(&connLogger{name: name, nameOf: nameOf})
}

// dstLabel renders a destination as "name(ip:port)", or just "ip:port"
// when no name is known for the address.
func (l *connLogger) dstLabel(dst string) string {
	if l == nil || l.nameOf == nil {
		return dst
	}
	host, _, err := net.SplitHostPort(dst)
	if err != nil || host == "" {
		return dst
	}
	if name := l.nameOf(host); name != "" && name != host {
		return name + "(" + dst + ")"
	}
	return dst
}

// emit writes one line if its class still has allowance this second,
// else counts it as held. Held counts are flushed as an aggregate line
// ahead of the next emitted line once connSummaryEvery has passed.
// The line is formatted lazily (3856 Part A): the quota is
// checked first, so a held line costs no Sprintf, no dstLabel
// lookup and no error trimming -- in a reconnect storm that
// formatting was paid for lines nobody ever saw.
func (l *connLogger) emit(priority bool, format func() string) {
	if l == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	if l.lastSummary.IsZero() {
		l.lastSummary = now
	}
	if now.Sub(l.windowStart) >= time.Second {
		l.windowStart = now
		l.normalInWin, l.priorityInWin = 0, 0
	}
	allow := false
	if priority {
		if l.priorityInWin < connPriorityPerSecond {
			l.priorityInWin++
			allow = true
		} else {
			l.heldPriority++
		}
	} else {
		if l.normalInWin < connNormalPerSecond {
			l.normalInWin++
			allow = true
		} else {
			l.heldNormal++
		}
	}
	summary := l.summaryLocked(now)
	l.mu.Unlock()
	if summary != "" {
		log.Print(summary)
	}
	if allow {
		log.Print(format())
	}
}

// countShort records a short normal close without a line of its
// own. DNS aggregates apart (countDNS): folding hundreds of DNS
// events into "short normal closes" hid the successful-short-flow
// count beside the abnormal lines, so a log could read as all
// failures with no对照组 (3886).
func (l *connLogger) countShort() { l.countHeld(false) }

// countShortFirst aggregates a short normal close and keeps its
// first-byte timing for the summary's slowest value.
func (l *connLogger) countShortFirst(first time.Duration, has bool) {
	if l == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	if l.lastSummary.IsZero() {
		l.lastSummary = now
	}
	l.heldShort++
	if has {
		l.heldFirstN++
		if first > l.heldFirstMax {
			l.heldFirstMax = first
		}
	}
	summary := l.summaryLocked(now)
	l.mu.Unlock()
	if summary != "" {
		log.Print(summary)
	}
}
func (l *connLogger) countDNS() { l.countHeld(true) }

func (l *connLogger) countHeld(dns bool) {
	if l == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	if l.lastSummary.IsZero() {
		l.lastSummary = now
	}
	if dns {
		l.heldDNS++
	} else {
		l.heldShort++
	}
	summary := l.summaryLocked(now)
	l.mu.Unlock()
	if summary != "" {
		log.Print(summary)
	}
}

// summaryLocked renders and clears the held counts when they are due.
// The caller holds mu. A storm that stops leaves its last counts for
// the next connection event to flush; nothing here runs a timer.
func (l *connLogger) summaryLocked(now time.Time) string {
	held := l.heldNormal + l.heldPriority + l.heldShort + l.heldDNS
	if held == 0 || now.Sub(l.lastSummary) < connSummaryEvery {
		return ""
	}
	s := fmt.Sprintf("[conn] %s 连接日志聚合: 省略建立/正常断开 %d 条, 异常断开 %d 条, 短连接正常关闭 %d 条, DNS聚合 %d 条 (限流防刷屏; 异常全显/短正常聚合, 成功短连接看此计数)",
		l.name, l.heldNormal, l.heldPriority, l.heldShort, l.heldDNS)
	if l.heldFirstN > 0 {
		s += fmt.Sprintf(", 短连接首字节最慢=%dms (n=%d)",
			l.heldFirstMax.Milliseconds(), l.heldFirstN)
	}
	l.heldNormal, l.heldPriority, l.heldShort, l.heldDNS = 0, 0, 0, 0
	l.heldFirstMax, l.heldFirstN = 0, 0
	l.lastSummary = now
	return s
}

func isDNSDst(dst string) bool {
	_, port, err := net.SplitHostPort(dst)
	return err == nil && port == "53"
}

func (l *connLogger) established(network, dst string) {
	if l == nil {
		return
	}
	if isDNSDst(dst) {
		l.countDNS() // DNS queries are hundreds a minute; aggregate only
		return
	}
	l.emit(false, func() string {
		return fmt.Sprintf("[conn] 建立 %s %s %s", l.name, network, l.dstLabel(dst))
	})
}

// downMark256 emits the instant 256KB-crossing line (3891): a
// pooled connection's close line arrives tens of seconds after
// the cold first batch it should explain. Priority quota, same
// bound as abnormal lines; DNS never reaches here (TCP only).
func (l *connLogger) downMark256(network, dst string, started, at time.Time) {
	if l == nil || isDNSDst(dst) {
		return
	}
	ms := at.Sub(started).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	l.emit(true, func() string {
		return fmt.Sprintf("[conn] 下行达256KB %s %s %s 时刻=%dms (建立起算, 首批爬坡)",
			l.name, network, l.dstLabel(dst), ms)
	})
}

func (l *connLogger) dialFailed(network, dst string, err error) {
	if l == nil {
		return
	}
	l.emit(true, func() string {
		return fmt.Sprintf("[conn] 拨号失败 %s %s %s 原因=%s err=%s",
			l.name, network, l.dstLabel(dst), dialReason(err), trimErr(err))
	})
}

// closed reports a finished flow. r carries the splice outcome; reason
// and priority are decided by classifyClose.
func (l *connLogger) closed(network, dst string, started time.Time, r spliceResult, engineStopped bool) {
	if l == nil {
		return
	}
	if isDNSDst(dst) {
		l.countDNS()
		return
	}
	reason, abnormal := classifyClose(network, r, engineStopped)
	active := time.Duration(0)
	if !r.lastActive.IsZero() {
		active = r.lastActive.Sub(started)
	}
	// First downlink byte from flow start (dial included):
	// where a small flow's wait sat. No byte reads as none.
	firstDown, hasFirst := time.Duration(0), !r.firstDownAt.IsZero()
	if hasFirst {
		firstDown = r.firstDownAt.Sub(started)
		if firstDown < 0 {
			firstDown = 0
		}
	}
	slowFirst := hasFirst && firstDown >= connSlowFirstByte
	if !abnormal && !slowFirst && active < connLongActive && r.up+r.down < connLongBytes {
		l.countShortFirst(firstDown, hasFirst)
		return
	}
	l.emit(abnormal || slowFirst, func() string {
		// Byte counts are what the write side accepted (into the
		// stream queue up, into the app end down), not proof the
		// far end or the app read them; the line says so.
		first := "无"
		if hasFirst {
			first = fmt.Sprintf("%dms", firstDown.Milliseconds())
		}
		line := fmt.Sprintf("[conn] 断开 %s %s %s 时长=%s 首字节=%s 上行(写接受)=%s 下行(写接受)=%s 原因=%s",
			l.name, network, l.dstLabel(dst),
			formatConnDuration(time.Since(started)), first, humanBytes(r.up), humanBytes(r.down), reason)
		for i, label := range []string{"64KB", "256KB", "1MB"} {
			if !r.downMarks[i].IsZero() {
				ms := r.downMarks[i].Sub(started).Milliseconds()
				if ms < 0 {
					ms = 0
				}
				line += fmt.Sprintf(" 达%s=%dms", label, ms)
			}
		}
		if hasFirst {
			line += fmt.Sprintf(" 停滞=%d次/最大%dms", r.stallN, r.stallMax.Milliseconds())
		}
		if r.firstErr != nil && abnormal {
			line += " err=" + trimErr(r.firstErr)
		}
		return line
	})
}

// classifyClose names who ended a flow. The first error's
// endpoint decides, not the copy direction: a reset met writing
// to the remote (in the app->remote copy) is the remote's, and
// one met writing to the app (remote->app copy) is the app's —
// direction alone labelled both backwards (3886). The reason
// carries the endpoint and direction so the log never claims
// more than was seen. For UDP an idle reap is the design, not
// an abnormality, unless the flow had actually lived (a
// long-lived UDP session silently reaped is exactly a reconnect
// cause worth its own line).
func classifyClose(network string, r spliceResult, engineStopped bool) (reason string, abnormal bool) {
	if engineStopped {
		return "本端停止(核心关闭)", false
	}
	dir := "上行"
	if r.firstFromRemote {
		dir = "下行"
	}
	// Who the first error belongs to: the endpoint when the
	// splice recorded one, else the copy direction's source
	// (older callers/tests).
	appSide := !r.firstFromRemote
	detail := ""
	switch r.firstEndpoint {
	case "app-read":
		appSide, detail = true, "(首错=应用端读,方向="+dir+")"
	case "app-write":
		appSide, detail = true, "(首错=应用端写,方向="+dir+")"
	case "remote-read":
		appSide, detail = false, "(首错=远端读,方向="+dir+")"
	case "remote-write":
		appSide, detail = false, "(首错=远端写,方向="+dir+")"
	}
	side := "对端"
	if appSide {
		side = "本端"
	}
	err := r.firstErr
	switch {
	case err == nil || errors.Is(err, io.EOF):
		if appSide {
			return "本端关闭", false
		}
		return "对端关闭", false
	case isTimeout(err):
		if network == "udp" {
			return "超时回收(UDP静默)", r.up+r.down >= connLongBytes
		}
		return side + "超时" + detail, true
	case isRefused(err):
		return "对端拒绝" + detail, true // refused is done BY the peer, whichever endpoint noticed
	case isStreamReset(err):
		return "stream重置" + detail, true // the stream layer aborted it (server dial failed / zombie session)
	case isReset(err):
		if appSide {
			return "应用重置" + detail, true
		}
		return "对端重置" + detail, true
	default:
		return side + "错误" + detail, true
	}
}

// formatConnDuration renders a flow's span without rounding it
// into a whole second it never lived: milliseconds under a
// second, one decimal above. The span starts before dialling,
// so it includes any dial wait.
func formatConnDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func dialReason(err error) string {
	switch {
	case isTimeout(err):
		return "拨号超时"
	case isRefused(err):
		return "拒绝"
	case isStreamReset(err):
		return "stream重置"
	case isReset(err):
		return "重置"
	default:
		return "拨号错误"
	}
}

func isTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func isRefused(err error) bool {
	return err != nil && strings.Contains(err.Error(), "connection refused")
}

// isStreamReset is the relay stream layer's own abort ("stream: reset",
// internal/stream.ErrReset): the exit could not dial the target, or the
// stream session is a zombie. Kept apart from a TCP RST so a log full of
// resets says which side of the splice they came from.
func isStreamReset(err error) bool {
	return err != nil && strings.Contains(err.Error(), "stream: reset")
}

func isReset(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "connection reset") ||
		strings.Contains(s, "connection was reset") || // the official stack's own wording
		strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "reset by peer")
}

func trimErr(err error) string {
	s := err.Error()
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	return s
}

func humanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%dB", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1fKB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1fMB", float64(n)/1024/1024)
	default:
		return fmt.Sprintf("%.2fGB", float64(n)/1024/1024/1024)
	}
}
