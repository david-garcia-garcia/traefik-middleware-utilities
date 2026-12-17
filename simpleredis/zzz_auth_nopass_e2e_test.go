package simpleredis

import (
	"context"
	"errors"
	"testing"
)

// TestLive_PassAgainstNoPassServerIsNoAuth sends a password to the CI engines that run without requirepass.
// Redis and Valkey reject it with "ERR AUTH <password> called without any password configured for the default
// user", which must surface as redis:noauth so a caller can tell a credential misconfiguration from any other
// Redis error. Dragonfly's default user accepts any password while it has none, so there the command succeeds.
func TestLive_PassAgainstNoPassServerIsNoAuth(t *testing.T) {
	for _, backend := range liveEngineAddrs(t, "") {
		backend := backend
		t.Run(backend.name, func(t *testing.T) {
			client := newTestRedis(t, Config{Host: backend.addr, Pass: "unexpected-password", MaxRetries: -1})
			t.Cleanup(client.Close)
			_, err := client.Get(context.Background(), "auth-nopass-probe")
			if backend.name == "dragonfly" {
				if err != nil && !errors.Is(err, ErrMiss) {
					t.Fatalf("dragonfly accepts any AUTH without requirepass: Get = %v, want success or %s", err, RedisMiss)
				}
				return
			}
			if !errors.Is(err, ErrNoAuth) || err.Error() != RedisNoAuth {
				t.Fatalf("Get = %v, want %s", err, RedisNoAuth)
			}
		})
	}
}
