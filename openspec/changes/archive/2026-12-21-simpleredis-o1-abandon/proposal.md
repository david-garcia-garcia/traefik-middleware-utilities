## Why

A stress test of the crowdsec-bouncer-traefik-plugin rate limiter (two Traefik replicas sharing one Dragonfly, plugin interpreted by Yaegi) found that the SimpleRedis pool collapses under load. Past a load threshold the same run flips between serving almost everything and serving 1 to 4 percent, with failures returned seconds past their 250ms budget while Dragonfly sits at 1 percent CPU.

A goroutine dump taken during the collapse showed about 5000 goroutines blocked on `inUseMu`: `time.AfterFunc` and `context.AfterFunc` abandon callbacks, and borrows. Each waiter that gives up runs `abandon`, which searched `turnWaiters` for itself and shifted the tail, all under `inUseMu`, and it runs twice per waiter (pool timer and request context). Interpreted, that search is slow enough that give-backs queue behind the abandons, more waiters run out of time, and the queue they search grows: a metastable lock convoy. The give-back also shifted the whole queue with `copy` on every grant.

## What Changes

- `turnWaiter` gets a `settled` flag, set under `inUseMu` by whichever of grant and abandon closes `ready`.
- `abandon` only settles its waiter: no search, no shift. Its entry stays on `turnWaiters`.
- `freeInUseTurn` pops entries from the head, dropping settled ones, and grants the oldest waiter still waiting; with none it frees the turn. Each entry is popped once, so a give-back is O(1) amortized.
- FIFO order, the no-overtake rule, the pool-wait error, and the grant/abandon race guarantees are unchanged. At rest the queue is empty.

Out of scope: bounding the queue (shedding borrows early once it is deep), and deadline-aware hand-off. A load test found that when callers' deadlines are shorter than `PoolTimeout`, or a caller runs two commands under one deadline, the FIFO hands turns to waiters about to expire and goodput falls with either implementation. That is a separate limit of the FIFO, measured here and left for its own change.

## Capabilities

### Modified Capabilities

- `std_go_simpleredis_tcp-session`: MODIFIED "Full pool wait returns redis:unreachable": a give-up marks and does not search; a give-back skips given-up entries; the queue is empty at rest. Added scenarios: give-back skips waiters that gave up, thousands of give-ups keep the hand-off, a give-up costs the same at any queue depth, a saturated interpreted pool stays whole.

## Impact

- `simpleredis/pool.go` (`turnWaiter`, `freeInUseTurn`, `borrowSocket` abandon), `simpleredis/simpleredis.go` (field comments).
- Tests: `zzz_pool_test.go` (queue helpers count live waiters; at rest the raw queue must be empty), new `zzz_pool_abandon_test.go` (unit and `BenchmarkTurnAbandon`), new `zzz_yaegi_pool_abandon_cost_test.go` (interpreted give-up cost ratio, the CI guard), new `zzz_yaegi_pool_load_test.go` (Yaegi load test, skipped under `-short` and `-race`; pool integrity always, collapse bounds under `SIMPLEREDIS_LOAD_STRICT=1`).
- `knowledge/devdocs/std_go_simpleredis.md`.
- No API change.
