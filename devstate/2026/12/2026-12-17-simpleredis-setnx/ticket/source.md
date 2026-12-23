# simpleredis: add SetNX

issueHost: local
issueRef: none
Requirement type: FEATURE (new public method on simpleredis.SimpleRedis).

## Upstream

maxlerebourg/simpleredis#8 (https://github.com/maxlerebourg/simpleredis/pull/8), commit ef1423288d4c8dab0545a981ae57c97d15118faa "add SetNX and Incr". This client already has Incr/IncrBy; it lacks SetNX. Upstream uses it for an atomic lease (replacing a GET-then-SET race).

## Design (binding)

- Signature: `func (sr *SimpleRedis) SetNX(ctx context.Context, name string, data []byte, duration int64) (bool, error)`, next to `Set` in `simpleredis/commands.go`.
- Wire: `SET <name> <data> NX EX <duration>` as one RESP array, through `sr.exec` like every other command (pool, CommandTimeout budget, existing retry policy, existing RESP reader).
- Reply: `+OK` → `(true, nil)`. Null bulk `$-1` (key already exists) → `(false, nil)`; it is NOT `redis:miss`. A Redis error reply → `(false, err)` with the reply text, exactly as `Set` returns it. Any other reply shape (wrong length, unexpected payload) → `(false, redis:issue?)`.
- `duration <= 0` is not validated client side: Redis's own `ERR invalid expire time` reply is returned, same as `Set`.
- Retry: SetNX follows the existing exec retry policy, the same as INCR/INCRBY/EVAL. The GoDoc on SetNX MUST state the consequence: when the first SET NX was applied but its reply was lost and the command is sent again, the retry sees the key and returns `false` for a key this call set. A caller that needs certainty sets MaxRetries to -1.
- Update the command list in the package comment (`simpleredis/simpleredis.go` line 1), the `Close` GoDoc command list, and the simpleredis section of README.md.

## Tests

- Fake-server unit tests (existing fake in `simpleredis/zzz_fake_redis_test.go`; extend its command handling for SET with NX if needed): missing key → true and key stored with the TTL argv `SET k v NX EX 60`; existing key → false and value unchanged; error reply returned verbatim; non-OK status payload → redis:issue?; one pooled connection reused across calls.
- Yaegi: one SetNX case in the existing Yaegi harness (`zzz_yaegi_test.go`) proving true then false interpreted.
- Live E2E (existing gating and `runForEachLiveEngine`, Redis, Dragonfly and Valkey): N concurrent SetNX on one fresh key produce exactly one true; TTL is set (PTTL > 0).
- New test files use the `zzz_` prefix like every other test file in the package.

## Out of scope

Incr (already exists), MGet, any change to the retry policy of other commands, Redis AUTH error mapping (separate PR).
