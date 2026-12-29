# Design

## Decisions

- **One mutex, no shards.** A `Get` moves the entry in the recency list, so a read lock would not be correct.
- **A list with concrete pointers.** `container/list` holds `any` values, a Yaegi risk.
- **Expiry on read.** No goroutine, so there is nothing to close or to stop on a Traefik reload. Expired entries nobody reads leave through eviction.
- **Two ttls in the layered cache.** `LocalTTL` bounds how stale an instance can be; `RedisTTL` is the life of the value.
- **Redis first on `Set` and `Delete`, then local.** A `Get` that is reading Redis at that moment may hold the previous value. A counter of local writes tells it not to keep what it read.
- **One counter for every key.** A write to another key also makes a concurrent `Get` skip the local copy. That costs one more Redis read later, and saves a structure per key.
- **A failed `Set` still stores locally and returns the error.** The instance keeps working from its own copy while Redis is down.
- **Reuse `backendbackoff` for Redis.** One private gate per cache with one key. Without it every call to a hung Redis waits for the client timeout. A pause of a fixed length was the alternative; the gate adds growing waits and a single probe.
- **`ErrBackoff` wraps the last Redis error.** A caller can tell "not called" from "failed" and still see the cause.

## Risks

- Another instance can serve a changed or deleted value for up to `LocalTTL`.
- Two concurrent `Set`s of one key on one instance can reach Redis and the local layer in a different order. The local copy is then wrong for up to `LocalTTL`.
- Writes made during an outage are not replayed. An older value in Redis can come back when the local copy is gone.
- The cap counts entries, not bytes.
- Values are not copied. A caller that modifies a slice changes the cached value.
