# Test coverage

1. [judgement] Live engine — `layeredcache/zzz_cache_test.go:1` — the permanent tests use a fake Redis that records expiries and does not apply them
   Fix: Add a live test per engine and its CI variables
   Status: skipped
   Argument: The package sends only GET, SET with EX, and DEL, which the SimpleRedis live jobs already cover. A temporary test with both ttls passed on Redis 7, Valkey 9.0.1 and Dragonfly 1.40.2 and was not committed.
