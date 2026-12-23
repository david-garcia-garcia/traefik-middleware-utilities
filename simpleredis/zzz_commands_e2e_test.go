package simpleredis

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestLive_Commands proves Get/Set/SetNX/Del/MGet/Incr/Expire against live Redis, Dragonfly, and Valkey.
func TestLive_Commands(t *testing.T) {
	runForEachLiveEngine(t, "", runLiveCommandsBackend)
}

// runLiveCommandsBackend proves engine-success Get/Set/SetNX/Del/MGet/Incr/Expire against one engine.
func runLiveCommandsBackend(t *testing.T, addr string) {
	t.Helper()
	client := waitLiveSimpleRedis(t, addr)
	t.Cleanup(client.Close)

	t.Run("getHitAndMiss", func(t *testing.T) {
		key := t.Name()
		if err := client.Set(context.Background(), key, []byte("t"), 60); err != nil {
			t.Fatalf("Set: %v", err)
		}
		got, err := client.Get(context.Background(), key)
		if err != nil {
			t.Fatalf("Get hit: %v", err)
		}
		if string(got) != "t" {
			t.Fatalf("Get hit = %q, want t", got)
		}
		if _, err = client.Get(context.Background(), key+"-missing"); err == nil || err.Error() != RedisMiss {
			t.Fatalf("Get missing = %v, want %s", err, RedisMiss)
		}
	})
	t.Run("setExThenGet", func(t *testing.T) {
		key := t.Name()
		if err := client.Set(context.Background(), key, []byte("v"), 60); err != nil {
			t.Fatalf("Set: %v", err)
		}
		got, err := client.Get(context.Background(), key)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if string(got) != "v" {
			t.Fatalf("Get = %q, want v", got)
		}
		assertLiveTTLPositive(t, client, key)
	})
	t.Run("del", func(t *testing.T) {
		key := t.Name()
		if err := client.Set(context.Background(), key, []byte("gone"), 60); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if err := client.Del(context.Background(), key); err != nil {
			t.Fatalf("Del: %v", err)
		}
		if _, err := client.Get(context.Background(), key); err == nil || err.Error() != RedisMiss {
			t.Fatalf("Get after Del = %v, want %s", err, RedisMiss)
		}
	})
	t.Run("mgetHitsMissesEmpty", func(t *testing.T) {
		hitA := t.Name() + "-a"
		hitC := t.Name() + "-c"
		missB := t.Name() + "-b"
		if err := client.Set(context.Background(), hitA, []byte("t"), 60); err != nil {
			t.Fatalf("Set a: %v", err)
		}
		if err := client.Set(context.Background(), hitC, []byte("f"), 60); err != nil {
			t.Fatalf("Set c: %v", err)
		}
		got, err := client.MGet(context.Background(), []string{hitA, missB, hitC})
		if err != nil {
			t.Fatalf("MGet: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("MGet returned %d values, want 3", len(got))
		}
		if string(got[0]) != "t" || got[1] != nil || string(got[2]) != "f" {
			t.Fatalf("MGet = %q, want [t <nil> f]", got)
		}
		empty, err := client.MGet(context.Background(), nil)
		if empty != nil || err != nil {
			t.Fatalf("MGet(nil) = %v, %v, want nil, nil", empty, err)
		}
	})
	t.Run("incrThenIncrBy", func(t *testing.T) {
		key := t.Name()
		first, err := client.Incr(context.Background(), key)
		if err != nil {
			t.Fatalf("Incr: %v", err)
		}
		if first != 1 {
			t.Fatalf("Incr = %d, want 1", first)
		}
		got, err := client.IncrBy(context.Background(), key, 5)
		if err != nil {
			t.Fatalf("IncrBy: %v", err)
		}
		if got != 6 {
			t.Fatalf("IncrBy = %d, want 6", got)
		}
	})
	t.Run("expireThenTTL", func(t *testing.T) {
		key := t.Name()
		if err := client.Set(context.Background(), key, []byte("1"), 60); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if err := client.Expire(context.Background(), key, 90); err != nil {
			t.Fatalf("Expire: %v", err)
		}
		assertLiveTTLPositive(t, client, key)
	})
	t.Run("expireAtThenTTL", func(t *testing.T) {
		key := t.Name()
		if err := client.Set(context.Background(), key, []byte("1"), 60); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if err := client.ExpireAt(context.Background(), key, time.Now().Unix()+90); err != nil {
			t.Fatalf("ExpireAt: %v", err)
		}
		assertLiveTTLPositive(t, client, key)
	})
	t.Run("concurrentSetNX", func(t *testing.T) {
		workers := 16
		if raceDetectorOn {
			workers = 4
		}
		nxClient := newTestRedis(t, Config{Host: addr})
		t.Cleanup(nxClient.Close)
		key := t.Name()
		// A run within the TTL of an earlier one would find the key and see no winner, so start from a missing key.
		if err := nxClient.Del(context.Background(), key); err != nil {
			t.Fatalf("Del before SetNX: %v", err)
		}
		var trueCount atomic.Int32
		var wg sync.WaitGroup
		errCh := make(chan error, workers)
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				wrote, err := nxClient.SetNX(context.Background(), key, []byte("v"), 60)
				if err != nil {
					errCh <- err
					return
				}
				if wrote {
					trueCount.Add(1)
				}
			}()
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("SetNX: %v", err)
		}
		if trueCount.Load() != 1 {
			t.Fatalf("true count = %d, want 1", trueCount.Load())
		}
		assertLiveTTLPositive(t, nxClient, key)
	})
}
