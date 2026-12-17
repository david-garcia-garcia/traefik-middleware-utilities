## Motivation
Not yet.

## Implementation
Not yet.

## What this changes
**Operators.** None.

**Admin users.** None.

**Developers.** None.

**End users.** None.

## Merge readiness
In progress. 0 items remain.

Priority: unknown — motivation not written
Reviewed head: d8bca88c
Owner decision: Required. See Explore Decisions.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 1/6 | Not ready |
| CI proof | 1/6 | not seen |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-17-simpleredis-setnx pushed | `git` |
| OpenSpec | none | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/130 | pr-host |
| CI | not seen | caller omitted CI snapshot |
| Local tests | none | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
None.

## Deviations from the ask
- taken: Live E2E afirma «TTL is set (PTTL > 0)». → el helper live existente `assertLiveTTLPositive` (`TTL` segundos vía Eval). — `simpleredis/zzz_simpleredis_e2e_test.go (assertLiveTTLPositive)` — honrar PTTL añade un verbo público o un comando crudo; el cliente no tiene PTTL; el helper ya prueba expiry > 0 en Set/Expire/MSetEX. El job (TTL puesto) sobrevive.. Requester: not asked.


## Follow-up issues
None.

## How this fits together
Ticket 2026-12-17-simpleredis-setnx on branch 2026-12-17-simpleredis-setnx targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/130; CI not seen.

## Explore Decisions
| Question | Rank | Decision | By |
| --- | --- | --- | --- |
| ¿Dragonfly y Valkey responden a `SET … NX EX` siempre `+OK` / `$-1` RESP2, u otra forma? | additive asked — el mapeo de SetNX es un método nuevo; Design Reply nombra `+OK` y null bulk `$-1` | assumed — mismo contrato Redis (simple-string OK o null). Matriz Dragonfly lista SETNX y SET sin NX entre los flags missing (solo IF*). Valkey hereda SET NX. Live e2e lo prueba cuando hay motor; skip si `SIMPLEREDIS_LIVE_*` unset. | explore |


## Findings
None.

## Axis review
None.

## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | none | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | d8bca88c1e79d8f7d61d6e14bfb5c84c59aa401a | Card must match the branch you measured |

### Stored data model
None.
