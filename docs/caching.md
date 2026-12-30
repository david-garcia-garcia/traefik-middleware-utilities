[Documentation](README.md) › Caching

# Caching

Two caches: one that lives in the process, and one that puts it in front of Redis so that every Traefik instance shares the values.

| | `lru` | `layeredcache` |
| --- | --- | --- |
| Shared between instances | No | Yes |
| Needs Redis | No | Yes, and keeps working for a while without it |
| Values | Anything (`any`) | `[]byte` |
| Expiry | Per entry, optional | One for memory and one for Redis |

## In memory: lru

A fixed number of entries. When it is full, a new key removes the one that was used least recently.

```go
cache, err := lru.New(10000)
if err != nil {
	return err
}
cache.Set("ip:"+ip, verdict, time.Minute) // 0 never expires
if stored, found := cache.Get("ip:" + ip); found {
	verdict = stored.(*Verdict)
}
```

- The limit counts entries, not bytes.
- Reading an entry does not extend its life.
- `Len` can include entries that have expired and nobody has read since.
- There is nothing to close.

## In memory and Redis: layeredcache

`Get` reads the local memory first, then Redis, and keeps what Redis returned.

![Animated diagram. The middleware asks the local layer, then Redis. A second Traefik instance finds in Redis what the first one stored.](../assets/diagrams/layered-cache.svg)

```go
cache, err := layeredcache.New(layeredcache.Config{
	Redis:           client, // from simpleredis.New
	LocalMaxEntries: 10000,
	LocalTTL:        10 * time.Second,
	RedisTTL:        time.Hour,
})
if err != nil {
	return err
}

value, found, err := cache.Get(ctx, "verdict:"+ip)
if !found {
	// Not cached, or err says why Redis could not answer. Either way, compute it.
	value = compute()
	err = cache.Set(ctx, "verdict:"+ip, value) // kept in memory even when Redis fails
}
```

| Setting | What it does |
| --- | --- |
| `Redis` | The client. The cache does not close it |
| `LocalMaxEntries` | Entries kept in memory |
| `LocalTTL` | How long an entry is served from memory without asking Redis. It cannot be longer than `RedisTTL` |
| `RedisTTL` | How long it is kept in Redis |
| `Backoff` | Optional. When to stop calling a Redis that fails: the settings of [`backendbackoff`](backend-backoff.md#settings) |

### Choose LocalTTL

`LocalTTL` is how old a value can be. Instances do not tell each other about changes: after a `Set` or a `Delete` in one, another can serve its own copy for up to `LocalTTL`.

### When Redis is down

- `Get` serves what is in memory. For other keys, `found` is false and `err` says why.
- `Set` keeps the value in memory and also returns the error.
- After repeated failures, 5 by default, the cache stops calling Redis and returns `layeredcache.ErrBackoff` at once. It tries one call at a time until Redis answers.
- `cache.Outage()` says when the failure started and its last error. Use it for logs and metrics.

> [!NOTE]
> What you set or delete during the outage is not sent to Redis later. An older value in Redis can come back when the local copy is gone.

### Good to know

- Misses are not cached, and several requests for the same missing key each read Redis.
- Values are not copied. Do not modify a slice after `Set`, or one that `Get` returned.

## After a reload

Keep either cache in a [reclaim table](reclaim.md) and its memory survives a Traefik reload. Neither needs hooks.
