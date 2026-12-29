# Explore

## Concepts
- `lru/` (new): one map, one recency list, one mutex. Values are `any`, with an optional ttl per entry.
- `layeredcache/` (new): `[]byte` values, an `lru.Cache` in front of a SimpleRedis the caller owns.
- Call sites of either in this library: 0. Searched every non-test package.
- Reproduce: not applicable, new capability.

```
middleware -- Get --> local LRU -- hit --> value
                        `- miss --> Redis GET -- hit --> keep locally for LocalTTL --> value
middleware -- Set / Delete --> Redis, then local LRU
```

## Decisions
- Chosen: a small list with concrete pointers, as `tokenbucket/memory.go` does. `container/list` holds `any` values, a Yaegi risk.
- Chosen: the local layer has its own ttl, never above the Redis one.
- Chosen: the constructor requires every setting. The right values depend on what each middleware stores.
- Rejected: a third-party LRU. A generics-based one was tried and panics when Yaegi v0.16.1 loads it. One based on `interface{}` loads, has no ttl, and costs about the same as this one interpreted (2.7 against 3.1 microseconds per `Get`).
- Rejected: sharding, out of scope.
- Rejected: a read lock for `Get`. A `Get` moves the entry in the recency list, so it writes.
- Live contract: one new spec per package.

## Open questions
- Q: How long may the local layer serve a value that changed in Redis?
  Rank: additive asked — new package; Desired 2
  Decision: resolved — accepted by the requester: up to `LocalTTL`, which the middleware chooses. Instances do not notify each other.
  By: explore
- Q: What happens while Redis is down?
  Rank: additive asked — new package; Desired 2
  Decision: resolved — chosen by the requester. The cache keeps working from the local layer, and a `backendbackoff` gate stops calls to Redis after repeated failures. `Get` returns not found plus the error for keys that are not local. `Set` keeps the value locally and returns the error.
  By: explore
- Q: Is one mutex enough?
  Rank: additive asked — new package; Desired 1
  Decision: resolved — yes. Compiled, a `Get` costs 20 ns on one core and 93 ns with 20 cores on the same cache. Interpreted, it costs 3 to 5 microseconds, most of it under the lock, so one interpreted `lru` serves roughly 200,000 to 300,000 `Get`s per second. A local hit of `layeredcache` costs 6 to 9 microseconds, so roughly 110,000 to 170,000.
  By: explore
