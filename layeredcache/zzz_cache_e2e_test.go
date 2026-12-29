package layeredcache

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// liveEngine is one live engine address taken from the environment.
type liveEngine struct {
	name string
	addr string
}

// liveEngines returns the engines whose LAYEREDCACHE_LIVE_<ENGINE> is set. It skips under -short or when none is.
func liveEngines(tb testing.TB) []liveEngine {
	tb.Helper()
	if testing.Short() {
		tb.Skip("live engines skipped under -short")
	}
	var engines []liveEngine
	for _, name := range []string{"redis", "dragonfly", "valkey"} {
		if addr := os.Getenv("LAYEREDCACHE_LIVE_" + strings.ToUpper(name)); addr != "" {
			engines = append(engines, liveEngine{name: name, addr: addr})
		}
	}
	if len(engines) == 0 {
		tb.Skip("LAYEREDCACHE_LIVE_REDIS, LAYEREDCACHE_LIVE_DRAGONFLY, LAYEREDCACHE_LIVE_VALKEY unset")
	}
	return engines
}

// TestLive runs every check against each live engine.
func TestLive(t *testing.T) {
	for _, engine := range liveEngines(t) {
		engine := engine
		t.Run(engine.name, func(t *testing.T) {
			t.Run("BothLayersAndExpiry", func(t *testing.T) { checkLiveExpiry(t, engine.addr) })
			t.Run("LoadNeverServesOlderThanTheLastWrite", func(t *testing.T) { runConsistencyLoad(t, engine.addr) })
			t.Run("LoadInstancesConverge", func(t *testing.T) { runConvergenceLoad(t, engine.addr) })
			t.Run("OutageAndRecovery", func(t *testing.T) { runProxyOutage(t, engine.addr) })
			t.Run("YaegiLoad", func(t *testing.T) { runYaegiLoad(t, engine.addr) })
		})
	}
}

// checkLiveExpiry proves what the fake does not: the engine accepts the commands, keeps binary values, and expires the key.
func checkLiveExpiry(t *testing.T, addr string) {
	t.Helper()
	ctx := context.Background()
	cache, err := New(Config{Redis: newLoadCache(t, addr, 1, time.Second).redis, LocalMaxEntries: 10, LocalTTL: 50 * time.Millisecond, RedisTTL: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	other := newLoadCache(t, addr, 10, 50*time.Millisecond)
	key := loadPrefix(t) + "k"
	const binary = "a\r\nb\x00\xff"

	wantMiss(t, cache, key)
	if err := cache.Set(ctx, key, []byte(binary)); err != nil {
		t.Fatal(err)
	}
	wantGet(t, cache, key, binary)
	wantGet(t, other, key, binary)
	time.Sleep(100 * time.Millisecond) // local copy gone, Redis still has it
	wantGet(t, cache, key, binary)
	time.Sleep(2500 * time.Millisecond) // Redis expired it
	wantMiss(t, cache, key)
	wantMiss(t, other, key)

	if err := other.Set(ctx, key, nil); err != nil {
		t.Fatal(err)
	}
	wantGet(t, cache, key, "")
	if err := cache.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	wantMiss(t, cache, key)
}
