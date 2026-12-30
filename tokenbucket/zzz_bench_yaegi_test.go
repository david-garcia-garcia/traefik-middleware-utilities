package tokenbucket

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// runYaegiAllowBench times loop, an allowbench call with the count as its last argument, after setup. redisAddr is the live
// engine the loop talks to ("" for Memory); its round trips are reported as redis-roundtrips/op.
func runYaegiAllowBench(b *testing.B, redisAddr, setup, loop string) {
	b.Helper()
	var roundTrips func() int64
	if redisAddr != "" {
		roundTrips = func() int64 { return liveBenchRoundTrips(b, redisAddr) }
	}
	yaegitest.Bench(b, roundTrips, setup, loop, allowbenchSrc)
}

// BenchmarkYaegiMemoryAllow measures interpreted in-process Allow: one hot key (the tail of the expiry list, never moved),
// 10k rotating sources (every Allow moves a stored source), and a never-seen key against a full table of live sources.
func BenchmarkYaegiMemoryAllow(b *testing.B) {
	b.Run("hot-key", func(b *testing.B) {
		runYaegiAllowBench(b, "", "", `allowbench.MemoryHotKeyLoop(%d)`)
	})
	b.Run("rotating-10k", func(b *testing.B) {
		runYaegiAllowBench(b, "", fmt.Sprintf(`allowbench.SetupMemoryRotating(%d)`, benchRotatingKeys), `allowbench.MemoryRotatingLoop(%d)`)
	})
	b.Run("new-key-full-table", func(b *testing.B) {
		runYaegiAllowBench(b, "", fmt.Sprintf(`allowbench.SetupMemoryFullTable(%d)`, maxMemorySources), `allowbench.MemoryNewKeyLoop(%d)`)
	})
}

// BenchmarkYaegiRedisAllow measures interpreted Redis Allow against each live engine (TOKENBUCKET_LIVE_*): one hot key and
// 10k rotating keys, each Allowed once during setup, untimed. It skips under -short or when no engine address is set.
func BenchmarkYaegiRedisAllow(b *testing.B) {
	for _, engine := range liveEngineAddrs(b) {
		engine := engine
		b.Run(engine.name+"/hot-key", func(b *testing.B) {
			runYaegiAllowBench(b, engine.addr, "", fmt.Sprintf(`allowbench.RedisHotKeyLoop(%q, %%d)`, engine.addr))
		})
		b.Run(engine.name+"/rotating-10k", func(b *testing.B) {
			runYaegiAllowBench(b, engine.addr, fmt.Sprintf(`allowbench.SetupRedisRotating(%q, %d)`, engine.addr, benchRotatingKeys), `allowbench.RedisRotatingLoop(%d)`)
		})
	}
}

// allowbenchSrc is the interpreted probe: each loop builds one limiter with the bench settings and Allows count times.
const allowbenchSrc = `package allowbench

import (
	"context"
	"strconv"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/tokenbucket"
)

// benchMemory, benchRedis, benchKeys, and benchNewKeys are the state a Setup function leaves for the timed loop.
var (
	benchMemory  *tokenbucket.Memory
	benchRedis   *tokenbucket.Redis
	benchKeys    []string
	benchNewKeys int
)

// newBenchMemory builds an in-process limiter with the bench settings.
func newBenchMemory() (*tokenbucket.Memory, string) {
	limiter, err := tokenbucket.NewMemory(1000, 100, 5*time.Millisecond, 2*time.Second)
	if err != nil {
		return nil, "new:" + err.Error()
	}
	return limiter, ""
}

// SetupMemoryRotating stores count live sources ip:0..ip:(count-1) on the real clock for MemoryRotatingLoop.
func SetupMemoryRotating(count int) string {
	limiter, msg := newBenchMemory()
	if msg != "" {
		return msg
	}
	benchKeys = make([]string, count)
	for i := range benchKeys {
		benchKeys[i] = "ip:" + strconv.Itoa(i)
	}
	benchMemory = limiter
	return MemoryRotatingLoop(count)
}

// MemoryRotatingLoop runs count Allow calls over the stored sources in turn.
func MemoryRotatingLoop(count int) string {
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := benchMemory.Allow(ctx, benchKeys[i%len(benchKeys)]); err != nil {
			return "allow:" + err.Error()
		}
	}
	return "ok"
}

// SetupMemoryFullTable fills the store with count live sources on a frozen clock for MemoryNewKeyLoop.
func SetupMemoryFullTable(count int) string {
	limiter, msg := newBenchMemory()
	if msg != "" {
		return msg
	}
	now := time.Unix(1700000000, 0)
	limiter.SetNowForTest(func() time.Time { return now })
	benchMemory = limiter
	return MemoryNewKeyLoop(count)
}

// MemoryNewKeyLoop runs count Allow calls, each on a never-seen key, so every one evicts a live source.
func MemoryNewKeyLoop(count int) string {
	ctx := context.Background()
	for i := 0; i < count; i++ {
		benchNewKeys++
		if _, err := benchMemory.Allow(ctx, "new:"+strconv.Itoa(benchNewKeys)); err != nil {
			return "allow:" + err.Error()
		}
	}
	return "ok"
}

// MemoryHotKeyLoop runs count in-process Allow calls on one key.
func MemoryHotKeyLoop(count int) string {
	limiter, err := tokenbucket.NewMemory(1000, 100, 5*time.Millisecond, 2*time.Second)
	if err != nil {
		return "new:" + err.Error()
	}
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := limiter.Allow(ctx, "ip:1.2.3.4"); err != nil {
			return "allow:" + err.Error()
		}
	}
	return "ok"
}

// SetupRedisRotating builds a Redis limiter and Allows keys ip:0..ip:(count-1) once each for RedisRotatingLoop.
func SetupRedisRotating(host string, count int) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host})
	if err != nil {
		return "client:" + err.Error()
	}
	limiter, err := tokenbucket.NewRedis(client, 1000, 100, 5*time.Millisecond, 2*time.Second)
	if err != nil {
		return "new:" + err.Error()
	}
	benchRedis = limiter
	benchKeys = make([]string, count)
	for i := range benchKeys {
		benchKeys[i] = "ip:" + strconv.Itoa(i)
	}
	return RedisRotatingLoop(count)
}

// RedisRotatingLoop runs count Redis Allow calls over the stored keys in turn.
func RedisRotatingLoop(count int) string {
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := benchRedis.Allow(ctx, benchKeys[i%len(benchKeys)]); err != nil {
			return "allow:" + err.Error()
		}
	}
	return "ok"
}

// RedisHotKeyLoop runs count Redis Allow calls on one key through one client.
func RedisHotKeyLoop(host string, count int) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host})
	if err != nil {
		return "client:" + err.Error()
	}
	limiter, err := tokenbucket.NewRedis(client, 1000, 100, 5*time.Millisecond, 2*time.Second)
	if err != nil {
		return "new:" + err.Error()
	}
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := limiter.Allow(ctx, "ip:1.2.3.4"); err != nil {
			return "allow:" + err.Error()
		}
	}
	return "ok"
}
`
