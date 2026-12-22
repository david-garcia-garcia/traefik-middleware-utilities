## Why

The previous window's weight used the elapsed time rounded down to whole seconds. During each second the estimate counted up to one second too much of the previous window, so the highest steady rate never denied was `limit/(window+1s)`: 50% of the configured limit for a 1s window, 67% for 2s, 75% for 3s, 98% for 60s. Above it, denied hits still count, so even fewer are admitted. Found in crowdsec-bouncer-traefik-plugin: static files at 25/s under a 90 per 3s limit got 15/s, with exact counts in Dragonfly.

## What Changes

- The weight uses the elapsed time with the clock's fraction of a second.
- Window keys, TTL, whole-second window lengths, and the whole-second `RetryAfter` keep their behavior.
- No API change. Callers admit more than before for the same limit, up to the configured one.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `std_go_windowcounter_sliding-take`: the elapsed time in the weight is not rounded to whole seconds.

## Impact

- `windowcounter/limiter.go` (`slidingAt`, `weightAt`), `windowcounter/status.go` (`admitsNextTake`).
- Tests: `windowcounter/zzz_repro_subsecond_weight_test.go`, `windowcounter/zzz_status_test.go`, `windowcounter/zzz_limiter_yaegi_test.go`, `windowcounter/zzz_limiter_yaegi_e2e_test.go`.
- Docs: `knowledge/devdocs/std_go_windowcounter.md`.
