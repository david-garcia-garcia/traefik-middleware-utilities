## ADDED Requirements

### Requirement: SetNX sets only if missing
`SetNX(ctx, name, data, duration)` SHALL send Redis `SET` with the key, the value, `NX`, `EX`, and that duration as decimal seconds. One-slot `OK` SHALL return `(true, nil)`. One-slot nil (`$-1`) SHALL return `(false, nil)` and MUST NOT be `redis:miss`. A Redis `-` error SHALL return `(false, err)` as `Set` does. Any other reply SHALL return `(false, redis:issue?)`. Duration `<= 0` is not validated client-side.

#### Scenario: SetNX argv is SET NX EX
- **WHEN** SetNX is called with a key, value, and positive duration
- **THEN** the command sent is `SET`, that key, that value, `NX`, `EX`, and those seconds as decimal digits
- **AND** the argv MUST NOT be the legacy `SETNX` verb

#### Scenario: Missing key returns true
- **WHEN** SetNX is called for a missing key with a positive duration
- **THEN** SetNX returns `true` and a nil error
- **AND** a later Get of that key returns the bytes that were set

#### Scenario: Existing key returns false and leaves the value
- **WHEN** a key already holds a value
- **AND** SetNX is called for that key
- **THEN** SetNX returns `false` and a nil error
- **AND** Get still returns the previous bytes
- **AND** the error is not `redis:miss`

#### Scenario: Redis error reply is returned
- **WHEN** Redis replies to SET NX with an error line that is not AUTH-class
- **THEN** SetNX returns `(false, err)` with that error text

#### Scenario: Non-OK status is redis:issue?
- **WHEN** SetNX receives a one-slot status whose payload is not `OK`
- **THEN** SetNX returns `(false, redis:issue?)`

#### Scenario: Integer reply is redis:issue?
- **WHEN** SetNX receives a well-formed integer `1` or `0`
- **THEN** SetNX returns `(false, redis:issue?)`

#### Scenario: Non-positive duration is passed through
- **WHEN** SetNX is called with duration `<= 0` against a peer that replies with a Redis expire-time error
- **THEN** SetNX returns that error text
- **AND** the client MUST NOT reject duration before send

#### Scenario: One pooled connection is reused
- **WHEN** SetNX is called twice against the in-process fake
- **THEN** the fake reports one accepted connection

### Requirement: SetNX retry may return false after a lost reply
SetNX SHALL follow the same command retry policy as INCR, INCRBY, and EVAL. The SetNX GoDoc SHALL state that when the first `SET NX` applied but its reply was lost and the command is sent again, the retry sees the key and returns `false` for a key this call set. A caller that needs certainty SHALL set `MaxRetries` to `-1`.

#### Scenario: GoDoc names the lost-reply false
- **WHEN** a reader opens the SetNX GoDoc
- **THEN** it states that a lost reply plus retry can return `false` for a key this call set
- **AND** it names `MaxRetries` `-1` as the way to turn extra retries off

## MODIFIED Requirements

### Requirement: Interpreter tests observe Init Get Set Del
Tests that import Yaegi v0.16.1 SHALL prove interpreted code can `New`, `Get`, `Set`, `Del`, `Incr`, `Eval`, `MSetEX`, and `SetNX` against a compiled fake TCP Redis, including the NOSCRIPT fallback path. Those tests MUST use GOPATH with stdlib symbols only and `useunsafe` false. Those tests MUST NOT start Traefik. Yaegi SHALL cover both MSetEX paths: a fake that implements MSETEX (native), and a fake that rejects MSETEX so the first call falls back to EVAL and a second call does not send `MSETEX`. Interpreted `clientprobe` SHALL also observe `errors.Is` against an exported sentinel and one of `IsMiss`, `IsUnreachable`, or `IsPoolWait`. Those tests SHALL also prove interpreted matchers on errors the package returns: handshake AUTH peer-close (`IsUnreachable`) and handshake AUTH-class (`errors.Is` against `ErrNoAuth`). A `%w` wrap of a sentinel alone MUST NOT be the only interpreted matcher coverage.

#### Scenario: Yaegi Init Get Set Del
- **WHEN** interpreted code Inits a client to a compiled fake Redis listener
- **AND** it Sets a key and Gets that key
- **AND** it Dels that key
- **THEN** Get returns the bytes that were Set
- **AND** a later Get of that key is a miss or the Del returned no error

#### Scenario: Yaegi Incr and Eval
- **WHEN** interpreted code Inits a client to a compiled fake Redis listener
- **AND** it calls Incr on a missing key
- **AND** it calls Eval with a script that returns an integer
- **THEN** Incr returns `1`
- **AND** Eval returns one element whose bytes are that integer

#### Scenario: Yaegi Eval NOSCRIPT fallback
- **WHEN** interpreted code Inits a client to a compiled fake Redis listener whose first EVALSHA for that script is a miss
- **AND** it calls Eval
- **THEN** Eval returns the script result
- **AND** the caller does not see NOSCRIPT

#### Scenario: Yaegi MSetEX native
- **WHEN** interpreted code constructs a client with New to a compiled fake that implements MSETEX
- **AND** it calls MSetEX with one name and value
- **THEN** MSetEX returns no error
- **AND** Get of that name returns the written bytes

#### Scenario: Yaegi MSetEX Lua fallback
- **WHEN** interpreted code constructs a client with New to a compiled fake that replies unknown-command to MSETEX
- **AND** it calls MSetEX twice
- **THEN** the first call returns no error
- **AND** the second call does not send `MSETEX`

#### Scenario: Yaegi SetNX true then false
- **WHEN** interpreted code Inits a client to a compiled fake Redis listener
- **AND** it calls SetNX on a missing key then SetNX on that same key
- **THEN** the first call returns true
- **AND** the second call returns false with a nil error

#### Scenario: Yaegi matches an exported sentinel
- **WHEN** interpreted code calls `errors.Is` on an exported SimpleRedis sentinel and one predicate
- **THEN** both matches succeed

#### Scenario: Yaegi matches handshake AUTH unreachable
- **WHEN** interpreted code constructs a client with New with a password against a compiled fake that accepts TCP, reads AUTH, and closes with no reply
- **THEN** `IsUnreachable` is true
- **AND** a compiled control against the same kind of peer also matches `IsUnreachable`

#### Scenario: Yaegi matches handshake AUTH noauth
- **WHEN** interpreted code constructs a client with New with a password against a compiled fake that replies `-WRONGPASS` to AUTH
- **THEN** `errors.Is` matches `ErrNoAuth`
- **AND** a compiled control against the same kind of fake also matches `ErrNoAuth`

### Requirement: Public verbs take a context
Each public command (`Get`, `MGet`, `Set`, `SetNX`, `Del`, `Incr`, `IncrBy`, `Expire`, `ExpireAt`, `Eval`, `MSetEX`, `MSetEXAt`) SHALL take `context.Context` as its first argument. There SHALL NOT be a matching `*Context` twin or an unadorned method that wraps `context.Background()`. A caller with no deadline SHALL pass `context.Background()` at the call site. Wire behavior SHALL include the session overall deadline and zero-Config defaults specified on `std_go_simpleredis_tcp-session`.

#### Scenario: Get sends GET
- **WHEN** Get is called with a context and a key
- **THEN** the session sends Redis GET for that key
- **AND** a bulk reply returns those bytes

#### Scenario: Already-cancelled Get does not send
- **WHEN** Get is called with a context that is already cancelled
- **THEN** the call returns that context's `Err()`
- **AND** the session MUST NOT send GET
