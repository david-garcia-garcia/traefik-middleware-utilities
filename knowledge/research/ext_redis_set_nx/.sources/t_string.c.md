---
url: https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/t_string.c
title: setGenericCommand NX abort and expire
fetched: 2026-12-17
authority: source
ref: github.com/redis/redis@335554f18caf7bbf6b0ac2b3548133d750f00a1b:src/t_string.c
---

Tag 7.2.16. Commit 335554f18caf7bbf6b0ac2b3548133d750f00a1b.

setGenericCommand comment: if ok_reply is NULL, "+OK" is used; if abort_reply is NULL, "$-1" is used.

NX abort (flags OBJ_SET_NX && found), when GET is not set: addReply(c, abort_reply ? abort_reply : shared.null[c->resp]); return. Success without GET: addReply(c, ok_reply ? ok_reply : shared.ok).

setCommand: parseExtendedStringArgumentsOrReply then setGenericCommand(..., NULL, NULL) — default +OK / $-1.

setnxCommand: setGenericCommand(..., shared.cone, shared.czero) — integer 1 / 0.

getExpireMillisecondsOrReply: parse long long; if *milliseconds <= 0 or (UNIT_SECONDS and overflow on *1000), addReplyErrorExpireTime(c) and C_ERR. Relative EX/PX then add commandTimeSnapshot(); if the result <= 0 (overflow), same error.
