package windowcounter

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// newSimpleRedisForTest returns a New client for tests.
func newSimpleRedisForTest(tb testing.TB, host string) *simpleredis.SimpleRedis {
	tb.Helper()
	client, err := simpleredis.New(simpleredis.Config{Host: host})
	if err != nil {
		tb.Fatal(err)
	}
	return client
}

func TestCountFromRedisGet_WrappedMissIsZero(t *testing.T) {
	wrapped := fmt.Errorf("context: %w", simpleredis.ErrMiss)
	if wrapped.Error() == simpleredis.RedisMiss {
		t.Fatal("wrapped.Error() still equals RedisMiss; test would not catch dest string compare")
	}
	n, err := countFromRedisGet(nil, wrapped)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("count %d, want 0", n)
	}
}

func TestTake_NThenDeny(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	const limit int64 = 3
	window := time.Minute
	for i := int64(0); i < limit; i++ {
		status, takeErr := limiter.Take(context.Background(), "k", limit, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if !status.Allowed {
			t.Fatalf("take %d denied, estimated %v", i+1, status.Estimated)
		}
	}
	status, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if status.Allowed {
		t.Fatalf("take %d allowed, estimated %v", limit+1, status.Estimated)
	}
	if status.Estimated <= float64(limit) {
		t.Fatalf("denied estimate %v want > %d", status.Estimated, limit)
	}
}

func TestTake_ExpireOnFirstHit(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	window := 10 * time.Second
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	if _, err := limiter.Take(context.Background(), "k", 5, window); err != nil {
		t.Fatal(err)
	}
	got := fake.lastExpireCommand()
	if len(got) < 3 || got[0] != redisExpireCommand || got[2] != "20" {
		t.Fatalf("expire argv %v want EXPIRE … 20", got)
	}
	afterFirst := fake.expireCommandCount()
	if _, err := limiter.Take(context.Background(), "k", 5, window); err != nil {
		t.Fatal(err)
	}
	if got := fake.expireCommandCount(); got != afterFirst {
		t.Fatalf("second Take expire count %d want %d (TTL already set)", got, afterFirst)
	}
}

func TestTake_SlidingBoundaryDoesNotDouble(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	window := 10 * time.Second
	const limit int64 = 2
	start := time.Unix(1_700_000_000, 0)
	now := start.Add(9 * time.Second)
	limiter.SetNowForTest(func() time.Time { return now })
	for i := int64(0); i < limit; i++ {
		status, takeErr := limiter.Take(context.Background(), "k", limit, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if !status.Allowed {
			t.Fatalf("fill take %d denied", i+1)
		}
	}
	now = start.Add(window)
	limiter.SetNowForTest(func() time.Time { return now })
	status, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if status.Allowed {
		t.Fatalf("boundary take allowed, estimated %v (fixed-window double)", status.Estimated)
	}
}

func TestTake_Unreachable(t *testing.T) {
	client := newSimpleRedisForTest(t, "127.0.0.1:1")
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = limiter.Take(context.Background(), "k", 1, time.Minute)
	if err == nil || err.Error() != simpleredis.RedisUnreachable {
		t.Fatalf("err %v want %s", err, simpleredis.RedisUnreachable)
	}
}

func TestNew_NegativeSyncRate(t *testing.T) {
	client := newSimpleRedisForTest(t, "")
	if _, err := New(client, -time.Second); err == nil {
		t.Fatal("want error")
	}
}

func TestNew_FloorsSyncRateBelow20ms(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	if limiter.syncRate != minSyncRate {
		t.Fatalf("syncRate %v want %v", limiter.syncRate, minSyncRate)
	}
}

func TestTake_SubSecondWindow(t *testing.T) {
	client := newSimpleRedisForTest(t, "127.0.0.1:1")
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = limiter.Take(context.Background(), "k", 1, 500*time.Millisecond)
	if err == nil {
		t.Fatal("want window error")
	}
}

func TestBuffered_TickerFlushesWithoutSleep(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	status, err := limiter.Take(context.Background(), "tick-k", 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Allowed {
		t.Fatal("first take denied")
	}
	windowStart := now.Unix() / 60 * 60
	redisKey := redisWindowKey("tick-k", windowStart)
	deadline := time.Now().Add(time.Second)
	for {
		raw, getErr := client.Get(context.Background(), redisKey)
		if getErr == nil && string(raw) == "1" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ticker did not flush; get err %v value %q", getErr, raw)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestBuffered_TwoClientsShareWithoutLastWriteWins(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	aClient := newSimpleRedisForTest(t, addr)
	bClient := newSimpleRedisForTest(t, addr)
	a, err := New(aClient, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(bClient, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	const limit int64 = 3
	window := time.Minute
	for i := 0; i < 2; i++ {
		status, takeErr := a.Take(context.Background(), "share", limit, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if !status.Allowed {
			t.Fatalf("a take %d denied", i+1)
		}
		status, takeErr = b.Take(context.Background(), "share", limit, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if !status.Allowed {
			t.Fatalf("b take %d denied", i+1)
		}
	}
	a.Sleep()
	b.Sleep()
	status, err := a.Take(context.Background(), "share", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if status.Allowed {
		t.Fatalf("shared count last-write-wins? allowed estimated %v", status.Estimated)
	}
}

func TestClose_StopsTickerAndKeepsRedis(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, minSyncRate)
	if err != nil {
		t.Fatal(err)
	}
	limiter.Sleep()
	limiter.Close()
	if _, err := client.Incr(context.Background(), "still-open"); err != nil {
		t.Fatalf("redis closed by limiter: %v", err)
	}
	limiter.Wake()
	limiter.mu.Lock()
	running := limiter.flushTimer != nil
	limiter.mu.Unlock()
	if running {
		t.Fatal("Wake after Close started a ticker")
	}
}

// TestWake_StartsTickerAfterSleep checks that Wake after a completed Sleep starts the flush ticker again, including a second Sleep while already stopped.
func TestWake_StartsTickerAfterSleep(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, minSyncRate)
	if err != nil {
		t.Fatal(err)
	}
	defer limiter.Close()
	limiter.Sleep()
	limiter.Sleep()
	limiter.mu.Lock()
	stopped := limiter.flushTimer == nil
	limiter.mu.Unlock()
	if !stopped {
		t.Fatal("Sleep left a ticker running")
	}
	limiter.Wake()
	limiter.mu.Lock()
	running := limiter.flushTimer != nil
	limiter.mu.Unlock()
	if !running {
		t.Fatal("Wake after Sleep did not start a ticker")
	}
}

func TestAllow_IsTake(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	status, err := limiter.Allow(context.Background(), "k", 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Allowed {
		t.Fatal("first Allow denied")
	}
}

func TestPeek_DoesNotIncrement(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 5
	window := time.Minute
	for i := 0; i < 5; i++ {
		status, peekErr := limiter.Peek(context.Background(), "k", limit, window)
		if peekErr != nil {
			t.Fatal(peekErr)
		}
		if !status.Allowed {
			t.Fatalf("peek %d denied, estimated %v", i+1, status.Estimated)
		}
		if status.Estimated != 0 {
			t.Fatalf("peek %d estimated %v want 0", i+1, status.Estimated)
		}
	}
	status, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Allowed {
		t.Fatal("take after peeks denied")
	}
	if status.Estimated != 1 {
		t.Fatalf("take estimated %v want 1", status.Estimated)
	}
}

func TestPeek_BufferedDoesNotIncrement(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 5
	window := time.Minute
	for i := 0; i < 5; i++ {
		status, peekErr := limiter.Peek(context.Background(), "k", limit, window)
		if peekErr != nil {
			t.Fatal(peekErr)
		}
		if !status.Allowed {
			t.Fatalf("peek %d denied, estimated %v", i+1, status.Estimated)
		}
		if status.Estimated != 0 {
			t.Fatalf("peek %d estimated %v want 0", i+1, status.Estimated)
		}
	}
	status, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Allowed {
		t.Fatal("take after buffered peeks denied")
	}
	if status.Estimated != 1 {
		t.Fatalf("take estimated %v want 1", status.Estimated)
	}
}

func TestPeek_AgreesWithTakeBeforeIncrement(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 3
	window := time.Minute
	for i := int64(0); i < limit-1; i++ {
		if _, takeErr := limiter.Take(context.Background(), "k", limit, window); takeErr != nil {
			t.Fatal(takeErr)
		}
	}
	peekStatus, err := limiter.Peek(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	takeStatus, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if takeStatus.Allowed != peekStatus.Allowed {
		t.Fatalf("take allowed %v peek allowed %v", takeStatus.Allowed, peekStatus.Allowed)
	}
	if takeStatus.Estimated != peekStatus.Estimated+1 {
		t.Fatalf("take estimated %v peek estimated %v", takeStatus.Estimated, peekStatus.Estimated)
	}
}

func TestPeek_BufferedTakeThenPeekDenies(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 2
	window := time.Minute
	for i := int64(0); i < limit+1; i++ {
		if _, takeErr := limiter.Take(context.Background(), "k", limit, window); takeErr != nil {
			t.Fatal(takeErr)
		}
	}
	peekStatus, err := limiter.Peek(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if peekStatus.Allowed {
		t.Fatalf("buffered peek after fill allowed, estimated %v", peekStatus.Estimated)
	}
	takeStatus, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if takeStatus.Allowed != peekStatus.Allowed {
		t.Fatalf("take allowed %v peek allowed %v", takeStatus.Allowed, peekStatus.Allowed)
	}
	if takeStatus.Estimated != peekStatus.Estimated+1 {
		t.Fatalf("take estimated %v peek estimated %v", takeStatus.Estimated, peekStatus.Estimated)
	}
}

func TestPeek_StaysDeniedThenSlidesAllowed(t *testing.T) {
	_, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	window := 10 * time.Second
	const limit int64 = 2
	start := time.Unix(1_700_000_000, 0)
	now := start
	limiter.SetNowForTest(func() time.Time { return now })
	for i := int64(0); i < limit+1; i++ {
		if _, takeErr := limiter.Take(context.Background(), "k", limit, window); takeErr != nil {
			t.Fatal(takeErr)
		}
	}
	status, err := limiter.Peek(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if status.Allowed {
		t.Fatalf("peek after fill allowed, estimated %v", status.Estimated)
	}
	now = start.Add(window)
	limiter.SetNowForTest(func() time.Time { return now })
	status, err = limiter.Peek(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if status.Allowed {
		t.Fatalf("peek at next window start allowed, estimated %v (weight still 1)", status.Estimated)
	}
	now = start.Add(window + 4*time.Second)
	limiter.SetNowForTest(func() time.Time { return now })
	status, err = limiter.Peek(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Allowed {
		t.Fatalf("peek after formula cooldown denied, estimated %v", status.Estimated)
	}
	if status.Estimated > float64(limit) {
		t.Fatalf("allowed estimate %v want <= %d", status.Estimated, limit)
	}
}

func TestPeek_BufferedSkipStormDoesNotGetEveryCall(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 10
	window := time.Minute
	if _, err := limiter.Peek(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	afterSeed := fake.getCallCount()
	if afterSeed == 0 {
		t.Fatal("seed peek sent no GET")
	}
	for i := 0; i < 20; i++ {
		if _, peekErr := limiter.Peek(context.Background(), "k", limit, window); peekErr != nil {
			t.Fatal(peekErr)
		}
	}
	if got := fake.getCallCount(); got != afterSeed {
		t.Fatalf("skip storm GET %d want %d (seed only)", got, afterSeed)
	}
}

// TestTake_ExactSendsOneCommand proves each exact Take is one EVALSHA that also reads the previous window.
func TestTake_ExactSendsOneCommand(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	fake.enableScriptCache()
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	window := 10 * time.Second
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	// Two hits fill the first window; the first one also loads the script.
	for i := 0; i < 2; i++ {
		if _, takeErr := limiter.Take(context.Background(), "k", 10, window); takeErr != nil {
			t.Fatal(takeErr)
		}
	}
	// At the start of the next window those two hits still weigh 1 each.
	now = now.Add(window)
	before := fake.commandCount()
	const n = 4
	for i := 1; i <= n; i++ {
		status, takeErr := limiter.Take(context.Background(), "k", 10, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if want := float64(2 + i); status.Estimated != want {
			t.Fatalf("take %d estimated %v want %v", i, status.Estimated, want)
		}
	}
	if got := fake.commandCount() - before; got != n {
		t.Fatalf("%d exact Takes sent %d commands, want %d", n, got, n)
	}
}

// TestPeek_ExactSendsOneMGet proves each exact Peek reads both windows in one MGET.
func TestPeek_ExactSendsOneMGet(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	window := 10 * time.Second
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	// Two hits in the previous window, one in the current.
	for _, at := range []time.Time{now, now, now.Add(window)} {
		now = at
		if _, takeErr := limiter.Take(context.Background(), "k", 10, window); takeErr != nil {
			t.Fatal(takeErr)
		}
	}
	before := fake.commandCount()
	const n = 4
	for i := 0; i < n; i++ {
		status, peekErr := limiter.Peek(context.Background(), "k", 10, window)
		if peekErr != nil {
			t.Fatal(peekErr)
		}
		if status.Estimated != 3 {
			t.Fatalf("peek estimated %v want 3", status.Estimated)
		}
	}
	if got := fake.commandCount() - before; got != n {
		t.Fatalf("%d exact Peeks sent %d commands, want %d", n, got, n)
	}
	if got := fake.mgetCallCount(); got != n {
		t.Fatalf("exact Peek MGET %d want %d", got, n)
	}
}

func TestPeek_Unreachable(t *testing.T) {
	client := newSimpleRedisForTest(t, "127.0.0.1:1")
	limiter, err := New(client, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = limiter.Peek(context.Background(), "k", 1, time.Minute)
	if err == nil || err.Error() != simpleredis.RedisUnreachable {
		t.Fatalf("err %v want %s", err, simpleredis.RedisUnreachable)
	}
}

// takeUntilLocalDeny takes until this node's sliding estimate exceeds limit, requiring a nil error on every call.
func takeUntilLocalDeny(t *testing.T, limiter *Limiter, key string, hitsTaken, limit int64, window time.Duration) {
	t.Helper()
	ctx := context.Background()
	for hit := hitsTaken; hit < limit; hit++ {
		status, err := limiter.Take(ctx, key, limit, window)
		if err != nil {
			t.Fatalf("buffered take after outage err %v want nil, estimated %v", err, status.Estimated)
		}
		if !status.Allowed {
			t.Fatalf("buffered take %d denied, estimated %v want admit until %d", hit+1, status.Estimated, limit)
		}
	}
	status, err := limiter.Take(ctx, key, limit, window)
	if err != nil {
		t.Fatalf("buffered take after limit err %v want nil", err)
	}
	if status.Allowed {
		t.Fatalf("buffered take after limit allowed, estimated %v want deny", status.Estimated)
	}
}

// peekNilError requires Peek to return a nil error.
func peekNilError(t *testing.T, limiter *Limiter, key string, limit int64, window time.Duration) {
	t.Helper()
	status, err := limiter.Peek(context.Background(), key, limit, window)
	if err != nil {
		t.Fatalf("buffered peek after outage err %v want nil, estimated %v", err, status.Estimated)
	}
}

func TestTake_BufferedPendingDeltaOutage(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 5
	window := 2 * time.Hour
	if _, err := limiter.Take(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	getsAfterSeed := fake.getCallCount()
	if _, err := limiter.Take(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	if fake.getCallCount() != getsAfterSeed {
		t.Fatal("buffered Take GETs while the delta is still fresh")
	}
	fake.Kill()
	now = now.Add(time.Hour)
	limiter.SetNowForTest(func() time.Time { return now })
	getsAfterKill := fake.getCallCount()
	takeUntilLocalDeny(t, limiter, "k", 2, limit, window)
	if fake.getCallCount() != getsAfterKill {
		t.Fatal("buffered Take GETs Redis after kill with a pending delta")
	}
	peekNilError(t, limiter, "k", limit, window)
}

func TestTake_BufferedFlushThenKillKeepsLocalCap(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, minSyncRate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	const limit int64 = 5
	window := time.Minute
	if _, err := limiter.Take(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		limiter.mu.Lock()
		delta := int64(0)
		for _, state := range limiter.windows {
			delta += state.localDelta
		}
		limiter.mu.Unlock()
		if delta == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("flush did not clear localDelta")
		}
		time.Sleep(5 * time.Millisecond)
	}
	fake.Kill()
	takeUntilLocalDeny(t, limiter, "k", 1, limit, window)
	peekNilError(t, limiter, "k", limit, window)
}

func TestTake_BufferedStoredOutageSkipsShareRefreshGET(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	const limit int64 = 5
	window := time.Minute
	if _, err := limiter.Take(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	if err := limiter.flushPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	getsBeforeOutage := fake.getCallCount()
	limiter.mu.Lock()
	limiter.rememberOutageLocked(errors.New(simpleredis.RedisUnreachable))
	limiter.mu.Unlock()
	status, err := limiter.Take(context.Background(), "k", limit, window)
	if err != nil {
		t.Fatalf("buffered take with stored outage err %v want nil, estimated %v", err, status.Estimated)
	}
	if !status.Allowed {
		t.Fatalf("buffered take denied while under limit, estimated %v", status.Estimated)
	}
	if fake.getCallCount() != getsBeforeOutage {
		t.Fatal("share-refresh GET while lastOutageErr is stored")
	}
}

func TestTake_BufferedTwoInstancesOutage(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	a, err := New(newSimpleRedisForTest(t, addr), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(newSimpleRedisForTest(t, addr), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		b.Close()
	})
	now := time.Unix(1_700_000_000, 0)
	a.SetNowForTest(func() time.Time { return now })
	b.SetNowForTest(func() time.Time { return now })
	const limit int64 = 5
	window := 2 * time.Hour
	for _, limiter := range []*Limiter{a, b} {
		status, takeErr := limiter.Take(context.Background(), "share", limit, window)
		if takeErr != nil {
			t.Fatal(takeErr)
		}
		if !status.Allowed {
			t.Fatal("healthy take denied")
		}
	}
	fake.Kill()
	now = now.Add(time.Hour)
	a.SetNowForTest(func() time.Time { return now })
	b.SetNowForTest(func() time.Time { return now })
	takeUntilLocalDeny(t, a, "share", 1, limit, window)
	takeUntilLocalDeny(t, b, "share", 1, limit, window)
	peekNilError(t, a, "share", limit, window)
	peekNilError(t, b, "share", limit, window)
}

// TestStatusFromWindowSlots_BadReply proves an exact reply without two integer-or-nil slots is redis:issue? with its cause.
func TestStatusFromWindowSlots_BadReply(t *testing.T) {
	for name, slots := range map[string][][]byte{
		"one slot":     {[]byte("1")},
		"bad current":  {[]byte("x"), nil},
		"bad previous": {[]byte("1"), []byte("x")},
	} {
		status, err := statusFromWindowSlots(slidingWindow{}, 1, slots)
		if err == nil || !strings.HasPrefix(err.Error(), simpleredis.RedisIssue) {
			t.Fatalf("%s: err %v want %s", name, err, simpleredis.RedisIssue)
		}
		if status != (Status{}) {
			t.Fatalf("%s: status %+v want zero", name, status)
		}
		if len(slots) == 2 && !errors.Is(err, strconv.ErrSyntax) {
			t.Fatalf("%s: err %v want wrapped syntax", name, err)
		}
	}
}

func TestTake_BufferedSleepStoresFlushError(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	if _, err := limiter.Take(context.Background(), "k", 5, time.Minute); err != nil {
		t.Fatal(err)
	}
	fake.Kill()
	limiter.Sleep()
	getsAfterSleep := fake.getCallCount()
	takeUntilLocalDeny(t, limiter, "k", 1, 5, time.Minute)
	if fake.getCallCount() != getsAfterSleep {
		t.Fatal("buffered Take GETs Redis after a stored flush error")
	}
	peekNilError(t, limiter, "k", 5, time.Minute)
}

func TestPeek_BufferedEmptyFlushThenKill(t *testing.T) {
	fake, addr := startTestFakeRedis(t)
	client := newSimpleRedisForTest(t, addr)
	limiter, err := New(client, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { limiter.Close() })
	now := time.Unix(1_700_000_000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	const limit int64 = 5
	window := 2 * time.Hour
	if _, err := limiter.Take(context.Background(), "k", limit, window); err != nil {
		t.Fatal(err)
	}
	limiter.Sleep()
	fake.Kill()
	now = now.Add(time.Hour)
	limiter.SetNowForTest(func() time.Time { return now })
	getsAfterKill := fake.getCallCount()
	peekNilError(t, limiter, "k", limit, window)
	if fake.getCallCount() != getsAfterKill {
		t.Fatal("buffered Peek GETs Redis after kill")
	}
}
