## MODIFIED Requirements

### Requirement: Exact mode increments Redis on every Take
When `sync_rate` is zero, each Take SHALL increment the current-window key and SHALL set a TTL of two window lengths when that key has no TTL (`PTTL < 0`), including when the increment is not 1. Exact Take SHALL perform that increment, that expire, and the previous-window read in one EVAL with the current-window and previous-window keys declared in `KEYS`, so a Take is one Redis round trip once the engine holds the script. A missing previous-window key SHALL count as zero. Exact Take MUST NOT refresh TTL when the key already has a TTL. Exact Take MUST NOT delete the key when expire would fail. Counter updates MUST NOT be a GET-then-SET of the integer.

#### Scenario: Exact mode expires the new window key
- **WHEN** `sync_rate` is 0
- **AND** Take creates a missing current-window key
- **THEN** Redis TTL on that key is two window lengths
- **WHEN** that TTL elapses
- **THEN** a later Take in a new window admits again

#### Scenario: Exact mode expires a leftover no-TTL key
- **WHEN** `sync_rate` is 0
- **AND** the current-window key already exists with count at least 1 and no TTL
- **AND** Take is called for that key
- **THEN** Redis TTL on that key is two window lengths
- **AND** the increment is not discarded

#### Scenario: Exact Take is one command
- **WHEN** `sync_rate` is 0 and the engine holds the script
- **AND** the previous window holds hits
- **AND** Take is called
- **THEN** Redis receives exactly one command
- **AND** the estimate includes the previous window's weighted hits

## ADDED Requirements

### Requirement: Exact Peek reads both windows in one command
When `sync_rate` is zero, each Peek SHALL read the current-window and previous-window keys with one `MGET` and MUST NOT write. A missing key SHALL count as zero.

#### Scenario: Exact Peek is one MGET
- **WHEN** `sync_rate` is 0
- **AND** both windows hold hits
- **AND** Peek is called
- **THEN** Redis receives exactly one command, an `MGET`
- **AND** the estimate includes the previous window's weighted hits
