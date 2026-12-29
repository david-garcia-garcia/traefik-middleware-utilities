# Test coverage

1. [judgement] Live engine — `layeredcache/zzz_cache_test.go:1` — the permanent tests use a fake Redis that records expiries and does not apply them
   Fix: Add a live test per engine and its CI variables
   Status: done
   Argument: `zzz_cache_e2e_test.go` runs expiry and load on each engine, compiled and under Yaegi, in the three Go E2E jobs.

2. [hard] Concurrent use — `layeredcache/zzz_cache_test.go:1` — nothing proved the cache under load, and the LRU test only checked the cap
   Fix: Add load tests that check every answer and the LRU structure
   Status: done
   Argument: `zzz_load_test.go` in both packages. Six injected faults, such as a missing lock or a stale fill, each make tests fail.
