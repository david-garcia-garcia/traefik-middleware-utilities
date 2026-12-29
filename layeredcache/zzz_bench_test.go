package layeredcache

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// benchWorkers is how many goroutines the parallel benchmarks use in both modes.
const benchWorkers = 16

// BenchmarkGet measures Get against each live engine (LAYEREDCACHE_LIVE_*), compiled and interpreted, from one goroutine and
// from benchWorkers. local-hit never reaches Redis. redis-hit alternates two keys in a local layer of one entry.
func BenchmarkGet(b *testing.B) {
	for _, engine := range liveEngines(b) {
		for _, scenario := range []struct {
			name            string
			localMaxEntries int
		}{{"local-hit", 2}, {"redis-hit", 1}} {
			for _, workers := range []int{1, benchWorkers} {
				engine, scenario, workers := engine, scenario, workers
				name := fmt.Sprintf("%s/%s/%d", engine.name, scenario.name, workers)
				b.Run("compiled/"+name, func(b *testing.B) {
					benchCompiledGet(b, engine.addr, scenario.localMaxEntries, workers)
				})
				b.Run("yaegi/"+name, func(b *testing.B) {
					prefix := loadPrefix(b)
					interpreter := newCacheInterpreter(b)
					if got := evalCacheProbe(b, interpreter, fmt.Sprintf(`cacheprobe.Setup(%q, %q, %d)`, engine.addr, prefix, scenario.localMaxEntries)); got != "ok" {
						b.Fatal(got)
					}
					b.ResetTimer()
					if got := evalCacheProbe(b, interpreter, fmt.Sprintf(`cacheprobe.Loop(%q, %d, %d)`, prefix, workers, b.N)); got != "ok" {
						b.Fatal(got)
					}
				})
			}
		}
	}
}

// benchCompiledGet reads two keys in turn, b.N times, split between workers goroutines.
func benchCompiledGet(b *testing.B, addr string, localMaxEntries, workers int) {
	b.Helper()
	cache := newLoadCache(b, addr, localMaxEntries, time.Minute)
	prefix := loadPrefix(b)
	keys := []string{prefix + "0", prefix + "1"}
	for _, key := range keys {
		if err := cache.Set(context.Background(), key, []byte("value")); err != nil {
			b.Fatal(err)
		}
	}
	errs := make(chan error, workers)
	b.ResetTimer()
	for worker := 0; worker < workers; worker++ {
		go func() {
			var firstErr error
			for i := 0; i < b.N/workers+1; i++ {
				if _, found, err := cache.Get(context.Background(), keys[i%2]); err != nil || !found {
					firstErr = fmt.Errorf("found=%v err=%w", found, err)
					break
				}
			}
			errs <- firstErr
		}()
	}
	for worker := 0; worker < workers; worker++ {
		if err := <-errs; err != nil {
			b.Error(err)
		}
	}
}
