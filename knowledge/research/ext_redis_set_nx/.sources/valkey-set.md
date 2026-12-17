---
url: https://valkey.io/commands/set/
title: SET
fetched: 2026-12-17
authority: official
---

Syntax includes NX | XX | IFEQ | IFNE, GET, and EX seconds | PX milliseconds | EXAT | PXAT | KEEPTTL.

NX: only set the key if it does not already exist.

EX seconds: expire time in seconds (a positive integer). Same positive-integer wording for PX, EXAT, PXAT.

SET options can replace SETNX, SETEX, PSETEX, GETSET; those commands may be deprecated later.

Reply if GET not given:

- Null: operation was aborted (conflict with one of the XX/NX options).
- OK: the key was set.

Lock pattern: SET resource-name anystring NX EX max-lock-time. Acquire if OK; retry if Nil.

History: EX, PX, NX, XX added in 2.6.12. GET, EXAT, PXAT in 6.2.0. NX and GET together allowed in 7.0.0. IFEQ in 8.1.0. IFNE in 9.2.0.
