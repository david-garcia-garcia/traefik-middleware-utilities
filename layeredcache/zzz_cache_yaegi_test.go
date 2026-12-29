package layeredcache

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/traefik/yaegi/interp"
	"github.com/traefik/yaegi/stdlib"
)

// TestYaegi_LayeredCache proves both layers run interpreted against a compiled fake. Traefik is not started.
func TestYaegi_LayeredCache(t *testing.T) {
	fake, addr := startFakeRedis(t)
	fake.put("remote", "from-redis")
	interpreter := newCacheInterpreter(t)
	if got := evalCacheProbe(t, interpreter, fmt.Sprintf(`cacheprobe.Check(%q)`, addr)); got != "ok" {
		t.Fatalf("yaegi layered cache: %q, want ok", got)
	}
	// remote is read once and then served locally; the deleted key is read once.
	if fake.getCount() != 2 {
		t.Fatalf("GETs = %d, want 2", fake.getCount())
	}
}

// TestYaegi_LoadNeverServesOlderThanTheLastWrite is TestLoad_NeverServesOlderThanTheLastWrite with the cache, the client and
// the goroutines interpreted.
func TestYaegi_LoadNeverServesOlderThanTheLastWrite(t *testing.T) {
	_, addr := startFakeRedis(t)
	runYaegiLoad(t, addr)
}

// runYaegiLoad runs the interpreted load against addr.
func runYaegiLoad(t *testing.T, addr string) {
	t.Helper()
	if raceDetectorOn {
		t.Skip("race is inside github.com/traefik/yaegi/interp (itype.refType), not this package; the run without -race covers this")
	}
	got := evalCacheProbe(t, newCacheInterpreter(t), fmt.Sprintf(`cacheprobe.Load(%q, %q)`, addr, loadPrefix(t)))
	if got != "ok" {
		t.Fatalf("yaegi load: %q, want ok", got)
	}
}

// TestYaegi_KeepsWorkingWhileRedisIsDown proves the backoff interpreted, across an outage and a recovery.
func TestYaegi_KeepsWorkingWhileRedisIsDown(t *testing.T) {
	fake, addr := startFakeRedis(t)
	interpreter := newCacheInterpreter(t)
	fake.setDown(true)
	if got := evalCacheProbe(t, interpreter, fmt.Sprintf(`cacheprobe.Down(%q)`, addr)); got != "ok" {
		t.Fatalf("yaegi outage: %q, want ok", got)
	}
	fake.setDown(false)
	if got := evalCacheProbe(t, interpreter, `cacheprobe.Recovered()`); got != "ok" {
		t.Fatalf("yaegi recovery: %q, want ok", got)
	}
	if value, _, _ := fake.stored("after"); value != "v" {
		t.Fatalf("Redis has %q after the recovery, want v", value)
	}
}

// newCacheInterpreter loads the packages and cacheprobe with stdlib only (no unsafe), as Traefik loads a plugin.
func newCacheInterpreter(tb testing.TB) *interp.Interpreter {
	tb.Helper()
	goPath := tb.TempDir()
	for _, pkg := range []string{"backendbackoff", "layeredcache", "lru", "simpleredis"} {
		copyPackage(tb, goPath, pkg)
	}
	writeFile(tb, filepath.Join(goPath, "src", "cacheprobe", "probe.go"), []byte(cacheprobeSrc))
	writeFile(tb, filepath.Join(goPath, "src", "cacheprobe", "load.go"), []byte(cacheloadSrc))
	writeFile(tb, filepath.Join(goPath, "src", "cacheprobe", "outage.go"), []byte(cacheoutageSrc))
	interpreter := interp.New(interp.Options{GoPath: goPath})
	if err := interpreter.Use(stdlib.Symbols); err != nil {
		tb.Fatalf("use stdlib: %v", err)
	}
	if _, err := interpreter.Eval(`import "cacheprobe"`); err != nil {
		tb.Fatalf("import cacheprobe: %v", err)
	}
	return interpreter
}

// evalCacheProbe evaluates a probe call that returns a string.
func evalCacheProbe(tb testing.TB, interpreter *interp.Interpreter, expr string) string {
	tb.Helper()
	evaluated, err := interpreter.Eval(expr)
	if err != nil {
		tb.Fatalf("eval %s: %v", expr, err)
	}
	return evaluated.Interface().(string)
}

