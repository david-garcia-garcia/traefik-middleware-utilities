# Storage

## Stored data model
- **New store** — Redis, one string key per `layeredcache` entry. The caller names the key and chooses the bytes. It expires after `RedisTTL`. No migration: keys are created on the first `Set`.
