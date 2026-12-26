# Design

## Decisions

- **One writer per response.** It implements `http.ResponseWriter`, so `http.Error` and templates write into it. The next handler gets the original writer.
- **The deadline starts with the response**, not with the request, so a slow lookup before the page does not consume it.
- **Set after `WriteHeader`.** Traefik's router `writeTimeout` sets its own deadline on that call and would replace an earlier one.
- **Flush inside the deadline.** `net/http` sends a small response after the handler returns. Without the flush, `Finish` could not tell that the client did not get it.
- **Then clear.** A middleware in front, such as Traefik `errors`, may still write on the same connection. `net/http` clears the deadline between requests by itself.
- **After a failure the deadline stays.** That connection or stream is not reused.
- **`Write` never fails.** Call sites do not handle client errors; `Finish` reports them once. HTTP/2 reports an expired deadline as a closed stream, so the clock decides between the two results.
- **`Controller` instead of `Unwrap`.** `net/http` does not see an `Unwrap` method of a type that Yaegi interprets.

## Risks

- The flush turns a small HTTP/1.1 response into a chunked one unless the caller sets `Content-Length`.
- The writer bounds the time of one response, not how many are written at once.
- It relies on `SetWriteDeadline` of the client writer. Where that is not supported, the response is written without a limit.
