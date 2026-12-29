package layeredcache

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// loadPrefix is a key prefix no other run uses, so tests can share a live engine.
func loadPrefix(tb testing.TB) string {
	tb.Helper()
	return fmt.Sprintf("layeredcache:%s:%d:", tb.Name(), time.Now().UnixNano())
}

// loadPoolSize is the socket cap of every load client.
const loadPoolSize = 32

// newLoadCache builds a cache on its own client, as one Traefik instance has. The timeouts are long so a slow machine does
// not turn into a Redis error. MaxIdleConns equals PoolSize: a lower one closes and dials sockets all the time under load.
func newLoadCache(tb testing.TB, addr string, localMaxEntries int, localTTL time.Duration) *Cache {
	tb.Helper()
	client, err := simpleredis.New(simpleredis.Config{
		Host:           addr,
		PoolSize:       loadPoolSize,
		MaxIdleConns:   loadPoolSize,
		PoolTimeout:    20 * time.Second,
		DialTimeout:    20 * time.Second,
		CommandTimeout: 20 * time.Second,
	})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(client.Close)
	cache, err := New(Config{Redis: client, LocalMaxEntries: localMaxEntries, LocalTTL: localTTL, RedisTTL: time.Minute})
	if err != nil {
		tb.Fatal(err)
	}
	return cache
}

// keyHistory is the last write of one key that started, and the last one that returned.
type keyHistory struct {
	started   atomic.Int64
	completed atomic.Int64
}

// deleteEvery makes every fifth write of a key a Delete. Step 0, before any write, is also "not stored".
const deleteEvery = 5

// checkAnswer requires a Get result to be the outcome of some write between oldest, the last one completed before the Get
// started, and newest, the last one started before it returned.
func checkAnswer(key int, value []byte, found bool, oldest, newest int64) error {
	if !found {
		if lastDelete := newest - newest%deleteEvery; lastDelete < oldest {
			return fmt.Errorf("key %d not found, but write %d had completed and no later delete started", key, oldest)
		}
		return nil
	}
	name, rawStep, _ := strings.Cut(string(value), ":")
	step, err := strconv.ParseInt(rawStep, 10, 64)
	if err != nil || name != strconv.Itoa(key) {
		return fmt.Errorf("key %d returned %q, not one of its values", key, value)
	}
	if step < oldest || step > newest {
		return fmt.Errorf("key %d returned write %d, want one from %d to %d", key, step, oldest, newest)
	}
	return nil
}

// runConsistencyLoad has one writer per key and many readers on one cache. The local layer is smaller than the key set and
// expires quickly, so reads keep crossing evictions, expiries, Redis reads and writes in flight.
func runConsistencyLoad(t *testing.T, addr string) {
	t.Helper()
	const keys, steps, readers = 8, 400, 24
	cache := newLoadCache(t, addr, keys/2, 2*time.Millisecond)
	prefix := loadPrefix(t)
	ctx := context.Background()
	histories := make([]keyHistory, keys)
	var writers, reading sync.WaitGroup
	var done atomic.Bool
	var reads atomic.Int64
	for key := 0; key < keys; key++ {
		writers.Add(1)
		go func(key int) {
			defer writers.Done()
			history := &histories[key]
			for step := int64(1); step <= steps; step++ {
				history.started.Store(step)
				var err error
				if step%deleteEvery == 0 {
					err = cache.Delete(ctx, prefix+strconv.Itoa(key))
				} else {
					err = cache.Set(ctx, prefix+strconv.Itoa(key), []byte(fmt.Sprintf("%d:%d", key, step)))
				}
				if err != nil {
					t.Errorf("write %d of key %d: %v", step, key, err)
					return
				}
				history.completed.Store(step)
			}
		}(key)
	}
	for reader := 0; reader < readers; reader++ {
		reading.Add(1)
		go func(seed int64) {
			defer reading.Done()
			random := rand.New(rand.NewSource(seed)) //nolint:gosec // reproducible test input
			for !done.Load() {
				key := random.Intn(keys)
				oldest := histories[key].completed.Load()
				value, found, err := cache.Get(ctx, prefix+strconv.Itoa(key))
				newest := histories[key].started.Load()
				if err == nil {
					err = checkAnswer(key, value, found, oldest, newest)
				}
				if err != nil {
					t.Error(err)
					return
				}
				reads.Add(1)
			}
		}(int64(reader))
	}
	writers.Wait()
	done.Store(true)
	reading.Wait()
	t.Logf("%d writes, %d reads", keys*steps, reads.Load())
}

