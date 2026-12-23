# Delivery

## Motivation
With `sync_rate` 0, every `windowcounter` Take and every Peek waited for Redis twice to make one decision. Take sent an `EVALSHA` that counted the hit and then a `GET` for the previous window. Peek sent two `GET`s. Both keys are known up front, so the second wait bought nothing.

It costs a full round trip per request, and it grows with the distance to Redis. It also means two waits for a pooled connection under one request deadline, which #132 names as a cause of failed calls on a saturated pool.

Priority: P2 — every exact-mode request pays an avoidable Redis round trip; it is slow, not wrong

## Implementation
The Take script now receives both window keys and returns both counts: `{INCR, GET previous}`. Peek sends one `MGET`. Both replies have the same two slots, so one function (`statusFromWindowSlots`) turns either into the `Status`. A missing window arrives as a nil slot and counts as zero.

Keys, values, TTL, the sliding formula, and buffered mode are unchanged, so old and new instances can share the same Redis.

`BenchmarkPeek` and its Yaegi twin are new. The benchmarks' round-trip counter had to change: `INFO commandstats` also counts the `GET` a script runs inside the engine, so it now subtracts those.

## What this changes
**Operators.** Dragonfly needs `--num_shards=1`: with default flags exact Take is slower than before (see the table). A Redis ACL that lists commands must allow `MGET`.
**Admin users.** None.
**Developers.** Exact Peek counts a window key that is not a string as zero instead of returning `WRONGTYPE`; Take still returns the error. No API change.
**End users.** None.
