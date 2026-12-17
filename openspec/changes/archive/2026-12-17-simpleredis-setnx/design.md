## Context

See `proposal.md` — Why. Binding design is `devstate/requirement.md` Design; proceed policies are `devstate/explore.md`. Baseline: `Set` in `simpleredis/commands.go` sends `SET name data EX duration` and ignores a clean payload; `exec` retries as today; `readReply` maps `+OK` to `[][]byte{"OK"}` and `$-1` to a nil slot (not `redis:miss` — `Get` does that). Fake `SET` always writes `+OK`. No public `PTTL`. Research: `knowledge/research/ext_redis_set_nx/` (Redis 7.2.16 plus-OK or null bulk; Valkey OK/Nil; Dragonfly SET NX accepted).

## Goals / Non-Goals

**Goals:**

- Transcribe the binding signature, `SET … NX EX` argv, reply map, and existing `exec` retry into `SetNX` next to `Set`.
- Honor NX on the fake so unit tests can prove argv, miss/hit, errors, and pool reuse.
- Prove compiled, Yaegi (new `clientprobe` function plus `LiveVerbs`), and live engines (concurrent SetNX; TTL via `assertLiveTTLPositive`).

**Non-Goals:**

- Probe `/setnx`, Pester, or compose routers.
- Public `PTTL`/`TTL`; changing `Get` miss; validating duration in the client; changing `exec` retry for other verbs.
- Completing README with INCRBY/EXPIREAT/MSetEXAt.
- A new spec folder.

## Decisions

1. **Seam is `SetNX` beside `Set`.** `func (sr *SimpleRedis) SetNX(ctx context.Context, name string, data []byte, duration int64) (bool, error)` in `simpleredis/commands.go`. Wire: one RESP array `SET`, name, data, `NX`, `EX`, decimal duration, via `sr.exec`. Alternative: legacy `SETNX` integer 0/1 — rejected (binding is `SET … NX`). Alternative: new package file — rejected; verbs of this shape live in `commands.go`.

2. **Reply map in SetNX, not in `readReply`.** `len==1` and nil slot → `(false, nil)` (not `redis:miss`); `len==1` and payload `OK` → `(true, nil)`; `exec` error → `(false, err)` (AUTH-class still `redis:noauth`); any other shape → `(false, errIssue)`. `readReply` already drops the type byte, so plus-OK and bulk OK are both payload `OK` (true); plus-QUEUED and integer 1/0 are `errIssue`. Alternative: preserve type byte in the decoder — rejected (structural reshape; Redis SET NX does not emit bulk OK).

3. **Duration `<= 0` is Redis's error.** No client-side check. Fake error path: `startStaticRedis` like `TestSetReturnsReplyError`.

4. **Retry is existing `exec`.** SetNX GoDoc MUST name lost-reply → `false` and `MaxRetries` `-1` for certainty. Do not edit `exec`'s INCR/INCRBY/EVAL sentence unless a one-word SET NX mention is needed for symmetry — bound the ask: SetNX GoDoc is the MUST.

5. **Fake `SET` honors NX.** If argv contains `NX` and the key is already in `store`, do not overwrite; reply `$-1\r\n`. Otherwise write and `+OK`. Always refresh `lastSet`. SET without `NX` stays overwrite (existing `Set` tests).

6. **Tests stay in existing `zzz_` files.** Unit cases in `zzz_commands_test.go`. Yaegi: new function in `clientprobeSrc` + `TestYaegi_SetNX`; also add SetNX to `LiveVerbs`. Live: subtest in `runLiveCommandsBackend`. Zero-value row in `TestZeroValueExportedMethodsDoNotPanic`. N=16, 4 if `raceDetectorOn`. TTL: `assertLiveTTLPositive`, not a PTTL verb.

7. **Docs named by the ticket.** Package comment, `Close` GoDoc, README SimpleRedis (SET NX only). Language in `knowledge/devdocs/std_go_simpleredis.md` waits for devdocsimpact.

8. **FindSpecHost.** Fold into `std_go_simpleredis_resp-commands` (high) and `std_go_simpleredis_live-e2e` (high). Candidates `std_go_simpleredis_tcp-session` unchanged. Probe requirement "each public verb SHALL be one path" is left stale on purpose (explore; another ticket).

## Risks / Trade-offs

- [Lost SET NX reply then retry returns `false`] → Accepted; GoDoc + `MaxRetries` `-1`. Same class as INCR double-apply.
- [`$-1` is miss on Get and false on SetNX] → Binding; tests pin `errors.Is` miss is false for SetNX abort.
- [Dragonfly/Valkey reply bytes not measured here] → Official docs + live e2e on CI engines; unit tests use the fake/`startStaticRedis`.
- [Probe SHALL "one path per public verb" becomes stale] → Bound the ask; no `/setnx` in this change.

## Migration Plan

Additive public method. Existing `Set` callers compile unchanged. Rollback is revert. No module tag in this change.

## Open Questions

None. Proceed policies live on `devstate/explore.md`.
