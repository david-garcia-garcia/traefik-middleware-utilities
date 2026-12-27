package windowcounter

import (
	"context"
	"math/rand"
	"sort"
	"strconv"
	"testing"
	"time"
)

// newLimiterFlushDirtyIndex builds a buffered limiter whose timer never fires, on the clock now points at.
func newLimiterFlushDirtyIndex(t *testing.T, addr string, now *time.Time) *Limiter {
	t.Helper()
	limiter, err := New(newSimpleRedisForTest(t, addr), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limiter.Close)
	limiter.SetNowForTest(func() time.Time { return *now })
	return limiter
}

// checkIndexesFlushDirtyIndex asserts dirty is exactly the windows with a local delta, every window is listed under its
// expireAt second, and no due window outlived the last flush when justFlushed.
func checkIndexesFlushDirtyIndex(t *testing.T, limiter *Limiter, justFlushed bool) {
	t.Helper()
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	listed := map[string]map[int64]bool{}
	for expireAt, redisKeys := range limiter.expiry {
		for _, redisKey := range redisKeys {
			if listed[redisKey] == nil {
				listed[redisKey] = map[int64]bool{}
			}
			listed[redisKey][expireAt] = true
		}
	}
	nowUnix := limiter.now().Unix()
	for redisKey, state := range limiter.windows {
		if isDirty := limiter.dirty[redisKey] == state; isDirty != (state.localDelta > 0) {
			t.Fatalf("window %q dirty=%v localDelta=%d", redisKey, isDirty, state.localDelta)
		}
		if !listed[redisKey][state.expireAt] {
			t.Fatalf("window %q expireAt %d is not listed, so it would never be dropped", redisKey, state.expireAt)
		}
		if justFlushed && state.expireAt <= nowUnix {
			t.Fatalf("window %q expireAt %d outlived a flush at %d", redisKey, state.expireAt, nowUnix)
		}
	}
	for redisKey := range limiter.dirty {
		if limiter.windows[redisKey] == nil {
			t.Fatalf("dirty window %q is not in windows", redisKey)
		}
	}
}

// dueDeltasFlushDirtyIndex is the local delta of every window whose TTL has passed: what a failed flush drops.
func dueDeltasFlushDirtyIndex(limiter *Limiter) map[string]int64 {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	due := map[string]int64{}
	for redisKey, state := range limiter.dirty {
		if state.expireAt <= limiter.now().Unix() {
			due[redisKey] = state.localDelta
		}
	}
	return due
}

// TestFlushDirtyIndex_RandomizedKeepsEveryHit mixes Takes and Peeks of several window lengths, flushes with injected per-key
// failures, and clock jumps past expiry. The indexes hold after every step, and Redis ends with exactly the Takes made, less
// the deltas of expired windows whose flush failed.
func TestFlushDirtyIndex_RandomizedKeepsEveryHit(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	now := time.Unix(1_700_000_000, 0)
	limiter := newLimiterFlushDirtyIndex(t, addr, &now)
	ctx := context.Background()
	windows := []time.Duration{time.Second, 10 * time.Second, time.Minute}
	takes := map[string]int64{}
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // G404: deterministic test mix, not a secret

	for step := 0; step < 1000; step++ {
		key := "k" + strconv.Itoa(rng.Intn(8))
		window := windows[rng.Intn(len(windows))]
		flushed := false
		switch rng.Intn(6) {
		case 0, 1, 2:
			sliding, err := limiter.slidingAt(key, window)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := limiter.Take(ctx, key, 1<<40, window); err != nil {
				t.Fatalf("step %d Take: %v", step, err)
			}
			takes[sliding.currentKey]++
		case 3:
			if _, err := limiter.Peek(ctx, key, 1<<40, window); err != nil {
				t.Fatalf("step %d Peek: %v", step, err)
			}
		case 4:
			if rng.Intn(2) == 0 {
				fake.failNextFlushIncrBy(key+":", 1)
			}
			due := dueDeltasFlushDirtyIndex(limiter)
			_ = limiter.flushPending(ctx)
			flushed = true
			for redisKey, delta := range due {
				if fakeStoredCountForTest(t, fake, redisKey) == takes[redisKey]-delta {
					takes[redisKey] -= delta
				}
			}
		default:
			now = now.Add(time.Duration(rng.Intn(30)+1) * time.Second)
		}
		checkIndexesFlushDirtyIndex(t, limiter, flushed)
	}

	// An armed failure may still hit the first of these.
	for i := 0; i < 10 && limiter.flushPending(ctx) != nil; i++ {
		checkIndexesFlushDirtyIndex(t, limiter, true)
	}
	if len(limiter.dirty) != 0 {
		t.Fatalf("dirty windows after the last flush %d, want 0", len(limiter.dirty))
	}
	for redisKey, want := range takes {
		if got := fakeStoredCountForTest(t, fake, redisKey); got != want {
			t.Fatalf("Redis %s = %d, want %d Takes", redisKey, got, want)
		}
	}
	// Past every window, nothing stays in memory.
	now = now.Add(time.Hour)
	if err := limiter.flushPending(ctx); err != nil {
		t.Fatal(err)
	}
	if len(limiter.windows) != 0 || len(limiter.expiry) != 0 {
		t.Fatalf("after expiry windows=%d expiry seconds=%d, want 0 and 0", len(limiter.windows), len(limiter.expiry))
	}
}

// TestFlushDirtyIndex_IdleTickDoesNotScaleWithLiveWindows: 20 times the live windows must not make an idle flush 8 times
// slower. A flush that walks every window is at least 20 times slower.
func TestFlushDirtyIndex_IdleTickDoesNotScaleWithLiveWindows(t *testing.T) {
	small := idleFlushCostFlushDirtyIndex(t, 10_000)
	large := idleFlushCostFlushDirtyIndex(t, 200_000)
	t.Logf("idle flush: 10k windows %.0f ns, 200k windows %.0f ns", small, large)
	if large > 8*small {
		t.Fatalf("idle flush at 200k windows is %.1f times the cost at 10k, want at most 8", large/small)
	}
}

// idleFlushCostFlushDirtyIndex is the median ns of a flush with live windows that hold no delta and are not due.
func idleFlushCostFlushDirtyIndex(t *testing.T, live int) float64 {
	t.Helper()
	_, addr := startTestFakeRedis(t)
	now := time.Unix(1_700_000_000, 0)
	limiter := newLimiterFlushDirtyIndex(t, addr, &now)
	limiter.mu.Lock()
	for i := 0; i < live; i++ {
		limiter.seedUnreadWindowLocked("idle:"+strconv.Itoa(i), now.Unix()+3600)
	}
	limiter.mu.Unlock()
	samples := make([]float64, 7)
	for i := range samples {
		// Count flushes over 20ms: one is far below the clock resolution.
		flushes := 0
		start := time.Now()
		for time.Since(start) < 20*time.Millisecond {
			if err := limiter.flushPending(context.Background()); err != nil {
				t.Fatal(err)
			}
			flushes++
		}
		samples[i] = float64(time.Since(start)) / float64(flushes)
	}
	if got := len(limiter.windows); got != live {
		t.Fatalf("live windows after idle flushes %d, want %d", got, live)
	}
	sort.Float64s(samples)
	return samples[len(samples)/2]
}
