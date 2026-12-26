## Motivation
Some middlewares answer a request themselves: a ban page, a challenge, an error. They write that page with no time limit unless the operator sets one in Traefik. A client that asks for the page and stops reading keeps the request, its goroutine and the page in memory.

crowdsec-bouncer-traefik-plugin solved this inside its own tree. traefik-geoblock writes a ban page and has no limit. The solution has several details that are easy to copy wrong, and some only fail under Yaegi.

Priority: P2 — a few clients can hold memory on a proxy that does not set `writeTimeout`, and a workaround exists

## Implementation
New package `answerwriter`, moved from the plugin. `New(rw, timeout)` returns a response writer. It sets a write deadline when the response starts. `Finish` flushes inside the deadline, clears it, and returns `timeout` or `closed` when the client did not get the whole response. The next handler keeps the original writer.

Two differences from the plugin's package:
- A timeout of zero or less sets no deadline. In the plugin it would cut the response at once.
- The reason written for clearing the deadline was wrong. `net/http` already clears it between requests. The clear is needed when a middleware in front writes later, and a test now covers that.

Tested on real servers, compiled and under Yaegi v0.16.1: an HTTP/1.1 client that never reads, an HTTP/2 client with a window of 0, and a handler in front that writes after the deadline. The tests fail when the flush or the clear is removed. This repository does not run the package inside Traefik; the plugin does.

Limits: it does not limit how many responses are written at once. From a Yaegi plugin the deadline works on Traefik v3.7.17 and later.

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** New package `answerwriter`. Use it only for responses the middleware writes itself, and always call `Finish`.
**End users.** None.

## Merge readiness
Ready for review. 0 items remain.

Priority: P2 — a few clients can hold memory on a proxy that does not set `writeTimeout`, and a workaround exists
Reviewed head: 018e4d41
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51912346415 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-26-answerwriter pushed | `git` |
| OpenSpec | add-answerwriter | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/137 | pr-host |
| CI | build 51912346415 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51912346415 | https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51912346415 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [std_go_answerwriter_write-deadline](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/openspec/changes/archive/2026-12-26-add-answerwriter/proposal.md) — added

Completed:
- [std_go_answerwriter_write-deadline](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/openspec/specs/std_go_answerwriter_write-deadline/spec.md) — added


## Deviations from the ask
None.

## Follow-up issues
None.

## How this fits together
Ticket 2026-12-26-answerwriter on branch 2026-12-26-answerwriter targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/137; CI build 51912346415 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51912346415.

## Explore Decisions
None.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_standards.md) — 0 total, 0 pending, 0 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_nitpicks.md) — 1 total, 0 pending, 1 completed
[Spec](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_spec.md) — 0 total, 0 pending, 0 completed
[Scope](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_performance.md) — 0 total, 0 pending, 0 completed
[Dead](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-26-answerwriter/devstate/2026/12/2026-12-26-answerwriter/codereview_coverage.md) — 1 total, 0 pending, 1 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 2 added / 0 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | 018e4d41e444684638ca69db51e43a6cbb12fa68 | Card must match the branch you measured |

### Stored data model
None.
