package lru

import (
	"math/rand"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// checkStructure requires the map and the recency list, walked both ways, to hold the same entries within the cap.
func checkStructure(t *testing.T, cache *Cache) {
	t.Helper()
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if len(cache.entries) > cache.maxEntries {
		t.Errorf("%d entries, above the cap of %d", len(cache.entries), cache.maxEntries)
	}
	forward := 0
	var prev *entry
	for e := cache.oldest; e != nil && forward <= len(cache.entries); e = e.next {
		if e.prev != prev {
			t.Errorf("%s: prev does not point at the entry before it", e.key)
			return
		}
		if cache.entries[e.key] != e {
			t.Errorf("%s is in the list and not in the map", e.key)
			return
		}
		prev = e
		forward++
	}
	if cache.newest != prev || forward != len(cache.entries) {
		t.Errorf("list has %d entries and the map %d, or newest is not the last one", forward, len(cache.entries))
	}
}

// modelEntry is one entry of the reference model.
type modelEntry struct {
	key      string
	value    int
	expireAt time.Time
}

// model is a slow, obviously correct LRU: a slice ordered from oldest to newest use.
type model struct {
	maxEntries int
	entries    []modelEntry
}

// take removes key from the slice and returns its entry.
func (m *model) take(key string) (modelEntry, bool) {
	for i, e := range m.entries {
		if e.key == key {
			m.entries = append(append([]modelEntry{}, m.entries[:i]...), m.entries[i+1:]...)
			return e, true
		}
	}
	return modelEntry{}, false
}

// get mirrors Cache.Get.
func (m *model) get(key string, now time.Time) (int, bool) {
	e, found := m.take(key)
	if !found || (!e.expireAt.IsZero() && !now.Before(e.expireAt)) {
		return 0, false
	}
	m.entries = append(m.entries, e)
	return e.value, true
}

// set mirrors Cache.Set.
func (m *model) set(key string, value int, ttl time.Duration, now time.Time) {
	m.take(key)
	if ttl < 0 {
		return
	}
	e := modelEntry{key: key, value: value}
	if ttl > 0 {
		e.expireAt = now.Add(ttl)
	}
	if len(m.entries) == m.maxEntries {
		m.entries = m.entries[1:]
	}
	m.entries = append(m.entries, e)
}

// TestCache_MatchesModel runs random operations on the cache and on the model and requires the same answers and the same
// recency order after every one.
func TestCache_MatchesModel(t *testing.T) {
	for _, maxEntries := range []int{1, 2, 7, 32} {
		maxEntries := maxEntries
		t.Run(strconv.Itoa(maxEntries), func(t *testing.T) {
			random := rand.New(rand.NewSource(int64(maxEntries))) //nolint:gosec // reproducible test input
			cache := newTestCache(t, maxEntries)
			reference := &model{maxEntries: maxEntries}
			now := time.Unix(1700000000, 0)
			cache.SetNowForTest(func() time.Time { return now })
			ttls := []time.Duration{0, 0, 5 * time.Second, 20 * time.Second, -1}
			for step := 0; step < 20000; step++ {
				now = now.Add(time.Duration(random.Intn(1000)) * time.Millisecond)
				key := strconv.Itoa(random.Intn(maxEntries * 2))
				switch action := random.Intn(10); {
				case action < 5:
					value, found := cache.Get(key)
					wantValue, wantFound := reference.get(key, now)
					if found != wantFound || (found && value.(int) != wantValue) {
						t.Fatalf("step %d: Get(%s) = %v, %v; want %d, %v", step, key, value, found, wantValue, wantFound)
					}
				case action < 9:
					ttl := ttls[random.Intn(len(ttls))]
					cache.Set(key, step, ttl)
					reference.set(key, step, ttl, now)
				default:
					cache.Delete(key)
					reference.take(key)
				}
				want := make([]string, 0, len(reference.entries))
				for _, e := range reference.entries {
					want = append(want, e.key)
				}
				wantKeys(t, cache, want...)
			}
		})
	}
}

// TestCache_LoadKeepsStructure hammers a small cache from many goroutines, with evictions, expiries, deletes and purges,
// while another goroutine checks the structure.
func TestCache_LoadKeepsStructure(t *testing.T) {
	cache := newTestCache(t, 64)
	var workers, checker sync.WaitGroup
	var done atomic.Bool
	checker.Add(1)
	go func() {
		defer checker.Done()
		for !done.Load() {
			checkStructure(t, cache)
			time.Sleep(time.Millisecond)
		}
	}()
	for worker := 0; worker < 32; worker++ {
		workers.Add(1)
		go func(seed int64) {
			defer workers.Done()
			random := rand.New(rand.NewSource(seed)) //nolint:gosec // reproducible test input
			for i := 0; i < 10000; i++ {
				key := strconv.Itoa(random.Intn(200))
				switch action := random.Intn(1000); {
				case action < 600:
					if value, found := cache.Get(key); found && value.(string) != key {
						t.Errorf("Get(%s) returned the value of %v", key, value)
						return
					}
				case action < 950:
					cache.Set(key, key, time.Duration(random.Intn(3))*100*time.Microsecond)
				case action < 999:
					cache.Delete(key)
				default:
					cache.Purge()
				}
			}
		}(int64(worker))
	}
	workers.Wait()
	done.Store(true)
	checker.Wait()
	checkStructure(t, cache)
}
