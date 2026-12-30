package lru

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// TestYaegi_LRU proves eviction order, ttl, and interpreted struct values run interpreted. Traefik is not started.
func TestYaegi_LRU(t *testing.T) {
	if got := yaegitest.Eval(t, `lruprobe.Check()`, lruprobeSrc); got != "ok" {
		t.Fatalf("yaegi lru: %q, want ok", got)
	}
}

// TestYaegi_LRULoad shares one cache between interpreted goroutines.
func TestYaegi_LRULoad(t *testing.T) {
	if got := yaegitest.Eval(t, `lruprobe.Load(16, 1500)`, lruprobeSrc); got != "ok" {
		t.Fatalf("yaegi lru load: %q, want ok", got)
	}
}

// benchCap is the cache size of every benchmark.
const benchCap = 10000

// BenchmarkCache measures compiled Get of one hot key, Get over every stored key (each one relinks), and Set of a new key
// in a full cache (each one evicts).
func BenchmarkCache(b *testing.B) {
	b.Run("get-hot", func(b *testing.B) {
		cache := newTestCache(b, benchCap)
		cache.Set("k", 1, 0)
		for i := 0; i < b.N; i++ {
			cache.Get("k")
		}
	})
	b.Run("get-rotating", func(b *testing.B) {
		cache := newTestCache(b, benchCap)
		keys := make([]string, benchCap)
		for i := range keys {
			keys[i] = strconv.Itoa(i)
			cache.Set(keys[i], i, 0)
		}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			cache.Get(keys[i%benchCap])
		}
	})
	b.Run("get-parallel", func(b *testing.B) {
		cache := newTestCache(b, benchCap)
		cache.Set("k", 1, 0)
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				cache.Get("k")
			}
		})
	})
	b.Run("set-evict", func(b *testing.B) {
		cache := newTestCache(b, benchCap)
		for i := 0; i < b.N; i++ {
			cache.Set(strconv.Itoa(i), i, 0)
		}
	})
}

// BenchmarkYaegiCache is BenchmarkCache interpreted, as Traefik runs a plugin.
func BenchmarkYaegiCache(b *testing.B) {
	for _, loop := range []string{"GetHot", "GetRotating", "GetParallel", "SetEvict"} {
		loop := loop
		b.Run(loop, func(b *testing.B) {
			yaegitest.Bench(b, nil, fmt.Sprintf(`lruprobe.Setup(%d)`, benchCap), `lruprobe.`+loop+`(%d)`, lruprobeSrc)
		})
	}
}

// lruprobeSrc is the interpreted caller.
const lruprobeSrc = `package lruprobe

import (
	"strconv"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
)

type verdict struct {
	name string
}

// Check returns "ok" or the first thing that is wrong.
func Check() string {
	if _, err := lru.New(0); err == nil {
		return "cap-0-accepted"
	}
	cache, err := lru.New(2)
	if err != nil {
		return "new:" + err.Error()
	}
	now := time.Unix(1700000000, 0)
	cache.SetNowForTest(func() time.Time { return now })
	cache.Set("a", &verdict{name: "va"}, 0)
	cache.Set("b", []byte("vb"), time.Second)
	stored, found := cache.Get("a")
	if !found || stored.(*verdict).name != "va" {
		return "a"
	}
	cache.Set("c", "vc", 0) // evicts b
	if _, found := cache.Get("b"); found {
		return "b-not-evicted"
	}
	cache.Set("b", []byte("vb"), time.Second) // evicts a
	if _, found := cache.Get("a"); found {
		return "a-not-evicted"
	}
	raw, found := cache.Get("b")
	if !found || string(raw.([]byte)) != "vb" {
		return "b"
	}
	now = now.Add(time.Second)
	if _, found := cache.Get("b"); found {
		return "b-not-expired"
	}
	cache.Delete("c")
	if cache.Len() != 0 {
		return "len:" + strconv.Itoa(cache.Len())
	}
	return "ok"
}

// Load runs workers goroutines on one small cache and returns "ok" when every value belongs to its key and the cap holds.
func Load(workers, count int) string {
	const maxEntries = 32
	cache, err := lru.New(maxEntries)
	if err != nil {
		return "new:" + err.Error()
	}
	var mu sync.Mutex
	problem := "ok"
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			for i := 0; i < count; i++ {
				key := strconv.Itoa((i*7 + seed) % 80)
				switch i % 6 {
				case 0, 1:
					cache.Set(key, &verdict{name: key}, time.Minute)
				case 2:
					cache.Delete(key)
				default:
					stored, found := cache.Get(key)
					if found && stored.(*verdict).name != key {
						mu.Lock()
						problem = "value of another key in " + key
						mu.Unlock()
					}
				}
				if cache.Len() > maxEntries {
					mu.Lock()
					problem = "above the cap"
					mu.Unlock()
				}
			}
		}(w)
	}
	wg.Wait()
	// The structure still works: fill it and find exactly the last maxEntries keys.
	for i := 0; i < 2*maxEntries; i++ {
		cache.Set("after"+strconv.Itoa(i), i, 0)
	}
	for i := 0; i < 2*maxEntries; i++ {
		if _, found := cache.Get("after" + strconv.Itoa(i)); found != (i >= maxEntries) {
			return "broken after the load at " + strconv.Itoa(i)
		}
	}
	return problem
}

var (
	benchCache *lru.Cache
	benchKeys  []string
)

// Setup fills the benchmark cache.
func Setup(count int) string {
	benchCache, _ = lru.New(count)
	benchKeys = nil
	for i := 0; i < count; i++ {
		benchKeys = append(benchKeys, strconv.Itoa(i))
		benchCache.Set(benchKeys[i], i, 0)
	}
	return "ok"
}

func GetHot(count int) string {
	for i := 0; i < count; i++ {
		benchCache.Get("1")
	}
	return "ok"
}

func GetRotating(count int) string {
	for i := 0; i < count; i++ {
		benchCache.Get(benchKeys[i%len(benchKeys)])
	}
	return "ok"
}

// GetParallel splits count reads of one key between 16 goroutines.
func GetParallel(count int) string {
	const workers = 16
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < count/workers+1; i++ {
				benchCache.Get("1")
			}
		}()
	}
	wg.Wait()
	return "ok"
}

func SetEvict(count int) string {
	for i := 0; i < count; i++ {
		benchCache.Set("n"+strconv.Itoa(i), i, 0)
	}
	return "ok"
}
`
