package lru

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

// newTestCache builds a cache or fails the test.
func newTestCache(tb testing.TB, maxEntries int) *Cache {
	tb.Helper()
	cache, err := New(maxEntries)
	if err != nil {
		tb.Fatal(err)
	}
	return cache
}

// wantKeys checks the exact recency order, oldest first, walking the list both ways, and that the map agrees with it.
func wantKeys(t *testing.T, cache *Cache, want ...string) {
	t.Helper()
	var forward []string
	for e := cache.oldest; e != nil; e = e.next {
		forward = append(forward, e.key)
	}
	var backward []string
	for e := cache.newest; e != nil; e = e.prev {
		backward = append(backward, e.key)
	}
	if len(forward) != len(want) || len(backward) != len(want) || cache.Len() != len(want) {
		t.Fatalf("forward=%v backward=%v len=%d, want %v", forward, backward, cache.Len(), want)
	}
	for i, key := range want {
		if forward[i] != key || backward[len(want)-1-i] != key {
			t.Fatalf("forward=%v backward=%v, want %v", forward, backward, want)
		}
	}
}

func TestNew_RejectsNonPositiveCap(t *testing.T) {
	for _, maxEntries := range []int{0, -1} {
		if cache, err := New(maxEntries); err == nil || cache != nil {
			t.Fatalf("New(%d) = %v, %v; want nil and an error", maxEntries, cache, err)
		}
	}
}

func TestCache_EvictsLeastRecentlyUsed(t *testing.T) {
	cache := newTestCache(t, 3)
	cache.Set("a", 1, 0)
	cache.Set("b", 2, 0)
	cache.Set("c", 3, 0)
	wantKeys(t, cache, "a", "b", "c")

	// A read and an overwrite both count as use.
	if value, found := cache.Get("a"); !found || value.(int) != 1 {
		t.Fatalf("a = %v, %v", value, found)
	}
	cache.Set("b", 20, 0)
	wantKeys(t, cache, "c", "a", "b")

	cache.Set("d", 4, 0)
	wantKeys(t, cache, "a", "b", "d")
	if _, found := cache.Get("c"); found {
		t.Fatal("c survived eviction")
	}
	if value, _ := cache.Get("b"); value.(int) != 20 {
		t.Fatalf("b = %v, want 20", value)
	}
}

func TestCache_SingleEntry(t *testing.T) {
	cache := newTestCache(t, 1)
	cache.Set("a", 1, 0)
	cache.Set("b", 2, 0)
	wantKeys(t, cache, "b")
	cache.Delete("b")
	wantKeys(t, cache)
}

func TestCache_DeleteAndPurge(t *testing.T) {
	cache := newTestCache(t, 4)
	for _, key := range []string{"a", "b", "c", "d"} {
		cache.Set(key, key, 0)
	}
	cache.Delete("b") // middle
	wantKeys(t, cache, "a", "c", "d")
	cache.Delete("a") // oldest
	wantKeys(t, cache, "c", "d")
	cache.Delete("d") // newest
	cache.Delete("missing")
	wantKeys(t, cache, "c")
	cache.Purge()
	wantKeys(t, cache)
	cache.Set("e", 5, 0)
	wantKeys(t, cache, "e")
}

func TestCache_TTL(t *testing.T) {
	cache := newTestCache(t, 4)
	now := time.Unix(1700000000, 0)
	cache.SetNowForTest(func() time.Time { return now })
	cache.Set("short", 1, time.Second)
	cache.Set("forever", 2, 0)

	now = now.Add(time.Second - 1)
	if _, found := cache.Get("short"); !found {
		t.Fatal("short expired early")
	}
	// Reading does not extend the ttl.
	now = now.Add(1)
	if _, found := cache.Get("short"); found {
		t.Fatal("short served at its expiry")
	}
	wantKeys(t, cache, "forever")
	now = now.Add(1000 * time.Hour)
	if _, found := cache.Get("forever"); !found {
		t.Fatal("ttl 0 expired")
	}

	// An overwrite replaces the ttl, and a negative one removes the key.
	cache.Set("forever", 3, time.Second)
	now = now.Add(time.Second)
	if _, found := cache.Get("forever"); found {
		t.Fatal("overwrite kept the old ttl")
	}
	cache.Set("gone", 1, 0)
	cache.Set("gone", 1, -1)
	cache.Set("never", 1, -1)
	wantKeys(t, cache)
}

func TestCache_Concurrent(t *testing.T) {
	cache := newTestCache(t, 16)
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				key := strconv.Itoa((i*7 + seed) % 40)
				switch i % 5 {
				case 0, 1:
					cache.Set(key, key, time.Minute)
				case 2:
					cache.Delete(key)
				default:
					if value, found := cache.Get(key); found && value.(string) != key {
						t.Errorf("%s = %v", key, value)
						return
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	if cache.Len() > 16 {
		t.Fatalf("len = %d, above the cap", cache.Len())
	}
}
