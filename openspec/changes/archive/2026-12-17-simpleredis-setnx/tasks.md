# Tasks

## 1. Fake SET NX

- [x] 1.1 In `simpleredis/zzz_fake_redis_test.go` `commandReply` case `"SET"`: if argv contains `NX` and the key is already in `store`, do not overwrite and reply `$-1\r\n`; otherwise write and `+OK`; always refresh `lastSet`. Verify existing `TestSetSendsExpire` still passes (`go test -short -count=1 ./simpleredis/ -run TestSetSendsExpire`).

## 2. SetNX method and unit tests

- [x] 2.1 Add `SetNX` next to `Set` in `simpleredis/commands.go` with the binding signature, argv `SET name data NX EX duration` through `sr.exec`, and the reply map (`OK` → true, nil slot → false not miss, `-` error → `(false, err)`, other shape → `redis:issue?`). GoDoc MUST name lost-reply `false` and `MaxRetries` `-1`. Verify `go test -short -count=1 ./simpleredis/` compiles the new method.
- [x] 2.2 In `zzz_commands_test.go`: missing key → true and argv `SET k v NX EX 60`; existing key → false and value unchanged (not `redis:miss`); error reply verbatim via `startStaticRedis`; non-OK status → `redis:issue?`; integer 1/0 → `redis:issue?`; one pooled connection (`connections()==1`). Verify `go test -short -count=1 ./simpleredis/ -run 'TestSetNX'`.
- [x] 2.3 Add a SetNX row to `TestZeroValueExportedMethodsDoNotPanic` in `zzz_not_from_new_test.go`. Verify that test still wants `redis:unreachable` with no panic.

## 3. Docs named by the ticket

- [x] 3.1 Add SET NX / SetNX to the package comment and `Close` GoDoc in `simpleredis/simpleredis.go`. Verify those lists name SetNX and do not drop existing verbs.
- [x] 3.2 Add SET NX to the README SimpleRedis section only (do not add INCRBY/EXPIREAT/MSetEXAt). Verify the section lists SET NX.

## 4. Yaegi

- [x] 4.1 Add a new `clientprobeSrc` function that SetNX missing then SetNX same key (true then false) and `TestYaegi_SetNX` in `zzz_yaegi_test.go` against the compiled fake. Verify `go test -short -count=1 ./simpleredis/ -run TestYaegi_SetNX`.
- [x] 4.2 Add SetNX to `LiveVerbs` in `zzz_yaegi_test.go` (true then false on a fresh key; do not break existing verb assertions). Verify the function still returns `"ok"` on the fake path used by compiled callers of `LiveVerbs` helpers, or that `go test -short -count=1 ./simpleredis/ -run TestYaegi_` stays green.

## 5. Live e2e

- [x] 5.1 Add a subtest in `runLiveCommandsBackend` (`zzz_commands_e2e_test.go`): N=16 goroutines (4 if `raceDetectorOn`) SetNX one fresh key; exactly one true; rest false with nil error; `assertLiveTTLPositive` on that key. Verify `go test -short -count=1 ./simpleredis/ -run TestLive_Commands` still skips when live addrs are unset.

## 6. Integration check

- [x] 6.1 Keep change deltas on `std_go_simpleredis_resp-commands` and `std_go_simpleredis_live-e2e` aligned with apply. Verify `openspec validate --change simpleredis-setnx`.
- [x] 6.2 Run `go test -short -count=1 ./simpleredis/` and repo lint (`.golangci.yml`). Verify both pass.

## Workflow follow-up

- Update `knowledge/devdocs/std_go_simpleredis.md` Language (SetNX) in the devdocsimpact phase.
- Archive the change after review requirements are satisfied.
- Do not add probe `/setnx` or Pester in this change.
