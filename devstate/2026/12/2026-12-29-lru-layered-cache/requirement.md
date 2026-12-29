# Requirement
IssueKey: 2026-12-29-lru-layered-cache

## Problem
Several middlewares need a bounded in-process cache, and a cache that several Traefik instances share without a Redis round trip on every request. This library has neither, so each middleware writes its own.

## Current (code)
- A general LRU cache: not found
- A cache with a local layer in front of Redis: not found
- A bounded, expiry-ordered list private to the in-memory limiter — `tokenbucket/memory.go`
- Redis GET, SET with expiry, DEL — `simpleredis/commands.go`
- Yaegi proof pattern (package sources copied into a GOPATH, stdlib symbols only) — `windowcounter/zzz_limiter_yaegi_test.go`

## Desired
1. An LRU cache with a fixed number of entries. No sharding.
2. A layered cache: LRU first, Redis second, with configurable LRU size and Redis expiry.

## Affected
- New packages `lru/` and `layeredcache/`, `README.md`, `knowledge/devdocs/`, new specs.

## Out of scope
- Sharding.
- Moving `tokenbucket` or `backendbackoff` onto the new LRU.
- Invalidation messages between instances.
- Caching misses, and joining concurrent reads of one missing key.

## Unknowns
- How long the local layer may serve a value that changed in Redis.
- What `Get` and `Set` do while Redis is down.
- Whether one mutex is enough.

## Tensions
- none
