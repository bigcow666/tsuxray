// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package netstack

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClassifyClose(t *testing.T) {
	cases := []struct {
		network  string
		r        spliceResult
		stopped  bool
		reason   string
		abnormal bool
	}{
		{"tcp", spliceResult{firstErr: io.EOF}, false, "本端关闭", false},
		{"tcp", spliceResult{firstFromRemote: true, firstErr: io.EOF}, false, "对端关闭", false},
		{"tcp", spliceResult{firstFromRemote: true, firstErr: errors.New("read: connection reset by peer")}, false, "对端重置", true},
		{"tcp", spliceResult{firstErr: errors.New("read tcp 192.0.2.2:1234->198.51.100.52:443: read: connection reset by peer")}, false, "应用重置", true},
		{"tcp", spliceResult{firstFromRemote: true, firstErr: errors.New("stream: reset")}, false, "stream重置", true},
		{"udp", spliceResult{firstErr: errors.New("read: connection refused")}, false, "对端拒绝", true},
		{"udp", spliceResult{firstErr: errTimeout{}}, false, "超时回收(UDP静默)", false},
		{"udp", spliceResult{firstErr: errTimeout{}, down: connLongBytes}, false, "超时回收(UDP静默)", true},
		{"tcp", spliceResult{firstErr: errors.New("boom")}, true, "本端停止(核心关闭)", false},
	}
	for _, c := range cases {
		reason, abnormal := classifyClose(c.network, c.r, c.stopped)
		if reason != c.reason || abnormal != c.abnormal {
			t.Errorf("classifyClose(%s, %+v) = %q,%v want %q,%v",
				c.network, c.r, reason, abnormal, c.reason, c.abnormal)
		}
	}
}

type errTimeout struct{}

func (errTimeout) Error() string   { return "i/o timeout" }
func (errTimeout) Timeout() bool   { return true }
func (errTimeout) Temporary() bool { return true }

func TestConnLoggerLimitsAndAggregates(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "direct", nameOf: func(ip string) string {
		if ip == "192.0.2.4" {
			return "example.com"
		}
		return ""
	}}
	for i := 0; i < 10; i++ {
		l.established("tcp", "192.0.2.4:443")
	}
	out := buf.String()
	if n := strings.Count(out, "[conn] 建立"); n != connNormalPerSecond {
		t.Fatalf("established lines = %d, want %d:\n%s", n, connNormalPerSecond, out)
	}
	if !strings.Contains(out, "example.com(192.0.2.4:443)") {
		t.Fatalf("name not rendered:\n%s", out)
	}
	// Short normal closes aggregate; the summary flushes on a later
	// event once the summary interval has passed.
	start := time.Now()
	for i := 0; i < 5; i++ {
		l.closed("tcp", "198.51.100.8:80", start, spliceResult{up: 100, down: 200, firstErr: io.EOF, lastActive: start}, false)
	}
	if strings.Contains(buf.String(), "断开") {
		t.Fatalf("short close got its own line:\n%s", buf.String())
	}
	l.mu.Lock()
	l.lastSummary = time.Now().Add(-connSummaryEvery - time.Second)
	l.mu.Unlock()
	l.dialFailed("tcp", "198.51.100.8:80", errors.New("dial tcp: connect: connection refused"))
	out = buf.String()
	if !strings.Contains(out, "连接日志聚合") || !strings.Contains(out, "短连接正常关闭 5 条") {
		t.Fatalf("aggregate summary missing:\n%s", out)
	}
	if !strings.Contains(out, "拨号失败") || !strings.Contains(out, "原因=拒绝") {
		t.Fatalf("dial failure line missing:\n%s", out)
	}
}

