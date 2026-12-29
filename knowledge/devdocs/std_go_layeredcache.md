# Layered cache

## Language

**Local layer**:
The `lru` cache of this process. It answers first and never holds a value longer than `LocalTTL`.
_Avoid_: calling it L1 in settings; expecting other instances to see it

**LocalTTL**:
How long this process serves a value without asking Redis again, so also how stale it can be.
_Avoid_: reading it as the life of the value, which is `RedisTTL`

**Backoff**:
The state after repeated Redis failures: calls skip Redis and return `ErrBackoff` until a probe is answered. The local layer keeps working.
_Avoid_: a second gate around the cache in the middleware

## Overview

Import `github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache`. `[]byte` values through a local LRU in front of a SimpleRedis client the caller owns. A private `backendbackoff` gate stops calls to a failing Redis. It starts no goroutine and has no `Close`.

## How to use

- `New(Config{Redis, LocalMaxEntries, LocalTTL, RedisTTL, Backoff})`. Every field but `Backoff` is required, and `LocalTTL` cannot be above `RedisTTL`.
- `Get` returns `value, found, err`. Not found has a nil error; with an error the answer is unknown.
- A middleware that only wants a cache treats an error as a miss: compute the value and `Set` it. One that keeps the only copy of a decision in Redis must read the error.
- Errors to tell apart with `errors.Is`: `layeredcache.ErrBackoff` (Redis not called; also wraps the cause), `simpleredis.ErrUnreachable`, `ErrPoolWait`, `ErrTimeout`, `ErrNoAuth`, `ErrTLS`, `ErrUnsupportedReply`, `ErrIssue`, and `context.Canceled` or `context.DeadlineExceeded` from the caller. Anything else is the text of a Redis error reply.
- `IsUnreachable` is false for a hung Redis: that is `ErrTimeout`.
- Log and count from `Outage()`, not from every error.
- Prefix keys in the caller. Close the Redis client in its owner, not here.
- Prove with `go test -short ./layeredcache/`. Set `LAYEREDCACHE_LIVE_REDIS`, `LAYEREDCACHE_LIVE_DRAGONFLY` or `LAYEREDCACHE_LIVE_VALKEY` and drop `-short` for the live engines. Benchmarks need one of them: `go test -run '^$' -bench . ./layeredcache/`.

## Pattern snippet

```go
value, found, err := cache.Get(req.Context(), "verdict:"+ip)
if !found {
	// err is nil for a miss. Otherwise Redis could not answer.
	value = compute()
	err = cache.Set(req.Context(), "verdict:"+ip, value)
}
```

## Key files

- `layeredcache/cache.go`
- `layeredcache/backoff.go` — when Redis is called, and what counts as a failure
- `layeredcache/zzz_backoff_test.go` — backoff, probes, and a proxy that stops or hangs a live engine
- `layeredcache/zzz_cache_test.go` — both layers, an outage, a write during a `Get`
- `layeredcache/zzz_load_test.go` — stale reads, several instances, an outage under load
- `layeredcache/zzz_cache_e2e_test.go` — live engines
- `layeredcache/zzz_cache_yaegi_test.go` — interpreted

## Gotchas

- Instances do not notify each other. A `Set` or `Delete` elsewhere can go unnoticed for up to `LocalTTL`.
- `Set` returns the Redis error and still keeps the value locally. It is not sent to Redis later: once the local copy is gone, an older value in Redis can come back.
- Until the backoff starts, each call to a hung Redis waits for the client's `CommandTimeout`. The default needs 5 failures in a row.
- During a backoff a key that is not local is not found even if Redis has already recovered, until the next probe.
- Error replies such as `OOM` or `WRONGTYPE`, `ErrIssue`, and canceled requests do not start a backoff. `ErrIssue` is left out because one value above the client's 64 MiB limit returns it on every `Get`. A caller deadline that expires during a call does count, so a middleware with very short deadlines can start one with a healthy Redis.
- After a failed `Delete` the key may remain in Redis, and the next `Get` can bring it back.
- Any `Set` or `Delete` that completes while a `Get` reads Redis makes that `Get` skip the local copy, also for other keys. Under constant writes more `Get`s reach Redis.
- When you raise the client `PoolSize`, raise `MaxIdleConns` with it. Otherwise load closes and dials sockets all the time, which can use up the local ports.
- Misses are not cached, and concurrent `Get`s of one missing key each read Redis.
- Values are not copied. Do not modify a slice after `Set` or one returned by `Get`.
