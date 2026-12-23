## Context

See `proposal.md`. Both window keys are known before the first command, so the second read needs nothing from the first reply.

## Decisions

1. **Take: the script returns `{INCR, GET previous}`.** Both keys are in `KEYS` (Dragonfly rejects undeclared keys). A missing previous window is Lua `false`, which arrives as a nil slot and counts as zero.
2. **Peek: `MGET`, not a script.** It needs no script cache and no NOSCRIPT fallback.
3. **One reply parser.** Both replies are two slots, current then previous, so `statusFromWindowSlots` serves both.
4. **Rejected: caching the previous window in the process.** Another instance can still count into it, so the mode would not be exact.

## Risks

- `MGET` answers nil for a key that is not a string, so exact Peek counts it as zero where `GET` returned `WRONGTYPE`. Take still returns the error. Only the limiter writes these keys.
- On Dragonfly with default flags the two keys can live on different shards, which makes the script a cross-shard transaction. Measured in the README next to `--num_shards=1`.
- A lost reply can count a hit twice when SimpleRedis retries the EVAL. Same as before this change.
