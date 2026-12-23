# Tasks

## 1. API

- [x] 1.1 Add `outageSince` to `Limiter`, set it in `rememberOutageLocked` on the first failure after a success, clear it with the stored error in `clearOutageLocked` (GET and flush success). Route the flush failure through `rememberOutageLocked`.
- [x] 1.2 Add `Limiter.Outage()`: read under `l.mu`, no Redis call.

## 2. Tests

- [x] 2.1 `windowcounter/zzz_outage_test.go`: flush failures keep the start and a flush success ends it; a GET failure starts it and a GET after `sync_rate` ends it; a dead Redis behind a nil-error buffered Take; exact mode stores nothing.
- [x] 2.2 `TestYaegi_BufferedOutage`: buffered Take on a dead Redis under Yaegi, stdlib only, returns a nil error and `Outage()` reports it.

## 3. Docs

- [x] 3.1 `README.md` and `knowledge/devdocs/std_go_windowcounter.md` describe `Outage`.

## 4. Local gate

- [x] 4.1 `go vet` and `go test -short -count=1` on every package, `golangci-lint run ./windowcounter/...`.
