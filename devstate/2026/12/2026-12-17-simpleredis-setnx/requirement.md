# Requirement
IssueKey: 2026-12-17-simpleredis-setnx

El texto del solicitante es un diseño de producto completo (`ticket/source.md`, spec del llamante con `issueHost: local`). Se copia íntegro a continuación; las secciones posteriores (`Current (code)`, `Out of scope`, `Unknowns`, `Tensions`) son el análisis de prepare y no sustituyen al spec. El diseño es vinculante: lo decide el tech lead; propose lo transcribe y no lo rediseña.

---

# simpleredis: add SetNX

issueHost: local
issueRef: none
Requirement type: FEATURE (new public method on simpleredis.SimpleRedis).

## Upstream

maxlerebourg/simpleredis#8 (https://github.com/maxlerebourg/simpleredis/pull/8), commit ef1423288d4c8dab0545a981ae57c97d15118faa "add SetNX and Incr". This client already has Incr/IncrBy; it lacks SetNX. Upstream uses it for an atomic lease (replacing a GET-then-SET race).

## Design (binding)

- Signature: `func (sr *SimpleRedis) SetNX(ctx context.Context, name string, data []byte, duration int64) (bool, error)`, next to `Set` in `simpleredis/commands.go`.
- Wire: `SET <name> <data> NX EX <duration>` as one RESP array, through `sr.exec` like every other command (pool, CommandTimeout budget, existing retry policy, existing RESP reader).
- Reply: `+OK` → `(true, nil)`. Null bulk `$-1` (key already exists) → `(false, nil)`; it is NOT `redis:miss`. A Redis error reply → `(false, err)` with the reply text, exactly as `Set` returns it. Any other reply shape (wrong length, unexpected payload) → `(false, redis:issue?)`.
- `duration <= 0` is not validated client side: Redis's own `ERR invalid expire time` reply is returned, same as `Set`.
- Retry: SetNX follows the existing exec retry policy, the same as INCR/INCRBY/EVAL. The GoDoc on SetNX MUST state the consequence: when the first SET NX was applied but its reply was lost and the command is sent again, the retry sees the key and returns `false` for a key this call set. A caller that needs certainty sets MaxRetries to -1.
- Update the command list in the package comment (`simpleredis/simpleredis.go` line 1), the `Close` GoDoc command list, and the simpleredis section of README.md.

## Tests

- Fake-server unit tests (existing fake in `simpleredis/zzz_fake_redis_test.go`; extend its command handling for SET with NX if needed): missing key → true and key stored with the TTL argv `SET k v NX EX 60`; existing key → false and value unchanged; error reply returned verbatim; non-OK status payload → redis:issue?; one pooled connection reused across calls.
- Yaegi: one SetNX case in the existing Yaegi harness (`zzz_yaegi_test.go`) proving true then false interpreted.
- Live E2E (existing gating and `runForEachLiveEngine`, Redis, Dragonfly and Valkey): N concurrent SetNX on one fresh key produce exactly one true; TTL is set (PTTL > 0).
- New test files use the `zzz_` prefix like every other test file in the package.

## Out of scope

Incr (already exists), MGet, any change to the retry policy of other commands, Redis AUTH error mapping (separate PR).

---

## Current (code)

Base: `origin/master` @ `3e73cb9a4b53cbd2505c2ec5a4a564b13753f2c5`.

