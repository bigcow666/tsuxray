package yamabiko

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestCutLogWriterAggregates(t *testing.T) {
	var buf bytes.Buffer
	w := newCutLogWriter(&buf)
	now := time.Unix(1000, 0)
	w.now = func() time.Time { return now }
	line := "path 0: its flow was cut after 20 datagrams\n"
	for i := 0; i < 5; i++ {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Count(buf.String(), "was cut after"); got != 1 {
		t.Fatalf("first shown once, repeats held: got %d lines:\n%s", got, buf.String())
	}
	now = now.Add(31 * time.Second)
	if _, err := w.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "期间另判切 4 次") || !strings.Contains(out, "累计判切 6 次") {
		t.Fatalf("summary count missing:\n%s", out)
	}
	if _, err := w.Write([]byte("fec: ordinary line\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "fec: ordinary line") {
		t.Fatal("ordinary line swallowed")
	}
}
