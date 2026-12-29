## Motivation
Several middlewares keep results that are expensive to compute or to ask for, such as a decision about a client address. They need a cache that does not grow without limit and, when several Traefik instances run, one they can share.

This library had neither. A plain map grows with every new client. Redis alone is shared, but costs a round trip on every request and stops answering when Redis is down. Each middleware had to write its own solution, and the details that are easy to get wrong are the same in all of them.

Priority: P3 — internal building blocks; no current user or operator harm

## Implementation
**`lru`** keeps a fixed number of entries and evicts the least recently used one. Each entry can have a ttl. It is one map, one list and one mutex: no sharding and no goroutine.

**`layeredcache`** puts that LRU in front of Redis. `Get` looks locally, then in Redis, and keeps what it found. `Set` and `Delete` change both. The local size, the local ttl and the Redis ttl are required settings.

Behavior to know when reviewing:
- **Stale values.** Instances do not notify each other. A change made by one can go unnoticed in another for up to `LocalTTL`.
- **Redis down.** The cache keeps working from the local layer. `Get` serves local values and returns not found plus an error for the rest. `Set` keeps the value locally and also returns the error.
- **Backoff.** After repeated failures (5 by default) the cache stops calling Redis and answers at once with `ErrBackoff`. One call at a time probes Redis, after 1 second at first and up to 10. This uses the existing `backendbackoff` package. Without it, every `Get` that is not local waits 900 ms for a hung Redis.
- **What is not a failure.** Canceled requests and error replies such as `OOM` do not start a backoff. Neither does a value above the client's 64 MiB limit, which would otherwise let one key cut off the rest.
- **Detecting an outage.** `Outage()` returns when the current failure started and its last error.
- **After an outage.** What was set or deleted during it is not sent to Redis later. An older value in Redis can come back once the local copy is gone.
- **A write during a read.** If a `Set` or `Delete` completes while a `Get` is reading Redis, that `Get` does not put the old value back in the local layer. The test for this fails without the check.
- **Not included.** Misses are not cached, and concurrent `Get`s of one missing key each read Redis.

Time per `layeredcache` `Get`, as total time divided by calls. The range covers Redis 7, Dragonfly 1.40.2 and Valkey 9.0.1 in local containers:

| | Compiled | Yaegi |
| --- | --- | --- |
| Local hit, 1 goroutine | 19 to 22 ns | 7 to 9 microseconds |
| Local hit, 16 goroutines | 56 to 72 ns | 9 to 10 microseconds |
| Redis hit, 1 goroutine | 277 to 324 microseconds | 472 to 560 microseconds |
| Redis hit, 16 goroutines | 28 to 32 microseconds | 55 to 58 microseconds |

Under Yaegi the lock is held for most of a local hit, so more goroutines do not raise the total much: one cache serves roughly 100,000 to 145,000 local hits per second.

Third-party LRUs were tried as an alternative. The generics-based one makes Yaegi v0.16.1 panic when it loads. An older one loads, but has no ttl and is not meaningfully faster.

What the load tests check:
- **LRU against a reference.** 80,000 random operations give the same answers and the same eviction order as a simple, slow implementation.
- **LRU structure.** 32 goroutines read, write, delete and purge while another one checks the list and the map.
- **No stale reads.** Writers and readers share keys that keep expiring and being evicted. No `Get` may return something older than the last write that finished before it started.
- **Several instances.** Three instances write the same keys. When they stop and `LocalTTL` passes, all of them answer what Redis holds.
- **Outage.** Redis goes down and up three times under load. Local keys are always served, and errors only appear while it is down or until the next probe.
- **Stopped and hung Redis.** A proxy cuts or freezes the connection. 14,400 calls from 16 goroutines then return in about 5 ms in total, values set meanwhile are found, and Redis is used again after it recovers.

Expiry, stale reads, several instances and the stopped and hung cases also run on live Redis, Dragonfly and Valkey in the Go E2E jobs. The stale-read load also runs under Yaegi there. The three-outage test uses a fake Redis.

The interpreted load tests are skipped under the race detector: it reports a race inside Yaegi itself, as it already does for SimpleRedis. The compiled ones run under it. Neither package was run inside Traefik.

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** New packages `lru` and `layeredcache`. Do not modify a slice after `Set` or one returned by `Get`: values are not copied.
**End users.** None.

## Merge readiness
Ready for review. 0 items remain.

Priority: P3 — internal building blocks; no current user or operator harm
Reviewed head: b836a06a
Owner decision: Required. See Explore Decisions.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/52489546519 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-29-lru-layered-cache pushed | `git` |
| OpenSpec | add-lru-layered-cache | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/139 | pr-host |
| CI | build 52489546519 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/52489546519 | https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/52489546519 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [std_go_layeredcache_two-layers](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/openspec/changes/archive/2026-12-29-add-lru-layered-cache/proposal.md) — added
- [std_go_lru_bounded-entries](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/openspec/changes/archive/2026-12-29-add-lru-layered-cache/proposal.md) — added

Completed:
- [std_go_layeredcache_two-layers](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/openspec/specs/std_go_layeredcache_two-layers/spec.md) — added
- [std_go_lru_bounded-entries](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/openspec/specs/std_go_lru_bounded-entries/spec.md) — added


## Deviations from the ask
None.

## Follow-up issues
None.

## How this fits together
Ticket 2026-12-29-lru-layered-cache on branch 2026-12-29-lru-layered-cache targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/139; CI build 52489546519 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/52489546519.

## Explore Decisions
| Question | Rank | Decision | By |
| --- | --- | --- | --- |
| How long may the local layer serve a value that changed in Redis? | additive asked — new package; Desired 2 | assumed — up to `LocalTTL`, which the middleware chooses. Instances do not notify each other. | explore |


## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_standards.md) — 0 total, 0 pending, 0 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_nitpicks.md) — 0 total, 0 pending, 0 completed
[Spec](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_spec.md) — 0 total, 0 pending, 0 completed
[Scope](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_performance.md) — 1 total, 0 pending, 0 completed, 1 skipped
[Dead](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_dead.md) — 1 total, 0 pending, 1 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-29-lru-layered-cache/devstate/2026/12/2026-12-29-lru-layered-cache/codereview_coverage.md) — 3 total, 0 pending, 3 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 4 added / 0 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | b836a06aa9de485cadc3e393952a5c899547d939 | Card must match the branch you measured |

### Stored data model
- **New store** — Redis, one string key per `layeredcache` entry. The caller names the key and chooses the bytes. It expires after `RedisTTL`. No migration: keys are created on the first `Set`.
