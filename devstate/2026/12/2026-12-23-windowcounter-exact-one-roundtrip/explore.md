# Explore

## Concepts
- `takeExact` y `peekExact` (`windowcounter/limiter.go`): un caller cada uno (`Take`, `Peek`). Raíces buscadas: `windowcounter/`, `tokenbucket/`, `e2e/`.
- `takeExactScript`: 1 uso en producción y 1 en el fake (`zzz_fake_redis_test.go`).
- `parseEvalInt`: 1 uso en producción (Take exacto) y 1 test. Se queda sin callers.
- `getCount`: lo sigue usando el modo buffered (`getCountUnlocked`).
- Reproduce: path run. El test existente cuenta 2 comandos por Take y por Peek; el benchmark contra motores reales da 2 viajes.
- Hechos medidos en Redis 7, Valkey 9.0.1 y Dragonfly 1.40.2: `INFO commandstats` suma el GET lanzado dentro de un EVAL; `MGET` responde nil para una clave que no es un string.

## Decisions
- Take: el script recibe las dos claves en KEYS y devuelve `{INCR, GET anterior}`. Una clave que falta llega como slot nil y cuenta cero.
- Peek: `MGet` de las dos claves.
- Los dos comparten `statusFromWindowSlots`: misma forma de respuesta, un solo parser.
- Rechazado: script Lua para Peek. MGET no necesita script ni fallback NOSCRIPT.
- Rechazado: pipeline. SimpleRedis no lo tiene.
- Rechazado: guardar la ventana anterior en memoria. Otra instancia puede seguir contando en ella y el modo dejaría de ser exacto.
- Live contract: `std_go_windowcounter_sync-flush`, Requirement "Exact mode increments Redis on every Take".

## Open questions
- Q: Should exact Take ship although it is slower on Dragonfly with default flags?
  Rank: additive asked — Desired asks for one round trip and for the measurement; no contract moves
  Decision: assumed — yes. Redis, Valkey, and Dragonfly with `--num_shards=1` (the setup the README already asks for) take about half the time. The regression is measured and documented. Alternative: ship only Peek, which is faster on every setup.
  By: implement
- Q: What does exact Peek do when a window key is not a string?
  Rank: additive incidental — only the answer to a foreign key changes; no criterion names it
  Decision: assumed — it counts as zero, because MGET answers nil. Before, GET returned WRONGTYPE. Take still returns the error. Only the limiter writes these keys.
  By: explore
- Q: How are round trips counted when commandstats includes the GET a script runs?
  Rank: additive asked — Desired asks for the measurement
  Decision: resolved — subtract the INCR calls: the script runs one INCR per GET and nothing else in the package sends INCR.
  By: explore
