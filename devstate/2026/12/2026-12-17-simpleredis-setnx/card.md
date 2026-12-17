## Motivation
Quien usa Set para un lease (escribir una clave con TTL y asumir que es el único poseedor) no tiene un «solo si falta». Set siempre pisa: `SET name data EX duration`. Incr e IncrBy ya existen; el verbo atómico de existencia no. Upstream añadió SetNX para sustituir GET-luego-SET; aquí no estaba.

Sin él, dos llamadas concurrentes hacen GET, las dos ven ausencia, las dos hacen Set, y las dos creen haber adquirido. Redis ofrece eso en un solo comando (`SET … NX EX`: `+OK` o `$-1`). Este cliente no lo enviaba.

Dejarlo así no rompe los limitadores de este árbol (tokenbucket y windowcounter no toman leases así). Quien construya un lock o un lease sobre SimpleRedis no puede hacerlo atómico: el rodeo GET-luego-Set compite.

Priority: P3 — contrato público que faltaba y su prueba; sin daño actual a operadores ni usuarios finales

## Implementation
Se añade SetNX junto a Set, con la firma `SetNX(ctx, name, data, duration) (bool, error)`. Un array RESP `SET`, name, data, `NX`, `EX` y la duration en decimal pasa por el `exec` existente (pool, CommandTimeout, la misma política de reintento). No se toca `readReply`.

El mapeo vive en el método: un slot `OK` es `(true, nil)`; un slot nil (`$-1`) es `(false, nil)` y no es `redis:miss` (Get sí traduce nil a miss; SetNX no); un error de `exec` es `(false, err)` y AUTH-class sigue `redis:noauth`; cualquier otra forma (status no-OK, entero `1`/`0` del SETNX legado) es `(false, redis:issue?)`. Duration `<= 0` no se valida en cliente: sale el error de Redis, igual que en Set. El GoDoc de SetNX nombra que un SET NX aplicado cuya respuesta se pierde puede devolver `false` en el reintento; la certeza es MaxRetries `-1`. No se cambia la política de los otros verbos.

El fake SET honra NX: si la clave existe no pisa y responde `$-1`; si no, escribe y `+OK`. Las pruebas cubren missing luego existing (argv `SET k v NX EX 60`, valor intacto, no `redis:miss`, una conexión del pool), error de Redis tal cual, `+QUEUED` e integer `1`/`0` como `redis:issue?`, la fila zero-value, Yaegi true-luego-false más SetNX en LiveVerbs, y e2e live concurrente (16 goroutines, 4 con el race detector: exactamente un `true`; TTL con el helper Eval que ya había). El comentario de paquete, el GoDoc de Close y la sección SimpleRedis del README nombran SET NX / SetNX. El contrato queda en el delta del change (`std_go_simpleredis_resp-commands` y `std_go_simpleredis_live-e2e`).

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** SimpleRedis gana `SetNX(ctx, name, data, duration) (bool, error)` (`SET … NX EX`): `true` si esta llamada escribió, `false` con error nil si la clave ya existía (no es `redis:miss`), error de Redis como Set, otra forma `redis:issue?`; un reintento tras respuesta perdida puede devolver `false` y la certeza es MaxRetries `-1`; Set no cambia.
**End users.** None.

## Merge readiness
Ready for review. 0 items remain.

Priority: P3 — contrato público que faltaba y su prueba; sin daño actual a operadores ni usuarios finales
Reviewed head: 2f06bb0c
Owner decision: Required. See Explore Decisions.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/49967172090 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-17-simpleredis-setnx pushed | `git` |
| OpenSpec | simpleredis-setnx | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/130 | pr-host |
| CI | build 49967172090 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/49967172090 | https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/49967172090 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [std_go_simpleredis_live-e2e](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/openspec/changes/archive/2026-12-17-simpleredis-setnx/proposal.md) — modified
- [std_go_simpleredis_resp-commands](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/openspec/changes/archive/2026-12-17-simpleredis-setnx/proposal.md) — modified

Completed:
- [std_go_simpleredis_live-e2e](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/openspec/specs/std_go_simpleredis_live-e2e/spec.md) — modified
- [std_go_simpleredis_resp-commands](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/openspec/specs/std_go_simpleredis_resp-commands/spec.md) — modified


## Deviations from the ask
- taken: Live E2E afirma «TTL is set (PTTL > 0)». → el helper live existente `assertLiveTTLPositive` (`TTL` segundos vía Eval). — `simpleredis/zzz_simpleredis_e2e_test.go (assertLiveTTLPositive)` — honrar PTTL añade un verbo público o un comando crudo; el cliente no tiene PTTL; el helper ya prueba expiry > 0 en Set/Expire/MSetEX. El job (TTL puesto) sobrevive.. Requester: not asked.


## Follow-up issues
None.

## How this fits together
Ticket 2026-12-17-simpleredis-setnx on branch 2026-12-17-simpleredis-setnx targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/130; CI build 49967172090 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/49967172090.

## Explore Decisions
| Question | Rank | Decision | By |
| --- | --- | --- | --- |
| El e2e live llama PTTL o reutiliza assertLiveTTLPositive (TTL via Eval)? | additive incidental — asercion de un test nuevo; Tests nombra TTL is set (PTTL greater than 0) y no un verbo publico PTTL (Out of scope inferido) | assumed — reusar assertLiveTTLPositive (1 def, 5 callers en simpleredis/). Expiry greater than 0 sigue valiendo. Ver deviations.md. | propose |


## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_standards.md) — 0 total, 0 pending, 0 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_nitpicks.md) — 0 total, 0 pending, 0 completed
[Spec](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_spec.md) — 0 total, 0 pending, 0 completed
[Scope](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_performance.md) — 0 total, 0 pending, 0 completed
[Dead](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-12-17-simpleredis-setnx/devstate/2026/12/2026-12-17-simpleredis-setnx/codereview_coverage.md) — 1 total, 0 pending, 1 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 0 added / 4 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | 2f06bb0c9865d3623e5c5244efd97d2ead7b1be4 | Card must match the branch you measured |

### Stored data model
- Redis: `SetNX` escribe en el motor `SET name data NX EX duration` sobre la clave `name` que pasa el llamador. Si la clave no existe, el motor guarda `data` con caducidad `EX`; si ya existe, no hay escritura.
