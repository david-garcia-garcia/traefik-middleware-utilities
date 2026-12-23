## Context

See proposal.md and `devstate/explore.md` options: dirty set, grouping by `windowStart`, grouping by `expireAt`, a `tokenbucket`-style recency list, a cap. A recency list does not order heterogeneous `expireAt` (one Limiter mixes window sizes, and `expireAt` only grows on bump). Grouping by `windowStart` breaks with mixed window sizes; grouping by `expireAt` does not. A cap bounds K but leaves the O(K) tick below it.

## Goals / Non-Goals

**Goals:**

- Idle tick cost independent of the number of live windows, compiled and Yaegi.
- Exactly the same flush outcomes and admission results.
- No pending delta can be lost; index consistency checkable in tests.

**Non-Goals:**

- A window cap or eviction policy.
- Changing batching (256 keys per EVAL), outage handling, or Redis scripts.

## Decisions

1. **Dirty index = map keyed by Redis window key.** `dirty map[string]*windowState`. In `takeBuffered`, before `localDelta++`, `if state.localDelta == 0 { l.dirty[key] = state }` (one map write only on the 0→1 transition, so hot keys pay nothing extra). `applyFlushOutcomeLocked`: after a successful apply, if `localDelta == 0 && flushDelta == 0`, `delete(l.dirty, key)`. A failed key keeps its delta and stays. Collect iterates `l.dirty` with the existing condition (`localDelta > 0 && flushDelta == 0`).

2. **Expiry list = window keys by `expireAt` second.** `expiry map[int64][]string`. `setExpireLocked(key, state, expireAt)` sets the field and appends the key; every insert and every raise of `expireAt` calls it. A raised window stays listed under its earlier second too, and the prune skips it there. Alternative: buckets that are maps of windows, with move and delete helpers — built first and replaced: under load it measured the same and needed more code and more memory per window.

3. **Prune visits due seconds only.** `pruneLocked` takes every second `<= now` off the list and drops its windows without a delta (same condition as before). A due window with a delta goes under second 0, so the next flush looks at it again. The number of distinct seconds is small because `expireAt = windowStart + 2*window` aligns to epoch boundaries.

4. **Flush outcomes look the window up in `dirty`.** That is where the flush took it from, and it leaves `dirty` only when its delta is 0.

5. **Tests.** `windowcounter/zzz_flush_dirty_index_test.go`: (a) a randomized mix of Takes, Peeks, failed flushes, and clock jumps keeps the indexes consistent, Redis ends with exactly the Takes made, and nothing stays in memory after expiry; (b) an idle flush at 200k windows costs less than 8 times one at 10k (a full walk is at least 20 times).

## Risks / Trade-offs

- [A write of `expireAt` that skips `setExpireLocked` leaves a window that is never dropped] → test (a) fails on it.
- [Extra memory: one listed key per window, plus one `dirty` entry while it has a delta] → the cap debt still applies.
- [Yaegi cost on the Take path] → one extra map write only on 0→1 transitions and on `expireAt` changes; measure warm Take compiled and Yaegi (existing benchmarks) and report.

## Migration Plan

Internal change. Rollback is revert.

## Open Questions

None.