// 3856 Part A: the quota is checked before formatting -- a held
// line never runs its format func (no Sprintf/dstLabel/trim).
func TestConnLoggerQuotaBeforeFormat(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "direct"}
	formatted := 0
	for i := 0; i < 10; i++ {
		l.emit(false, func() string { formatted++; return "line" })
	}
	if formatted != connNormalPerSecond {
		t.Fatalf("formatted %d lines, want %d (quota first)", formatted, connNormalPerSecond)
	}
	if n := strings.Count(buf.String(), "line"); n != connNormalPerSecond {
		t.Fatalf("emitted %d lines, want %d", n, connNormalPerSecond)
	}
}

// 3886: the label must name the endpoint whose read/write failed
// first, not merely the copy direction: a write to the remote
// failing (remote RST) in the app->remote copy is a remote reset,
// and a write to the app failing (app RST) in the remote->app
// copy is an app reset.
func TestClassifyCloseFirstEndpoint(t *testing.T) {
	reset := errors.New("write: connection reset by peer")
	cases := []struct {
		r      spliceResult
		reason string
	}{
		{spliceResult{firstErr: reset, firstEndpoint: "remote-write"}, "对端重置(首错=远端写,方向=上行)"},
		{spliceResult{firstFromRemote: true, firstErr: reset, firstEndpoint: "app-write"}, "应用重置(首错=应用端写,方向=下行)"},
		{spliceResult{firstErr: reset, firstEndpoint: "app-read"}, "应用重置(首错=应用端读,方向=上行)"},
		{spliceResult{firstFromRemote: true, firstErr: reset, firstEndpoint: "remote-read"}, "对端重置(首错=远端读,方向=下行)"},
		// The official stack's own reset wording must classify as
		// a reset, not a generic error.
		{spliceResult{firstErr: errors.New("netstack: read: the connection was reset"), firstEndpoint: "app-read"}, "应用重置(首错=应用端读,方向=上行)"},
		{spliceResult{firstErr: errors.New("boom"), firstEndpoint: "remote-write"}, "对端错误(首错=远端写,方向=上行)"},
		{spliceResult{firstFromRemote: true, firstErr: io.EOF, firstEndpoint: "remote-read"}, "对端关闭"},
	}
	for _, c := range cases {
		reason, _ := classifyClose("tcp", c.r, false)
		if reason != c.reason {
			t.Errorf("classifyClose(%+v) = %q, want %q", c.r, reason, c.reason)
		}
	}
	if !isReset(errors.New("the connection was reset")) {
		t.Error("isReset misses the official stack reset wording")
	}
}

// spliceFake is a scripted net.Conn: reads serve queued chunks then
// block until Close; writes fail with writeErr when set.
type spliceFake struct {
	mu       sync.Mutex
	chunks   [][]byte
	writeErr error
	closed   chan struct{}
	once     sync.Once
}

func newSpliceFake(writeErr error, chunks ...[]byte) *spliceFake {
	return &spliceFake{chunks: chunks, writeErr: writeErr, closed: make(chan struct{})}
}

func (f *spliceFake) Read(p []byte) (int, error) {
	f.mu.Lock()
	if len(f.chunks) > 0 {
		n := copy(p, f.chunks[0])
		f.chunks = f.chunks[1:]
		f.mu.Unlock()
		return n, nil
	}
	f.mu.Unlock()
	<-f.closed
	return 0, net.ErrClosed
}

func (f *spliceFake) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}

func (f *spliceFake) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}
func (f *spliceFake) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (f *spliceFake) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (f *spliceFake) SetDeadline(time.Time) error      { return nil }
func (f *spliceFake) SetReadDeadline(time.Time) error  { return nil }
func (f *spliceFake) SetWriteDeadline(time.Time) error { return nil }

