---
url: https://redis.io/docs/latest/develop/reference/protocol-spec/
title: Redis serialization protocol specification — Null bulk strings
fetched: 2026-12-17
authority: official
---

In-tree full extract: knowledge/research/ext_redis_resp_bulk-string/.sources/protocol-spec.md.

RESP2 null bulk string: `$-1\r\n`. Clients must treat that as nil, not an empty string. Used for a missing GET key; SET NX abort uses the same null bulk (see redis.io SET Return information).

A RESP2 bulk string is `$<length>\r\n<data>\r\n`. Null bulk is a complete reply, not a truncated payload.
