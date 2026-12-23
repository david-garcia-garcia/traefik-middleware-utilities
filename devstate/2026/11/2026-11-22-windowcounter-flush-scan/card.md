## Motivation
Con `syncRate > 0`, `windowcounter` cuenta los hits en memoria y un temporizador los envía a Redis. En cada tick, el flush recorre dos veces todas las ventanas en memoria con el lock del `Limiter` cogido: una para buscar hits pendientes y otra para borrar las caducadas. Lo hace aunque no haya nada que enviar ni que borrar.

Mientras dura el recorrido, todos los Take y Peek de ese `Limiter` esperan, sea cual sea su clave. Con un límite por IP, el número de ventanas lo decide quien llama: basta con rotar direcciones. Con 200 000 ventanas y `syncRate` de 20 ms, el 1 % de los Take más lentos tarda más de 10 ms compilado y más de 58 ms en Yaegi, y el caudal en Yaegi cae a la tercera parte que con 10 000.

Priority: P2 — dolor real de operador y usuario final, con radio de impacto limitado

## Implementation
El flush deja de recorrer todas las ventanas:

- `dirty` guarda solo las ventanas con hits sin enviar. Take añade una al pasar de 0 a 1 hit pendiente; el flush la quita cuando Redis confirma todos.
- `expiry` lista las claves por el segundo en que caducan. La poda mira solo los segundos vencidos. Una ventana vencida con hits pendientes se conserva y se revisa en el siguiente flush.

Son 55 líneas añadidas y 15 quitadas en `limiter.go`, con dos funciones nuevas pequeñas (`setExpireLocked`, `pruneLocked`). Sustituye a una versión anterior de esta rama con cubos de mapas y tres helpers: rindió igual bajo carga y tenía más código. Admisión, scripts de Redis, lotes de 256 y comportamiento en outage no cambian.

**Prueba de carga.** Redis 7 real, `syncRate` 20 ms, ventana de 1 minuto, 1000 claves legítimas más clientes que estrenan clave en cada petición; 6 núcleos, tres pasadas de 4 s alternando versiones. Rango de las tres pasadas:

| Modo | Ventanas vivas | Espera del lock p99, antes | después | Take p99, antes | después | Takes legítimos/s, antes | después |
|---|---:|---:|---:|---:|---:|---:|---:|
| Compilado | 10 000 | 0,42-0,52 ms | 0,02-0,04 ms | 1,0-1,3 ms | 0,3-0,5 ms | 22 400-23 100 | 23 100-25 000 |
| Compilado | 200 000 | 5,8-6,5 ms | 0,03-0,04 ms | 10,2-12,9 ms | 0,3-0,4 ms | 14 800-16 800 | 23 500-24 900 |
| Compilado | 1 000 000 | 37-50 ms | 0,03-0,05 ms | 74-93 ms | 0,3-0,4 ms | 4 500-5 500 | 23 100-24 800 |
| Yaegi | 10 000 | 2,0-2,5 ms | 1,0-1,1 ms | 4,3-4,8 ms | 1,8-2,1 ms | 7 200-7 700 | 7 700-8 100 |
| Yaegi | 50 000 | 6,5-7,3 ms | 0,9-1,0 ms | 12,8-14,2 ms | 1,7-1,8 ms | 5 500-5 800 | 7 900-8 300 |
| Yaegi | 200 000 | 34-44 ms | 0,8-0,9 ms | 59-73 ms | 1,8-3,0 ms | 1 900-2 400 | 7 600-8 100 |

**Prueba de estrés.** 20 000 claves con ventanas de 2 s que caducan durante la prueba, sin pausa entre peticiones: la suma en Redis coincide con los Takes hechos en las 6 ejecuciones de esta versión (unos 460 000-513 000 compilado y 47 000-52 000 en Yaegi por ejecución).

**Límites.** Con 10 000 ventanas el caudal apenas cambia; la mejora importa a partir de decenas de miles. El mapa sigue sin tope de memoria (deuda ya anotada).

**Revisión.** Los informes de `## Axis review` son de la versión anterior de esta rama; no se han repetido por ejes sobre la versión simplificada. Sobre esta se han pasado tests, detector de carreras, lint, carga y estrés.

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** None.
**End users.** None.

## Merge readiness
Ready for review. 1 items remain.

Priority: P2 — dolor real de operador y usuario final, con radio de impacto limitado
Reviewed head: 16409262
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51280472325 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-11-22-windowcounter-flush-scan pushed | `git` |
| OpenSpec | windowcounter-flush-dirty-index | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/120 | pr-host |
| CI | build 51280472325 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51280472325 | https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51280472325 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
None.

## Deviations from the ask
None.

## Follow-up issues
- [ ] [`Close` drops hits taken while a flush tick is in flight](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/knowledge/debt/2026-12-23-windowcounter-close-drops-late-hits.md) — `Close` during an in-flight flush drops the hits taken after that flush copied its deltas; `master` does the same.


## How this fits together
Ticket 2026-11-22-windowcounter-flush-scan on branch 2026-11-22-windowcounter-flush-scan targeting master; PR https://github.com/david-garcia-garcia/traefik-middleware-utilities/pull/120; CI build 51280472325 succeeded https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/runs/51280472325.

## Explore Decisions
None.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_standards.md) — 0 total, 0 pending, 0 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_nitpicks.md) — 2 total, 0 pending, 2 completed
[Spec](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_spec.md) — 0 total, 0 pending, 0 completed
[Scope](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_performance.md) — 0 total, 0 pending, 0 completed
[Dead](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-middleware-utilities/blob/2026-11-22-windowcounter-flush-scan/devstate/2026/11/2026-11-22-windowcounter-flush-scan/codereview_coverage.md) — 3 total, 0 pending, 3 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | none | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | 16409262df4dda686d7ae6f9a03323786e96f26a | Card must match the branch you measured |

### Stored data model
None.
