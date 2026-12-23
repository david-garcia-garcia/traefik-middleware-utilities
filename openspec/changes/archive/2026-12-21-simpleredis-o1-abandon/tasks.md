# Tasks

## 1. Pool

- [x] 1.1 Add `settled` to `turnWaiter`; set it under `inUseMu` in both grant and abandon before `close(ready)`.
- [x] 1.2 `abandon`: settle if not settled, without searching or shifting `turnWaiters`.
- [x] 1.3 `freeInUseTurn`: pop from the head, drop settled entries, grant the oldest live waiter, else free the turn, else count an over-free. Verify `go test -short -count=1 ./simpleredis/ -run 'TestTurn|TestOverFree|TestChaos'`.

## 2. Unit tests and benchmark

- [x] 2.1 `queuedTurnWaiters` counts live waiters; `turnQueueLen` is the raw length; `assertTurnsFullAndNoOverFrees` requires an empty raw queue at rest.
- [x] 2.2 `TestTurnAbandonSettlesWithoutTouchingQueue`, `TestTurnGiveBackSkipsAbandonedWaiters`, `TestTurnDeepQueueAbandonKeepsHandoff` (4000 give-ups, 1000 under `-race`).
- [x] 2.3 `BenchmarkTurnAbandon` at depth 64, 1024, 8192 reporting ns/abandon.

## 3. Interpreted cost guard and load test

- [x] 3.1 `TestYaegi_PoolAbandonCostIsFlatWithQueueDepth`: interpreted, hold the only turn, queue 64 or 4096 borrows that stay, then 1024 that give up on cancel; best of three mean cost per give-up. Fail when the deep cost is over 4 times the shallow one and over 20µs (a coarse clock can read the shallow run as 0). Runs in `-short`, skipped under `-race`. Previous code: ratio 9.7 to 18.5, 72 to 79µs deep; new code: ratio 0.96 to 1.15, Linux at 4 and 1.5 CPUs and Windows.
- [x] 3.2 `TestYaegiLoad_SaturatedPoolKeepsServing`: interpreted probe on two Ps, fake GET held 2ms, capacity measured with `PoolSize` closed-loop workers, then open loop at six times that for 3s with 250ms deadlines, in order and with 50 percent jitter. Always assert only pool-wait or deadline errors, `OverFrees()` 0, `PoolSize` Gets succeed at rest. With `SIMPLEREDIS_LOAD_STRICT=1`, also goodput at least a quarter of capacity, slowest call at most deadline + 750ms, run at most 1.5s over its length.
- [x] 3.3 Prove the strict bounds discriminate on a desktop CPU: fail on the previous `pool.go` (all three), pass on the new one ten runs in a row. They were first enforced in CI and failed there on Go 1.21 runners, reproduced in Docker at 1.5 CPUs: the load saturates the CPU and any implementation degrades. Hence the CI split: cost ratio as the guard, load test for integrity, strict bounds opt-in.

## 4. Docs and checks

- [x] 4.1 Spec delta and main spec for `std_go_simpleredis_tcp-session`; devdocs test list and the abandon note.
- [x] 4.2 `go test -count=1 ./...`, golangci-lint, `openspec validate`.
