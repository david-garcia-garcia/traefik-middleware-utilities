# Tasks

## 1. Indexes

- [x] 1.1 Add `dirty` and `expiry` to `Limiter` (initialized in `New`) and the helper `setExpireLocked` (design.md Decision 2). Every `expireAt` write goes through it. Verify `grep -n "expireAt =" windowcounter/limiter.go` shows only the helper and `go build ./windowcounter/`.
- [x] 1.2 Maintain the dirty index in `takeBuffered` and `applyFlushOutcomeLocked`; rewrite collect and prune in `flushPendingLocked` per Decisions 1 and 3. Verify `go test -count=1 ./windowcounter/` passes all existing tests.

## 2. Tests and benchmarks

- [x] 2.1 Add `windowcounter/zzz_flush_dirty_index_test.go` with cases (a) and (b) of Decision 5. Case (b) must fail on a full walk.
- [x] 2.2 Load test against a real Redis, compiled and Yaegi, before and after; record it on the delivery card.

## 3. Local gate

- [x] 3.1 `go vet ./...` and `go test -short -count=1 ./...`; then `go test -count=1 ./windowcounter/` with the live engine env vars (TOKENBUCKET_LIVE_REDIS / TOKENBUCKET_LIVE_DRAGONFLY or the package's own) if available. Verify all exit 0.
