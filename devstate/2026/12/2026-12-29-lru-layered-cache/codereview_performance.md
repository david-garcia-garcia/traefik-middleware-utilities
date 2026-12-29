# Performance

1. [judgement] Shared write counter — `layeredcache/cache.go:114` — a write to any key makes a concurrent `Get` skip the local copy, so constant writes send more `Get`s to Redis
   Fix: Count writes per key
   Status: skipped
   Argument: The cost is one more Redis read, only when a write completes during a `Get`. A counter per key needs its own bounded structure. Documented as a gotcha.
