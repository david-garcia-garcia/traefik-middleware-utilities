# Requirement
IssueKey: 2026-12-26-answerwriter

## Problem
A middleware that answers a request itself writes to the client with no time limit unless the operator sets one in Traefik. A client that stops reading keeps the request, its goroutine and the page in memory. crowdsec-bouncer-traefik-plugin has a writer for this in its own tree; traefik-geoblock has the same need and none.

## Current (code)
- A writer for a middleware's own responses: not found
- Any use of `http.ResponseController` in a library package: not found
- Yaegi proof pattern (package sources copied into a GOPATH, stdlib symbols only) — `backendbackoff/zzz_gate_yaegi_test.go`

## Desired
1. Package `answerwriter`: `New`, `Writer`, `Finish`, `Controller`, `CutTimeout`, `CutClosed`, with the behavior of the plugin's package.
2. A timeout of zero or less sets no deadline.
3. Docs limit it to responses the middleware writes itself.
4. Proven compiled and under Yaegi.

## Affected
- New package `answerwriter/`, `README.md`, `knowledge/devdocs/`, a new spec.

## Out of scope
- A limit of simultaneous responses.
- Reading WAF responses.
- The setting, its default, and how a middleware logs a cut response.

## Unknowns
- What clearing the deadline protects.

## Tensions
- none
