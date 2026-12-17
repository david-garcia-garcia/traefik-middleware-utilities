---
url: https://redis.io/docs/latest/commands/setnx/
title: SETNX
fetched: 2026-12-17
authority: official
---

Deprecated as of Redis 2.6.12. Replace with SET plus the NX argument.

Syntax: SETNX key value.

Set key to value only if key does not exist. Equal to SET in that case. No operation when the key already holds a value. SETNX is “SET if Not eXists”.

Example: SETNX mykey "Hello" → (integer) 1; second SETNX mykey "World" → (integer) 0; GET mykey → "Hello".

Return information:

- Integer reply: 0 if the key was not set.
- Integer reply: 1 if the key was set.
