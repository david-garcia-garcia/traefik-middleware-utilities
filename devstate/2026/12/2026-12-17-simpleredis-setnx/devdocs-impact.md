# Devdocs impact
change: simpleredis-setnx

## Units
- SimpleRedis — subsystem — `simpleredis/` public `SetNX` (`simpleredis/commands.go`)

## Findings
- [x] language-gap  SimpleRedis — `std_go_simpleredis` Language lists `Set` with EX, no SetNX
- [x] stale-usage  SimpleRedis — `std_go_simpleredis` How-to, snippet, Key files, Gotchas, and domain-index description omit SetNX (bool map, not miss, lost-reply false)
