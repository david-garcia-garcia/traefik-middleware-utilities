# LRU cache and layered cache shared by several middlewares

Origin of the ask: owner, chat 2026-12-29.

Several middlewares need the same new components.

## Desired
1. An LRU cache, simple: no sharding and no other complexity.
2. A layered cache: the first layer is an LRU, the second is Redis. The size of the LRU, the Redis expiry and the like are configurable.
