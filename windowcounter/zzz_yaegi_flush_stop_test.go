package windowcounter

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// TestYaegi_BufferedShareSleepDoesNotHang proves interpreted Sleep and Close return while the flush timer runs.
func TestYaegi_BufferedShareSleepDoesNotHang(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.BufferedShare(%q, %q)`, addr, t.Name()), takeprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi buffered share: %q, want ok", got)
	}
}
