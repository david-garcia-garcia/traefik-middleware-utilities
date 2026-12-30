package windowcounter

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// TestYaegiLive_Engines runs the same live limiter scenarios interpreted against each engine.
func TestYaegiLive_Engines(t *testing.T) {
	runForEachLiveEngine(t, func(t *testing.T, addr string) {
		t.Helper()
		t.Run("exactNThenDeny", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.UntilDeny(%q, %q, 3)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live take: %q, want ok", got)
			}
		})
		t.Run("bufferedTwoClients", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.BufferedShare(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live buffered: %q, want ok", got)
			}
		})
		t.Run("slidingBoundary", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.SlidingBoundary(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live sliding: %q, want ok", got)
			}
		})
		t.Run("peekThenTake", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.PeekThenTake(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live peek: %q, want ok", got)
			}
		})
		t.Run("peekDeniedThenSlides", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.PeekDeniedThenSlides(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live peek-slide: %q, want ok", got)
			}
		})
		t.Run("steadyRate", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.SteadyRate(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live steady rate: %q, want ok", got)
			}
		})
		t.Run("bufferedPeek", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.BufferedPeek(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live buffered peek: %q, want ok", got)
			}
		})
		t.Run("expireOnFirstHit", func(t *testing.T) {
			got := yaegitest.Eval(t, fmt.Sprintf(`takeprobe.ExpireOnFirstHit(%q, %q)`, addr, t.Name()), takeprobeSrc)
			if got != "ok" {
				t.Fatalf("yaegi live expire: %q, want ok", got)
			}
		})
	})
}
