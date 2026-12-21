# Tasks

## 1. Pool

- [x] 1.1 Add `settled` to `turnWaiter`; set it under `inUseMu` in both grant and abandon before `close(ready)`.
- [x] 1.2 `abandon`: settle if not settled, without searching or shifting `turnWaiters`.
- [x] 1.3 `freeInUseTurn`: pop from the head, drop settled entries, grant the oldest live waiter, else free the turn, else count an over-free. Verify `go test -short -count=1 ./simpleredis/ -run 'TestTurn|TestOverFree|TestChaos'`.

## 2. Unit tests and benchmark

- [x] 2.1 `queuedTurnWaiters` counts live waiters; `turnQueueLen` is the raw length; `assertTurnsFullAndNoOverFrees` requires an empty raw queue at rest.
- [x] 2.2 `TestTurnAbandonSettlesWithoutTouchingQueue`, `TestTurnGiveBackSkipsAbandonedWaiters`, `TestTurnDeepQueueAbandonKeepsHandoff` (4000 give-ups, 1000 under `-race`).
- [x] 2.3 `BenchmarkTurnAbandon` at depth 64, 1024, 8192 reporting ns/abandon.

## 3. Load test

- [x] 3.1 `TestYaegiLoad_SaturatedPoolKeepsServing`: interpreted probe on two Ps, fake GET held 2ms, capacity measured with `PoolSize` closed-loop workers, then open loop at six times that for 3s with 250ms deadlines, in-order and 50 percent jitter. Assert goodput at least a quarter of capacity, slowest call at most deadline + 750ms, run at most 1.5s over its length, no other error, `OverFrees()` 0, `PoolSize` Gets succeed at rest.
- [x] 3.2 Prove the test discriminates: it fails on the previous `pool.go` (all three load assertions) and passes on the new one, ten runs in a row.

## 4. Docs and checks

- [x] 4.1 Spec delta and main spec for `std_go_simpleredis_tcp-session`; devdocs test list and the abandon note.
- [x] 4.2 `go test -count=1 ./...`, golangci-lint, `openspec validate`.
