## Why

Several middlewares need a bounded in-process cache, and a cache that Traefik instances share without a Redis round trip on every request. This library has neither, so each middleware writes its own.

## What Changes

- New package `lru`: a fixed number of entries, eviction of the least recently used one, and an optional ttl per entry.
- New package `layeredcache`: that LRU in front of a SimpleRedis client. The local size, the local ttl and the Redis ttl are settings. It keeps working locally while Redis is down, with a `backendbackoff` gate in front of Redis.
- Additive. No other package changes.

## Capabilities

### New Capabilities

- `std_go_lru_bounded-entries`: store a bounded number of values in process and evict the least recently used.
- `std_go_layeredcache_two-layers`: read and write byte values through a local LRU and Redis.

### Modified Capabilities

- None.

## Impact

- `lru/cache.go`, `layeredcache/cache.go`, `layeredcache/backoff.go`, tests compiled and under Yaegi, and on live engines.
- `.github/workflows/ci.yml`: `LAYEREDCACHE_LIVE_*` in the three Go E2E jobs.
- Docs: `README.md`, `knowledge/devdocs/std_go_lru.md`, `knowledge/devdocs/std_go_layeredcache.md`.
