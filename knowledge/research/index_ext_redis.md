# ext / redis

## INCR and INCRBY
priority: normal
local: ext_redis_incr/
description: Redis INCR/INCRBY wire replies, missing-key init, TTL preservation, and error cases.

## EXPIRE and EXPIREAT
priority: normal
local: ext_redis_expire/
description: Redis EXPIRE/EXPIREAT integer :0/:1 replies, missing keys, and delete-on-non-positive behavior.

## EVAL
priority: normal
local: ext_redis_eval/
description: Redis EVAL argument shape, zero keys, Lua-to-RESP reply mapping, and script error format.

## EVALSHA
priority: normal
local: ext_redis_evalsha/
description: Redis EVALSHA SHA-1 digest, volatile script cache, and NOSCRIPT miss wire text.

## AUTH
priority: normal
local: ext_redis_auth/
description: Redis AUTH requirepass/ACL replies (WRONGPASS, nopass AUTH text) on redis:7-alpine.

## SELECT
priority: normal
local: ext_redis_select/
description: Redis SELECT logical-DB indexes and the DB-index-out-of-range error.

## RESP bulk strings
priority: normal
local: ext_redis_resp_bulk-string/
description: RESP2 bulk-string wire form, null bulk, and why a truncated payload is a transport fake not a Redis command.

## RESP2 null array
priority: normal
local: ext_redis_resp_null-array/
description: Official RESP2 encoding of a null array (*-1) versus null bulk and empty array.

## Idle client close
priority: normal
local: ext_redis_clients_idle-close/
description: How Redis closes a client TCP socket from the server (idle timeout vs CLIENT KILL).

## MSETEX
priority: normal
local: ext_redis_msetex/
description: Redis 8.4 MSETEX argv/reply and Redis 7 unknown-command detection for engines that lack it.

## proto-max-bulk-len
priority: normal
local: ext_redis_proto_max-bulk-len/
description: What Redis proto-max-bulk-len defaults to and which protocol sizes it caps.

## TLS
priority: normal
local: ext_redis_tls/
description: How Redis 7.4 serves TLS (flags, default client-cert requirement) and the failure modes a Go TLS client sees.

## HMGET missing field
priority: normal
local: ext_redis_hmget_missing-field/
description: Lua type of an HMGET element when that hash field is not stored.

## SET NX
priority: normal
local: ext_redis_set_nx/
description: Redis SET NX (and EX) wire reply, SETNX integer vs SET NX nil/OK, and Dragonfly/Valkey support of that command.

## SET NX
priority: normal
local: ext_redis_set_nx/
description: Redis SET NX EX wire reply (plus-OK or null bulk), legacy SETNX integers, and Dragonfly/Valkey SET NX compatibility.
