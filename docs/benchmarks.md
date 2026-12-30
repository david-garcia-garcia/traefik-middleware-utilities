[Documentation](README.md) › Benchmarks

# Benchmarks

Each number is the time one rate-limit check takes inside the library: one `tokenbucket` `Allow` or one `windowcounter` `Take`, the call a middleware makes per request before it forwards or rejects it. When the configuration uses Redis, the time includes the round trips to a real Redis server. Traefik, HTTP, and the backend are not included.

Every configuration runs in both deployment modes, from the same source:

- **Compiled**: the middleware is built into a custom Traefik binary.
- **Yaegi**: the middleware is loaded as a Traefik plugin and interpreted (Yaegi v2.0.2, the version in Traefik v3.8.3).

## Results

Two traffic patterns:

- **1 client**: every request carries the same key, as when one IP sends all the traffic.
- **10,000 clients**: requests cycle through 10,000 keys, all seen before the timing starts.

Against Redis 7.4:

| Configuration | Traffic | Compiled | Yaegi | Redis round trips per request (compiled / Yaegi) |
|---|---|---:|---:|---:|
| `tokenbucket.NewMemory` | 1 client | 71 ns | 1.7 µs | 0 |
| `tokenbucket.NewMemory` | 10,000 clients | 89 ns | 2.2 µs | 0 |
| `tokenbucket.NewRedis` | 1 client | 70 µs | 148 µs | 1 |
| `tokenbucket.NewRedis` | 10,000 clients | 63 µs | 139 µs | 1 |
| `windowcounter`, `sync_rate` 0 | 1 client | 52 µs | 131 µs | 1 |
| `windowcounter`, `sync_rate` 0 | 10,000 clients | 52 µs | 111 µs | 1 |
| `windowcounter`, `sync_rate` 20 ms | 1 client | 284 ns | 2.6 µs | ~0 |
| `windowcounter`, `sync_rate` 20 ms | 10,000 clients | 105 µs | 194 µs | 2 / 2 |
| `windowcounter`, `sync_rate` 1 s | 1 client | 284 ns | 2.5 µs | ~0 |
| `windowcounter`, `sync_rate` 1 s | 10,000 clients | 4.7 µs (3.1 to 7.5 µs across runs) | 100 µs (90 to 152 µs) | 0.09 / 1.1 |

