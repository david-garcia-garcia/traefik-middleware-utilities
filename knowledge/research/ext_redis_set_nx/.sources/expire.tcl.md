---
url: https://github.com/redis/redis/blob/335554f18caf7bbf6b0ac2b3548133d750f00a1b/tests/unit/expire.tcl
title: expire.tcl SET EX invalid expire
fetched: 2026-12-17
authority: source
ref: github.com/redis/redis@335554f18caf7bbf6b0ac2b3548133d750f00a1b:tests/unit/expire.tcl
---

Tag 7.2.16.

SET with EX 10000000000000000 (overflow) expects: ERR invalid expire time in 'set' command.

SET with EX -9999999999999999 (negative) expects the same string, including lowercase 'set' even when the client sends SET uppercase.
