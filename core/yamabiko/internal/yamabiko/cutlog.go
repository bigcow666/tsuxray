package yamabiko

import (
	"io"
	"log"
	"strings"
	"sync"
	"time"
)

// cutLogWriter is the relay Logger sink for Android (3889 graft).
//
// The relay's logf lines (flow cut / nothing arrives) were invisible in
// integrated mode: the active node's relay.Config never got a Logger
// (only the exits fallback config did), so every cut judgement was
// silently dropped and could not be counted from the app log.
//
// Cut lines pass through rate-limited: the first is shown at once,
// repeats inside a window are counted and summarised, so the count is
// readable without flooding. Other lines pass through unchanged. The
// app log redactor still runs downstream; nothing here adds addresses
// beyond what the relay line already carries.
type cutLogWriter struct {
	mu     sync.Mutex
	out    io.Writer
	window time.Duration
	now    func() time.Time
	last   time.Time
	held   int
	total  int
}

func newCutLogWriter(out io.Writer) *cutLogWriter {
	return &cutLogWriter{out: out, window: 30 * time.Second, now: time.Now}
}

func isCutLine(s string) bool {
	return strings.Contains(s, "was cut after") ||
		strings.Contains(s, "nothing arrives") ||
		strings.Contains(s, "are cut after")
}

func (w *cutLogWriter) Write(p []byte) (int, error) {
	s := string(p)
	if !isCutLine(s) {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.out.Write(p)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.total++
	now := w.now()
	if w.last.IsZero() || now.Sub(w.last) >= w.window {
		if w.held > 0 {
			_, _ = io.WriteString(w.out, summaryLine(w.held, w.total))
			w.held = 0
		}
		w.last = now
		return w.out.Write(p)
	}
	w.held++
	return len(p), nil
}

func summaryLine(held, total int) string {
	return "yamabiko: [cutlog] 期间另判切 " + itoa(held) + " 次, 累计判切 " + itoa(total) + " 次 (限流聚合)\n"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// relayLogger is the Logger handed to the relay client in Android TUN
// mode: cut judgements visible and countable, everything else as before.
func relayLogger() *log.Logger {
	return log.New(newCutLogWriter(log.Writer()), "", 0)
}
