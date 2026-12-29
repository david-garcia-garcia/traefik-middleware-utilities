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

### Requirement: A Redis failure is reported
While Redis fails, `Get` SHALL keep returning the values of the local layer, and SHALL return the SimpleRedis error for any other key. `Set` SHALL store the value locally and return the error. `Delete` SHALL remove the local value and return the error.

#### Scenario: Outage
- **WHEN** a key was stored and then Redis goes down
- **THEN** `Get` of that key returns its value until `LocalTTL` has passed
- **AND** `Get` of a key that is not local returns the error

### Requirement: Settings are validated
`New` SHALL fail when the Redis client is missing, the local size is not positive, either ttl is not positive, or `LocalTTL` is above `RedisTTL`. `New` SHALL NOT contact Redis.

#### Scenario: Local ttl above the Redis ttl
- **WHEN** `LocalTTL` is 2 seconds and `RedisTTL` is 1 second
- **THEN** `New` returns an error and no cache
