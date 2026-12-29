package layeredcache

import (
	"context"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// newTestClient builds a client that does not retry, so an outage fails fast.
func newTestClient(tb testing.TB, addr string) *simpleredis.SimpleRedis {
	tb.Helper()
	client, err := simpleredis.New(simpleredis.Config{Host: addr, MaxRetries: -1})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(client.Close)
	return client
}

// newTestCache builds a cache with a 10s local ttl and a 60s Redis ttl.
func newTestCache(tb testing.TB, addr string, localMaxEntries int) *Cache {
	tb.Helper()
	cache, err := New(Config{
		Redis:           newTestClient(tb, addr),
		LocalMaxEntries: localMaxEntries,
		LocalTTL:        10 * time.Second,
		RedisTTL:        time.Minute,
	})
	if err != nil {
		tb.Fatal(err)
	}
	return cache
}

// wantGet requires a hit with value.
func wantGet(t *testing.T, cache *Cache, key, value string) {
	t.Helper()
	got, found, err := cache.Get(context.Background(), key)
	if err != nil || !found || string(got) != value {
		t.Fatalf("Get(%s) = %q, %v, %v; want %q", key, got, found, err, value)
	}
}

// wantMiss requires a clean miss.
func wantMiss(t *testing.T, cache *Cache, key string) {
	t.Helper()
	got, found, err := cache.Get(context.Background(), key)
	if err != nil || found || got != nil {
		t.Fatalf("Get(%s) = %q, %v, %v; want a miss", key, got, found, err)
	}
}

func TestNew_Validation(t *testing.T) {
	client := newTestClient(t, "127.0.0.1:1")
	valid := Config{Redis: client, LocalMaxEntries: 1, LocalTTL: time.Second, RedisTTL: time.Second}
	if _, err := New(valid); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"no redis":        func(c *Config) { c.Redis = nil },
		"no local size":   func(c *Config) { c.LocalMaxEntries = 0 },
		"no local ttl":    func(c *Config) { c.LocalTTL = 0 },
		"no redis ttl":    func(c *Config) { c.RedisTTL = 0 },
		"local above ttl": func(c *Config) { c.LocalTTL = 2 * time.Second },
	} {
		cfg := valid
		change(&cfg)
		if cache, err := New(cfg); err == nil || cache != nil {
			t.Errorf("%s: New = %v, %v; want nil and an error", name, cache, err)
		}
	}
}

func TestCache_SetWritesBothLayers(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache := newTestCache(t, addr, 10)
	if err := cache.Set(context.Background(), "k", []byte("v")); err != nil {
		t.Fatal(err)
	}
	if value, seconds, _ := fake.stored("k"); value != "v" || seconds != "60" {
		t.Fatalf("redis = %q EX %s, want v EX 60", value, seconds)
	}
	wantGet(t, cache, "k", "v")
	if fake.getCount() != 0 {
		t.Fatal("a local hit read Redis")
	}
}

func TestCache_RedisTTLRoundsUp(t *testing.T) {
	fake, addr := startFakeRedis(t)
	for _, tc := range []struct {
		ttl  time.Duration
		want string
	}{{time.Millisecond, "1"}, {1500 * time.Millisecond, "2"}, {2 * time.Second, "2"}} {
		cache, err := New(Config{Redis: newTestClient(t, addr), LocalMaxEntries: 1, LocalTTL: time.Millisecond, RedisTTL: tc.ttl})
		if err != nil {
			t.Fatal(err)
		}
		if err := cache.Set(context.Background(), "k", nil); err != nil {
			t.Fatal(err)
		}
		if _, seconds, _ := fake.stored("k"); seconds != tc.want {
			t.Errorf("RedisTTL %v sent EX %s, want %s", tc.ttl, seconds, tc.want)
		}
	}
}

