# traefik-middleware-utilities

[![Build Status](https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/workflows/ci.yml/badge.svg)](https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/david-garcia-garcia/traefik-middleware-utilities)](https://goreportcard.com/report/github.com/david-garcia-garcia/traefik-middleware-utilities)
[![Latest GitHub release](https://img.shields.io/github/v/release/david-garcia-garcia/traefik-middleware-utilities?sort=semver)](https://github.com/david-garcia-garcia/traefik-middleware-utilities/releases/latest)
[![License](https://img.shields.io/badge/license-Apache%202.0-brightgreen.svg)](LICENSE)

Shared Go libraries for Traefik middlewares.

## Why this exists

Traefik loads local and catalog plugins through [Yaegi](https://github.com/traefik/yaegi), an interpreter. It does not compile your plugin into Traefik.

That is why this repo exists. The official Go Redis client (and other compiled-only libraries) will not run under Yaegi. A middleware that imports them cannot be loaded the way Traefik actually loads plugins, and cannot be tested that way either.

These packages are the pieces those middlewares otherwise rewrite: a Redis client, a reclaim table, two rate-limit clocks, an in-memory backend backoff gate, an LRU cache, a layered LRU plus Redis cache, a CIDR lookup helper, and a writer for the middleware's own responses. They stay in the subset of Go that Yaegi can interpret, and they are tested under Yaegi, not only as compiled Go. The same packages are also compiled when a middleware is built into a custom Traefik binary, so they run both ways.

They look like unrelated libraries. They share one module on purpose: the window counter and the token bucket are built on SimpleRedis, reclaim is how a middleware keeps a client or gate across a Traefik reload, and not every package talks to Redis. Splitting them would hide that they are one middleware stack under the same Yaegi constraint.

## Reclaim table

Package `reclaim/`. Keep one Go value per key for the life of a Traefik plugin instance — a Redis client, a counter, a limiter.

Call `table.Open` from the plugin constructor (`New`), on a `*Table` the plugin package holds (`reclaim.New`). Pass Traefik's constructor context, not `req.Context()`. The first `Open` for a key runs `create` once. Later `Open`s on the same key return that same value. When Traefik reloads config it cancels the old context; the table sleeps the value, and if a new `New` opens the same key before grace ends, it wakes the stored value instead of creating another.

Pass `Sleep` / `Wake` / `Close` as `reclaim.Hooks` when the stored value has those methods. Prefix keys when more than one type shares a table.

```go
var table = reclaim.New(reclaim.Config{Grace: reclaim.DefaultGrace})

var limiter *windowcounter.Limiter
stored, err := table.Open(ctx, "window:"+hash, logger, func() (any, error) {
	var createErr error
	limiter, createErr = windowcounter.New(client, 0)
	return limiter, createErr
}, reclaim.Hooks{
	Sleep: func() { limiter.Sleep() },
	Wake:  func() { limiter.Wake() },
	Close: func() { limiter.Close() },
})
if err != nil {
	return nil, err
}
limiter = stored.(*windowcounter.Limiter)
```

## SimpleRedis

Package `simpleredis/`. A stdlib Redis/Dragonfly/Valkey client (GET, MGET, SET, SET NX, DEL, INCR, EXPIRE, EVAL, MSetEX). Use this instead of go-redis: that client does not interpret under Yaegi.

Call `simpleredis.New` in Traefik `New`. It stores host, password, and database; it does not dial. The first command in `ServeHTTP` dials. Pass `req.Context()` on the request path.

```go
client := simpleredis.New(simpleredis.Config{Host: "redis:6379"})
got, err := client.Get(req.Context(), "k")
if err != nil {
	return err
}
```

Set `Pass` and `Database` on `Config` when AUTH or SELECT is needed. Match errors with `simpleredis.IsMiss`, `IsUnreachable`, and `errors.Is` against the exported sentinels — not by comparing error text. Call `Close` when the client is done; later commands do not redial. Apache-2.0 (`LICENSE`).

## Window counter

Package `windowcounter/`. A sliding-window hit counter: how many hits landed on a key in the last window. Kong-style, not Traefik RateLimit.

`Take` records one hit and returns a `windowcounter.Status`: `Allowed` (still under `limit`) and `Estimated` (the sliding estimate), plus what a middleware needs for rate-limit headers: `Limit`, `Remaining` (Takes that still fit now), `Period` (the window), `Reset` (until the end of the current fixed, epoch-aligned window) and, when denied, `RetryAfter` (until the first whole second at which one more Take would be admitted). `Peek` is the same observation without recording a hit. The estimate mixes this window with the previous one so the count slides instead of resetting at the boundary; that is also why the full `limit` is not back at `Reset`.

Build it on a SimpleRedis you already constructed. Prefix keys in the caller. Do not mix this clock with `tokenbucket/`.

```go
counter, err := windowcounter.New(client, 0)
if err != nil {
	return err
}
status, err := counter.Peek(req.Context(), "ip:"+ip, 100, time.Minute)
if err != nil {
	return err
}
if !status.Allowed {
	return errLimited // the middleware writes 429 and Retry-After from status.RetryAfter
}
// call backend; on failure:
_, err = counter.Take(req.Context(), "ip:"+ip, 100, time.Minute)
```

`sync_rate` `0` talks to Redis on every Take or Peek and returns that call's Redis error. A positive duration batches locally and flushes on that interval; while Redis is down, buffered Take/Peek keep this instance's `limit` with a nil error (per-node cap), not a retained flush error, and retry Redis one `sync_rate` after the last failure. Pass `Sleep` / `Wake` / `Close` into reclaim when the counter is the stored value. Do not close the Redis client from the counter.

## Token bucket

Package `tokenbucket/`. Traefik RateLimit's clock: tokens refill at `rate` per second, cap at `burst`, one token per `Allow`. It is not a hit counter.

`NewMemory` is in-process. `NewRedis` shares the bucket across Traefik instances on a SimpleRedis you already constructed. `Allow` returns a `tokenbucket.Status`: `Allowed`; the wait as `Delay` when allowed (sleep it to keep Traefik's delayed admit) or `RetryAfter` when denied; and the bucket after this consume as `Limit` (`burst`), `Remaining` (whole tokens left), `Period` (`burst / rate`, the time to refill an empty bucket) and `Reset` (until the bucket is full). The library does not sleep and does not write HTTP 429 or headers — the middleware does.

```go
limiter, err := tokenbucket.NewRedis(client, 100, 50, 5*time.Millisecond, 2*time.Second)
if err != nil {
	return err
}
status, err := limiter.Allow(req.Context(), "ip:"+ip)
if err != nil {
	return err
}
if !status.Allowed {
	return errLimited // the middleware writes 429 and Retry-After from status.RetryAfter
}
time.Sleep(status.Delay) // zero unless maxDelay admitted this request with a wait
```

Compute `rate` from Traefik `average/period`. Prefix keys in the caller. Two limiter instances on one Redis key share burst. Do not mix this clock with `windowcounter/`.

## Rate limiters compared

Two packages limit request rates: `tokenbucket/` (two stores) and `windowcounter/` (two modes). They are different clocks, not two speeds of one clock. `backendbackoff/` is not a rate limiter: it gates calls into an unhealthy backend.

| | `tokenbucket.NewMemory` | `tokenbucket.NewRedis` | `windowcounter`, `sync_rate` 0 | `windowcounter`, `sync_rate` > 0 |
|---|---|---|---|---|
| Algorithm | Token bucket: refill at `rate`/s, cap at `burst`, one token per `Allow`; Traefik's Lua formulas computed in Go | Same token bucket, in a Lua script derived from Traefik's `AllowTokenBucketRaw` | Sliding window: `current + previous × (1 − elapsed/window)`, whole-second windows | Same sliding window |
| Where state lives | One map per limiter instance in the process, at most 65536 sources, each expiring `ttl` after its last use | One Redis hash per key (`tokens`, `last`), `EXPIRE ttl` | One Redis integer per key and window, TTL two windows | Redis integers as in exact mode, plus a local delta per window key in the process |
| Redis round trips per request | 0 | 1 (`EVALSHA`; one extra `EVAL` when the engine does not have the script yet) | 1 per Take (`EVALSHA` of INCR, EXPIRE-if-no-TTL, and a read of the previous window; one extra `EVAL` when the engine does not have the script yet); 1 per Peek (`MGET` of both windows) | Usually 0. A `GET` when a key is first seen, after a flush leaves its local delta at 0, and at most once per `sync_rate` for the previous window. A timer flushes dirty keys every `sync_rate` in ⌈keys/256⌉ `EVAL`s |
| Several Traefik instances | Not shared: each instance has its own buckets, so N instances admit up to N times the rate | Shared: one bucket per key for all instances | Shared and exact: every hit is counted in Redis before the decision | Shared after each flush. Between flushes each instance decides from its own view, so instances together can admit more than `limit` within one `sync_rate` |
| Many keys | `Allow` on a stored key and on a new key is O(1). At 65536 sources a new key first drops expired sources, then one live source, which comes back as a full bucket | Nothing per key in the process; Redis holds one hash per active key | Nothing per key in the process; Redis holds two counters per active key | Memory per active window key. Flush cost grows with dirty keys, 256 keys per `EVAL` |
| Redis outage | Not affected | `Allow` returns the Redis error; the middleware decides what to do | Take and Peek return the Redis error | Take and Peek return a nil error and keep this instance's `limit` (per-node cap). Redis is retried one `sync_rate` after the last failure; unsent deltas stay pending. `Outage()` reports when the outage started and the last Redis error |

Pros and cons:

- `tokenbucket.NewMemory`: no network and the lowest cost per request. The limit is per Traefik instance, and the 65536-source cap evicts a live source under a large key set.
- `tokenbucket.NewRedis`: one shared bucket across instances with one round trip per request. Every request depends on Redis, and an outage is an error the caller has to handle.
- `windowcounter`, `sync_rate` 0: exact shared count. One round trip per Take or Peek, and Redis errors reach the caller. Denied Takes still count.
- `windowcounter`, `sync_rate` > 0: close to in-memory cost per request and keeps working through a Redis outage. The shared limit is approximate between flushes, and outage admits are per node.

The buffered flush sends several keys in one `EVAL`, so all of them have to live on one Redis node. A Redis Cluster engine or cluster proxy would answer `CROSSSLOT`; SimpleRedis does not support Redis Cluster either.

Exact `Take` also sends two keys in one `EVAL` (the current and the previous window), so the same rule applies to it.

On Dragonfly, start the engine with `--num_shards=1`. With its default flags, a script whose keys land on more than one Dragonfly shard is slow: a 1,000-key buffered flush took 68 to 78 ms instead of 1.7 to 1.8 ms, and a `tokenbucket.NewRedis` `Allow` over 10,000 clients took 111 to 123 µs instead of 71 to 82 µs. `--num_shards=1` keeps Dragonfly's I/O threads but processes data on one shard, like Redis, for every application on that instance. The alternative is `--lock_on_hashtags` with every limiter key under one hashtag (for example `{rl}ip:1.2.3.4`): same flush time, but the flag changes locking for every hashtagged key on the instance and puts all limiter calls behind one lock. Both were measured with 20 concurrent goroutines from one process, not under the load of many Traefik instances. `--cache_mode`, `--lua_auto_async`, `--multi_eval_squash_buffer`, `--num_shards=4`, and `disable-atomicity` did not help.

### Compared with Traefik's rate limiters

Traefik Proxy `RateLimit` (open source, read at commit `903e8a9`): a token bucket configured with `average`, `period`, and `burst`. Without Redis it keeps a `golang.org/x/time/rate` limiter per source in an in-memory map capped at 65536 sources. With Redis it runs the Lua script `AllowTokenBucketRaw` (`EVALSHA`, then `EVAL` when the engine does not have the script). The maximum wait is computed from the rate, not configured. The middleware waits up to that delay, answers 429 with `Retry-After` above it, and answers 500 when Redis returns an error; its documentation says nothing about a Redis outage.

`tokenbucket/` follows that clock. `NewRedis` runs a script derived from Traefik's with two declared changes: `#rl_source == 4` replaces `table.maxn` (Dragonfly runs Lua 5.4), and a missing hash starts as a full bucket with `last` at the request time instead of `last` 0. `NewMemory` computes the same formulas in Go instead of using `x/time/rate`. The library does not sleep and does not write HTTP: the middleware passes `maxDelay` and `ttl`, and decides how to answer a denied request or a Redis error.

Traefik Hub `DistributedRateLimit` (commercial; only its documentation was read, on 2026-11-21): documented as a token bucket with `limit`, `period`, and `burst`, kept in Redis so the limit applies across the cluster. Redis is required and can be a single instance, Redis Cluster, or Sentinel. `denyOnError` (default `true`) answers 429 when the limit cannot be read from Redis, and `responseHeaders` adds `X-RateLimit-*` headers. Its internals are unknown: the documentation does not say whether it caches locally, how instances synchronize, or how many Redis round trips a request costs, so no performance comparison is made here. This repo does not reproduce Hub's options (`denyOnError`, `limit` 0, response headers, `sourceCriterion`).

### Benchmarks

Each number is the time one rate-limit check takes inside the library: one `tokenbucket` `Allow` or one `windowcounter` `Take`, the call a middleware makes per request before it forwards or rejects it. When the configuration uses Redis, the time includes the round trips to a real Redis server. Traefik, HTTP, and the backend are not included.

Every configuration runs in both deployment modes, from the same source:

- **Compiled**: the middleware is built into a custom Traefik binary.
- **Yaegi**: the middleware is loaded as a Traefik plugin and interpreted (Yaegi v0.16.1, the version Traefik v3.7.11 pins).

Two traffic patterns:

- **1 client**: every request carries the same key, as when one IP sends all the traffic.
- **10,000 clients**: requests cycle through 10,000 keys, all seen before the timing starts.

Against Redis 7.4:

| Configuration | Traffic | Compiled | Yaegi | Redis round trips per request (compiled / Yaegi) |
|---|---|---:|---:|---:|
| `tokenbucket.NewMemory` | 1 client | 72 ns | 9.2 µs | 0 |
| `tokenbucket.NewMemory` | 10,000 clients | 90 ns | 9.2 µs | 0 |
| `tokenbucket.NewRedis` | 1 client | 70 µs | 219 µs | 1 |
| `tokenbucket.NewRedis` | 10,000 clients | 63 µs | 211 µs | 1 |
| `windowcounter`, `sync_rate` 0 | 1 client | 52 µs | 170 µs | 1 |
| `windowcounter`, `sync_rate` 0 | 10,000 clients | 52 µs | 187 µs | 1 |
| `windowcounter`, `sync_rate` 20 ms | 1 client | 284 ns | 15 µs | ~0 |
| `windowcounter`, `sync_rate` 20 ms | 10,000 clients | 105 µs | 385 µs | 2 / 2 |
| `windowcounter`, `sync_rate` 1 s | 1 client | 284 ns | 15 µs | ~0 |
| `windowcounter`, `sync_rate` 1 s | 10,000 clients | 4.7 µs (3.1 to 7.5 µs across runs) | 318 µs | 0.09 / 2 |

The same Redis-backed rows on each supported engine, compiled / Yaegi (Dragonfly with its default flags; see `--num_shards=1` above):

| Configuration | Traffic | Redis 7.4 | Dragonfly 1.40.2 | Valkey 9.0.1 |
|---|---|---:|---:|---:|
| `tokenbucket.NewRedis` | 1 client | 70 / 219 µs | 64 / 212 µs | 63 / 214 µs |
| `tokenbucket.NewRedis` | 10,000 clients | 63 / 211 µs | 102 / 285 µs | 63 / 199 µs |
| `windowcounter`, `sync_rate` 0 | 1 client | 52 / 170 µs | 197 / 331 µs | 49 / 180 µs |
| `windowcounter`, `sync_rate` 0 | 10,000 clients | 52 / 187 µs | 197 / 328 µs | 50 / 180 µs |
| `windowcounter` buffered flush of 1,000 keys (background, every `sync_rate`, 4 round trips) | — | 1.7 / 12.6 ms | 58 / 70 ms | 1.4 / 11.8 ms |

Exact `windowcounter` (`sync_rate` 0) with one round trip per call, against the previous two (`EVALSHA` plus `GET` per Take, two `GET`s per Peek). 10,000 clients, one call at a time, before → after:

| Call | Mode | Redis 7.4 | Valkey 9.0.1 | Dragonfly 1.40.2, `--num_shards=1` | Dragonfly 1.40.2, default flags |
|---|---|---:|---:|---:|---:|
| Take | Compiled | 93 → 52 µs | 93 → 50 µs | 97 → 51 µs | 169 → **197 µs** |
| Take | Yaegi | 299 → 187 µs | 306 → 180 µs | 333 → 170 µs | 420 → 328 µs |
| Peek | Compiled | 89 → 46 µs | 110 → 46 µs | 90 → 47 µs | 157 → 90 µs |
| Peek | Yaegi | 288 → 157 µs | 291 → 163 µs | 308 → 155 µs | 372 → 214 µs |

**On Dragonfly with default flags, exact Take got slower**: its two window keys can live on different shards. With 20 goroutines on one hot key it went from 33 to 118 µs per Take, while `--num_shards=1` went from 17 to 8 µs and Redis from 20 to 11 µs. Use `--num_shards=1` there.

How to read it:

- **Redis rows include a real network round trip.** The engine runs in its own container and the benchmark in another, on the same Docker network. One `PING` between them takes about 35 µs on average (`redis-benchmark`, one client). If your Traefik-to-Redis round trip is longer, each round trip in the last column costs that much more.
- **Buffered `windowcounter` stays local only while a key comes back before the next flush.** A `Take` on a key with no hit since the last flush reads Redis (2 round trips, one more than `sync_rate` 0). In the 10,000-client rows that depends on how fast the benchmark cycles through the keys: compiled at 1 s most keys come back in time, so the cost varies from run to run; at 20 ms, under Yaegi, or on Dragonfly, almost every `Take` reads Redis. In production the deciding factor is requests per key per `sync_rate`, not CPU.
- **Dragonfly with default flags flushes slowly.** A 1,000-key flush took 58 ms on Dragonfly against 1.4 to 1.7 ms on Redis and Valkey, longer than a 20 ms `sync_rate`. With `--num_shards=1` it took 1.7 to 1.8 ms (see above).
- **Limits.** The token bucket runs at 1000 req/s with a burst of 100, so in the 1-client rows the bucket is empty after about 100 calls and most calls are denied. The window counter limit is never reached, so every `Take` is admitted.
- **One more in-process cost.** In `tokenbucket.NewMemory`, a new client while 65,536 clients are live evicts one: 182 ns compiled, 14 µs under Yaegi.

Measured on 2026-11-22 on an Intel Core Ultra 7 265K (20 threads), Windows 11 with Docker Desktop (WSL2). Go `go1.25.6 linux/amd64` ran in a `golang:1.25.6` container; each engine ran in its own container and served only the benchmark. Each value is the median of five runs. The exact `windowcounter` (`sync_rate` 0) rows and the before → after table were measured the same way on 2026-12-23, old and new code interleaved, 0.4 s per run. To reproduce:

```text
docker network create tmu-bench
docker run -d --name tmu-bench-redis --network tmu-bench redis:7-alpine
docker run --rm --network tmu-bench -v "$PWD:/src" -w /src \
  -e TOKENBUCKET_LIVE_REDIS=tmu-bench-redis:6379 -e WINDOWCOUNTER_LIVE_REDIS=tmu-bench-redis:6379 \
  golang:1.25.6 go test -run '^$' -bench . -benchtime 1s -count 5 ./tokenbucket/ ./windowcounter/
```

Add `*_LIVE_DRAGONFLY` / `*_LIVE_VALKEY` for the other engines. Without any `*_LIVE_*` address, the Redis benchmarks skip and only the in-process ones run. Compiled rows are `BenchmarkMemoryAllow`, `BenchmarkRedisAllow`, `BenchmarkTake`, `BenchmarkPeek`, and `BenchmarkFlush`; Yaegi rows are the `BenchmarkYaegi*` twins, which run the same code inside one interpreter `Eval` per timed loop. Round trips are counted on the engine: the `EVAL`, `EVALSHA`, `GET`, and `MGET` calls in `INFO commandstats`, minus the `GET` that the exact `windowcounter` script runs inside the engine. The suite also has parallel-goroutine variants (compiled only), which are not in the tables. CI compiles the benchmarks but does not run them.

## Backend backoff

Package `backendbackoff/`. An in-memory per-key admission gate: stop forwarding into an unhealthy backend, then back off exponentially while it recovers. It is not Traefik's CircuitBreaker middleware and not a token bucket.

`Allow` returns a `Permit` for whether a real backend attempt may proceed and how long to wait if not. After an admitted attempt, `Report(p, success)` the boolean outcome. A report from another generation is ignored; `Report` returns `applied` false for it. The library does not sleep, does not write HTTP, and does not classify status codes. Denied requests must not be Reported.

```go
gate, err := backendbackoff.New(backendbackoff.Config{})
if err != nil {
	return err
}
p, retryAfter, err := gate.Allow("backend:"+host)
if err != nil {
	return err
}
if !p.Allowed() {
	return errLimited
}
_ = retryAfter
ok := callBackend()
_, _ = gate.Report(p, ok)
```

`p.Probe()` is true when the permit is the HALF-OPEN probe of a tripped key. `Tripped(key)` reports whether the key is OPEN or HALF-OPEN, without touching it. A key idle for `TTL` (60s by default) is dropped: `Tripped` turns false and the next admit is not a probe. A caller that logs "backoff started" and "backoff ended" can use the two to tell a probe that closed the gate from a key the gate forgot.

Prefix keys in the caller. Store the Gate in a reclaim table the caller owns so a Traefik reload keeps the map (`Close` as the reclaim hook; no Sleep/Wake). Two Gate instances do not share state. Do not import `tokenbucket`.

## LRU cache

Package `lru/`. An in-process cache with a fixed number of entries: when it is full, storing a new key evicts the least recently used one. One map, one list, one mutex; no sharding and no goroutine, so there is nothing to close.

```go
cache, err := lru.New(10000)
if err != nil {
	return err
}
cache.Set("ip:"+ip, verdict, time.Minute) // ttl 0 never expires
if stored, found := cache.Get("ip:" + ip); found {
	verdict = stored.(*Verdict)
}
```

Values are `any`: the caller asserts the type. The cap counts entries, not bytes. Reading an entry does not extend its ttl. An expired entry is dropped when it is read or evicted, so `Len` can include expired ones.

## Layered cache

Package `layeredcache/`. The `lru/` cache in front of Redis, for `[]byte` values that several Traefik instances share. `Get` reads the local layer, then Redis, and keeps what Redis returned.

```go
cache, err := layeredcache.New(layeredcache.Config{
	Redis:           client, // a SimpleRedis you already constructed
	LocalMaxEntries: 10000,
	LocalTTL:        10 * time.Second,
	RedisTTL:        time.Hour,
})
if err != nil {
	return err
}
value, found, err := cache.Get(req.Context(), "verdict:"+ip)
if !found {
	// Not cached, or err says why Redis could not answer. Either way the middleware can compute it.
	value = compute()
	err = cache.Set(req.Context(), "verdict:"+ip, value) // kept locally even when Redis fails
}
```

- `LocalTTL` is the staleness bound. Instances do not notify each other: a `Set` or `Delete` made by another instance, or an expiry in Redis, can go unnoticed here for up to `LocalTTL`.
- The cache keeps working from the local layer while Redis is down. `Get` serves local keys, and returns `found` false plus an error for the others. `Set` keeps the value locally and also returns the error.
- After repeated failures the cache stops calling Redis and answers at once with `layeredcache.ErrBackoff`, which also wraps the Redis error. One call at a time probes Redis until it answers. `Backoff` in the config takes the `backendbackoff` settings; the default stops after 5 failures, for 1s at first and up to 10s.
- `cache.Outage()` returns when the current Redis failure started and its last error, for logs and metrics. A canceled request is not a failure.
- What was set or deleted during the outage is not sent to Redis later, so an older value in Redis can come back when the local copy is gone.
- Misses are not cached, and concurrent `Get`s of one missing key each read Redis.
- Values are not copied: do not modify a slice after `Set` or one returned by `Get`.

Prefix keys in the caller. Store the cache in a reclaim table to keep the local layer across a Traefik reload. Do not close the Redis client from the cache.

## CIDR lookup

Package `iplookup/`. An in-process CIDR store: IPv4 and IPv6 prefixes live on separate trees so a prefix cannot match the other family. Callers pass `net.IP` they already selected. The library does not read HTTP.

```go
h := iplookup.New()
if err := h.AddCIDR("10.0.0.0/8", "office"); err != nil {
	return err
}
found, prefixLen, label, err := h.Contains(net.ParseIP(ip))
if err != nil {
	return err
}
_ = prefixLen
if found && label == "office" {
	return nil
}
```

The same canonical prefix stored again replaces the label. `RemoveCIDR` drops one prefix. `Reset` clears both families.

For config lists that mix CIDRs and single addresses, use `AddEntry`. A bare address is stored as its host prefix (`HostCIDR`): `10.0.0.1/32`, `2001:db8::1/128`, and an IPv4-mapped `::ffff:10.0.0.1` as the IPv4 host `10.0.0.1/32`.

```go
for _, entry := range cfg.TrustedProxies { // "10.0.0.0/8", "192.0.2.10", "2001:db8::1"
	if err := h.AddEntry(entry, "proxy"); err != nil {
		return err
	}
}
```

## Answer writer

Package `answerwriter/`. Writes a response the middleware sends itself (a ban page, a challenge, an error) under a write deadline, and tells whether the client received it. Without a deadline, a client that stops reading keeps the request, its goroutine, and the page in memory.

```go
answer := answerwriter.New(rw, 5*time.Second)
http.Error(answer, "blocked", http.StatusForbidden)
if cut := answer.Finish(); cut != "" {
	logger.Debug("client did not receive the page", "cut", cut) // "timeout" or "closed"
}
```

The deadline starts with the response, not with the request. A timeout of zero or less sets none. `Write` never returns an error; `Finish` reports it. Always call `Finish`, and set the headers before the status.

Give the next handler the original `rw`, never the `Writer`: the deadline would cut downloads and streams. For a response controller on a `Writer`, call `answerwriter.Controller(rw)`; `http.NewResponseController` cannot see through it under Yaegi.

From a Yaegi plugin the deadline works on Traefik v3.7.17 and later. Before that the response is written without a limit. The package does not limit how many responses are written at once.

## Traefik emulator

Package `traefikemulator/`. A stdlib test helper that stands in for Traefik `RouterFactory.CreateRouters`. One configuration generation at a time: `Apply` cancels the previous context, constructs each route with your plugin `New`, and `Serve` / `Handler` hit the current generation by route name. No live Traefik, Redis, or Yaegi — compiled `go test` only.

```go
emu := traefikemulator.New(myPluginNew)
t.Cleanup(emu.Stop)
if failed := emu.Apply([]traefikemulator.Route{{Name: "mw", Next: next, Config: cfg}}); failed != nil {
	t.Fatal(failed)
}
rec := httptest.NewRecorder()
if !emu.Serve("mw", rec, httptest.NewRequest(http.MethodGet, "/", nil)) {
	t.Fatal("route missing")
}
```

Constructor errors omit that route and leave siblings on the same generation context. Duplicate route names in one `Apply` fail without replacing an earlier success.

## Yaegi

This code runs interpreted inside Traefik when a middleware is loaded as a plugin, and compiled when the middleware is built into a custom Traefik binary. The interpreted path is the constraint: treat it as a hard rule, not a later port.

- Prefer the Go standard library. Every import is also interpreted.
- No cgo, no `unsafe`, no assembly, no `//go:embed` unless Yaegi in the target Traefik version is known to support it.
- Avoid features the Traefik Yaegi build does not implement (some generics, some `reflect`, runtime-heavy packages).
- Keep APIs simple: concrete types, explicit methods, no clever init-time magic.
- Prove each package with tests that a normal `go test` run covers, then sanity-check the same sources under Yaegi before calling a library done.

If a change would be fine in compiled Go but fails under Yaegi, the Yaegi failure wins.

## Layout

```text
reclaim/         reclaim table
simpleredis/     stdlib Redis client (Apache-2.0)
windowcounter/   sliding-window hit counter
tokenbucket/     Traefik token bucket (in-process and Redis)
backendbackoff/  in-memory backend backoff gate
lru/              in-process LRU cache
layeredcache/     LRU in front of Redis
iplookup/         CIDR lookup helper (family-isolated)
answerwriter/     write deadline for a middleware's own responses
traefikemulator/  Traefik router factory test helper (stdlib)
e2e/             fake Traefik plugins + Pester harness (Yaegi)
```

Module path: `github.com/david-garcia-garcia/traefik-middleware-utilities`.

## Tests

Four suites (see `knowledge/devdocs/std_go_test-suites.md`):

```text
go test -short ./...          # unit Go — fake TCP, no Redis (CI job Unit; TestAlloc* run)
go test -race -short ./...   # same suite under the detector (CI job race; needs gcc)
go test ./...                # also Go E2E for each *_LIVE_REDIS / *_LIVE_DRAGONFLY / *_LIVE_VALKEY addr that is set
./Test-Integration.ps1                         # Pester reclaim, then rate limiters and SimpleRedis on redis, dragonfly, valkey
./Test-Integration.ps1 -Suite reclaim             # CI Integration Tests
./Test-Integration.ps1 -Suite simpleredis,ratelimit -Engine redis
./Test-Integration.ps1 -Suite simpleredis,ratelimit -Engine dragonfly
./Test-Integration.ps1 -Suite simpleredis,ratelimit -Engine valkey
```

`Test-Integration.ps1` starts Traefik v3.7.11 with fake local plugins (`e2e/reclaimprobe`, `e2e/simpleredisprobe`, `e2e/ratelimitprobe`) so reclaim, SimpleRedis, and both rate limiters run under Traefik's Yaegi. Docker is required. `-Suite reclaim` is reclaim only; `-Suite simpleredis,ratelimit -Engine redis|dragonfly|valkey` runs the rate-limit file then the SimpleRedis file against that backend.

Go E2E files are `{domain}_e2e_test.go` next to that domain (`zzz_commands_e2e_test.go`, `zzz_limiter_e2e_test.go`). They skip under `-short` or when no live addr is set. Each addr that is set runs that engine. Set `SIMPLEREDIS_LIVE_*`, `WINDOWCOUNTER_LIVE_*`, `TOKENBUCKET_LIVE_*`, and `LAYEREDCACHE_LIVE_*` for the engines to hit (Redis `:6379`, Dragonfly `:6380`, Valkey `:6385`). Passworded AUTH proof uses `SIMPLEREDIS_LIVE_<ENGINE>_AUTH` (`:6381` / `:6382` / `:6386`). `backendbackoff/` and `iplookup/` have no store and no `*_LIVE_*` var.

The rate limiter benchmarks (`zzz_bench_test.go`, `zzz_bench_yaegi_test.go` in `tokenbucket/` and `windowcounter/`) compile in CI but do not run there. The Redis ones need a live engine from the same `*_LIVE_*` vars; the command and the results are in `## Rate limiters compared`.

CI (`.github/workflows/ci.yml`) runs golangci-lint, unit `go test -short` (no engines, 2m timeout, `TestAlloc*` run), unit `go test -race -short` (no engines, 10m timeout), Go E2E Redis (`go test` with Redis 7, no `-race`), Go E2E Dragonfly (`go test` with Dragonfly, no `-race`), Go E2E Valkey (`go test` with Valkey 9, no `-race`), Pester reclaim (`Integration Tests`), and Pester SimpleRedis plus rate limiters on Redis, Dragonfly, and Valkey on every pull request and on pushes to `master`.

Tag a version (`v1.0.0`) to cut a GitHub release via GoReleaser (source archive + SBOM; no plugin binary).
