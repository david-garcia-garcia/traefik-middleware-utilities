## Purpose

Read and write byte values through an in-process LRU in front of Redis. The library does not own the Redis client, does not prefix keys, and does not notify other instances.

## ADDED Requirements

### Requirement: Get reads the local layer, then Redis
`Get` SHALL return a value of the local layer without contacting Redis. When the local layer does not have the key, `Get` SHALL read Redis and keep a found value locally for `LocalTTL`. A key in neither layer SHALL be not found with a nil error. An empty value SHALL be found.

#### Scenario: Served locally until LocalTTL
- **WHEN** `Get` read a value from Redis
- **AND** another instance changes it
- **THEN** `Get` returns the first value until `LocalTTL` has passed
- **AND** the new value after that

### Requirement: Set and Delete change both layers
`Set` SHALL store the value in Redis with `RedisTTL` in whole seconds, rounded up, and locally for `LocalTTL`. `Delete` SHALL remove the key from both. A `Get` that was reading Redis while a `Set` or `Delete` of this instance completed SHALL NOT replace the result of that write in the local layer.

#### Scenario: Delete during a Get
- **WHEN** a `Get` has read the old value from Redis and has not returned
- **AND** `Delete` of the key completes on the same instance
- **THEN** the next `Get` does not find the key

### Requirement: The cache works locally while Redis fails
While Redis fails, `Get` SHALL keep returning the values of the local layer, and SHALL return not found and an error for any other key. `Set` SHALL store the value locally and return the error. `Delete` SHALL remove the local value and return the error.

#### Scenario: Outage
- **WHEN** a key was stored and then Redis goes down
- **THEN** `Get` of that key returns its value until `LocalTTL` has passed
- **AND** `Get` of a key that is not local returns the error

### Requirement: Repeated failures stop calls to Redis
After repeated Redis failures the cache SHALL answer without contacting Redis, with an error that matches `ErrBackoff` and the last Redis error. It SHALL then admit one probe at a time, on the schedule of its `Backoff` settings, and use Redis again once a probe is answered. A miss, a Redis error reply, a value above the client's size limit and a canceled call SHALL NOT count as failures.

#### Scenario: Redis stops or hangs under load
- **WHEN** live Redis, Dragonfly or Valkey stops or stops answering, and the cache has started its backoff
- **THEN** `Get`, `Set` and `Delete` return without waiting for Redis
- **AND** values set during the outage are found locally
- **AND** both layers are used again after the engine recovers

### Requirement: The outage can be read
`Outage` SHALL return when the current Redis failure started and its latest error, and zero values when the last call that reached Redis was answered. It SHALL NOT contact Redis.

#### Scenario: Outage and recovery
- **WHEN** Redis fails and later answers a probe
- **THEN** `Outage` returns the start and the error during the failure
- **AND** zero values after the probe

### Requirement: Concurrent use keeps the order of writes
A cache SHALL be safe for concurrent use. When one goroutine at a time writes a key through an instance, a `Get` of that instance that starts after a `Set` or `Delete` returned without error SHALL NOT return the outcome of an earlier write. When several instances write the same keys and then stop, every instance SHALL return what Redis holds once `LocalTTL` has passed.

#### Scenario: Load on each engine
- **WHEN** writers and readers use the same keys at once against live Redis, Dragonfly or Valkey, compiled and under Yaegi
- **THEN** no `Get` returns an outcome older than the last write that completed before it started

### Requirement: Settings are validated
`New` SHALL fail when the Redis client is missing, the local size is not positive, either ttl is not positive, `LocalTTL` is above `RedisTTL`, or a `Backoff` setting is invalid. `New` SHALL NOT contact Redis.

#### Scenario: Local ttl above the Redis ttl
- **WHEN** `LocalTTL` is 2 seconds and `RedisTTL` is 1 second
- **THEN** `New` returns an error and no cache