func TestCache_RedisHitFillsLocalUntilLocalTTL(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache := newTestCache(t, addr, 10)
	now := time.Unix(1700000000, 0)
	cache.SetNowForTest(func() time.Time { return now })

	wantMiss(t, cache, "k")
	fake.put("k", "v1")
	wantGet(t, cache, "k", "v1")
	fake.put("k", "v2") // another instance writes
	wantGet(t, cache, "k", "v1")
	if fake.getCount() != 2 {
		t.Fatalf("GETs = %d, want 2 (the miss and the fill)", fake.getCount())
	}
	now = now.Add(10 * time.Second)
	wantGet(t, cache, "k", "v2")
}

func TestCache_LocalEvictionFallsBackToRedis(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache := newTestCache(t, addr, 1)
	for _, key := range []string{"a", "b"} {
		if err := cache.Set(context.Background(), key, []byte(key)); err != nil {
			t.Fatal(err)
		}
	}
	wantGet(t, cache, "b", "b")
	wantGet(t, cache, "a", "a")
	if fake.getCount() != 1 {
		t.Fatalf("GETs = %d, want 1 for the evicted key", fake.getCount())
	}
}

func TestCache_EmptyValueIsAHit(t *testing.T) {
	fake, addr := startFakeRedis(t)
	fake.put("k", "")
	cache := newTestCache(t, addr, 10)
	wantGet(t, cache, "k", "")
	wantGet(t, cache, "k", "")
	if fake.getCount() != 1 {
		t.Fatalf("GETs = %d, want 1", fake.getCount())
	}
}

func TestCache_DeleteRemovesBothLayers(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache := newTestCache(t, addr, 10)
	if err := cache.Set(context.Background(), "k", []byte("v")); err != nil {
		t.Fatal(err)
	}
	if err := cache.Delete(context.Background(), "k"); err != nil {
		t.Fatal(err)
	}
	if _, _, found := fake.stored("k"); found {
		t.Fatal("k is still in Redis")
	}
	wantMiss(t, cache, "k")
}

func TestCache_RedisOutage(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache := newTestCache(t, addr, 10)
	ctx := context.Background()
	if err := cache.Set(ctx, "before", []byte("v")); err != nil {
		t.Fatal(err)
	}
	fake.kill()

	wantGet(t, cache, "before", "v")
	if _, found, err := cache.Get(ctx, "other"); err == nil || found {
		t.Fatalf("Get during outage = %v, %v; want an error", found, err)
	}
	if err := cache.Set(ctx, "during", []byte("v")); err == nil {
		t.Fatal("Set hid the outage")
	}
	wantGet(t, cache, "during", "v")
	if err := cache.Delete(ctx, "before"); err == nil {
		t.Fatal("Delete hid the outage")
	}
	if _, found, _ := cache.Get(ctx, "before"); found {
		t.Fatal("Delete kept the local copy")
	}
}

// TestCache_WriteDuringGetIsNotOverwritten holds a GET that already read the old value, writes, and then lets it answer.
func TestCache_WriteDuringGetIsNotOverwritten(t *testing.T) {
	for _, tc := range []struct {
		name  string
		write func(cache *Cache) error
		check func(t *testing.T, cache *Cache)
	}{
		{
			name:  "delete",
			write: func(cache *Cache) error { return cache.Delete(context.Background(), "k") },
			check: func(t *testing.T, cache *Cache) { t.Helper(); wantMiss(t, cache, "k") },
		},
		{
			name:  "set",
			write: func(cache *Cache) error { return cache.Set(context.Background(), "k", []byte("new")) },
			check: func(t *testing.T, cache *Cache) { t.Helper(); wantGet(t, cache, "k", "new") },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake, addr := startFakeRedis(t)
			fake.put("k", "old")
			cache := newTestCache(t, addr, 10)
			held, release := fake.holdNextGet()
			done := make(chan error, 1)
			go func() {
				_, _, err := cache.Get(context.Background(), "k")
				done <- err
			}()
			<-held
			writeErr := tc.write(cache)
			release()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if writeErr != nil {
				t.Fatal(writeErr)
			}
			tc.check(t, cache)
		})
	}
}
