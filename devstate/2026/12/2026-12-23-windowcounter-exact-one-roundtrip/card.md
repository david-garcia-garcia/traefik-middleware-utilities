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

## Merge readiness
Ready for review. 0 items remain.

Priority: P2 — every exact-mode request pays an avoidable Redis round trip; it is slow, not wrong
Reviewed head: b750b76e
Owner decision: Required. See Explore Decisions.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51278921333 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-23-windowcounter-exact-one-roundtrip pushed | `git` |
| OpenSpec | windowcounter-exact-one-roundtrip | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/135 | pr-host |
| CI | build 51278921333 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51278921333 | https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51278921333 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [std_go_windowcounter_sync-flush](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/openspec/changes/archive/2026-12-23-windowcounter-exact-one-roundtrip/proposal.md) — modified

Completed:
- [std_go_windowcounter_sync-flush](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/openspec/specs/std_go_windowcounter_sync-flush/spec.md) — modified


## Deviations from the ask
None.

## Follow-up issues
None.

## How this fits together
Ticket 2026-12-23-windowcounter-exact-one-roundtrip on branch 2026-12-23-windowcounter-exact-one-roundtrip targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/135; CI build 51278921333 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51278921333.

## Explore Decisions
| Question | Rank | Decision | By |
| --- | --- | --- | --- |
| Should exact Take ship although it is slower on Dragonfly with default flags? | additive asked — Desired asks for one round trip and for the measurement; no contract moves | assumed — yes. Redis, Valkey, and Dragonfly with `--num_shards=1` (the setup the README already asks for) take about half the time. The regression is measured and documented. Alternative: ship only Peek, which is faster on every setup. | implement |


## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_standards.md) — 0 total, 0 pending, 0 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_nitpicks.md) — 0 total, 0 pending, 0 completed
[Spec](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_spec.md) — 0 total, 0 pending, 0 completed
[Scope](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_performance.md) — 1 total, 0 pending, 0 completed, 1 skipped
[Dead](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-23-windowcounter-exact-one-roundtrip/devstate/2026/12/2026-12-23-windowcounter-exact-one-roundtrip/codereview_coverage.md) — 0 total, 0 pending, 0 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 0 added / 2 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | b750b76e6d5211eec257a408eefc46281a50da33 | Card must match the branch you measured |

### Stored data model
None.
