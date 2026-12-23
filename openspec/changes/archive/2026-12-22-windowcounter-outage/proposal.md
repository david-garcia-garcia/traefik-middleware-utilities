## Why

Buffered mode (`sync_rate` > 0) rides out a Redis outage: Take and Peek return a nil error and keep this instance's `limit`. The limiter stores the failure in the unexported `lastOutageErr`, so a caller cannot tell that Redis is down. Found in crowdsec-bouncer-traefik-plugin: its rate limit on the buffered sliding window logs nothing during a Redis outage, and cannot warn that the limit has become per replica. Copying the outage rules into the caller would tie it to internals of this package.

## What Changes

- `Limiter.Outage() (since time.Time, err error)`: when the first failed flush or GET of the current outage was stored (limiter clock), and the last error. Both are zero once a flush or GET succeeds, and always in exact mode.
- The limiter keeps `outageSince`, set by the first failure after a success and cleared with the stored error.
- Additive. Take, Peek, Allow, and the outage rules keep their behavior.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `std_go_windowcounter_sync-flush`: the stored buffered outage is readable through `Outage()`.

## Impact

- `windowcounter/limiter.go` (`outageSince`, `clearOutageLocked`, `Outage`).
- Tests: `windowcounter/zzz_outage_test.go`, `TestYaegi_BufferedOutage` in `zzz_limiter_yaegi_test.go`.
- Docs: `README.md`, `knowledge/devdocs/std_go_windowcounter.md`.
