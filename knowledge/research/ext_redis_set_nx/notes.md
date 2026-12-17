# Redis SET NX wire reply

Official Redis `SET key value NX [EX seconds]` reply (RESP2), how it differs from legacy `SETNX`, and that Dragonfly and Valkey accept the same `SET NX` command. Dragonfly matrix rows and Valkey SET docs are folded here; there is no separate `ext_dragonfly_set_nx/` or `ext_valkey_set_nx/`.

Pinned Redis source is `https://github.com/redis/redis` @ `335554f18caf7bbf6b0ac2b3548133d750f00a1b` (tag `7.2.16`), the 7.x line this product’s compose `redis:7-alpine` sits on (`ext_redis_proto_max-bulk-len`).

## Syntax

```
SET key value [NX | XX | IFEQ ifeq-value | IFNE ifne-value |
  IFDEQ ifdeq-digest | IFDNE ifdne-digest] [GET] [EX seconds |
  PX milliseconds | EXAT unix-time-seconds |
  PXAT unix-time-milliseconds | KEEPTTL]
```

`NX` (since 2.6.12): only set the key if it does not already exist. `EX seconds` (since 2.6.12): expire time in seconds, a **positive integer**. Condition flags (`NX` / `XX` / `IF*`) are mutually exclusive; expiration flags (`EX` / `PX` / `EXAT` / `PXAT` / `KEEPTTL`) are mutually exclusive. ([redis.io SET](https://redis.io/docs/latest/commands/set/), [.sources/set-command.md](.sources/set-command.md))

A client that needs “set if missing, with TTL” sends `SET key value NX EX seconds`. That argv is what upstream SimpleRedis `SetNX` emits. ([maxlerebourg/simpleredis@ef14232:simpleredis.go](https://github.com/maxlerebourg/simpleredis/blob/ef1423288d4c8dab0545a981ae57c97d15118faa/simpleredis.go) `SetNX`, [.sources/simpleredis-setnx.go.md](.sources/simpleredis-setnx.go.md))

## Reply without GET: OK or null bulk

When `GET` is not on the command, Redis documents:

| Outcome | RESP2 | Meaning |
|---------|-------|---------|
| Key was set | Simple string `OK` (`+OK\r\n`) | `NX` allowed the write (key was missing) |
| Key was not set | Null bulk string | The key exists and `NX` was specified |

([redis.io SET — Return information](https://redis.io/docs/latest/commands/set/#return-information), [.sources/set-command.md](.sources/set-command.md))

RESP2 encodes that null bulk as `$-1\r\n`. It is a complete reply, not a truncated payload and not integer `0`. ([redis.io protocol spec — Null bulk strings](https://redis.io/docs/latest/develop/reference/protocol-spec/#null-bulk-strings), `ext_redis_resp_bulk-string`, [.sources/protocol-spec-null-bulk.md](.sources/protocol-spec-null-bulk.md))

Redis 7.2.16 `setGenericCommand`: NX abort uses `shared.null[c->resp]` when `abort_reply` is NULL; the file comment states that default is `"$-1"`. Success uses `shared.ok` (`+OK`). ([redis/redis@335554f:src/t_string.c](https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/t_string.c) `setGenericCommand`, [.sources/t_string.c.md](.sources/t_string.c.md))

**Official vs source:** no conflict on this reply. Docs say null bulk / `OK`; 7.2.16 emits `$-1` / `+OK`.

The lock pattern on the same page is `SET resource-name anystring NX EX max-lock-time`: acquire if the reply is `OK`, retry if Nil. ([redis.io SET — Patterns](https://redis.io/docs/latest/commands/set/), [.sources/set-command.md](.sources/set-command.md))

## SETNX is the legacy integer form

`SETNX key value` is deprecated as of Redis 2.6.12; new code uses `SET` with `NX`. Return is an **integer**, not nil/`OK`:

| Reply | Meaning |
|-------|---------|
| `:1` | Key was set |
| `:0` | Key was not set |

([redis.io SETNX — Return information](https://redis.io/docs/latest/commands/setnx/#return-information), [.sources/setnx-command.md](.sources/setnx-command.md))

7.2.16 `setnxCommand` calls `setGenericCommand` with `ok_reply = shared.cone` and `abort_reply = shared.czero`. `setCommand` (the `SET NX` path) passes NULL/NULL, so it keeps `+OK` / `$-1`. Same existence check, different reply objects. ([redis/redis@335554f:src/t_string.c](https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/t_string.c) `setnxCommand` / `setCommand`, [.sources/t_string.c.md](.sources/t_string.c.md))

A client that sends `SET … NX` must not treat integer `0`/`1` as the miss/hit contract. A client that sends `SETNX` must not treat `$-1` as the abort.

## EX seconds <= 0 is an error, not a delete

Official SET text requires `EX` / `PX` / `EXAT` / `PXAT` values to be a **positive integer**. It does **not** name the error string. ([redis.io SET — Optional arguments](https://redis.io/docs/latest/commands/set/), [.sources/set-command.md](.sources/set-command.md))

7.2.16 `getExpireMillisecondsOrReply`: if the parsed expire is `<= 0` (zero or negative), or seconds would overflow when converted to milliseconds, it calls `addReplyErrorExpireTime`. That helper formats `invalid expire time in '%s' command` with `c->cmd->fullname`. `addReplyErrorLength` prefixes `-ERR ` when the payload does not already start with `-`. For `SET`, the wire error is:

```
-ERR invalid expire time in 'set' command\r\n
```

([redis/redis@335554f:src/t_string.c](https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/t_string.c) `getExpireMillisecondsOrReply`, [.sources/t_string.c.md](.sources/t_string.c.md); [redis/redis@335554f:src/networking.c](https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/networking.c) `addReplyErrorExpireTime` / `addReplyErrorLength`, [.sources/networking.c.md](.sources/networking.c.md); [redis/redis@335554f:tests/unit/expire.tcl](https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/tests/unit/expire.tcl), [.sources/expire.tcl.md](.sources/expire.tcl.md))

This is not `EXPIRE` with a non-positive timeout, which **deletes** the key (`ext_redis_expire`). `SET EX 0` errors; it does not write then delete.

**Official vs source:** docs omit the error text; source owns the string and the `<= 0` gate. Follow source for Redis 7.2.16. “Positive integer” on the SET page is consistent with rejecting zero; it is not a disagreement.

## Dragonfly: SET NX is supported

Dragonfly’s command matrix lists **SETNX** as fully supported and **SET** as partially supported. The missing SET flags are Redis 8.4 `IFEQ` / `IFNE` / `IFDEQ` / `IFDNE`. `NX` and `EX` are not in that missing list. ([dragonflydb.io API Compatibility](https://www.dragonflydb.io/docs/command-reference/compatibility), [.sources/compatibility-string.md](.sources/compatibility-string.md))

Fetched 2026-12-17 the page verifies against Dragonfly **v2.2.0** / Redis 8.6.4. The in-tree extract under `ext_dragonfly_msetex` (fetched 2026-09-11) verified **v1.40.0**, the line this product pins as `v1.40.2`. SET / SETNX rows are the same on both snapshots: SETNX present; SET missing only the IF* flags. MSETEX is listed Unsupported on the 2026-12-17 page (absent from the 2026-09-11 string-family extract); that is `ext_dragonfly_msetex`, not this finding.

The matrix is command-surface compatibility, not a byte-for-byte reply guarantee. It does state Dragonfly accepts `SET` with `NX` / `EX`.

## Valkey: same nil/OK contract

Valkey `SET` documents `NX` (only set if missing) and `EX seconds` (positive integer). Without `GET`:

- Null: operation aborted (conflict with `XX` / `NX`)
- `OK`: the key was set

The lock pattern is the same command: `SET resource-name anystring NX EX max-lock-time` acquires on `OK`, retries on Nil. `NX`/`XX`/`EX`/`PX` arrived in 2.6.12, matching Redis. ([valkey.io SET](https://valkey.io/commands/set/), [.sources/valkey-set.md](.sources/valkey-set.md))

Valkey’s page does not spell RESP2 `$-1`; Redis protocol spec owns that encoding (`ext_redis_resp_bulk-string`). Valkey also does not name the invalid-expire error string.

## Upstream SimpleRedis SetNX argv

`SetNX(name, data, duration)` sends `SET`, `name`, `data`, `NX`, `EX`, decimal `duration`. A null-bulk reply (`errMiss` from `$-1`) is mapped to `(false, nil)` — key existed. Any other `-` error is returned. Success (`+OK`) is `(true, nil)`. It does **not** send the legacy `SETNX` verb. ([maxlerebourg/simpleredis@ef14232:simpleredis.go](https://github.com/maxlerebourg/simpleredis/blob/ef1423288d4c8dab0545a981ae57c97d15118faa/simpleredis.go) `SetNX` / `readBulk`, [.sources/simpleredis-setnx.go.md](.sources/simpleredis-setnx.go.md); [PR #8](https://github.com/maxlerebourg/simpleredis/pull/8) @ `ef1423288d4c8dab0545a981ae57c97d15118faa`)