// The splice itself must record which endpoint failed: writing to
// a reset remote is not an app reset, writing to a reset app is
// not a remote reset.
func TestSpliceStatsFirstEndpoint(t *testing.T) {
	reset := errors.New("write: connection reset by peer")
	// App sends, the remote write fails: remote reset.
	app := newSpliceFake(nil, []byte("hello"))
	remote := newSpliceFake(reset)
	r := spliceStats(app, remote, 0, nil, nil, nil)
	if r.firstEndpoint != "remote-write" {
		t.Errorf("remote write failure: firstEndpoint=%q, want remote-write", r.firstEndpoint)
	}
	if reason, _ := classifyClose("tcp", r, false); !strings.HasPrefix(reason, "对端重置") {
		t.Errorf("remote write failure labelled %q, want 对端重置", reason)
	}
	// Remote sends, the app write fails: app reset, bytes the
	// write refused are not counted as delivered down.
	app = newSpliceFake(reset)
	remote = newSpliceFake(nil, []byte("hello"))
	r = spliceStats(app, remote, 0, nil, nil, nil)
	if r.firstEndpoint != "app-write" {
		t.Errorf("app write failure: firstEndpoint=%q, want app-write", r.firstEndpoint)
	}
	if reason, _ := classifyClose("tcp", r, false); !strings.HasPrefix(reason, "应用重置") {
		t.Errorf("app write failure labelled %q, want 应用重置", reason)
	}
	if r.down != 0 {
		t.Errorf("down=%d for a refused write, want 0 (write-accepted counting)", r.down)
	}
}

// Durations must not round to whole seconds: 0.6s is not "1s".
func TestConnLogDurationAndCountingBasis(t *testing.T) {
	if got := formatConnDuration(600 * time.Millisecond); got != "600ms" {
		t.Errorf("600ms rendered %q", got)
	}
	if got := formatConnDuration(1400 * time.Millisecond); got != "1.4s" {
		t.Errorf("1.4s rendered %q", got)
	}
	if got := formatConnDuration(90 * time.Second); got != "90.0s" {
		t.Errorf("90s rendered %q", got)
	}
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "stream"}
	start := time.Now().Add(-600 * time.Millisecond)
	l.closed("tcp", "192.0.2.9:443", start, spliceResult{
		up: 300, down: 178, firstFromRemote: true,
		firstErr: errors.New("stream: reset"), firstEndpoint: "remote-read",
		lastActive: time.Now(),
	}, false)
	out := buf.String()
	if !strings.Contains(out, "时长=600ms") && !strings.Contains(out, "时长=601ms") && !strings.Contains(out, "时长=602ms") {
		t.Errorf("close line duration rounded or missing:\n%s", out)
	}
	if !strings.Contains(out, "写接受") {
		t.Errorf("close line does not state the byte counting basis:\n%s", out)
	}
}

// The aggregate must split held lines by outcome so short normal
// closes and DNS are visible beside abnormal ones, not swallowed.
func TestConnLoggerAggregateSplitsOutcomes(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "direct"}
	start := time.Now()
	for i := 0; i < 4; i++ {
		l.closed("tcp", "192.0.2.9:80", start, spliceResult{up: 10, down: 10, firstErr: io.EOF, lastActive: start}, false)
	}
	for i := 0; i < 3; i++ {
		l.established("udp", "192.0.2.53:53")
		l.closed("udp", "192.0.2.53:53", start, spliceResult{up: 10, down: 10, firstErr: io.EOF, lastActive: start}, false)
	}
	l.mu.Lock()
	l.lastSummary = time.Now().Add(-connSummaryEvery - time.Second)
	l.mu.Unlock()
	l.dialFailed("tcp", "192.0.2.9:80", errors.New("dial: connection refused"))
	out := buf.String()
	if !strings.Contains(out, "短连接正常关闭 4 条") || !strings.Contains(out, "DNS聚合 6 条") {
		t.Errorf("aggregate does not split short-normal/DNS outcomes:\n%s", out)
	}
}

