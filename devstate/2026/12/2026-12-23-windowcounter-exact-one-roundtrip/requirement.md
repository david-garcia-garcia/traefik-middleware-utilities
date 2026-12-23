# Requirement
IssueKey: 2026-12-23-windowcounter-exact-one-roundtrip

## Problem
En modo exacto (`sync_rate` 0) cada Take y cada Peek pagan dos viajes a Redis para una sola decisión. El segundo solo lee la ventana anterior.

## Current (code)
- Take exacto: EVALSHA de INCR más EXPIRE y después GET de la ventana anterior: `windowcounter/limiter.go` (`takeExact`).
- Peek exacto: GET de la ventana actual y GET de la anterior: `windowcounter/limiter.go` (`peekExact`).
- `MGet` ya existe en el cliente: `simpleredis/commands.go` (`MGet`).
- El benchmark cuenta viajes con `INFO commandstats`: `windowcounter/zzz_bench_test.go` (`liveBenchRoundTrips`).
- Benchmark de Peek: not found.

## Desired
- Take exacto: un viaje. Peek exacto: un viaje.
- Medida antes y después, compilada y en Yaegi, en Redis, Valkey y Dragonfly (con y sin `--num_shards=1`).

## Affected
`windowcounter/`, sus benchmarks, `README.md`, el spec `std_go_windowcounter_sync-flush` y el devdoc `std_go_windowcounter`.

## Out of scope
- Modo buffered (sus GET y su flush).
- `tokenbucket/` y `simpleredis/`.
- Redis Cluster (SimpleRedis no lo soporta).

## Unknowns
- Coste en Dragonfly con los flags por defecto cuando las dos claves caen en shards distintos.
- Si `commandstats` cuenta los comandos que lanza un script.

## Tensions
- El spec actual exige `GET` para leer la ventana anterior.
- `TestStatus_ExactModeSendsOnlyItsCommands` y `TestPeek_ExactGetsEveryCall` fijan dos comandos por llamada.
