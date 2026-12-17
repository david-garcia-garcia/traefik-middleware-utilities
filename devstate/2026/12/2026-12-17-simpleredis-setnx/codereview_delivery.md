# Delivery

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
