# Explore

## Concepts

FEATURE: método público `SetNX` en `simpleredis.SimpleRedis`. El diseño es vinculante (firma, `SET … NX EX`, mapeo de respuesta, retry de `exec`, listas de comandos). Explore no rediseña.

Unidades que este cambio toca:

| Unidad | Path | Job |
|---|---|---|
| `SetNX` (nuevo) | `simpleredis/commands.go` (junto a `Set`) | `SET name data NX EX duration` atómico; `(bool, error)`. |
| `Set` | `simpleredis/commands.go` | Hermano: `SET name data EX duration`; solo `error`; ignora payload `+OK`. No migrar callers. |
| `exec` | `simpleredis/commands_exec.go` | Pool, `CommandTimeout`, retry. SetNX llama; no se cambia la política. GoDoc de `exec` ya nombra INCR/INCRBY/EVAL double-apply; SetNX GoDoc debe nombrar el `false` tras reply perdida. |
| `readReply` | `simpleredis/resp.go` | `+OK` → `[][]byte{"OK"}`; `$-1` → `[][]byte{nil}` (no `redis:miss` en el lector); `-ERR` → error. No se cambia. |
| `Get` | `simpleredis/commands.go` | `values[0]==nil` → `redis:miss`. SetNX no reusa ese mapeo. |
| Fake `SET` | `simpleredis/zzz_fake_redis_test.go` (`commandReply` case `"SET"`) | Hoy siempre escribe y responde `+OK`. Tests unitarios de NX no pasan sin honrar `NX` y `$-1`. |
| `lastSetCommand` / `connections` | `simpleredis/zzz_fake_redis_test.go` | Argv `SET k v NX EX 60` y reuso de pool. |
| Comentario de paquete + GoDoc `Close` | `simpleredis/simpleredis.go` | Listas de verbos sin SET NX / SetNX. |
| README sección SimpleRedis | `README.md` | Lista GET/MGET/SET/DEL/INCR/EXPIRE/EVAL/MSetEX; añadir SET NX, no alinear INCRBY/EXPIREAT/MSetEXAt. |
| Yaegi `clientprobeSrc` | `simpleredis/zzz_yaegi_test.go` | RoundTrip / IncrAndEval / MSetEX / `LiveVerbs`. Ningún caso SetNX. |
| Live verbs | `simpleredis/zzz_commands_e2e_test.go` (`TestLive_Commands`, `runLiveCommandsBackend`) | Gate `runForEachLiveEngine` Redis/Dragonfly/Valkey. |
| `assertLiveTTLPositive` | `simpleredis/zzz_simpleredis_e2e_test.go` | TTL vía Eval (`ttlScript`); no hay verbo `PTTL`. |
| Tabla zero-value | `simpleredis/zzz_not_from_new_test.go` | Un row por verbo público. |
| Probe HTTP | `e2e/simpleredisprobe/plugin.go` | Un path por verbo. Fuera de alcance inferido. |
| Catálogo live | `openspec/specs/std_go_simpleredis_resp-commands/spec.md` | Requirement Set con EX; lista de verbos públicos; Yaegi Init Get Set Del. Sin SetNX. |
| Live e2e spec | `openspec/specs/std_go_simpleredis_live-e2e/spec.md` | Verbos live compilados e interpretados. Sin SetNX. |
| Devdoc | `knowledge/devdocs/std_go_simpleredis.md` | Language lista `Set` with EX, no SetNX. Produce: nada en explore (el método aún no existe). |

```
  caller  SetNX(ctx, name, data, duration)
                │
                ▼
         commands.go  argv SET, name, data, NX, EX, decimal duration
                │
                ▼
              exec  (pool, CommandTimeout, MaxRetries — sin cambio)
                │
                ▼
            readReply
         ┌──────┼──────────────┐
         ▼      ▼              ▼
      +OK    $-1            -ERR …
    ["OK"]  [nil]         (false, err)
    true     false          AUTH-class → redis:noauth
```

Call sites que importan:

- `func (sr *SimpleRedis) SetNX`: **0** (`not found`). Roots: `simpleredis/`, `e2e/simpleredisprobe/`, `tokenbucket/`, `windowcounter/`, `README.md`, `openspec/specs/`, `knowledge/devdocs/`, `knowledge/research/`.
- `Set` de producción (no tests): **2** en `e2e/simpleredisprobe/plugin.go` (health + `serveSet`). `tokenbucket/` y `windowcounter/` producción: **0** `.Set(`. No se migran.
- Fake case `"SET"`: **1** (`zzz_fake_redis_test.go` `commandReply`).
- `exec`: **1** definición; todos los verbos pasan por ahí; no se edita.
- `assertLiveTTLPositive`: **1** definición, **5** llamadas (`zzz_commands_e2e_test.go` ×3, `zzz_commands_msetex_e2e_test.go` ×2). Roots: `simpleredis/`.
- `LiveVerbs`: **1** función; **1** caller (`zzz_yaegi_e2e_test.go` `TestYaegiLive_Engines`).
- Tabla `TestZeroValueExportedMethodsDoNotPanic`: **11** verbos.
- Probe `switch pathCase`: **1** (`case "set"` y hermanos); no se añade `setnx`.

