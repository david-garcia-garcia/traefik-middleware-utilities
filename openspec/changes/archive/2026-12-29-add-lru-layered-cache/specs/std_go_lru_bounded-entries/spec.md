## Purpose

Keep a bounded number of values in process and evict the least recently used one. The library does not start goroutines and does not measure the size of a value.

## ADDED Requirements

### Requirement: The cache holds at most its cap
`New(maxEntries)` SHALL fail when `maxEntries` is zero or less. A cache SHALL NOT hold more than `maxEntries` entries. Storing a new key in a full cache SHALL evict the least recently used entry. A `Get` that finds the key and every `Set` that stores it SHALL count as use. The cache SHALL be safe for concurrent use.

#### Scenario: A read protects an entry
- **WHEN** a cache of 3 entries stores `a`, `b`, `c`, and then `a` is read
- **AND** `d` is stored
- **THEN** `b` is evicted
- **AND** `a`, `c` and `d` are found

### Requirement: An entry expires after its ttl
`Set` SHALL replace the value and the ttl of the key. A ttl of zero SHALL mean no expiry. An entry SHALL NOT be returned once its ttl has passed since its `Set`, and a `Get` SHALL NOT extend it. A negative ttl SHALL remove the key and store nothing.

#### Scenario: Read at the expiry
- **WHEN** an entry was stored with a ttl of 1 second
- **AND** it is read 1 second later
- **THEN** it is not found

### Requirement: Runs interpreted
The package SHALL give the same results when Yaegi interprets it with the standard library symbols only, including values whose type is declared in interpreted code.

#### Scenario: A pointer to an interpreted struct
- **WHEN** an interpreted plugin stores a pointer to its own struct and reads it back
- **THEN** the type assertion succeeds
