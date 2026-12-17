## Why

Callers need an atomic “set if missing” with TTL (a lease) on `simpleredis.SimpleRedis`. Today they only have `Set`, which overwrites, so GET-then-SET races. Upstream SimpleRedis added `SetNX` (`SET … NX EX`); this client already has `Incr`/`IncrBy` and still lacks that verb.

## What Changes

- Add public `SetNX(ctx, name, data, duration) (bool, error)` next to `Set`: one RESP array `SET name data NX EX duration` through existing `exec` (pool, `CommandTimeout`, current retry policy).
- Map `+OK` → `(true, nil)`; null bulk `$-1` → `(false, nil)` (not `redis:miss`); Redis `-` errors → `(false, err)` as `Set` does; any other reply shape → `(false, redis:issue?)`.
- Document on `SetNX` that a lost reply plus retry can return `false` for a key this call set; certainty is `MaxRetries` `-1`. Do not change `exec` retry for other verbs.
- Extend the in-process fake `SET` to honor `NX`. Prove with fake unit tests, Yaegi (`TestYaegi_SetNX` plus `LiveVerbs`), live e2e (N concurrent SetNX on one fresh key; TTL via `assertLiveTTLPositive`), and a zero-value row.
- Name SetNX on the package comment, `Close` GoDoc, and the README SimpleRedis section (SET NX only).

Out of scope: Incr/IncrBy, MGet, retry-policy changes for other commands, AUTH mapping, public `PTTL`/`TTL`, probe HTTP `/setnx` and Pester, completing README with INCRBY/EXPIREAT/MSetEXAt, changing `Get` miss mapping.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `std_go_simpleredis_resp-commands`: ADDED SetNX (signature, `SET … NX EX` wire, plus-OK / null-bulk-not-miss, error, other-shape `redis:issue?`, retry GoDoc). MODIFIED public-verb context list and Interpreter tests (SetNX true-then-false). Probe path list unchanged (no `/setnx`).
- `std_go_simpleredis_live-e2e`: MODIFIED compiled live verbs (N concurrent SetNX, exactly one true, TTL via existing Eval helper) and Yaegi `LiveVerbs` to include SetNX.

## Impact

- `simpleredis/commands.go` (new method), `simpleredis/simpleredis.go` (package comment, `Close` GoDoc), `simpleredis/zzz_fake_redis_test.go` (`SET` NX).
- Tests: `zzz_commands_test.go`, `zzz_yaegi_test.go`, `zzz_commands_e2e_test.go`, `zzz_not_from_new_test.go`. No new production files; new test files would use `zzz_` if any.
- `README.md` SimpleRedis section: add SET NX only.
- Spec deltas under this change; `knowledge/devdocs/std_go_simpleredis.md` Language waits for devdocsimpact (method does not exist yet).
- `e2e/simpleredisprobe`, `tokenbucket/`, `windowcounter/` unchanged.
