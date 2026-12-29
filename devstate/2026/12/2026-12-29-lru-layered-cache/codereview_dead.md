# Dead

1. [hard] Leftover production path — `layeredcache/cache.go:87` — `Get` fell through to Redis when the local value was not `[]byte`, which cannot happen: only this package stores there
   Fix: Remove the branch
   Status: done
   Argument: A local hit always returns.
