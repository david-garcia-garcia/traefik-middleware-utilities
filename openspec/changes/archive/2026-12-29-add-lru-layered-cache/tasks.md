# Tasks

## 1. Packages

- [x] 1.1 Add `lru/cache.go`.
- [x] 1.2 Add `layeredcache/cache.go`.
- [x] 1.3 Add `layeredcache/backoff.go`: stop calls to a failing Redis, probe it, and report the outage.

## 2. Tests

- [x] 2.1 LRU: recency order, eviction, ttl, delete, purge, concurrent use; compiled and under Yaegi.
- [x] 2.2 Layered cache: both layers, both ttls, a Redis outage, a write during a `Get`; compiled and under Yaegi.

- [x] 2.3 Load: random operations against a reference LRU, structure checks, stale reads, several instances, an outage under load.
- [x] 2.4 Live Redis, Dragonfly and Valkey in the Go E2E jobs, compiled and under Yaegi.
- [x] 2.5 Backoff: no calls to Redis while it lasts, probes, recovery, and a stopped and a hung engine under load; compiled and under Yaegi.

## 3. Docs

- [x] 3.1 `README.md` and the two usage docs in `knowledge/devdocs/`.

## 4. Local gate

- [x] 4.1 `go vet`, `go test -short -count=1 ./...`, and `golangci-lint run ./...`.
