# Tasks

## 1. Packages

- [x] 1.1 Add `lru/cache.go`.
- [x] 1.2 Add `layeredcache/cache.go`.

## 2. Tests

- [x] 2.1 LRU: recency order, eviction, ttl, delete, purge, concurrent use; compiled and under Yaegi.
- [x] 2.2 Layered cache: both layers, both ttls, a Redis outage, a write during a `Get`; compiled and under Yaegi.

## 3. Docs

- [x] 3.1 `README.md` and the two usage docs in `knowledge/devdocs/`.

## 4. Local gate

- [x] 4.1 `go vet`, `go test -short -count=1 ./...`, and `golangci-lint run ./...`.
