package yamabiko

import (
	"strings"
	"testing"

	"github.com/AFK-in-RL/tsubasa/conf"
)

func TestViaPasswordConfig(t *testing.T) {
	base := "exits = [\"exit=127.0.0.1:20000\"]\npassword = \"exit-pw\"\ntun-addr = \"10.9.0.2/24\"\n"
	d, err := conf.Parse([]byte(base + "via-password = \"chain-pw\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateYamabikoDoc(d); err != nil {
		t.Fatalf("via-password 配置应通过校验: %v", err)
	}
	if got := tunMTU(d); got != 1343 {
		t.Fatalf("via 时 tunMTU=%d, want 1343", got)
	}
	d2, _ := conf.Parse([]byte(base + "via-password = \"chain-pw\"\ntransport = \"tcp\"\n"))
	if err := validateYamabikoDoc(d2); err == nil || !strings.Contains(err.Error(), "via-password") {
		t.Fatalf("via+tcp 应报错, got %v", err)
	}
	d3, _ := conf.Parse([]byte(base))
	if got := tunMTU(d3); got != 1380 {
		t.Fatalf("直连 tunMTU=%d, want 1380", got)
	}
}
