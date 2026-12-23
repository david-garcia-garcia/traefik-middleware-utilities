# Performance

1. [judgement] Cross-shard script on Dragonfly with default flags — `windowcounter/limiter.go:45` — the two window keys can live on different shards, so exact Take went from 169 to 197 us (10,000 clients) and from 33 to 118 us (one hot key, 20 goroutines)
   Fix: Run Dragonfly with `--num_shards=1`, or keep the separate GET in Take
   Status: skipped
   Argument: owner decision; documented in README and the usage doc. Redis, Valkey, and `--num_shards=1` take about half the time.
