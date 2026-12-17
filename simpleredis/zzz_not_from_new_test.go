package simpleredis

import (
	"context"
	"testing"
	"time"
)

// TestZeroValueGetDoesNotRetry is a Get on a client that did not come from New: redis:unreachable without the retry ladder.
func TestZeroValueGetDoesNotRetry(t *testing.T) {
	sr := &SimpleRedis{}
	if _, capacity := inUseTurnsForTest(sr); capacity != 0 {
		t.Fatalf("in-use-turn cap = %d, want 0 so New remains the only semaphore constructor", capacity)
	}
	start := time.Now()
	_, err := sr.Get(context.Background(), "k")
	elapsed := time.Since(start)
	if err == nil || err.Error() != RedisUnreachable {
		t.Fatalf("Get = %v, want %s", err, RedisUnreachable)
	}
	if elapsed >= 8*time.Millisecond {
		t.Fatalf("Get elapsed %v, want < 8ms so the retry ladder did not run", elapsed)
	}
}

// TestZeroValueExportedMethodsDoNotPanic smokes every exported command on a client that did not come from New, including Close twice.
func TestZeroValueExportedMethodsDoNotPanic(t *testing.T) {
	sr := &SimpleRedis{}
	ctx := context.Background()
	calls := []struct {
		name string
		run  func() error
	}{
		{name: "Get", run: func() error { _, err := sr.Get(ctx, "k"); return err }},
		{name: "MGet", run: func() error { _, err := sr.MGet(ctx, []string{"k"}); return err }},
		{name: "Set", run: func() error { return sr.Set(ctx, "k", []byte("v"), 1) }},
		{name: "SetNX", run: func() error { _, err := sr.SetNX(ctx, "k", []byte("v"), 1); return err }},
		{name: "Del", run: func() error { return sr.Del(ctx, "k") }},
		{name: "Incr", run: func() error { _, err := sr.Incr(ctx, "k"); return err }},
		{name: "IncrBy", run: func() error { _, err := sr.IncrBy(ctx, "k", 1); return err }},
		{name: "Expire", run: func() error { return sr.Expire(ctx, "k", 1) }},
		{name: "ExpireAt", run: func() error { return sr.ExpireAt(ctx, "k", 1) }},
		{name: "Eval", run: func() error { _, err := sr.Eval(ctx, "return 1", ScriptSHA1Hex("return 1"), nil, nil); return err }},
		{name: "MSetEX", run: func() error { return sr.MSetEX(ctx, []string{"k"}, [][]byte{[]byte("v")}, 1) }},
		{name: "MSetEXAt", run: func() error { return sr.MSetEXAt(ctx, []string{"k"}, [][]byte{[]byte("v")}, 1) }},
	}
	for _, call := range calls {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("%s panicked: %v", call.name, recovered)
				}
			}()
			err := call.run()
			if err == nil || err.Error() != RedisUnreachable {
				t.Fatalf("%s = %v, want %s", call.name, err, RedisUnreachable)
			}
		}()
	}
	sr.Close()
	sr.Close()
}
