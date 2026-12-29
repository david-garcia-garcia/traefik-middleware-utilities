package layeredcache

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// testClock is a clock the test moves. Safe for concurrent use.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newBackoffCache trips after 3 failures and probes after 1s, then 2s, then 4s, on a clock the test moves. Its client does
// not retry, so one call is one command.
func newBackoffCache(t *testing.T, addr string) (*Cache, *testClock) {
	t.Helper()
	cache, err := New(Config{
		Redis:           newTestClient(t, addr),
		LocalMaxEntries: 100,
		LocalTTL:        time.Hour,
		RedisTTL:        time.Hour,
		Backoff:         backendbackoff.Config{TripFailures: 3, BaseCooldown: time.Second, MaxCooldown: 4 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	clock := &testClock{now: time.Unix(1700000000, 0)}
	cache.SetNowForTest(clock.Now)
	return cache, clock
}

// trip takes Redis down and fails calls until the cache backs off.
func trip(t *testing.T, fake *fakeRedis, cache *Cache) {
	t.Helper()
	fake.setDown(true)
	for i := 0; i < 3; i++ {
		_, _, err := cache.Get(context.Background(), "trip")
		if !errors.Is(err, simpleredis.ErrUnreachable) || errors.Is(err, ErrBackoff) {
			t.Fatalf("failure %d = %v, want the plain Redis error", i, err)
		}
	}
}

func TestNew_RejectsBadBackoff(t *testing.T) {
	cfg := Config{Redis: newTestClient(t, "127.0.0.1:1"), LocalMaxEntries: 1, LocalTTL: time.Second, RedisTTL: time.Second}
	cfg.Backoff.FailureRatio = 2
	if cache, err := New(cfg); err == nil || cache != nil {
		t.Fatalf("New = %v, %v; want nil and an error", cache, err)
	}
}

func TestBackoff_CacheWorksLocallyWithoutCallingRedis(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, clock := newBackoffCache(t, addr)
	ctx := context.Background()
	started := clock.Now()
	trip(t, fake, cache)
	commands := fake.commandCount()

	for i := 0; i < 50; i++ {
		key := strconv.Itoa(i)
		_, found, err := cache.Get(ctx, key)
		if found || !errors.Is(err, ErrBackoff) || !simpleredis.IsUnreachable(err) {
			t.Fatalf("Get(%s) = %v, %v; want ErrBackoff wrapping the cause", key, found, err)
		}
		if err := cache.Set(ctx, key, []byte(key)); !errors.Is(err, ErrBackoff) {
			t.Fatalf("Set = %v, want ErrBackoff", err)
		}
		wantGet(t, cache, key, key)
	}
	if err := cache.Delete(ctx, "0"); !errors.Is(err, ErrBackoff) {
		t.Fatalf("Delete = %v, want ErrBackoff", err)
	}
	if _, found, _ := cache.Get(ctx, "0"); found {
		t.Fatal("Delete kept the local copy")
	}
	if got := fake.commandCount(); got != commands {
		t.Fatalf("%d commands reached Redis during the backoff", got-commands)
	}
	if since, lastErr := cache.Outage(); !since.Equal(started) || !simpleredis.IsUnreachable(lastErr) || errors.Is(lastErr, ErrBackoff) {
		t.Fatalf("Outage = %v, %v; want %v and the Redis error", since, lastErr, started)
	}
}

func TestBackoff_ProbesAndRecovers(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, clock := newBackoffCache(t, addr)
	ctx := context.Background()
	trip(t, fake, cache)

	// Each failed probe is one command and doubles the wait: 1s, then 2s, then 4s.
	for _, wait := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second} {
		commands := fake.commandCount()
		clock.advance(wait - time.Millisecond)
		if _, _, err := cache.Get(ctx, "k"); !errors.Is(err, ErrBackoff) {
			t.Fatalf("before %v: %v, want ErrBackoff", wait, err)
		}
		clock.advance(time.Millisecond)
		if _, _, err := cache.Get(ctx, "k"); errors.Is(err, ErrBackoff) || !simpleredis.IsUnreachable(err) {
			t.Fatalf("probe after %v: %v, want the Redis error", wait, err)
		}
		if got := fake.commandCount() - commands; got != 1 {
			t.Fatalf("%d commands for one probe", got)
		}
	}
	fake.setDown(false)
	fake.put("k", "v")
	clock.advance(4 * time.Second)
	wantGet(t, cache, "k", "v")
	if since, lastErr := cache.Outage(); !since.IsZero() || lastErr != nil {
		t.Fatalf("Outage after the recovery = %v, %v", since, lastErr)
	}
	if err := cache.Set(ctx, "after", []byte("v")); err != nil {
		t.Fatal(err)
	}
}

// TestBackoff_OneProbeAtATime holds the probe and requires every other call to return without waiting for it.
func TestBackoff_OneProbeAtATime(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, clock := newBackoffCache(t, addr)
	trip(t, fake, cache)
	fake.setDown(false)
	clock.advance(time.Second)
	held, release := fake.holdNextGet()
	probe := make(chan error, 1)
	go func() {
		_, _, err := cache.Get(context.Background(), "probe")
		probe <- err
	}()
	<-held
	commands := fake.commandCount()
	var wg sync.WaitGroup
	for worker := 0; worker < 32; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if _, _, err := cache.Get(context.Background(), strconv.Itoa(worker)); !errors.Is(err, ErrBackoff) {
					t.Errorf("Get during the probe = %v, want ErrBackoff", err)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	if got := fake.commandCount(); got != commands {
		t.Errorf("%d more commands reached Redis during the probe", got-commands)
	}
	release()
	if err := <-probe; err != nil {
		t.Fatal(err)
	}
	wantMiss(t, cache, "x")
}

func TestBackoff_AnswersAndCancellationsAreNotFailures(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, _ := newBackoffCache(t, addr)
	for i := 0; i < 10; i++ {
		if _, _, err := cache.Get(context.Background(), wrongTypeKey); err == nil || errors.Is(err, ErrBackoff) {
			t.Fatalf("error reply = %v, want it returned as it is", err)
		}
		if _, _, err := cache.Get(context.Background(), oversizedKey); !errors.Is(err, simpleredis.ErrIssue) || errors.Is(err, ErrBackoff) {
			t.Fatalf("oversized value = %v, want ErrIssue", err)
		}
	}
	for i := 0; i < 10; i++ {
		cancelDuringGet(t, fake, cache)
	}
	if since, lastErr := cache.Outage(); !since.IsZero() || lastErr != nil {
		t.Fatalf("Outage = %v, %v; want none", since, lastErr)
	}
	wantMiss(t, cache, "k")
}

// cancelDuringGet cancels a Get while Redis is working on it.
func cancelDuringGet(t *testing.T, fake *fakeRedis, cache *Cache) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	held, release := fake.holdNextGet()
	defer release()
	done := make(chan error, 1)
	go func() {
		_, _, err := cache.Get(ctx, "slow")
		done <- err
	}()
	select {
	case <-held:
	case err := <-done:
		t.Fatalf("Get = %v without reaching Redis", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Get = %v", err)
	}
}

// TestBackoff_CanceledProbeDoesNotEndTheOutage requires another probe after BaseCooldown.
func TestBackoff_CanceledProbeDoesNotEndTheOutage(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, clock := newBackoffCache(t, addr)
	trip(t, fake, cache)
	fake.setDown(false)
	clock.advance(time.Second)
	cancelDuringGet(t, fake, cache)
	if _, _, err := cache.Get(context.Background(), "k"); !errors.Is(err, ErrBackoff) {
		t.Fatalf("Get after a canceled probe = %v, want ErrBackoff", err)
	}
	if since, lastErr := cache.Outage(); since.IsZero() || lastErr == nil {
		t.Fatal("a canceled probe ended the outage")
	}
	clock.advance(time.Second)
	wantMiss(t, cache, "k")
	if since, lastErr := cache.Outage(); !since.IsZero() || lastErr != nil {
		t.Fatalf("Outage after the next probe = %v, %v", since, lastErr)
	}
}

func TestBackoff_CallerDeadlineCountsAsFailure(t *testing.T) {
	fake, addr := startFakeRedis(t)
	cache, _ := newBackoffCache(t, addr)
	for i := 0; i < 3; i++ {
		held, release := fake.holdNextGet()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		_, _, err := cache.Get(ctx, "slow")
		cancel()
		<-held
		release()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Get = %v, want the caller deadline", err)
		}
	}
	if _, _, err := cache.Get(context.Background(), "k"); !errors.Is(err, ErrBackoff) {
		t.Fatalf("Get = %v, want ErrBackoff", err)
	}
}

// waitRecovered sets key until Redis accepts it.
func waitRecovered(t *testing.T, cache *Cache, key string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := cache.Set(context.Background(), key, []byte("v"))
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no recovery: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// proxyMode is what a cutProxy does with traffic.
type proxyMode int

const (
	proxyForward proxyMode = iota
	// proxyRefuse closes every connection, as a stopped server does.
	proxyRefuse
	// proxyHang accepts connections and bytes and never answers.
	proxyHang
)

// cutProxy is a TCP proxy in front of a Redis the test cannot stop, such as a CI service.
type cutProxy struct {
	target string

	mu    sync.Mutex
	mode  proxyMode
	conns []net.Conn
}

// startCutProxy forwards a local port to target until the test ends.
func startCutProxy(t *testing.T, target string) (proxy *cutProxy, addr string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxy = &cutProxy{target: target}
	t.Cleanup(func() {
		_ = listener.Close()
		proxy.setMode(proxyRefuse)
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go proxy.serve(conn)
		}
	}()
	return proxy, listener.Addr().String()
}

// setMode changes the mode. proxyRefuse also closes the open connections.
func (p *cutProxy) setMode(mode proxyMode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = mode
	if mode == proxyRefuse {
		for _, conn := range p.conns {
			_ = conn.Close()
		}
		p.conns = nil
	}
}

// track registers a connection, or closes it when the proxy refuses.
func (p *cutProxy) track(conn net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mode == proxyRefuse {
		_ = conn.Close()
		return false
	}
	p.conns = append(p.conns, conn)
	return true
}

// forward sends client bytes to the server, or drops them when the proxy hangs.
func (p *cutProxy) forward(server net.Conn, data []byte) error {
	p.mu.Lock()
	hung := p.mode == proxyHang
	p.mu.Unlock()
	if hung {
		return nil
	}
	_, err := server.Write(data)
	return err
}

// serve copies both ways until either side closes.
func (p *cutProxy) serve(client net.Conn) {
	defer client.Close()
	if !p.track(client) {
		return
	}
	server, err := net.Dial("tcp", p.target)
	if err != nil {
		return
	}
	defer server.Close()
	if !p.track(server) {
		return
	}
	go func() {
		_, _ = io.Copy(client, server)
		_ = client.Close()
	}()
	buffer := make([]byte, 4096)
	for {
		n, err := client.Read(buffer)
		if err != nil {
			return
		}
		if p.forward(server, buffer[:n]) != nil {
			return
		}
	}
}

// runProxyOutage stops and hangs the Redis at addr under load. The cache must back off, answer without waiting for Redis,
// keep serving what is written during the outage, and recover.
func runProxyOutage(t *testing.T, addr string) {
	t.Helper()
	const commandTimeout, workers, calls = 200 * time.Millisecond, 16, 300
	for _, outage := range []struct {
		name string
		mode proxyMode
	}{{"stopped", proxyRefuse}, {"hung", proxyHang}} {
		outage := outage
		t.Run(outage.name, func(t *testing.T) {
			proxy, proxyAddr := startCutProxy(t, addr)
			client, err := simpleredis.New(simpleredis.Config{Host: proxyAddr, PoolSize: workers, MaxIdleConns: workers, PoolTimeout: 5 * time.Second, DialTimeout: 5 * time.Second, CommandTimeout: commandTimeout})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			// The cooldown is longer than the load below, so no call of it may be a probe.
			cache, err := New(Config{Redis: client, LocalMaxEntries: 10000, LocalTTL: time.Minute, RedisTTL: time.Minute, Backoff: backendbackoff.Config{BaseCooldown: 2 * time.Second, MaxCooldown: 2 * time.Second}})
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			prefix := loadPrefix(t)
			waitRecovered(t, cache, prefix+"before") // Redis works through the proxy

			proxy.setMode(outage.mode)
			for i := 0; ; i++ {
				_, _, err := cache.Get(ctx, prefix+"trip")
				if errors.Is(err, ErrBackoff) {
					break
				}
				if err == nil || i > 20 {
					t.Fatalf("Get %d with Redis %s = %v", i, outage.name, err)
				}
			}
			var wg sync.WaitGroup
			started := time.Now()
			for worker := 0; worker < workers; worker++ {
				wg.Add(1)
				go func(worker int) {
					defer wg.Done()
					for i := 0; i < calls; i++ {
						key := prefix + strconv.Itoa(worker) + ":" + strconv.Itoa(i)
						if _, _, err := cache.Get(ctx, key); !errors.Is(err, ErrBackoff) {
							t.Errorf("Get = %v, want ErrBackoff", err)
							return
						}
						if err := cache.Set(ctx, key, []byte(key)); !errors.Is(err, ErrBackoff) {
							t.Errorf("Set = %v, want ErrBackoff", err)
							return
						}
						if value, found, err := cache.Get(ctx, key); err != nil || !found || string(value) != key {
							t.Errorf("local Get = %q, %v, %v", value, found, err)
							return
						}
					}
				}(worker)
			}
			wg.Wait()
			t.Logf("%d calls in %v with Redis %s", 3*workers*calls, time.Since(started), outage.name)

			proxy.setMode(proxyForward)
			waitRecovered(t, cache, prefix+"after")
			if value, err := client.Get(ctx, prefix+"after"); err != nil || string(value) != "v" {
				t.Fatalf("Redis has %q, %v after the recovery", value, err)
			}
			if since, lastErr := cache.Outage(); !since.IsZero() || lastErr != nil {
				t.Fatalf("Outage after the recovery = %v, %v", since, lastErr)
			}
		})
	}
}

func TestLoad_KeepsWorkingWhileRedisIsStoppedOrHung(t *testing.T) {
	_, addr := startFakeRedis(t)
	runProxyOutage(t, addr)
}