// copyPackage copies the non-test sources of a sibling package into the GOPATH tree.
func copyPackage(tb testing.TB, goPath, pkg string) {
	tb.Helper()
	sources, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
	if err != nil {
		tb.Fatal(err)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_testb.go") {
			continue
		}
		body, err := os.ReadFile(source)
		if err != nil {
			tb.Fatal(err)
		}
		writeFile(tb, filepath.Join(goPath, "src", "github.com", "david-garcia-garcia", "traefik-middleware-utilities", pkg, filepath.Base(source)), body)
	}
}

// writeFile writes body to path, creating its directory.
func writeFile(tb testing.TB, path string, body []byte) {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		tb.Fatal(err)
	}
}

// cacheprobeSrc is the interpreted caller.
const cacheprobeSrc = `package cacheprobe

import (
	"context"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// Check returns "ok" or the first thing that is wrong.
func Check(addr string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: addr})
	if err != nil {
		return "client:" + err.Error()
	}
	defer client.Close()
	cache, err := layeredcache.New(layeredcache.Config{
		Redis:           client,
		LocalMaxEntries: 10,
		LocalTTL:        time.Minute,
		RedisTTL:        time.Hour,
	})
	if err != nil {
		return "new:" + err.Error()
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		value, found, err := cache.Get(ctx, "remote")
		if err != nil {
			return "get:" + err.Error()
		}
		if !found || string(value) != "from-redis" {
			return "remote:" + string(value)
		}
	}
	if err := cache.Set(ctx, "k", []byte("v")); err != nil {
		return "set:" + err.Error()
	}
	value, found, err := cache.Get(ctx, "k")
	if err != nil || !found || string(value) != "v" {
		return "k:" + string(value)
	}
	if err := cache.Delete(ctx, "k"); err != nil {
		return "delete:" + err.Error()
	}
	if _, found, err := cache.Get(ctx, "k"); err != nil || found {
		return "k-not-deleted"
	}
	return "ok"
}
`

