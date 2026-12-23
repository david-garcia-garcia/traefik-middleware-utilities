# `Close` drops hits taken while a flush tick is in flight

IssueKey: 2026-11-22-windowcounter-flush-scan
Size: large
Action: note

## Why this follow-up
`Close` flushes and then waits for an in-flight tick. Its flush skips a window whose delta that tick is already sending, and the tick sends only the delta it copied. Hits taken on that window after the copy are never written to Redis. After `Sleep` the same hits stay in memory until the next flush.

## Why it was not taken
It predates this change and this change does not alter it: the same hold-the-EVAL test fails on `master`. The fix belongs in the stop sequence, which https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/125 is already changing.

## Risks
A config reload under traffic can undercount a few hits in the shared window. A load run saw 1 of 496,157.

## Context
Current: `windowcounter/limiter.go` `Sleep` / `Close` call `flushPending`, then `stopFlushAndWait`.
Proposed: flush once more after `stopFlushAndWait` returns.
