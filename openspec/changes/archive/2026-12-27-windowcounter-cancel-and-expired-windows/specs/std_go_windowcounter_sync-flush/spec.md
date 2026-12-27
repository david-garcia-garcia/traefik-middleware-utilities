## MODIFIED Requirements

### Requirement: Failed buffered flush is retained
When `sync_rate` is greater than zero, a failed flush SHALL be stored on the limiter. `Sleep` and `Close` SHALL store that same error instead of discarding it. A later successful flush SHALL clear the stored error. Take and Peek MUST NOT return the stored error. A failed buffered GET SHALL be stored the same way, except a GET that ended because the caller canceled its context. For one `sync_rate` after the last stored failure (by the limiter clock), buffered Take and Peek MUST NOT GET Redis to refresh the share. After that interval, the next Take or Peek that needs a GET SHALL try Redis again; a successful GET or flush SHALL clear the stored error. A key seeded at zero while Redis was skipped or failing SHALL be GET again on that retry when it has no local or in-flight delta (a key with a delta gets the shared count back from its flush). A Peek-only limiter (no pending delta, so no flush) MUST NOT stay on the outage path after Redis recovers. Exact mode (`sync_rate` zero) is unchanged.

#### Scenario: Flush fails then Take stays local
- **WHEN** `sync_rate` is greater than zero
- **AND** a flush of a pending delta fails because Redis is unreachable
- **AND** Take is called
- **THEN** Take returns a nil error
- **AND** Peek on that limiter also returns a nil error
- **AND** Redis was not GET on that Take solely to surface the outage

#### Scenario: Clock advances one sync_rate after kill
- **WHEN** `sync_rate` is greater than zero and long enough that no tick fires
- **AND** one Take succeeds while Redis is up
- **AND** Redis is then killed
- **AND** the limiter clock advances one `sync_rate`
- **AND** Take is called
- **THEN** Take returns a nil error
- **AND** Redis was not GET on every Take between the healthy hit and that call
- **AND** Redis was not INCR on that Take

#### Scenario: Peek-only limiter recovers after a transient GET failure
- **WHEN** `sync_rate` is greater than zero
- **AND** a buffered GET failure is stored on a limiter that only Peeks
- **AND** Redis is healthy and holds a shared count above `limit` for the key
- **AND** Peek is called within one `sync_rate` of the failure
- **THEN** Peek returns a nil error from this instance's view and does not GET Redis
- **WHEN** the limiter clock advances one `sync_rate` and Peek is called
- **THEN** Peek GETs Redis, returns allowed false at the shared count, and the stored error is cleared

#### Scenario: Take seeded during an outage gets the shared count from flush
- **WHEN** `sync_rate` is greater than zero
- **AND** a Take seeds a key at zero while an outage is stored
- **AND** the next flush succeeds
- **THEN** the stored error is cleared
- **AND** later Takes estimate from the shared Redis count plus local hits

### Requirement: Buffered flush batches keys with a per-key outcome
When `sync_rate` is greater than zero, one flush EVAL SHALL carry at most 1024 window keys and SHALL report one outcome per key. A key reported applied SHALL leave the pending set and MUST NOT be sent again for that delta. A key reported failed, and every key of an EVAL that failed as a whole, SHALL keep its `local_delta` for the next flush while its window has not expired. A failure on one key MUST NOT change another key's outcome. The first failure of a flush SHALL be stored.

#### Scenario: Many dirty keys flush in fewer EVALs than keys
- **WHEN** `sync_rate` is greater than zero
- **AND** 1000 window keys have a pending `local_delta`
- **AND** a flush runs against a healthy engine
- **THEN** Redis receives fewer flush EVALs than keys
- **AND** no flush EVAL declares more than 1024 keys in `KEYS`
- **AND** each key's Redis count increases by its delta exactly once

#### Scenario: One failing key does not fail the others
- **WHEN** one flush EVAL carries keys A and B
- **AND** the engine applies A's increment and fails B's
- **THEN** A's `redis_known` is A's INCRBY result and A's `local_delta` drops by the amount sent
- **AND** B keeps its `local_delta`
- **AND** the next flush sends B's delta and does not send A's delta again
- **AND** the stored error is B's failure
- **AND** a Take after that flush returns a nil error

#### Scenario: Whole EVAL failure keeps every delta
- **WHEN** a flush EVAL fails as a whole because Redis is unreachable or times out
- **THEN** every key carried by that EVAL keeps its `local_delta`
- **AND** the error is stored
- **AND** a later successful flush sends each of those deltas once

#### Scenario: Several keys in one EVAL on both engines
- **WHEN** CI `e2e-redis` and `e2e-dragonfly` run `go test` without `-short`
- **THEN** a buffered flush that carries several keys in one EVAL applies every key's delta, against Redis and against Dragonfly

## ADDED Requirements

### Requirement: A caller that cancels during a buffered GET is not an outage
When `sync_rate` is greater than zero and the caller's context is canceled during a Redis GET of Take or Peek, that call SHALL return the zero `Status` and the caller's context error, SHALL NOT count a hit, SHALL NOT store an outage, and SHALL NOT seed the window key at zero. Other callers SHALL keep reading the shared count. A caller deadline that ends the GET SHALL stay a failed GET: a Redis that does not answer in time is an outage.

#### Scenario: Canceled caller does not change the next caller's verdict
- **WHEN** `sync_rate` is greater than zero and Redis holds a count above `limit` for key B
- **AND** a Take or Peek on key A is canceled by its caller while Redis has not answered the GET of its current or previous window
- **THEN** that call returns `context.Canceled`
- **AND** `Outage()` returns the zero time and a nil error
- **AND** a Take on key B returns `Allowed` false

#### Scenario: Caller deadline during a GET is an outage
- **WHEN** `sync_rate` is greater than zero and a caller's deadline passes while Redis has not answered the GET
- **THEN** Take returns a nil error from this instance's view
- **AND** `Outage()` returns a non-nil error

#### Scenario: Interpreted Take returns the caller's cancel
- **WHEN** interpreted code (Yaegi, stdlib only) cancels a buffered Take during its GET
- **THEN** Take returns the context error and `Outage()` returns zero values

### Requirement: Expired windows leave the buffer during an outage
When `sync_rate` is greater than zero, a flush SHALL drop every window whose expiry (`windowStart` plus two window lengths) has passed, with its `local_delta` when the flush of that key failed: no estimate reads that window. A window whose flush EVAL is in flight SHALL stay until that EVAL returns. The windows in memory during an outage SHALL be bounded by the live windows, not by the length of the outage.

#### Scenario: Long outage with short windows
- **WHEN** Redis is unreachable for 30 seconds
- **AND** 10 keys each Take once per second with a window of 1s
- **THEN** after each flush the limiter holds at most the current and the previous window of each key

#### Scenario: Window expires while its flush is in flight
- **WHEN** a window's expiry passes while the EVAL that carries its delta is in flight
- **THEN** the window stays in the buffer until that EVAL returns
