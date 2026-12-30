[Documentation](README.md) › How it works

# How it works

This is a toolbox, not a middleware. You write the middleware: what to check, in which order and what to answer. The packages do the parts that are hard to get right inside Traefik.

![Animated diagram. A request goes through an address check, a cache, a rate limit and a backend health check before reaching the backend. Refused requests get 429 or 503.](../assets/diagrams/request.svg)

This is one possible middleware. Use one package or all of them.

## Which package for what

| You need to | Use |
| --- | --- |
| Keep connections, counters or caches when Traefik reloads | [`reclaim`](reclaim.md) |
| Talk to Redis, Dragonfly or Valkey | [`simpleredis`](simpleredis.md) |
| Cache something in this process | [`lru`](caching.md#in-memory-lru) |
| Cache something that all instances share | [`layeredcache`](caching.md#in-memory-and-redis-layeredcache) |
| Limit requests like Traefik's RateLimit | [`tokenbucket`](rate-limiting.md#token-bucket) |
| Count hits in the last minute or hour | [`windowcounter`](rate-limiting.md#window-counter) |
| Stop sending traffic to a backend that fails | [`backendbackoff`](backend-backoff.md) |
| Know if an address is in a list of ranges | [`iplookup`](ip-lookup.md) |
| Send a ban page or an error yourself | [`answerwriter`](answer-writer.md) |
| Test reloads without starting Traefik | [`traefikemulator`](testing.md) |

## What the packages leave to you

- **HTTP.** The limiters and the gate return a decision. Your middleware writes the 429 or the 503, and the headers. Only `answerwriter` touches the response.
- **Keys.** Nothing adds a prefix. If two features share a Redis, a table or a cache, put a prefix in the key.
- **What to do on an error.** When Redis fails you get the error, and you decide whether the request goes on. The two exceptions keep working without Redis on purpose: the [buffered window counter](rate-limiting.md#when-redis-is-down) and the local layer of [`layeredcache`](caching.md#when-redis-is-down).
- **Who closes what.** The counter, the limiter and the cache use a Redis client you created. They never close it.

## Why they share one module

They look unrelated, but they are one stack. The window counter, the Redis token bucket and the layered cache are built on `simpleredis`. The layered cache uses `lru` and `backendbackoff`. And `reclaim` is how any of them survives a reload.

They also share one constraint. Traefik does not compile a plugin: it [interprets it with Yaegi](yaegi.md), and the usual Go libraries for these jobs, starting with the official Redis client, need permission to use unsafe code there. These packages are tested interpreted and compiled.