- `SetNX` — `not found` (ningún `func (sr *SimpleRedis) SetNX` en el paquete).
- `Set` envía `SET <name> <data> EX <duration>` (sin `NX`) y devuelve solo `error`; ignora el payload de `+OK`: `simpleredis/commands.go` (`func (sr *SimpleRedis) Set`).
- `Incr` / `IncrBy` ya existen; el ticket no pide rehacerlos: `simpleredis/commands.go` (`func (sr *SimpleRedis) Incr`, `IncrBy`).
- `exec` reintenta fallos retryable hasta `MaxRetries`; el comentario documenta que INCR/INCRBY/EVAL pueden aplicarse dos veces si se pierde la respuesta: `simpleredis/commands_exec.go` (`func (sr *SimpleRedis) exec`).
- `readReply`: `+OK` → `[][]byte{"OK"}`, err nil; `$-1` → `[][]byte{nil}`, err nil (no `redis:miss` en el lector); `-ERR …` → err con el texto (AUTH-class → `redis:noauth`): `simpleredis/resp.go` (`func readReply`, `func replyError`).
- `Get` traduce `values[0] == nil` a `redis:miss`: `simpleredis/commands.go` (`func (sr *SimpleRedis) Get`).
- `Set` con `duration <= 0` no valida en cliente; el error de Redis llega tal cual: `simpleredis/zzz_commands_test.go` (`TestSetReturnsReplyError`).
- Comentario de paquete lista GET, MGET, SET with EX, DEL, INCR, INCRBY, EXPIRE, EXPIREAT, EVAL, MSetEX, MSetEXAt — sin SET NX: `simpleredis/simpleredis.go` (línea 1).
- GoDoc de `Close` lista Get/Set/Del/MGet/Incr/IncrBy/Expire/ExpireAt/Eval/MSetEX/MSetEXAt — sin SetNX: `simpleredis/simpleredis.go` (`func (sr *SimpleRedis) Close`).
- README sección SimpleRedis: GET, MGET, SET, DEL, INCR, EXPIRE, EVAL, MSetEX — sin SET NX (tampoco lista INCRBY/EXPIREAT/MSetEXAt): `README.md`.
- Fake SET siempre escribe `store[args[1]] = args[2]` y responde `+OK`; no mira `NX`: `simpleredis/zzz_fake_redis_test.go` (`func (f *fakeRedis) commandReply`, case `"SET"`).
- `lastSetCommand` / `connections` ya sirven para argv y reuso de pool: `simpleredis/zzz_fake_redis_test.go`.
- Harness Yaegi (`clientprobeSrc` en `zzz_yaegi_test.go`): Set/Get/Del, Incr/Eval, MSetEX, `LiveVerbs` — ningún caso SetNX.
- Live E2E de verbos: `simpleredis/zzz_commands_e2e_test.go` (`TestLive_Commands`, `runLiveCommandsBackend`); gate `runForEachLiveEngine` Redis/Dragonfly/Valkey: `simpleredis/zzz_simpleredis_e2e_test.go`.
- TTL live se afirma con `TTL` vía Eval (`ttlScript` / `assertLiveTTLPositive`), no con `PTTL`: `simpleredis/zzz_simpleredis_e2e_test.go`.
- Ficheros de test del paquete usan prefijo `zzz_`: `simpleredis/zzz_*_test.go`.
- Catálogo live no nombra SetNX: `openspec/specs/std_go_simpleredis_resp-commands/spec.md` (Requirement: Set writes with EX duration).
- Devdoc de uso lista `Set` with EX, no `SetNX`: `knowledge/devdocs/std_go_simpleredis.md` (Language: SimpleRedis).
- Dragonfly research lista SETNX como presente; SET “Partially supported” por flags IF*: `knowledge/research/ext_dragonfly_msetex/.sources/compatibility-string.md`.

## Out of scope

Pedido o decidido por el binding (se listan, no se toman):

- Incr / IncrBy (ya existen).
- MGet.
- Cambiar la política de reintento de otros comandos.
- Mapeo de errores AUTH de Redis (PR aparte). El lector actual (`replyError`) sigue aplicando AUTH-class → `redis:noauth` a cualquier verbo que pase por `exec`.

Inferido por prepare, no pedido:

- Completar en README los verbos ya existentes omitidos (INCRBY, EXPIREAT, MSetEXAt).
- Exponer un método público `PTTL` / `TTL`.
- Cambiar `Get` para que `$-1` deje de ser `redis:miss`.
- Añadir un path HTTP en el probe Traefik / integración e2e de plugins.
- Cambiar `tokenbucket/` o `windowcounter/`.

## Unknowns

- Forma exacta de la respuesta live a `SET … NX EX` en Dragonfly y Valkey (¿siempre `+OK` / `$-1` RESP2, u otra forma). Explore / research.
- Si el e2e live debe llamar `PTTL` (el ticket lo nombra) o reutilizar `assertLiveTTLPositive` (`TTL` vía Eval). No hay `PTTL` en el cliente.
- N concreto de goroutines concurrentes en el e2e live (el ticket dice «N»).
- Si el caso Yaegi entra como función nueva en `clientprobeSrc` o se añade a `LiveVerbs`.
- Si propose debe añadir un Requirement SetNX al catálogo `openspec/specs/std_go_simpleredis_resp-commands` además del comentario de paquete / Close / README (el ticket no nombra un spec id).
- Comportamiento de un payload de estado no-OK distinto de `+OK` (p. ej. `+QUEUED`) frente a un bulk `"OK"` — el binding pide `redis:issue?` para «cualquier otra forma».

## Tensions

- `$-1` es `redis:miss` en `Get` y `(false, nil)` en SetNX. El binding lo deja explícito: no es miss.
- `Set` trata cualquier respuesta limpia (incluido un status no-OK) como éxito; SetNX exige `+OK` o `redis:issue?`. Simetría de verbos vs binding.
- Ticket: «TTL is set (PTTL > 0)». El helper live existente usa `TTL` segundos, no `PTTL`. El job (expiry > 0) sobrevive; el mecanismo no.
- README ya está incompleto respecto al comentario de paquete. El ticket pide añadir SetNX a esa sección, no alinear el resto.
- Retry: el mismo `exec` que INCR puede devolver `false` tras un SET NX aplicado cuya respuesta se perdió. El binding lo acepta y exige GoDoc + `MaxRetries -1` para certeza. No se cambia la política.
- Fake SET actual no implementa NX; los tests unitarios del ticket no pasan sin extender `commandReply`.
- Catálogo OpenSpec y devdoc no listan SetNX; el ticket solo nombra paquete / Close / README. Propose transcribe; prepare no inventa el delta de spec.
