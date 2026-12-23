---
url: https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/src/networking.c
title: addReplyErrorExpireTime
fetched: 2026-12-17
authority: source
ref: github.com/redis/redis@335554f18caf7bbf6b0ac2b3548133d750f00a1b:src/networking.c
---

Tag 7.2.16. Commit 335554f18caf7bbf6b0ac2b3548133d750f00a1b.

addReplyErrorLength: if the error payload is empty or does not start with '-', emit "-ERR " then the payload then CRLF.

addReplyErrorExpireTime: addReplyErrorFormat(c, "invalid expire time in '%s' command", c->cmd->fullname).

7.2.16 tests/unit/expire.tcl expects that string with lowercase `'set'` for SET EX overflow and SET EX negative (see expire.tcl.md). Combined with the `-ERR ` prefix: `-ERR invalid expire time in 'set' command\r\n`.
