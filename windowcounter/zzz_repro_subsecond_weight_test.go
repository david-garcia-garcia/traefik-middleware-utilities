package windowcounter

import (
	"context"
	"testing"
	"time"
)

// sustainedAdmittedForTest sends perSecond evenly spaced Takes for the given windows after one warm-up window and returns how
// many were sent and how many were admitted.
func sustainedAdmittedForTest(t *testing.T, mode statusModeForTest, window time.Duration, limit, perSecond int64, windows int) (sent, admitted int64) {
	t.Helper()
	start := windowStartForTest(window)
	clock := &statusClockForTest{now: start}
	limiter, _ := newStatusLimiterForTest(t, mode, clock)
	step := time.Second / time.Duration(perSecond)
	measureFrom := start.Add(window)
	end := measureFrom.Add(time.Duration(windows) * window)
	for clock.now.Before(end) {
		status, err := limiter.Take(context.Background(), "k", limit, window)
		if err != nil {
			t.Fatal(err)
		}
		if !clock.now.Before(measureFrom) {
			sent++
			if status.Allowed {
				admitted++
			}
		}
		clock.now = clock.now.Add(step)
	}
	return sent, admitted
}

// A steady rate under limit/window is never denied. With the weight taken at whole seconds the estimate counted up to one
// second too much, so the sustained rate was limit/(window+1s): half the limit for a 1s window.
func TestRepro_SteadyRateUnderTheLimitIsNeverDenied(t *testing.T) {
	for _, mode := range statusModesForTest {
		for _, scenario := range []struct {
			window    time.Duration
			limit     int64
			perSecond int64
		}{
			{window: time.Second, limit: 30, perSecond: 25},
			{window: 2 * time.Second, limit: 60, perSecond: 25},
			{window: 3 * time.Second, limit: 90, perSecond: 25},
			{window: 10 * time.Second, limit: 100, perSecond: 8},
		} {
			sent, admitted := sustainedAdmittedForTest(t, mode, scenario.window, scenario.limit, scenario.perSecond, 4)
			if admitted != sent {
				t.Errorf("%s window %v limit %d at %d/s: admitted %d of %d", mode.name, scenario.window, scenario.limit, scenario.perSecond, admitted, sent)
			}
		}
	}
}

// Within one second the previous window's weight keeps falling, for Take and for Peek.
func TestRepro_WeightFallsWithinASecond(t *testing.T) {
	window := 2 * time.Second
	for _, mode := range statusModesForTest {
		start := windowStartForTest(window)
		clock := &statusClockForTest{now: start.Add(-window)}
		limiter, _ := newStatusLimiterForTest(t, mode, clock)
		takeTimesForTest(t, limiter, "k", 10, window, 8)
		// 0.5s into a 2s window the weight is 0.75; 1.5s in it is 0.25.
		clock.now = start.Add(500 * time.Millisecond)
		if got := peekForTest(t, limiter, "k", 10, window).Estimated; got != 6 {
			t.Fatalf("%s: Peek at 0.5s estimated %v want 6", mode.name, got)
		}
		clock.now = start.Add(1500 * time.Millisecond)
		if got := takeTimesForTest(t, limiter, "k", 10, window, 1).Estimated; got != 3 {
			t.Fatalf("%s: Take at 1.5s estimated %v want 3", mode.name, got)
		}
	}
}
