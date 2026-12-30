[Documentation](README.md) › Rate limiting

# Rate limiting

Two packages limit requests, and each can work in two ways. They are different algorithms: do not use both on the same key.

- [Which one](#which-one)
- [Token bucket](#token-bucket)
- [Window counter](#window-counter)
- [When Redis is down](#when-redis-is-down)
- [Side by side](#side-by-side)
- [Dragonfly](#dragonfly)
- [Compared with Traefik](#compared-with-traefik)

![Animated diagram. An exact counter asks Redis for every request, a buffered counter sends totals at every interval, and an in-memory limiter never calls Redis.](../assets/diagrams/limiters.svg)

## Which one

| You want | Use |
| --- | --- |
| The same behavior as Traefik's RateLimit: a rate, with bursts | `tokenbucket.NewRedis` |
| The same, without Redis | `tokenbucket.NewMemory`. Each instance has its own limit |
| "At most 100 in the last minute", exact across instances | `windowcounter` with `sync_rate` 0 |
| The same, almost as fast as memory, and still working when Redis is down | `windowcounter` with a positive `sync_rate` |
| To count only some requests, such as failed logins | `windowcounter`: `Peek` before, `Take` when it fails |

`backendbackoff` is not a rate limiter: it [protects a backend that fails](backend-backoff.md).

## Token bucket

Package `tokenbucket`. Tokens come back at `rate` per second, up to `burst`. Each request takes one.

```go
limiter, err := tokenbucket.NewRedis(client, 100, 50, 5*time.Millisecond, 2*time.Second)
if err != nil {
	return err
}

status, err := limiter.Allow(ctx, "ip:"+ip)
if err != nil {
	return err // Redis did not answer: there is no decision
}
if !status.Allowed {
	return errLimited // answer 429, with Retry-After from status.RetryAfter
}
time.Sleep(status.Delay) // zero unless maxDelay let this request in with a wait
```

| Argument | Meaning |
| --- | --- |
| `rate` | Requests per second. In Traefik's terms, `average / period` |
| `burst` | Tokens in a full bucket, 1 or more |
| `maxDelay` | A request that would wait at most this is allowed, and `status.Delay` says how long. 0 refuses instead |
| `ttl` | How long an unused bucket is kept, in whole seconds. It is raised when a bucket needs longer to fill up |

`NewMemory` takes the same arguments without the client. To share its buckets between routes, or keep them after a reload, share the limiter through a [reclaim table](reclaim.md).

## Window counter

Package `windowcounter`. How many hits a key had in the last window. The window slides: the count does not drop to zero at the start of each minute.

```go
counter, err := windowcounter.New(client, 0) // sync_rate: 0 is exact
if err != nil {
	return err
}

status, err := counter.Peek(ctx, "login:"+ip, 100, time.Minute)
if err != nil {
	return err
}
if !status.Allowed {
	return errLimited // answer 429, with Retry-After from status.RetryAfter
}

// Call the backend. When it fails, count the hit:
_, err = counter.Take(ctx, "login:"+ip, 100, time.Minute)
```

- `Take` counts one hit and decides. `Allow` is the same function.
- `Peek` only looks. A `Peek` that allows is not a reservation: another request can take the last place.
- The window is a whole number of seconds, 1 or more.
- Hits that are refused also count. A client that keeps insisting stays blocked for longer.

### Exact or buffered

The second argument of `New`, `sync_rate`, decides where hits are counted:

- **0, exact.** Every call asks Redis. The count is the same for all instances.
- **Positive, buffered.** Hits are counted in memory and sent to Redis at that interval, 20 ms or more. Between two sends each instance only knows its own hits, so together they can admit more than the limit. Pass `Sleep`, `Wake` and `Close` to [reclaim](reclaim.md#hooks).

Buffered is fast only for keys that come back before the next send. A key without hits since the last one reads Redis again.

## Response headers

Both packages return a `Status` with what the headers need. Writing them is your job.

| Field | Meaning |
| --- | --- |
| `Allowed` | Whether the request can go on |
| `Limit` | The limit, or the burst |
| `Remaining` | How many more fit now |
| `Period` | The window, or the time to fill an empty bucket |
| `Reset` | Token bucket: until it is full. Window counter: until the current fixed window ends, when part of the previous hits still count |
| `RetryAfter` | How long to wait after a refusal |
| `Delay` | Token bucket only: how long to hold a request that is allowed |
| `Estimated` | Window counter only: the count that was compared with the limit |

## When Redis is down

| | What you get |
| --- | --- |
| `tokenbucket.NewMemory` | It does not use Redis |
| `tokenbucket.NewRedis` | `Allow` returns the error. You decide |
| `windowcounter`, exact | `Take` and `Peek` return the error. You decide |
| `windowcounter`, buffered | No error. Each instance applies the limit to its own hits, and tries Redis again after one `sync_rate`. The hits not sent yet are kept |

> [!WARNING]
> Look at `err` before `status.Allowed`. With an error the status is empty, so `Allowed` is false, but nobody refused the request. A 429 would be wrong there.

With the buffered counter, `counter.Outage()` says when the outage started and its last error. Both are empty when the last call to Redis worked.

## Side by side

| | `tokenbucket.NewMemory` | `tokenbucket.NewRedis` | `windowcounter`, exact | `windowcounter`, buffered |
|---|---|---|---|---|
| Algorithm | Token bucket | Token bucket | Sliding window: `current + previous × (1 − elapsed/window)` | The same sliding window |
| Where the state is | In the process, up to 65,536 keys | One Redis hash per key | One Redis integer per key and window | The same, plus the hits not sent yet |
| Redis round trips per request | 0 | 1 | 1 | Usually 0 |
| Several instances | Each has its own: N instances admit up to N times the rate | Shared | Shared and exact | Shared after each send |
| Many keys | A new key at the maximum removes another one, which comes back with a full bucket | Nothing in the process | Nothing in the process | Memory per active key. They are sent in groups of 256 |

The first time a server sees a script, `NewRedis` and the exact counter need one more round trip.

How long each one takes is in [Benchmarks](benchmarks.md).

## Dragonfly

Start Dragonfly with `--num_shards=1`. By default it splits the keys in shards, and a script whose keys are in more than one is slow:

| | Default flags | `--num_shards=1` |
|---|---:|---:|
| Send 1,000 buffered keys | 68 to 78 ms | 1.7 to 1.8 ms |
| `tokenbucket.NewRedis`, 10,000 clients | 111 to 123 µs | 71 to 82 µs |
| Exact `Take`, 20 at a time on one key | 118 µs | 8 µs |

It keeps its I/O threads, but processes the data in one shard, like Redis, for every application that uses it. These were measured with 20 goroutines in one process, not under the load of many Traefik instances.

The alternative is `--lock_on_hashtags`, with every limiter key under one hashtag, such as `{rl}ip:1.2.3.4`. Sending takes the same time, but the flag changes the locking of every key with a hashtag in the server, and puts all the limiter calls behind one lock.

Redis Cluster is not supported: the window counter sends several keys in one script.

## Compared with Traefik

**Traefik Proxy, `RateLimit`** (open source, read at commit `903e8a9`). It is a token bucket with `average`, `period` and `burst`, in memory or in Redis. It computes the maximum delay from the rate, and answers 500 when Redis returns an error.

`tokenbucket` follows it. `NewRedis` runs a script derived from Traefik's, with two changes: it does not use `table.maxn`, which Dragonfly does not have, and a new key starts with a full bucket. `NewMemory` uses the same formulas in Go. The differences are yours to use: you choose the maximum delay, and what to do when Redis fails.

**Traefik Hub, `DistributedRateLimit`** (commercial; only its documentation was read, on 2026-11-21). It is documented as a token bucket in Redis, with `denyOnError` and `X-RateLimit-*` headers. The documentation does not say how instances synchronize or how many round trips a request needs, so there is no performance comparison here. This module does not reproduce its options.
