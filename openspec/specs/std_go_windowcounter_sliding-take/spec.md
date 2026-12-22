## Purpose

Sliding-window hit counter: admit or deny a hit on an opaque key against a limit and window, using Redis integer counters for the current and previous windows. Callers own identity; the library never reads HTTP.

## Requirements

### Requirement: Take admits until the sliding estimate exceeds the limit
`Take(ctx, key, limit, window)` SHALL increment the current-window counter, then return a `Status` and an error. `Status.Allowed` SHALL be true when the sliding estimate is less than or equal to `limit`, and false otherwise. `Status.Estimated` SHALL be that sliding estimate. The other `Status` fields follow `std_go_windowcounter_status`. When the error is non-nil, the `Status` SHALL be the zero value. `Allow` SHALL be the same operation. The first argument SHALL be a `context.Context`. A caller with no deadline SHALL pass `context.Background()`. The estimate SHALL be `current + previous × (1 − elapsed/window)` using the caller's opaque `key`. Denied hits SHALL still occupy the window. Prefixing of `key` is the caller's job.

#### Scenario: N Takes then deny
- **WHEN** the limit is N and the window has no prior hits
- **AND** Take is called N times for the same key
- **THEN** each of those Takes returns `Allowed` true
- **WHEN** Take is called once more for that key in the same window
- **THEN** that Take returns `Allowed` false

#### Scenario: Caller owns the key
- **WHEN** Take is called with an opaque key
- **THEN** the library MUST NOT read HTTP headers, client address, user, tenant, or Host to build that key

#### Scenario: Error returns the zero status
- **WHEN** Take, Peek, or Allow returns a non-nil error (cancelled context, invalid window, or an exact-mode Redis error)
- **THEN** the returned `Status` is the zero value
- **AND** its `Allowed` is false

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

### Requirement: Peek observes without increment
`Peek(ctx, key, limit, window)` SHALL return a `Status` and an error using the same arguments, formula, and Redis keys as Take, and MUST NOT increment the current-window counter. `Status.Allowed` and `Status.Estimated` SHALL be Peek's occupancy result and sliding estimate. `Allow` SHALL remain the same operation as Take and MUST NOT become Peek. The first argument SHALL be a `context.Context`.

#### Scenario: N Peeks then Take sees count 1
- **WHEN** the window has no prior hits
- **AND** Peek is called N times for the same key, limit, and window
- **THEN** each Peek returns `Allowed` true and `Estimated` does not grow from those Peeks
- **WHEN** Take is then called once for that key
- **THEN** `Estimated` after that Take equals one hit, not N plus one

### Requirement: Peek agrees with Take before the increment
For the same clock, key, limit, and window, Peek's estimated SHALL be the already-used sliding occupancy (no hit added). Peek's `allowed` SHALL be true when that occupancy is less than or equal to `limit`. Those values SHALL match what Take would return for that same state before Take increments. Peek MUST NOT compare occupancy plus one. In buffered mode (`sync_rate` greater than zero) Peek MAY report a previous-window count older than Redis (another instance flushed into it after this instance last read it) until Take refreshes previous. Peek MUST NOT GET previous on every call to close that gap.

#### Scenario: Peek then Take when the increment does not cross limit
- **WHEN** the clock is held fixed
- **AND** occupancy is below `limit`
- **AND** Peek is called on a key
- **AND** Take is then called on that same key, limit, and window
- **THEN** Take's allowed matches Peek's allowed
- **AND** Take's estimated equals Peek's estimated plus the one new hit's contribution

#### Scenario: Occupancy at exactly limit
- **WHEN** the clock is held fixed
- **AND** Take has been called `limit` times for that key in the window
- **AND** Peek is then called
- **THEN** Peek returns allowed true and estimated equal to `limit`
- **WHEN** Take is then called once more
- **THEN** that Take returns allowed false and estimated equal to `limit` plus one

#### Scenario: Buffered Peek may lag previous until Take
- **WHEN** `sync_rate` is greater than zero
- **AND** another instance has flushed a higher shared count onto a key that is now previous
- **AND** Peek is called on this instance at that clock
- **THEN** Peek MAY still use this instance's last flush return for previous
- **AND** the next Take SHALL refresh previous under the sync-flush previous-refresh rule
- **AND** Peek MUST NOT GET previous solely because `local_delta` is 0

### Requirement: Peek follows the sliding window after Takes stop
After enough Takes to deny, further Peeks with no Takes SHALL stay denied while the weighted estimate remains above the limit, then SHALL become allowed when the clock advances enough that the formula (`current + previous × (1 − elapsed/window)`) drops to at most the limit. The cooldown MUST be that formula at the caller's clock, not a wait of two window lengths.

#### Scenario: Denied Peek becomes allowed as the window slides
- **WHEN** Takes have filled the window so the estimate exceeds the limit
- **AND** Peek is called with no further Takes at that same clock
- **THEN** Peek returns allowed false
- **WHEN** the clock advances within the sliding formula until the estimate is at most the limit
- **AND** Peek is called again with no Takes in between
- **THEN** Peek returns allowed true

