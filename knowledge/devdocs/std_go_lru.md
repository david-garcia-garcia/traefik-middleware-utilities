# LRU cache

## Language

**Cap**:
The most entries one `Cache` holds, set at `New`. It counts entries, not bytes.
_Avoid_: reading it as a memory limit

**Use**:
A `Get` that finds the key, or a `Set` that stores it. The entry with the oldest use is evicted first.
_Avoid_: expecting `Len` or a missed `Get` to count

## Overview

Import `github.com/david-garcia-garcia/traefik-middleware-utilities/lru`. An in-process map with a cap and an optional ttl per entry, behind one mutex. It starts no goroutine and has no `Close`. For a cache that Traefik instances share, use `std_go_layeredcache`.

## How to use

- `New(maxEntries)`, then `Set(key, value, ttl)` and `Get(key)`. Values are `any`: assert the type you stored.
- ttl 0 never expires. A negative ttl removes the key.
- Prefix keys when more than one kind of value shares a cache.
- Keep the cache in a reclaim table to survive a Traefik reload.
- Prove with `go test -short ./lru/`. Benchmarks, compiled and interpreted: `go test -run '^$' -bench . ./lru/`.

## Pattern snippet

```go
cache.Set("ip:"+ip, verdict, time.Minute)
if stored, found := cache.Get("ip:" + ip); found {
	verdict = stored.(*Verdict)
}
```

## Key files

- `lru/cache.go`
- `lru/zzz_cache_test.go` — recency order, ttl
- `lru/zzz_load_test.go` — random operations against a reference LRU, and structure checks under load
- `lru/zzz_cache_yaegi_test.go` — the same interpreted, and the benchmarks

## Gotchas

- `Get` writes: it moves the entry in the recency list. Do not change the mutex to a read lock.
- An expired entry stays until it is read or evicted, so `Len` can include expired ones.
- A `Get` does not extend the ttl.
- Interpreted by Yaegi v2, a `Get` costs hundreds of nanoseconds instead of tens, most of it under the lock.
