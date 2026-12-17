---
url: https://redis.io/docs/latest/commands/set/
title: SET
fetched: 2026-12-17
authority: official
---

Syntax: SET key value [NX | XX | IFEQ ifeq-value | IFNE ifne-value | IFDEQ ifdeq-digest | IFDNE ifdne-digest] [GET] [EX seconds | PX milliseconds | EXAT unix-time-seconds | PXAT unix-time-milliseconds | KEEPTTL].

NX (since 2.6.12): only set the key if it does not already exist.

EX seconds (since 2.6.12): set expire time in seconds (a positive integer). Same “positive integer” wording for PX, EXAT, PXAT.

Condition options (NX, XX, IFEQ, IFNE, IFDEQ, IFDNE) are mutually exclusive. Expiration options (EX, PX, EXAT, PXAT, KEEPTTL) are mutually exclusive.

SET options can replace SETNX, SETEX, PSETEX, GETSET; those commands may be deprecated later.

Return information when GET was not specified:

- Null bulk string reply (RESP2) / Null reply (RESP3) when: the key exists and NX was specified (key was not set); or XX/IFEQ/IFDEQ on a missing key.
- Simple string reply: OK — the key was set.

Lock pattern: SET resource-name anystring NX EX max-lock-time. Acquire if the command returns OK; retry if Nil.

History: EX, PX, NX, XX added in 2.6.12. IFEQ/IFNE/IFDEQ/IFDNE added in 8.4.0.