// runConvergenceLoad has three instances writing the same keys at once. When they stop and LocalTTL has passed, all of them
// must answer what Redis holds.
func runConvergenceLoad(t *testing.T, addr string) {
	t.Helper()
	const instances, workers, keys, localTTL = 3, 6, 10, 20 * time.Millisecond
	prefix := loadPrefix(t)
	ctx := context.Background()
	caches := make([]*Cache, instances)
	var wg sync.WaitGroup
	for i := range caches {
		caches[i] = newLoadCache(t, addr, keys, localTTL)
		for worker := 0; worker < workers; worker++ {
			wg.Add(1)
			go func(cache *Cache, seed int64) {
				defer wg.Done()
				random := rand.New(rand.NewSource(seed)) //nolint:gosec // reproducible test input
				for step := 0; step < 300; step++ {
					name := strconv.Itoa(random.Intn(keys))
					var err error
					switch random.Intn(10) {
					case 0:
						err = cache.Delete(ctx, prefix+name)
					case 1, 2, 3:
						err = cache.Set(ctx, prefix+name, []byte(fmt.Sprintf("%s:%d:%d", name, seed, step)))
					default:
						var value []byte
						var found bool
						value, found, err = cache.Get(ctx, prefix+name)
						if found && !strings.HasPrefix(string(value), name+":") {
							t.Errorf("key %s returned %q", name, value)
							return
						}
					}
					if err != nil {
						t.Error(err)
						return
					}
				}
			}(caches[i], int64(i*workers+worker))
		}
	}
	wg.Wait()
	time.Sleep(2 * localTTL)
	for key := 0; key < keys; key++ {
		name := prefix + strconv.Itoa(key)
		want, err := caches[0].redis.Get(ctx, name)
		if err != nil && !simpleredis.IsMiss(err) {
			t.Fatal(err)
		}
		for i, cache := range caches {
			got, found, getErr := cache.Get(ctx, name)
			if getErr != nil || found == simpleredis.IsMiss(err) || string(got) != string(want) {
				t.Errorf("instance %d: key %d = %q, %v, %v; Redis has %q, %v", i, key, got, found, getErr, want, err)
			}
		}
	}
}

func TestLoad_NeverServesOlderThanTheLastWrite(t *testing.T) {
	fake, addr := startFakeRedis(t)
	runConsistencyLoad(t, addr)
	if opened := fake.connCount(); opened > loadPoolSize {
		t.Fatalf("%d connections opened, want at most the pool of %d: sockets are not reused", opened, loadPoolSize)
	}
}

func TestLoad_InstancesConverge(t *testing.T) {
	_, addr := startFakeRedis(t)
	runConvergenceLoad(t, addr)
}

// TestLoad_LocalHitsDoNotReachRedis reads warm keys from many goroutines and requires no Redis read beyond the warm-up.
func TestLoad_LocalHitsDoNotReachRedis(t *testing.T) {
	const keys = 100
	fake, addr := startFakeRedis(t)
	cache := newLoadCache(t, addr, keys, time.Minute)
	for key := 0; key < keys; key++ {
		fake.put(strconv.Itoa(key), strconv.Itoa(key))
		wantGet(t, cache, strconv.Itoa(key), strconv.Itoa(key))
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 32; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 5000; i++ {
				key := strconv.Itoa((i + worker) % keys)
				value, found, err := cache.Get(context.Background(), key)
				if err != nil || !found || string(value) != key {
					t.Errorf("Get(%s) = %q, %v, %v", key, value, found, err)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	if fake.getCount() != keys {
		t.Fatalf("Redis GETs = %d, want the %d of the warm-up", fake.getCount(), keys)
	}
}

// TestLoad_OutageAndRecovery takes Redis down and up three times under load. Local keys must be served throughout, an error
// from Redis is only
// valid when it was down during the call, and everything must work after the last recovery.
func TestLoad_OutageAndRecovery(t *testing.T) {
	fake, addr := startFakeRedis(t)
	backoff := backendbackoff.Config{BaseCooldown: 5 * time.Millisecond, MaxCooldown: 10 * time.Millisecond}
	cache, err := New(Config{Redis: newLoadCache(t, addr, 1, time.Second).redis, LocalMaxEntries: 1000, LocalTTL: time.Minute, RedisTTL: time.Minute, Backoff: backoff})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := cache.Set(ctx, "hot", []byte("hot")); err != nil {
		t.Fatal(err)
	}
	// phase is odd from just before Redis goes down until just after it is back.
	var phase, outageErrors atomic.Int64
	var done atomic.Bool
	var wg sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; !done.Load(); i++ {
				if value, found, err := cache.Get(ctx, "hot"); err != nil || !found || string(value) != "hot" {
					t.Errorf("Get(hot) = %q, %v, %v", value, found, err)
					return
				}
				key := fmt.Sprintf("%d:%d", worker, i%20)
				before := phase.Load()
				var err error
				switch i % 3 {
				case 0:
					err = cache.Set(ctx, key, []byte(key))
				case 1:
					err = cache.Delete(ctx, key)
				default:
					_, _, err = cache.Get(ctx, key)
				}
				if err == nil {
					continue
				}
				outageErrors.Add(1)
				time.Sleep(time.Millisecond) // each failed call costs a connection
				// ErrBackoff may outlive the outage until the next probe.
				if before%2 == 0 && phase.Load() == before && !errors.Is(err, ErrBackoff) {
					t.Errorf("error while Redis was up: %v", err)
					return
				}
			}
		}(worker)
	}
	for outage := 0; outage < 3; outage++ {
		time.Sleep(40 * time.Millisecond)
		phase.Add(1)
		fake.setDown(true)
		time.Sleep(40 * time.Millisecond)
		fake.setDown(false)
		phase.Add(1)
	}
	time.Sleep(40 * time.Millisecond)
	done.Store(true)
	wg.Wait()
	if outageErrors.Load() == 0 {
		t.Fatal("no call reported the outage")
	}
	waitRecovered(t, cache, "after")
	if value, _, _ := fake.stored("after"); value != "v" {
		t.Fatalf("Redis has %q after the recovery, want v", value)
	}
}
