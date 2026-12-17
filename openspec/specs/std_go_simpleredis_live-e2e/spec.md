## Purpose

Compiled and Yaegi SimpleRedis tests against live Redis 7 and Dragonfly for every engine-success verb; fake TCP remains the proof for malformed replies. SELECT 99 and WRONGPASS are live Go E2E.

## Requirements

### Requirement: Live Redis and Dragonfly prove engine-success verbs
Compiled tests SHALL run Get hit and miss, Set with EX then Get, Del, MGet hits misses and empty, Incr then IncrBy, Expire then TTL via Eval, ExpireAt then TTL via Eval, Eval integer, Eval of a Lua 5.1-safe KEYS script (INCRBY plus EXPIREAT when the key is new), a second Eval that hits EVALSHA, Eval after SCRIPT FLUSH (NOSCRIPT then EVAL), existing MSetEX TTL, MSetEXAt with a future Unix time then Get and positive TTL, past EXAT then Get miss, N concurrent SetNX on one fresh key (exactly one true; others false without error; TTL remaining positive via Eval), pool-wait `redis:unreachable`, CLIENT KILL then Get, and SELECT 99 (`ERR DB index is out of range`, idle empty) against each SimpleRedis live engine whose address is set. Wrong-password tests SHALL run against each AUTH address that is set (`SIMPLEREDIS_LIVE_REDIS_AUTH` / `SIMPLEREDIS_LIVE_DRAGONFLY_AUTH`) and MUST map WRONGPASS to `redis:noauth` with idle empty. Those tests MUST skip under `-short` or when both addresses in that pair are unset. When exactly one address in a pair is set they MUST run that engine and MUST NOT fail for the missing engine. Pester on `/redis` and `/dragonfly` is not a substitute. Malformed RESP, truncated replies, LOADING retry, and AUTH-class prefixes dest engines do not emit MUST remain fake-TCP only.

#### Scenario: Live Redis verbs
- **WHEN** `SIMPLEREDIS_LIVE_REDIS` is set and tests are not `-short`
- **THEN** Get, Set, Del, MGet, Incr, IncrBy, Expire, ExpireAt, Eval integer, Eval KEYS, EVALSHA, NOSCRIPT fallback, MSetEX, future MSetEXAt TTL, past EXAT miss, concurrent SetNX (exactly one true), pool wait, and CLIENT KILL recovery pass against Redis

#### Scenario: Live Dragonfly verbs
- **WHEN** `SIMPLEREDIS_LIVE_DRAGONFLY` is set and tests are not `-short`
- **THEN** the same cases pass against Dragonfly

#### Scenario: Live concurrent SetNX
- **WHEN** a SimpleRedis dest live address is set and tests are not `-short`
- **AND** N goroutines (16, or 4 when the race detector is on) call SetNX on one fresh key with a positive duration
- **THEN** exactly one call returns true
- **AND** the others return false with a nil error
- **AND** Eval of TTL for that key in KEYS returns a positive integer

#### Scenario: Live SELECT 99
- **WHEN** a SimpleRedis dest live address is set and tests are not `-short`
- **THEN** SELECT database `99` returns `ERR DB index is out of range` and the socket is not pooled on that engine

#### Scenario: Live WRONGPASS
- **WHEN** a SimpleRedis AUTH live address is set and tests are not `-short`
- **THEN** a wrong password maps to `redis:noauth` and the socket is not pooled on that engine

#### Scenario: Fake-TCP keeps peer-abuse
- **WHEN** `go test -short ./simpleredis` runs
- **THEN** malformed and truncated RESP tests still run
- **AND** live tests skip

### Requirement: Yaegi live SimpleRedis on both engines
Tests that import Yaegi v0.16.1 SHALL prove interpreted `New` plus Get, MGet, Set, Del, Incr, IncrBy, Expire, ExpireAt, Eval, MSetEX, MSetEXAt, and SetNX against each live SimpleRedis engine whose address is set, with the compiled test owning start and skip. Those tests MUST use GOPATH with stdlib only and `useunsafe` false. They MUST NOT start Traefik. Skip and run rules SHALL match the compiled live file.

#### Scenario: Interpreted live Redis
- **WHEN** `SIMPLEREDIS_LIVE_REDIS` is set and tests are not `-short`
- **THEN** the Yaegi live probe passes against Redis

#### Scenario: Interpreted live Dragonfly
- **WHEN** `SIMPLEREDIS_LIVE_DRAGONFLY` is set and tests are not `-short`
- **THEN** the Yaegi live probe passes against Dragonfly

### Requirement: Live TLS and ACL user on Redis and Dragonfly
Compiled tests SHALL run against each TLS address that is set (`SIMPLEREDIS_LIVE_REDIS_TLS`, `SIMPLEREDIS_LIVE_DRAGONFLY_TLS`), loading the CA and client certificate from `SIMPLEREDIS_LIVE_TLS_DIR`. Each engine SHALL require a client certificate and have ACL user `app`. Skip rules SHALL match the AUTH pair: skip under `-short` or when both addresses are unset; one set address runs that engine only.

#### Scenario: Live mutual TLS with an ACL user
- **WHEN** a TLS live address is set and tests are not `-short`
- **AND** the client trusts the test CA, presents the test client certificate, and sets `User` `app` with that user's password
- **THEN** `Set` then `Get` round-trip on that engine

#### Scenario: Live wrong ACL password over TLS
- **WHEN** a TLS live address is set and tests are not `-short`
- **AND** the client sets `User` `app` with a wrong password
- **THEN** the command returns `redis:noauth`
- **AND** the socket is not pooled

#### Scenario: Live missing client certificate
- **WHEN** a TLS live address is set and tests are not `-short`
- **AND** the client trusts the test CA but presents no certificate
- **THEN** the command returns `redis:tls`

#### Scenario: Live untrusted server certificate
- **WHEN** a TLS live address is set and tests are not `-short`
- **AND** the client's `RootCAs` does not contain the test CA
- **THEN** the command returns `redis:tls`

#### Scenario: TLS addresses unset
- **WHEN** both TLS live addresses are unset
- **THEN** the live TLS tests skip

### Requirement: Yaegi live TLS and ACL user on both engines
Tests that import Yaegi v0.16.1 SHALL prove interpreted `New` with `Config.TLS` (test CA and client certificate) and `User`, plus `Set` and `Get`, against each live TLS engine whose address is set. They MUST use GOPATH with stdlib symbols only and `useunsafe` false, MUST NOT start Traefik, and SHALL follow the compiled TLS live skip rules.

#### Scenario: Interpreted live TLS
- **WHEN** a TLS live address is set and tests are not `-short`
- **THEN** the Yaegi live TLS probe round-trips `Set` then `Get` on that engine
