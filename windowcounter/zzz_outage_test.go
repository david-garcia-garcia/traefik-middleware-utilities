package windowcounter

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestOutage_FlushFailureStartsAndFlushSuccessEnds: a failed flush starts the outage at the limiter clock, a second
// failure keeps that start and reports the newer error, and a successful flush ends it.
func TestOutage_FlushFailureStartsAndFlushSuccessEnds(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	limiter := newFlushTestLimiter(t, addr)
	ctx := context.Background()
	start := time.Unix(1_700_000_000, 0)
	now := start
	limiter.SetNowForTest(func() time.Time { return now })

	if since, err := limiter.Outage(); err != nil || !since.IsZero() {
		t.Fatalf("Outage before any failure = (%v, %v), want zero and nil", since, err)
	}

	takeFlushTestHit(t, limiter, "a")
	fake.failNextFlushIncrBy("a:", 2)
	if err := limiter.flushPending(ctx); err == nil {
		t.Fatal("first flush: want the injected failure")
	}
	since, err := limiter.Outage()
	if err == nil || !strings.Contains(err.Error(), "injected incrby failure") {
		t.Fatalf("Outage error after the failed flush = %v, want the flush failure", err)
	}
	if !since.Equal(start) {
		t.Fatalf("Outage since = %v, want the first failure at %v", since, start)
	}

	now = start.Add(10 * time.Second)
	if flushErr := limiter.flushPending(ctx); flushErr == nil {
		t.Fatal("second flush: want the injected failure")
	}
	since, err = limiter.Outage()
	if err == nil {
		t.Fatal("Outage error after the second failed flush = nil, want the failure")
	}
	if !since.Equal(start) {
		t.Fatalf("Outage since after a second failure = %v, want the first failure at %v", since, start)
	}

	if flushErr := limiter.flushPending(ctx); flushErr != nil {
		t.Fatalf("third flush: %v", flushErr)
	}
	if since, err = limiter.Outage(); err != nil || !since.IsZero() {
		t.Fatalf("Outage after a successful flush = (%v, %v), want zero and nil", since, err)
	}
}

// TestOutage_GetFailureStartsAndGetSuccessEnds: a buffered Take whose GET fails starts the outage while still
// returning a nil error; once sync_rate has passed, a Take whose GET succeeds ends it.
func TestOutage_GetFailureStartsAndGetSuccessEnds(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	const syncRate = time.Hour
	limiter, err := New(newSimpleRedisForTest(t, addr), syncRate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limiter.Close)
	window := 2 * time.Hour
	now := outageTestClock(window)
	limiter.SetNowForTest(func() time.Time { return now })

	rememberOutageForTest(limiter)
	since, outageErr := limiter.Outage()
	if outageErr == nil || !since.Equal(now) {
		t.Fatalf("Outage after a stored GET failure = (%v, %v), want (%v, error)", since, outageErr, now)
	}

	// Within sync_rate the Take skips Redis, so the outage stays.
	if _, takeErr := limiter.Take(context.Background(), "k", 10, window); takeErr != nil {
		t.Fatalf("buffered Take during the outage: %v", takeErr)
	}
	if _, outageErr = limiter.Outage(); outageErr == nil {
		t.Fatal("Outage within sync_rate = nil, want the stored failure")
	}

	now = now.Add(syncRate)
	if _, takeErr := limiter.Take(context.Background(), "other", 10, window); takeErr != nil {
		t.Fatalf("buffered Take after sync_rate: %v", takeErr)
	}
	if since, outageErr = limiter.Outage(); outageErr != nil || !since.IsZero() {
		t.Fatalf("Outage after a successful GET = (%v, %v), want zero and nil", since, outageErr)
	}
}

// TestOutage_DeadRedisBufferedTakeReportsOutage: against a killed Redis, buffered Take keeps returning nil errors
// and Outage is what tells the caller Redis is down.
func TestOutage_DeadRedisBufferedTakeReportsOutage(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	limiter, err := New(newSimpleRedisForTest(t, addr), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limiter.Close)
	window := 2 * time.Hour
	now := outageTestClock(window)
	limiter.SetNowForTest(func() time.Time { return now })

	fake.Kill()
	if _, takeErr := limiter.Take(context.Background(), "k", 10, window); takeErr != nil {
		t.Fatalf("buffered Take on a dead Redis: %v, want nil", takeErr)
	}
	since, outageErr := limiter.Outage()
	if outageErr == nil {
		t.Fatal("Outage on a dead Redis = nil, want the GET failure")
	}
	if !since.Equal(now) {
		t.Fatalf("Outage since = %v, want %v", since, now)
	}
}

// TestOutage_ExactModeNeverStoresOutage: exact mode returns the Redis error from Take and stores no outage.
func TestOutage_ExactModeNeverStoresOutage(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	limiter, err := New(newSimpleRedisForTest(t, addr), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limiter.Close)

	fake.Kill()
	if _, takeErr := limiter.Take(context.Background(), "k", 10, 2*time.Hour); takeErr == nil {
		t.Fatal("exact Take on a dead Redis: nil error, want the Redis error")
	}
	if since, outageErr := limiter.Outage(); outageErr != nil || !since.IsZero() {
		t.Fatalf("exact-mode Outage = (%v, %v), want zero and nil", since, outageErr)
	}
}