// 3890 diagnostic: first downlink byte timing on the close line;
// a short normal close whose first byte took >=1s gets its own
// line instead of vanishing into the short-close aggregate, so a
// sticker-sized flow's wait is readable after the fact.
func TestConnLogFirstByte(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "stream"}
	start := time.Now()
	// Abnormal close carries the timing.
	l.closed("tcp", "192.0.2.9:443", start, spliceResult{
		up: 514, down: 178, firstErr: errors.New("read: connection reset by peer"),
		firstDownAt: start.Add(2400 * time.Millisecond), lastActive: start,
	}, false)
	// Short normal close, slow first byte: own line, not aggregated.
	l.closed("tcp", "192.0.2.10:443", start, spliceResult{
		up: 300, down: 4096, firstErr: io.EOF,
		firstDownAt: start.Add(1500 * time.Millisecond), lastActive: start,
	}, false)
	// Short normal close, fast first byte: aggregated as before.
	l.closed("tcp", "192.0.2.11:443", start, spliceResult{
		up: 300, down: 4096, firstErr: io.EOF,
		firstDownAt: start.Add(120 * time.Millisecond), lastActive: start,
	}, false)
	// No downlink byte at all reads as none, not 0ms.
	l.closed("tcp", "192.0.2.12:443", start, spliceResult{
		up: 300, down: 0, firstErr: errors.New("stream: reset"), lastActive: start,
	}, false)
	out := buf.String()
	for _, want := range []string{"首字节=2400ms", "首字节=1500ms", "首字节=无"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "192.0.2.11") {
		t.Fatalf("fast short close got its own line:\n%s", out)
	}
	// Aggregate summary reports the slowest held first byte.
	l.mu.Lock()
	l.lastSummary = time.Now().Add(-connSummaryEvery - time.Second)
	l.mu.Unlock()
	l.dialFailed("tcp", "192.0.2.13:443", errors.New("dial tcp: connect: connection refused"))
	out = buf.String()
	if !strings.Contains(out, "短连接首字节最慢=120ms") {
		t.Fatalf("aggregate first-byte max missing:\n%s", out)
	}
}

// 3891 diagnostic: downlink milestones (64KB/256KB/1MB from flow
// start) and stall gaps (>500ms between downlink reads after the
// first byte) on the close line; crossing 256KB emits one instant
// line so a cold first batch is readable before the pooled
// connection closes tens of seconds later.
func TestConnLogDownMilestones(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	l := &connLogger{name: "stream"}
	start := time.Now()
	l.closed("tcp", "192.0.2.9:443", start, spliceResult{
		up: 1024, down: 2 << 20, firstErr: io.EOF, lastActive: start,
		firstDownAt: start.Add(240 * time.Millisecond),
		downMarks: [3]time.Time{
			start.Add(480 * time.Millisecond),
			start.Add(1900 * time.Millisecond),
			start.Add(4200 * time.Millisecond),
		},
		stallN: 3, stallMax: 900 * time.Millisecond,
	}, false)
	// Instant line at the 256KB crossing, quota-bounded like the rest.
	l.downMark256("tcp", "192.0.2.9:443", start, start.Add(1900*time.Millisecond))
	out := buf.String()
	for _, want := range []string{
		"达64KB=480ms", "达256KB=1900ms", "达1MB=4200ms",
		"停滞=3次/最大900ms", "下行达256KB",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}

// Tracker unit: milestones fire once each in order, stall counts
// only gaps after the first byte.
func TestDownDiagTracker(t *testing.T) {
	t0 := time.Now()
	var d downDiag
	d.observe(t0, 100) // first byte
	d.observe(t0.Add(100*time.Millisecond), 70<<10)
	if d.marks[0].IsZero() || !d.marks[1].IsZero() {
		t.Fatalf("64KB mark wrong: %v", d.marks)
	}
	d.observe(t0.Add(900*time.Millisecond), 270<<10) // 800ms gap, crosses 256KB
	if d.marks[1].IsZero() || d.stallN != 1 || d.stallMax != 800*time.Millisecond {
		t.Fatalf("256KB/stall wrong: marks=%v stall=%d/%v", d.marks, d.stallN, d.stallMax)
	}
	d.observe(t0.Add(1000*time.Millisecond), 1100<<10) // crosses 1MB, no stall
	if d.marks[2].IsZero() || d.stallN != 1 {
		t.Fatalf("1MB mark wrong: marks=%v stall=%d", d.marks, d.stallN)
	}
}
