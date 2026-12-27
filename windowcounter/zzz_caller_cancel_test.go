package windowcounter

import (
	"context"
	"errors"
	"testing"
	"time"
)

// cancelDuringGetForTest runs call with a context canceled once the fake holds a GET whose Redis key has prefix.
func cancelDuringGetForTest(t *testing.T, fake *testFakeRedis, prefix string, call func(ctx context.Context) error) error {
	t.Helper()
	fake.blockGetPrefix(prefix, 0)
	defer fake.unblockGet()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	if !fake.waitGetBlocked(5 * time.Second) {
		t.Fatalf("GET on %s never started", prefix)
	}
	cancel()
	fake.unblockGet()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the canceled call never returned")
		return nil
	}
}

// TestCallerCancel_DuringBufferedGetIsNotAnOutage: a caller that leaves during a buffered GET, of the current or the previous
// window, gets its own context error and counts no hit. No outage is stored, so the next caller of another key still reads
// the shared count and is denied. Before, it was admitted from a count of zero for one sync_rate.
func TestCallerCancel_DuringBufferedGetIsNotAnOutage(t *testing.T) {
	const limit = 100
	take := func(limiter *Limiter) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := limiter.Take(ctx, "gone", limit, time.Minute)
			return err
		}
	}
	peek := func(limiter *Limiter) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := limiter.Peek(ctx, "gone", limit, time.Minute)
			return err
		}
	}
	now := time.Unix(1_700_000_000, 0)
	currentStart := now.Unix() / 60 * 60
	cases := map[string]struct {
		call   func(*Limiter) func(context.Context) error
		window int64
	}{
		"take current":  {take, currentStart},
		"take previous": {take, currentStart - 60},
		"peek current":  {peek, currentStart},
		"peek previous": {peek, currentStart - 60},
	}
	for name, testCase := range cases {
		testCase := testCase
		t.Run(name, func(t *testing.T) {
			fake, addr := startTestFakeRedis(t)
			limiter := newLimiterFlushDirtyIndex(t, addr, &now)
			fake.mu.Lock()
			fake.store[redisWindowKey("limited", currentStart)] = "1000"
			fake.mu.Unlock()

			err := cancelDuringGetForTest(t, fake, redisWindowKey("gone", testCase.window), testCase.call(limiter))
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled call err = %v, want context.Canceled", err)
			}
			if since, outageErr := limiter.Outage(); outageErr != nil || !since.IsZero() {
				t.Fatalf("Outage after a caller cancel = (%v, %v), want none", since, outageErr)
			}
			if len(limiter.dirty) != 0 {
				t.Fatalf("the canceled call left %d windows to flush, want 0", len(limiter.dirty))
			}
			status, err := limiter.Take(context.Background(), "limited", limit, time.Minute)
			if err != nil || status.Allowed {
				t.Fatalf("Take on a key with 1000 shared hits = (allowed %v, %v), want denied", status.Allowed, err)
			}
		})
	}
}

// TestCallerDeadline_DuringBufferedGetIsAnOutage: a caller deadline that ends the GET still counts locally with a nil error,
// because a Redis that does not answer in time is an outage.
func TestCallerDeadline_DuringBufferedGetIsAnOutage(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	now := time.Unix(1_700_000_000, 0)
	limiter := newLimiterFlushDirtyIndex(t, addr, &now)
	fake.blockGetPrefix("slow:", 0)
	defer fake.unblockGet()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	status, err := limiter.Take(ctx, "slow", 1, time.Minute)
	if err != nil || !status.Allowed {
		t.Fatalf("Take past its deadline = (allowed %v, %v), want the local admit", status.Allowed, err)
	}
	if _, outageErr := limiter.Outage(); outageErr == nil {
		t.Fatal("a GET that ran out of time must store an outage")
	}
}

// TestOutage_ExpiredWindowsAreDropped: while Redis is down each flush drops the windows whose TTL has passed, so the buffer
// holds the live windows only, however long the outage lasts.
func TestOutage_ExpiredWindowsAreDropped(t *testing.T) {
	const clients, seconds = 10, 30
	fake, addr := startTestFakeRedis(t)
	now := time.Unix(1_700_000_000, 0)
	limiter := newLimiterFlushDirtyIndex(t, addr, &now)
	fake.Kill()
	ctx := context.Background()
	for second := 0; second < seconds; second++ {
		for client := 0; client < clients; client++ {
			if _, err := limiter.Take(ctx, string(rune('a'+client)), 5, time.Second); err != nil {
				t.Fatal(err)
			}
		}
		if err := limiter.flushPending(ctx); err == nil {
			t.Fatal("flush on a killed Redis: want an error")
		}
		checkIndexesFlushDirtyIndex(t, limiter, true)
		now = now.Add(time.Second)
	}
	// The current and the previous window of every client.
	if held := len(limiter.windows); held > 2*clients {
		t.Fatalf("windows held after a %ds outage = %d, want at most %d", seconds, held, 2*clients)
	}
}

// TestFlush_ExpiredWindowInFlightIsKept: a window that expires while its EVAL is in flight stays until that EVAL returns, so
// a flush that succeeds still ends the outage and leaves nothing behind.
func TestFlush_ExpiredWindowInFlightIsKept(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	now := time.Unix(1_700_000_000, 0)
	limiter := newLimiterFlushDirtyIndex(t, addr, &now)
	ctx := context.Background()
	if _, err := limiter.Take(ctx, "a", 5, time.Second); err != nil {
		t.Fatal(err)
	}
	entered, release := fake.holdNextFlush()
	done := make(chan error, 1)
	go func() { done <- limiter.flushPending(ctx) }()
	<-entered
	limiter.mu.Lock()
	limiter.pruneLocked(now.Unix() + 10)
	held := len(limiter.dirty)
	limiter.mu.Unlock()
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if held != 1 {
		t.Fatalf("dirty windows while the EVAL is in flight = %d, want 1", held)
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if len(limiter.dirty) != 0 {
		t.Fatalf("dirty windows after the flush = %d, want 0", len(limiter.dirty))
	}
}
