## Why

In exact mode (`sync_rate` 0) every Take and every Peek pays two Redis round trips for one decision. The second one only reads the previous window. Under a request deadline, that is also a second wait for a pooled connection.

## What Changes

- Exact Take reads the previous window inside the script that counts the hit: one `EVALSHA` instead of `EVALSHA` plus `GET`.
- Exact Peek reads both windows with one `MGET` instead of two `GET`s.
- New `BenchmarkPeek` and `BenchmarkYaegiPeek`. The round-trip counter of the benchmarks discounts the `GET` the script runs inside the engine.

Keys, values, TTL, the sliding formula, and the public API do not change. Buffered mode does not change.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `std_go_windowcounter_sync-flush`: exact Take is one EVAL over both window keys; exact Peek is one MGET.

## Impact

- `windowcounter/limiter.go`, its tests and benchmarks.
- `README.md`, `knowledge/devdocs/std_go_windowcounter.md`.
- A Redis ACL that lists commands must allow `MGET` for exact Peek.