### Requirement: Redis errors propagate
When `sync_rate` is zero and Redis is unreachable or times out, Take and Peek SHALL return that error (`redis:unreachable` or `redis:timeout`). Exact-mode Take and Peek MUST NOT fail-open, fail-close, or health-gate inside the call. Buffered mode (`sync_rate` greater than zero) is not this requirement: a nil error with a local admit or deny is the buffered-outage contract.

#### Scenario: Unreachable Redis
- **WHEN** `sync_rate` is zero
- **AND** Take cannot complete the Redis increment or previous-window read because the server is unreachable
- **THEN** Take returns `redis:unreachable`
- **AND** MUST NOT admit or deny as a silent fallback

#### Scenario: Unreachable Redis on Peek
- **WHEN** `sync_rate` is zero
- **AND** Peek cannot complete the Redis read because the server is unreachable
- **THEN** Peek returns `redis:unreachable`
- **AND** MUST NOT admit or deny as a silent fallback

### Requirement: Buffered Take does not wait on another key's Redis GET
When `sync_rate` is greater than zero, a Take on one opaque key MUST NOT wait for an in-flight Redis GET that belongs to a different opaque key on the same limiter. Redis GET and EVAL for the local window buffer MUST NOT run while the limiter mutex that serializes that buffer is held. Exact mode (`sync_rate` zero) is unchanged.

#### Scenario: Fast Take during a delayed GET on another key
- **WHEN** `sync_rate` is greater than zero
- **AND** a Take on opaque key `slow` is blocked in Redis GET
- **AND** a Take on a different opaque key `fast` is issued on the same limiter
- **THEN** the Take on `fast` returns before that GET on `slow` finishes
- **AND** the wait is well under the GET delay

### Requirement: Unit and interpreter tests prove Take without Traefik
Compiled unit tests SHALL prove encoder and window math against an in-process fake TCP Redis (no Docker), including Peek-does-not-increment, Peek-agrees-with-Take, sliding cooldown via the formula, and that a buffered Take on one opaque key does not wait for a delayed GET on a different opaque key. That fake SHALL be able to close its listener and every live socket on demand so a pending-delta outage can be proven. That fake SHALL be able to hold a GET whose Redis key matches a prefix until release or a hold duration, without holding the fake's own mutex during that hold. Interpreter tests that import Yaegi SHALL run live Take and Peek scenarios against GOPATH copies of non-test `windowcounter` and `simpleredis` sources, stdlib symbols only, `useunsafe` false. Those interpreter tests MUST NOT start Traefik. The compiled test owns process start and skip.

#### Scenario: Yaegi Take against a fake
- **WHEN** interpreted code constructs a limiter on a compiled fake Redis
- **AND** it calls Take until the limit
- **THEN** the next Take is denied
- **AND** Traefik is not started

#### Scenario: Yaegi Peek and Take against a fake
- **WHEN** interpreted code constructs a limiter on a compiled fake Redis
- **AND** it calls Peek then Take
- **THEN** Peek does not increment
- **AND** Take records one hit
- **AND** Traefik is not started

#### Scenario: Pending buffered delta then kill
- **WHEN** `sync_rate` is long enough that no tick fires
- **AND** one Take succeeds while Redis is up, leaving a local delta
- **AND** the fake closes its listener and live sockets
- **AND** Take is called again
- **THEN** Take returns a nil error
- **AND** further Takes on that instance are allowed until `limit`, then denied

### Requirement: Buffered outage is a per-node cap with a nil error
When `sync_rate` is greater than zero and Redis is unreachable or times out, Take and Peek SHALL return the local admit or deny and a nil error. Admit SHALL continue until this instance's sliding estimate exceeds `limit`, then SHALL deny. Peek SHALL use the same estimate without recording a hit. Combined allowed hits across instances MUST NOT be treated as a global cap while Redis is down. Take and Peek MUST NOT return `redis:unreachable` or `redis:timeout` on this path. They MUST NOT GET or INCR on every buffered Take to detect the outage. They MUST NOT return `redis:unreachable` solely because a pending local delta skipped GET. This replaces dest's fail-closed rule that a nil error with a local admit MUST NOT occur.

#### Scenario: Pending buffered delta then kill
- **WHEN** `sync_rate` is greater than zero
- **AND** Take has left a local delta unflushed
- **AND** Redis becomes unreachable
- **AND** Take is called again
- **THEN** Take returns a nil error
- **AND** Take is allowed until this instance's estimate exceeds `limit`
- **AND** the next Take after that is denied
- **AND** Peek on that limiter also returns a nil error

#### Scenario: Successful flush then kill
- **WHEN** `sync_rate` is greater than zero
- **AND** a Take is followed by a successful flush
- **AND** Redis is then killed
- **AND** Take is called
- **THEN** Take returns a nil error
- **AND** allowed follows this instance's remaining room to `limit`

#### Scenario: Fast Take while GET on another key is held
- **WHEN** `sync_rate` is greater than zero
- **AND** the fake holds GET for Redis keys with prefix `slow:`
- **AND** a Take on opaque key `slow` has entered that hold
- **AND** a Take on opaque key `fast` is issued on the same limiter
- **THEN** the Take on `fast` returns well under the GET hold duration
- **AND** it MUST NOT wait for the held GET to finish
