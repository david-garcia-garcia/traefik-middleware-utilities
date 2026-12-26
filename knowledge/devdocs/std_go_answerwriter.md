# Answer writer

## Language

**Own response**:
A response the middleware writes itself instead of calling the next handler: a ban page, a challenge, a redirect, an error.
_Avoid_: using the word for a response of the next handler

**Cut**:
What `Finish` returns for a response the client did not receive whole: `CutTimeout` when the write deadline had passed, `CutClosed` when the client left before it. Empty when it is complete.
_Avoid_: reading it as an error to return; expecting a log line from the library

## Overview

Import `github.com/david-garcia-garcia/traefik-middleware-utilities/answerwriter`. One `Writer` per own response. It sets a write deadline when the response starts, and `Finish` flushes inside it and clears it. The library does not log, does not choose the timeout, and does not limit how many responses are written at once.

## How to use

- `New(rw, timeout)`, write the page, `Finish()`. The timeout counts from the status, not from the request. Zero or less sets no deadline.
- Pass the original `rw` to the next handler. The `Writer` would cut downloads and streams and hide their write errors.
- Set the headers before the status. Pass the final status, not a 1xx.
- Build a response controller with `Controller(rw)`: under Yaegi `net/http` does not see an `Unwrap` method of an interpreted type.
- Do not look for a client error at the write site: `Write` never fails.
- Prove with `go test -short ./answerwriter/`. The server tests run compiled and under Yaegi.

## Pattern snippet

```go
answer := answerwriter.New(rw, timeout)
http.Error(answer, "blocked", http.StatusForbidden)
if cut := answer.Finish(); cut != "" {
	logger.Debug("client did not receive the page", "cut", cut)
}
```

## Key files

- `answerwriter/writer.go`
- `answerwriter/zzz_writer_test.go` — order of the calls on a fake client writer
- `answerwriter/zzz_server_test.go` — real servers, compiled and under Yaegi

## Gotchas

- The deadline is set after `WriteHeader`: a Traefik router `writeTimeout` sets its own there and replaces an earlier one.
- The clear is for a middleware in front that writes later, such as Traefik `errors`. `net/http` clears the deadline between requests by itself, so a kept-alive test does not prove the clear.
- After a failed write the deadline stays: that connection or stream is not reused.
- HTTP/2 reports an expired deadline as a closed stream, so `Finish` follows the clock, not the error.
- The flush makes a small HTTP/1.1 response chunked unless the caller sets `Content-Length`.
- From a Yaegi plugin the deadline works on Traefik v3.7.17 and later. `httptest.ResponseRecorder` has none: the response is written without a limit.
