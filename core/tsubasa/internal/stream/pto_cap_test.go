package stream

import (
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/internal/cc"
)

// 3882 balance: first four probe rounds at base PTO (fast ask, image
// stall), then gentle doubling capped at 1s (no blackout probe storm).
func TestPTOIntervalBoundedBackoff(t *testing.T) {
	c := &Conn{
		cfg:  Config{MaxAckDelay: 5 * time.Millisecond},
		lane: &lane{pv: cc.View{SRTT: 222 * time.Millisecond, RTTVar: 20 * time.Millisecond}},
	}
	base := 307 * time.Millisecond
	want := map[int]time.Duration{0: base, 1: base, 2: base, 3: base, 4: 614 * time.Millisecond, 5: time.Second, 6: time.Second, 10: time.Second}
	for n, w := range want {
		c.ptoCount = n
		if got := c.pto(); got != w {
			t.Fatalf("ptoCount=%d: pto = %v, want %v", n, got, w)
		}
	}
}
