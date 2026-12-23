# Delivery

## Motivation

El `Limiter` de `windowcounter` en modo buffered (`syncRate > 0`) acumula deltas en `l.windows` y un `AfterFunc` (`flushAfterTick`) los envía a Redis. #105 ya agrupa esos EVAL para no sujetar `l.mu` durante Redis. Take y Peek del mismo `Limiter` siguen serializando en ese mutex; `Sleep` y `Close` llaman al mismo flush.

Cada tick recorre todo `l.windows` dos veces con `l.mu` cogido: recoger ventanas con `localDelta > 0` y podar las caducadas. Ambos pasos son O(K) aunque no haya nada sucio ni que caduque. El mapa no tiene tope; K ≈ claves distintas de las últimas 2–3 ventanas (`expireAt = windowStart + 2*window`). El limitador por IP con rotación de direcciones infla K. El timer se rearma al volver del flush, así que el duty cycle del mutex es `scan / (scan + syncRate)`.

Un tick idle (nada que enviar) mide ~11,1 ms compilado y ~51,9 ms bajo Yaegi a 200 000 ventanas vivas, y ~67 ms compilado a 1 000 000. Con `syncRate` 20 ms y 200 000 ventanas, Yaegi deja el mutex ocupado ~72 % del tiempo: cada Take/Peek de ese `Limiter`, de cualquier clave, espera detrás del scan (del orden de 20 ms de más, peor ~52 ms). Lo mismo pagan `Sleep` y `Close`.

Si se deja así, un `Limiter` buffered con muchas claves vivas atasca toda la admisión de esa instancia en cada tick, compilado y como plugin Traefik (Yaegi). No cambia el resultado de admisión; sí el stall, que crece con el número de ventanas vivas.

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

**Límites.** Por debajo de unas 10 000 ventanas la ganancia es pequeña. El mapa sigue sin tope de memoria (deuda ya anotada).

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** None.
**End users.** None.
