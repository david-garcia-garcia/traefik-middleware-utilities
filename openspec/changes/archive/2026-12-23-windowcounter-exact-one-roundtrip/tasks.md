# Tasks

- [x] 1.1 `takeExactScript` takes both window keys and returns both counts; `takeExact` sends one EVAL.
- [x] 1.2 `peekExact` sends one `MGET`; `statusFromWindowSlots` parses both replies.
- [x] 2.1 Unit tests on the fake: one command per exact Take and Peek, previous window counted, malformed replies.
- [x] 2.2 Full package with `-race` against Redis, Valkey, and Dragonfly (default flags and `--num_shards=1`), compiled and interpreted.
- [x] 3.1 `BenchmarkPeek`, `BenchmarkYaegiPeek`, and the round-trip counter.
- [x] 3.2 Before and after, interleaved, on the four engine setups; results in `README.md`.