The same Redis-backed rows on each supported engine, compiled / Yaegi (Dragonfly with its default flags; see [Dragonfly](rate-limiting.md#dragonfly)):

| Configuration | Traffic | Redis 7.4 | Dragonfly 1.40.2 | Valkey 9.0.1 |
|---|---|---:|---:|---:|
| `tokenbucket.NewRedis` | 1 client | 70 / 148 µs | 64 / 147 µs | 63 / 162 µs |
| `tokenbucket.NewRedis` | 10,000 clients | 63 / 139 µs | 102 / 205 µs | 63 / 142 µs |
| `windowcounter`, `sync_rate` 0 | 1 client | 52 / 131 µs | 197 / 279 µs | 49 / 116 µs |
| `windowcounter`, `sync_rate` 0 | 10,000 clients | 52 / 111 µs | 197 / 281 µs | 50 / 106 µs |
| `windowcounter` buffered flush of 1,000 keys (background, every `sync_rate`, 4 round trips) | — | 1.7 / 12.2 ms | 58 / 75 ms | 1.4 / 12.1 ms |

## Exact counter, before and after v1.0.17

Exact `windowcounter` (`sync_rate` 0) with one round trip per call, against the previous two (`EVALSHA` plus `GET` per Take, two `GET`s per Peek). 10,000 clients, one call at a time, before → after. The Yaegi rows are from the old interpreter, v0.16.1:

| Call | Mode | Redis 7.4 | Valkey 9.0.1 | Dragonfly 1.40.2, `--num_shards=1` | Dragonfly 1.40.2, default flags |
|---|---|---:|---:|---:|---:|
| Take | Compiled | 93 → 52 µs | 93 → 50 µs | 97 → 51 µs | 169 → **197 µs** |
| Take | Yaegi | 299 → 187 µs | 306 → 180 µs | 333 → 170 µs | 420 → 328 µs |
| Peek | Compiled | 89 → 46 µs | 110 → 46 µs | 90 → 47 µs | 157 → 90 µs |
| Peek | Yaegi | 288 → 157 µs | 291 → 163 µs | 308 → 155 µs | 372 → 214 µs |

**On Dragonfly with default flags, exact Take got slower**: its two window keys can live on different shards. With 20 goroutines on one hot key it went from 33 to 118 µs per Take, while `--num_shards=1` went from 17 to 8 µs and Redis from 20 to 11 µs. Use `--num_shards=1` there.

## How to read it

- **Redis rows include a real network round trip.** The engine runs in its own container and the benchmark in another, on the same Docker network. One `PING` between them takes about 35 µs on average (`redis-benchmark`, one client). If your Traefik-to-Redis round trip is longer, each round trip in the last column costs that much more.
- **Buffered `windowcounter` stays local only while a key comes back before the next flush.** A `Take` on a key with no hit since the last flush reads Redis (2 round trips, one more than `sync_rate` 0). In the 10,000-client rows that depends on how fast the benchmark cycles through the keys: compiled at 1 s most keys come back in time, so the cost varies from run to run; at 20 ms, under Yaegi, or on Dragonfly, almost every `Take` reads Redis. In production the deciding factor is requests per key per `sync_rate`, not CPU.
- **Dragonfly with default flags flushes slowly.** A 1,000-key flush took 58 ms on Dragonfly against 1.4 to 1.7 ms on Redis and Valkey, longer than a 20 ms `sync_rate`. With `--num_shards=1` it took 1.7 to 1.8 ms (see [Dragonfly](rate-limiting.md#dragonfly)).
- **Limits.** The token bucket runs at 1000 req/s with a burst of 100, so in the 1-client rows the bucket is empty after about 100 calls and most calls are denied. The window counter limit is never reached, so every `Take` is admitted.
- **One more in-process cost.** In `tokenbucket.NewMemory`, a new client while 65,536 clients are live evicts one: 187 ns compiled, 3.1 µs under Yaegi.

## How it was measured

Measured on 2026-11-22 on an Intel Core Ultra 7 265K (20 threads), Windows 11 with Docker Desktop (WSL2). Go `go1.25.6 linux/amd64` ran in a `golang:1.25.6` container; each engine ran in its own container and served only the benchmark. Each value is the median of five runs. The exact `windowcounter` (`sync_rate` 0) rows and the before → after table were measured the same way on 2026-12-23, old and new code interleaved, 0.4 s per run. The Yaegi columns of the first two tables and the compiled `tokenbucket.NewMemory` values were measured again on 2026-12-30, on the same machine and with the same images: the median of three runs under Yaegi v2.0.2 and of five compiled. To reproduce, with `YAEGI_BIN` set as in [Work on this repository](development.md#tests):

```text
docker network create tmu-bench
docker run -d --name tmu-bench-redis --network tmu-bench redis:7-alpine
docker run --rm --network tmu-bench -v "$PWD:/src" -w /src \
  -e TOKENBUCKET_LIVE_REDIS=tmu-bench-redis:6379 -e WINDOWCOUNTER_LIVE_REDIS=tmu-bench-redis:6379 \
  -v "$YAEGI_BIN:/yaegi:ro" -e YAEGI_BIN=/yaegi \
  golang:1.25.6 go test -run '^$' -bench . -benchtime 1s -count 5 ./tokenbucket/ ./windowcounter/
```

Add `*_LIVE_DRAGONFLY` / `*_LIVE_VALKEY` for the other engines. Without any `*_LIVE_*` address, the Redis benchmarks skip and only the in-process ones run. Compiled rows are `BenchmarkMemoryAllow`, `BenchmarkRedisAllow`, `BenchmarkTake`, `BenchmarkPeek`, and `BenchmarkFlush`; Yaegi rows are the `BenchmarkYaegi*` twins, which run the same code inside one interpreted program that times its own loop. Round trips are counted on the engine: the `EVAL`, `EVALSHA`, `GET`, and `MGET` calls in `INFO commandstats`, minus the `GET` that the exact `windowcounter` script runs inside the engine. The suite also has parallel-goroutine variants (compiled only), which are not in the tables. CI compiles the benchmarks but does not run them.
