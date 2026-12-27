## Why

Two buffered-mode (`sync_rate` above 0) defects, found while checking open Traefik `rateLimit` issues against this library:

- A caller that cancels while its Take or Peek waits for a Redis GET is stored as a Redis outage. For one `sync_rate` every caller then skips Redis, and a key this instance has not read yet starts from zero: a key far over its limit is admitted. `Outage()` reports a Redis failure that did not happen. Same class as traefik/traefik#14173 and traefik/traefik#13879.
- While Redis is down, windows with an unsent delta are never dropped, even after they expire. With 100 clients and a 1s window, 60 seconds of outage left 6,000 windows in memory, 5,900 of them expired. Compare traefik/traefik#13704.

## What Changes

- A buffered Take or Peek canceled by its caller during a GET returns the caller's context error, counts no hit, seeds nothing, and stores no outage. A caller deadline is still an outage.
- Each flush drops expired windows, with their delta when that key's flush failed. A window whose EVAL is in flight stays until it returns.

The public API, Redis keys, values, TTL, scripts, and exact mode do not change.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `std_go_windowcounter_sync-flush`: caller cancel during a buffered GET; expired windows during an outage.

## Impact

- `windowcounter/limiter.go` and its tests.
- `README.md`, `knowledge/devdocs/std_go_windowcounter.md`.
- Buffered Take and Peek can return `context.Canceled` after they started, not only when the context was already canceled.
- Hits of a window that expired during an outage never reach Redis. No estimate reads them.
