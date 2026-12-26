## Why

A middleware that answers a request itself (a ban page, a challenge, an error) writes to the client with no time limit unless the operator sets one in Traefik. A client that stops reading keeps the request, its goroutine and the page in memory. crowdsec-bouncer-traefik-plugin solved this in its own tree, and traefik-geoblock has the same need. The details are easy to copy wrong: when to set the deadline, why to flush, and what Yaegi hides from `net/http`.

## What Changes

- New package `answerwriter`: `New(rw, timeout)`, `Writer`, `Finish`, `Controller`, and the results `CutTimeout` and `CutClosed`.
- Unlike the plugin's package, a timeout of zero or less sets no deadline instead of cutting the response at once.
- Additive. No other package changes.

## Capabilities

### New Capabilities

- `std_go_answerwriter_write-deadline`: write one response under a deadline and report whether the client got it.

### Modified Capabilities

- None.

## Impact

- `answerwriter/writer.go`, tests compiled and under Yaegi.
- Docs: `README.md`, `knowledge/devdocs/std_go_answerwriter.md`.
