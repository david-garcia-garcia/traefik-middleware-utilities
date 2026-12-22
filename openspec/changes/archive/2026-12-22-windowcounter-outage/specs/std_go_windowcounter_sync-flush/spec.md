# Spec Delta

## ADDED Requirements

### Requirement: Outage reports the stored buffered outage
`Outage()` SHALL return the limiter-clock time at which the first failed flush or GET of the current outage was stored, and the error of the last stored failure. A later failure SHALL keep that start time and replace the error. A successful flush or GET that clears the stored error SHALL make both values zero. `Outage()` MUST NOT call Redis, create a window key, or change the stored outage. Exact mode (`sync_rate` zero) SHALL return zero values from `Outage()`, because its Take and Peek return the Redis error. Interpreted code (Yaegi, stdlib only) SHALL be able to call it.

#### Scenario: Flush failures start the outage and a flush success ends it
- **WHEN** `sync_rate` is greater than zero and a flush fails
- **THEN** `Outage()` returns the limiter clock of that failure and the flush error
- **WHEN** a later flush also fails
- **THEN** `Outage()` keeps the first failure's time
- **WHEN** the next flush succeeds
- **THEN** `Outage()` returns the zero time and a nil error

#### Scenario: Buffered Take on a dead Redis reports the outage
- **WHEN** `sync_rate` is greater than zero and Redis is unreachable
- **AND** Take returns a nil error
- **THEN** `Outage()` returns a non-nil error and a non-zero time, compiled and under Yaegi

#### Scenario: Exact mode stores no outage
- **WHEN** `sync_rate` is zero and Take returns a Redis error
- **THEN** `Outage()` returns the zero time and a nil error