// cacheloadSrc is the interpreted load: the same check as runConsistencyLoad, and the benchmark loops.
const cacheloadSrc = `package cacheprobe

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

type history struct {
	started   atomic.Int64
	completed atomic.Int64
}

func open(addr string, localMaxEntries int, localTTL time.Duration) (client *simpleredis.SimpleRedis, cache *layeredcache.Cache, err error) {
	client, err = simpleredis.New(simpleredis.Config{
		Host:           addr,
		PoolSize:       32,
		MaxIdleConns:   32,
		PoolTimeout:    20 * time.Second,
		DialTimeout:    20 * time.Second,
		CommandTimeout: 20 * time.Second,
	})
	if err != nil {
		return
	}
	cache, err = layeredcache.New(layeredcache.Config{
		Redis:           client,
		LocalMaxEntries: localMaxEntries,
		LocalTTL:        localTTL,
		RedisTTL:        time.Minute,
	})
	return
}

// Load has one writer per key, 12 readers, and returns the first answer older than the last completed write.
func Load(addr, prefix string) string {
	const keys, steps, readers = 6, 100, 12
	client, cache, err := open(addr, 3, 5*time.Millisecond)
	if err != nil {
		return err.Error()
	}
	defer client.Close()
	ctx := context.Background()
	var mu sync.Mutex
	problem := "ok"
	fail := func(text string) {
		mu.Lock()
		defer mu.Unlock()
		if problem == "ok" {
			problem = text
		}
	}
	histories := make([]*history, keys)
	for k := range histories {
		histories[k] = &history{}
	}
	var writers, reading sync.WaitGroup
	var done atomic.Bool
	for k := 0; k < keys; k++ {
		writers.Add(1)
		go func(k int) {
			defer writers.Done()
			key := prefix + strconv.Itoa(k)
			for step := int64(1); step <= steps; step++ {
				histories[k].started.Store(step)
				var err error
				if step%5 == 0 {
					err = cache.Delete(ctx, key)
				} else {
					err = cache.Set(ctx, key, []byte(strconv.Itoa(k)+":"+strconv.FormatInt(step, 10)))
				}
				if err != nil {
					fail("write:" + err.Error())
					return
				}
				histories[k].completed.Store(step)
			}
		}(k)
	}
	for r := 0; r < readers; r++ {
		reading.Add(1)
		go func(r int) {
			defer reading.Done()
			for i := r; !done.Load(); i++ {
				k := i % keys
				oldest := histories[k].completed.Load()
				value, found, err := cache.Get(ctx, prefix+strconv.Itoa(k))
				newest := histories[k].started.Load()
				if err != nil {
					fail("get:" + err.Error())
					return
				}
				if !found {
					// The last delete at or before newest must not be older than oldest.
					if newest-newest%5 < oldest {
						fail("lost a write of key " + strconv.Itoa(k))
						return
					}
					continue
				}
				parts := strings.Split(string(value), ":")
				step, err := strconv.ParseInt(parts[1], 10, 64)
				if err != nil || parts[0] != strconv.Itoa(k) || step < oldest || step > newest {
					fail("key " + strconv.Itoa(k) + " returned " + string(value) + " between " + strconv.FormatInt(oldest, 10) + " and " + strconv.FormatInt(newest, 10))
					return
				}
			}
		}(r)
	}
	writers.Wait()
	done.Store(true)
	reading.Wait()
	return problem
}

var benchCache *layeredcache.Cache

// Setup stores the two benchmark keys. localMaxEntries 1 makes alternating reads miss the local layer.
func Setup(addr, prefix string, localMaxEntries int) string {
	_, cache, err := open(addr, localMaxEntries, time.Minute)
	if err != nil {
		return err.Error()
	}
	benchCache = cache
	for _, name := range []string{"0", "1"} {
		if err := cache.Set(context.Background(), prefix+name, []byte("value")); err != nil {
			return err.Error()
		}
	}
	return "ok"
}

// Loop reads the two keys in turn, count times, split between workers goroutines.
func Loop(prefix string, workers, count int) string {
	var wg sync.WaitGroup
	var misses atomic.Int64
	keys := []string{prefix + "0", prefix + "1"}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < count/workers+1; i++ {
				if _, found, err := benchCache.Get(context.Background(), keys[i%2]); err != nil || !found {
					misses.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if misses.Load() != 0 {
		return "misses:" + strconv.FormatInt(misses.Load(), 10)
	}
	return "ok"
}
`

// cacheoutageSrc is the interpreted caller of an outage. The cache is kept between Down and Recovered.
const cacheoutageSrc = `package cacheprobe

import (
	"context"
	"errors"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

var outageCache *layeredcache.Cache

// Down uses the cache against a dead Redis until it backs off.
func Down(addr string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: addr})
	if err != nil {
		return err.Error()
	}
	outageCache, err = layeredcache.New(layeredcache.Config{
		Redis:           client,
		LocalMaxEntries: 10,
		LocalTTL:        time.Minute,
		RedisTTL:        time.Hour,
		Backoff:         backendbackoff.Config{TripFailures: 2, BaseCooldown: 200 * time.Millisecond},
	})
	if err != nil {
		return err.Error()
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, _, err := outageCache.Get(ctx, "k"); !errors.Is(err, simpleredis.ErrUnreachable) || errors.Is(err, layeredcache.ErrBackoff) {
			return "not a plain Redis error"
		}
	}
	err = outageCache.Set(ctx, "k", []byte("local"))
	if !errors.Is(err, layeredcache.ErrBackoff) || !errors.Is(err, simpleredis.ErrUnreachable) {
		return "not backing off"
	}
	value, found, err := outageCache.Get(ctx, "k")
	if err != nil || !found || string(value) != "local" {
		return "local layer does not work"
	}
	since, lastErr := outageCache.Outage()
	if since.IsZero() || !errors.Is(lastErr, simpleredis.ErrUnreachable) {
		return "Outage is empty"
	}
	return "ok"
}

// Recovered waits for a Set to reach Redis again.
func Recovered() string {
	deadline := time.Now().Add(10 * time.Second)
	for outageCache.Set(context.Background(), "after", []byte("v")) != nil {
		if time.Now().After(deadline) {
			return "no recovery"
		}
		time.Sleep(10 * time.Millisecond)
	}
	since, lastErr := outageCache.Outage()
	if !since.IsZero() || lastErr != nil {
		return "Outage did not end"
	}
	return "ok"
}
`
