# Layered cache

## Language

**Local layer**:
The `lru` cache of this process. It answers first and never holds a value longer than `LocalTTL`.
_Avoid_: calling it L1 in settings; expecting other instances to see it

**LocalTTL**:
How long this process serves a value without asking Redis again, so also how stale it can be.
_Avoid_: reading it as the life of the value, which is `RedisTTL`

## Overview

Import `github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache`. `[]byte` values through a local LRU in front of a SimpleRedis client the caller owns. It starts no goroutine and has no `Close`.

## How to use

- `New(Config{Redis, LocalMaxEntries, LocalTTL, RedisTTL})`. Every field is required, and `LocalTTL` cannot be above `RedisTTL`.
- `Get` returns `value, found, err`. Not found has a nil error; an error means Redis failed.
- Decide in the middleware what a Redis error means. The library does not fail open or closed.
- Prefix keys in the caller. Close the Redis client in its owner, not here.
- Prove with `go test -short ./layeredcache/`. Set `LAYEREDCACHE_LIVE_REDIS`, `LAYEREDCACHE_LIVE_DRAGONFLY` or `LAYEREDCACHE_LIVE_VALKEY` and drop `-short` for the live engines. Benchmarks need one of them: `go test -run '^$' -bench . ./layeredcache/`.

## Pattern snippet

```go
value, found, err := cache.Get(req.Context(), "verdict:"+ip)
if err != nil {
	return err
}
if !found {
	value = compute()
	err = cache.Set(req.Context(), "verdict:"+ip, value)
}
```

## Key files

- `layeredcache/cache.go`
- `layeredcache/zzz_cache_test.go` — both layers, an outage, a write during a `Get`
- `layeredcache/zzz_load_test.go` — stale reads, several instances, an outage under load
- `layeredcache/zzz_cache_e2e_test.go` — live engines
- `layeredcache/zzz_cache_yaegi_test.go` — interpreted

## Gotchas

- Instances do not notify each other. A `Set` or `Delete` elsewhere can go unnoticed for up to `LocalTTL`.
- `Set` returns the Redis error and still keeps the value locally.
- After a failed `Delete` the key may remain in Redis, and the next `Get` can bring it back.
- Any `Set` or `Delete` that completes while a `Get` reads Redis makes that `Get` skip the local copy, also for other keys. Under constant writes more `Get`s reach Redis.
- When you raise the client `PoolSize`, raise `MaxIdleConns` with it. Otherwise load closes and dials sockets all the time, which can use up the local ports.
- Misses are not cached, and concurrent `Get`s of one missing key each read Redis.
- Values are not copied. Do not modify a slice after `Set` or one returned by `Get`.
