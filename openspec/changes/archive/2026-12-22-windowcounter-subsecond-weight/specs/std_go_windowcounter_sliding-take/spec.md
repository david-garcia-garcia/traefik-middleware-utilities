# Spec Delta

## MODIFIED Requirements

### Requirement: Sliding estimate uses current and previous windows
The current window start SHALL be `floor(unixSeconds / windowSeconds) × windowSeconds`. Redis keys SHALL be `{opaqueKey}:{windowStart}` and `{opaqueKey}:{previousWindowStart}`. A missing previous window SHALL count as zero. Window length SHALL be a whole number of seconds. Sub-second windows MUST NOT be supported. Take and Peek MUST return an error when `window` is shorter than one second or is not an integer number of seconds (for example 1500ms). They MUST NOT accept that window and silently use truncated whole-second buckets. Weight and TTL SHALL use that whole-second length only. The elapsed time in the weight SHALL keep the fraction of a second of the caller's clock and MUST NOT be rounded down to whole seconds, so a steady rate at or below `limit/window` is not denied.

#### Scenario: Dump at the window boundary does not double the limit
- **WHEN** a key has used its full limit near the end of a window
- **AND** Take is called at the start of the next window
- **THEN** the estimate still includes the previous window's hits
- **AND** the new window MUST NOT admit a second full limit the way a fixed window would

#### Scenario: Buffered two-client dump at the window boundary
- **WHEN** two limiter instances with `sync_rate` greater than zero each record one hit in the same window (limit 2)
- **AND** the first instance Sleeps then the second instance Sleeps
- **AND** Take is called on the first instance at the start of the next window (previous-window weight 1)
- **THEN** that Take returns `Allowed` false
- **AND** `Estimated` is 3

#### Scenario: Usage is the sliding estimate
- **WHEN** Take returns
- **THEN** `Estimated` is the sliding estimate after this Take as a float
- **AND** it is not an integer ceiling of the estimate
- **AND** the Takes that still fit are reported separately as `Remaining`, not as `Estimated`

#### Scenario: Fractional window is rejected
- **WHEN** Take is called with a window of 1500ms
- **THEN** Take returns a non-nil error
- **AND** MUST NOT increment a Redis window key
- **WHEN** Take is called with a window of 500ms
- **THEN** Take returns a non-nil error

#### Scenario: Steady rate under the limit is never denied
- **WHEN** `limit` is 90, `window` is 3s, and Take is called at a steady 25 per second for several windows
- **THEN** every Take returns `Allowed` true
- **AND** the same holds for a 1s window with `limit` 30

#### Scenario: Weight falls within a second
- **WHEN** the previous 2s window holds 8 hits and the current window is empty
- **AND** Peek is called 500ms after the start of the current window
- **THEN** `Estimated` is 6