Reproduce: path run para el hueco; live `SET NX` **not reproduced**.

- `rg` / `func (sr *SimpleRedis) SetNX`: not found en el paquete.
- `go test -short -count=1 ./simpleredis/ -run 'TestSetSendsExpire|TestSetReturnsReplyError|TestGetNullBulkIsMiss|TestZeroValueExportedMethodsDoNotPanic'`: **PASS** (0.117s). `Set` envía `SET k v EX 60`; `$-1` en Get es `redis:miss`; zero-value no incluye SetNX.
- Live Redis/Dragonfly/Valkey `SET … NX EX`: **not reproduced** (`SIMPLEREDIS_LIVE_*` unset en esta máquina). Forma de respuesta: docs oficiales Redis (abajo), no un motor vivo aquí.

Hechos externos:

- Oficial Redis SET ([redis.io SET](https://redis.io/docs/latest/commands/set/), fetch 2026-12-17): `NX` = set only if missing; `EX seconds` = positive integer; return **simple-string OK** if executed, **null** if NX/XX condition not met. IF* son Redis 8.4 y no son NX.
- In-tree `knowledge/research/ext_redis_resp_bulk-string/`: null bulk RESP2 es `$-1\r\n`.
- In-tree `knowledge/research/ext_dragonfly_msetex/` (compatibility-string): familia String incluye **SETNX**; SET “Partially supported” solo por flags IF* (no por NX/EX).
- SETNX legado es integer `:0`/`:1`. El binding usa `SET … NX`, no el verbo SETNX. Un `:1` en SetNX es `redis:issue?`.
- Upstream maxlerebourg/simpleredis#8 (citado en requirement; Incr ya existe aquí).

`tokenbucket/` / `windowcounter/`: fuera de alcance. Identidad (client address, user, tenant, Host, trust hop): este trabajo no la reconstruye.

## Decisions

- Seam: `func (sr *SimpleRedis) SetNX(ctx context.Context, name string, data []byte, duration int64) (bool, error)` en `simpleredis/commands.go` junto a `Set`. Wire: un array RESP `SET`, name, data, `NX`, `EX`, duration decimal, vía `sr.exec`.
- Respuesta en SetNX, sin tocar `readReply`: `len==1` y `values[0]==nil` → `(false, nil)` (no `redis:miss`); `len==1` y payload `"OK"` → `(true, nil)`; error de `exec` → `(false, err)` (AUTH-class sigue `redis:noauth`); cualquier otra forma → `(false, errIssue)`.
- `duration <= 0`: sin validar en cliente; el `-ERR` de Redis (p. ej. invalid expire) sale igual que en `Set`. Fake unitario: `startStaticRedis` como `TestSetReturnsReplyError`.
- Retry: el `exec` existente. GoDoc de SetNX MUST decir que un SET NX aplicado cuya respuesta se pierde puede devolver `false` en el retry; certeza = `MaxRetries` `-1`. No se cambia la política de otros verbos.
- Fake: extender `commandReply` case `"SET"`: si argv contiene `NX` y la clave existe, no sobrescribir y responder `$-1\r\n` (`bulk` ya emite eso). Si no, escribir y `+OK`. Seguir rellenando `lastSet`.
- Tests unitarios: en `zzz_commands_test.go` (prefijo `zzz_` ya; no hace falta fichero nuevo). Missing → true + argv `SET k v NX EX 60`; existing → false y valor intacto; error verbatim; status no-OK → `redis:issue?`; un pooled conn (`connections()==1`). Fichero nuevo solo si se crea otro: `zzz_*_test.go`.
- Yaegi: función nueva en `clientprobeSrc` (true luego false contra fake compilado) + `TestYaegi_SetNX` en `zzz_yaegi_test.go`. También añadir SetNX a `LiveVerbs` (es el set público interpretado live; 1 caller).
- Live e2e: subtest en `runLiveCommandsBackend` (mismo `runForEachLiveEngine`). N concurrentes (pregunta abajo). TTL: `assertLiveTTLPositive`, no un verbo PTTL.
- Docs pedidas: comentario de paquete, GoDoc `Close`, README SimpleRedis (solo añadir SET NX).
- Hermanos del verbo nuevo (misma tabla, no scope extra): row SetNX en `TestZeroValueExportedMethodsDoNotPanic`.
- Rechazado: verbo Redis `SETNX` integer 0/1 (el binding es `SET … NX`).
- Rechazado: cambiar `Get` para que `$-1` deje de ser `redis:miss`.
- Rechazado: validar `duration` en cliente; cambiar retry de `exec`; exponer `PTTL`/`TTL`.
- Rechazado: path HTTP `/setnx` en el probe / Pester (Out of scope inferido; Tests nombra fake/Yaegi/live Go).
- Rechazado: preservar el type byte en `readReply` para distinguir `+OK` de bulk `"OK"` — reshaping estructural del decoder; Redis SET NX no emite bulk OK.
- Rechazado: completar README con INCRBY/EXPIREAT/MSetEXAt.
- Live contract: `openspec/specs/std_go_simpleredis_resp-commands` (y lista de verbos en `std_go_simpleredis_live-e2e`). No es `no live contract`. Propose transcribe un ADDED SetNX ahí; no carpeta nueva.

## Open questions

- Q: ¿Dragonfly y Valkey responden a `SET … NX EX` siempre `+OK` / `$-1` RESP2, u otra forma?
  Rank: additive asked — el mapeo de SetNX es un método nuevo; Design Reply nombra `+OK` y null bulk `$-1`
  Decision: assumed — mismo contrato Redis (simple-string OK o null). Matriz Dragonfly lista SETNX y SET sin NX entre los flags missing (solo IF*). Valkey hereda SET NX. Live e2e lo prueba cuando hay motor; skip si `SIMPLEREDIS_LIVE_*` unset.
  By: explore

- Q: ¿El e2e live debe llamar `PTTL` o reutilizar `assertLiveTTLPositive` (`TTL` vía Eval)?
  Rank: additive incidental — aserción de un test nuevo; Tests nombra «TTL is set (PTTL > 0)» y no un verbo público PTTL (Out of scope inferido)
  Decision: assumed — `assertLiveTTLPositive` (1 def, 5 callers en `simpleredis/`). El job (expiry > 0) sobrevive. Ver `devstate/deviations.md`.
  By: explore

- Q: ¿Qué N de goroutines concurrentes en el e2e live?
  Rank: additive asked — Tests nombra «N concurrent SetNX on one fresh key»
  Decision: assumed — N=16, 4 si `raceDetectorOn`, igual que `TestConcurrentMSetEXUnknownCommandFallback`. Una clave fresca; exactamente un `true`; el resto `false` sin error. Default `PoolSize` 8, así 16 contiende.
  By: explore

- Q: ¿El caso Yaegi entra como función nueva en `clientprobeSrc` o se añade a `LiveVerbs`?
  Rank: additive asked — Tests nombra un caso SetNX true-then-false en `zzz_yaegi_test.go`
  Decision: assumed — función nueva en `clientprobeSrc` + `TestYaegi_SetNX` contra fake (letra del Tests). Además SetNX en `LiveVerbs` (1 función, 1 caller `TestYaegiLive_Engines`): es el set público interpretado live (`std_go_simpleredis_live-e2e`, devdoc Key files).
  By: explore

- Q: ¿Propose añade un Requirement SetNX al catálogo `openspec/specs/std_go_simpleredis_resp-commands`?
  Rank: additive incidental — contrato añadido en spec live existente; el ticket nombra comentario de paquete / Close / README, no un spec id
  Decision: assumed — sí: ADDED Requirement SetNX (firma, wire NX EX, `+OK`/`$-1` no miss, error, retry GoDoc) y MODIFIED listas de verbos públicos / Interpreter tests en `std_go_simpleredis_resp-commands`; live-e2e lista el concurrente. No carpeta nueva. No path de probe.
  By: explore

- Q: ¿Un status no-OK (`+QUEUED`) o un bulk `"OK"` frente a `+OK`?
  Rank: additive asked — Design Reply: cualquier otra forma → `redis:issue?`
  Decision: resolved — `readReply` tira el type byte: `+OK` y `$2\r\nOK` son ambos `[][]byte{"OK"}`. SetNX trata `len==1` y `"OK"` como true; slot nil como false; `+QUEUED` → `"QUEUED"` → `errIssue`; `:1` (SETNX legado) → `"1"` → `errIssue`. No se cambia `readReply`. Evidencia: `simpleredis/resp.go` `readReply` cases `+`/`$`.
  By: explore

- Q: ¿El probe Traefik gana `/setnx` porque el spec dice un path por verbo público?
  Rank: additive incidental — path nuevo; Tests no nombra probe; prepare lo listó como Out of scope inferido
  Decision: assumed — no path, no Pester. Bound the ask. El SHALL «each public verb SHALL be one path» queda desfasado hasta otro ticket.
  By: explore
