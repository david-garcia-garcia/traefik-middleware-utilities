## MODIFIED Requirements

### Requirement: Full pool wait returns redis:unreachable
When every live socket is checked out, a further command SHALL wait for an in-use turn. If no turn frees before the pool wait (200 milliseconds) elapses, that command SHALL return an error whose `Error()` text is `redis:unreachable` and MUST NOT open another TCP connection. The wait MUST use only the Go standard library and MUST NOT leak its timeout or its cancel wake-up: when a turn arrives, both SHALL be released. A turn returned while a command waits SHALL be handed to a waiting command; a waiter that gives up on timeout or cancel MUST NOT keep a turn and MUST NOT cause a turn to be lost. That timeout MUST NOT be retried. The pool-wait sentinel SHALL wrap the unreachable sentinel so `errors.Is` matches unreachable, and the retry classifier MUST still treat pool wait as not retryable (`shouldRetry` false for pool wait, true for a plain unreachable sentinel). Identity compare, or a pool-wait check before unreachable, is required; rewriting the classifier to `errors.Is` against unreachable alone MUST NOT retry pool wait. A waiter that gives up MUST NOT search or shift the queue of waiting borrows: it SHALL mark itself given up under the in-use-turn lock and leave its queue entry, so giving up costs the same however many borrows are queued. A give-back SHALL drop given-up entries from the head of the queue and hand the turn to the oldest borrow still waiting; when none is waiting it SHALL free the turn. When every turn is free the queue SHALL hold no entry.

#### Scenario: Pool wait times out
- **WHEN** all live sockets at the default `poolSize` (8) are busy
- **AND** another command is issued
- **AND** no socket becomes free within 200 milliseconds
- **THEN** that command returns `redis:unreachable`
- **AND** the fake or server observes no additional TCP connection for that command

#### Scenario: Pool wait is not retried after wrapping unreachable
- **WHEN** the error is the pool-wait sentinel
- **THEN** command retry does not retry that error
- **WHEN** the error is the plain unreachable sentinel
- **THEN** command retry does retry that error

#### Scenario: Returned turn goes to a waiter
- **WHEN** a client with `PoolSize` 1 has its only turn held
- **AND** another command is waiting for a turn
- **AND** the holder returns its turn before `PoolTimeout`
- **THEN** the waiting command obtains that turn
- **AND** after it finishes the in-use-turn semaphore is full

#### Scenario: Racing handoff and give-up neither lose nor duplicate turns
- **WHEN** many commands wait on a saturated client while holders return turns and waiters time out or are cancelled at about the same instant
- **THEN** every waiter either obtains a turn or returns the pool-wait error or its context error
- **AND** after all callers return the in-use-turn semaphore is full
- **AND** `OverFrees()` is 0

#### Scenario: Give-back skips waiters that gave up
- **WHEN** a client with `PoolSize` 1 has its only turn held
- **AND** five commands queue for a turn and the first, third and fifth give up on cancel
- **AND** the holder returns its turn
- **THEN** the second command obtains the turn, then the fourth
- **AND** after they finish the in-use-turn semaphore is full and the queue holds no entry

#### Scenario: Thousands of give-ups keep the hand-off
- **WHEN** a client with `PoolSize` 1 has its only turn held
- **AND** 4000 queued commands give up on `PoolTimeout`
- **AND** another command then queues and the holder returns its turn
- **THEN** that command obtains the turn
- **AND** afterwards the in-use-turn semaphore is full and the queue holds no entry

#### Scenario: A give-up costs the same at any queue depth
- **WHEN** interpreted code holds the only turn of a `PoolSize` 1 client
- **AND** 1024 borrows queued behind 64 waiting borrows give up on cancel, and then 1024 queued behind 4096
- **THEN** the mean cost of a give-up behind 4096 is at most 4 times the cost behind 64, or under 20 microseconds

#### Scenario: A saturated interpreted pool stays whole
- **WHEN** an interpreted client limited to two Ps is offered, open loop, six times what `PoolSize` workers get through, every Get under a 250 millisecond deadline, with waiters giving up both in arrival order and out of it
- **THEN** every call returns a value, the pool-wait error, or its deadline error
- **AND** `OverFrees()` is 0 and `PoolSize` concurrent Gets succeed afterwards
- **AND** with `SIMPLEREDIS_LOAD_STRICT=1`, on a machine whose two cores the load does not saturate, it serves at least a quarter of that measured capacity, no call returns more than 750 milliseconds past its deadline, and the 3 second run ends within 1.5 seconds of its length
