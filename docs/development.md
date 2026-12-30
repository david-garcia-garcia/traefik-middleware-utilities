[Documentation](README.md) › Work on this repository

# Work on this repository

## Layout

```text
reclaim/          one value per key, kept across Traefik reloads
simpleredis/      Redis client, standard library only
windowcounter/    sliding-window hit counter
tokenbucket/      Traefik's token bucket, in memory and in Redis
backendbackoff/   backoff gate for a failing backend
lru/              in-memory LRU cache
layeredcache/     LRU in front of Redis
iplookup/         CIDR lookup
answerwriter/     time limit for a middleware's own responses
traefikemulator/  Traefik reloads in go test
e2e/              small Traefik plugins for the Pester tests
docs/             this documentation
docs-site/        what builds it into a website
```

## Tests

The interpreted tests run the `yaegi` v2 command, and are skipped when `YAEGI_BIN` does not name it. Building it needs Go 1.26, which `go install` downloads:

```bash
go install github.com/traefik/yaegi/v2/cmd/yaegi@v2.0.2
export YAEGI_BIN="$(go env GOPATH)/bin/yaegi"
```

```bash
go test -short ./...         # unit tests: no Redis needed
go test -race -short ./...   # the same with the race detector, needs gcc
go test ./...                # also the live tests, for each server that is set
```

The live tests run against the servers in these variables, and are skipped without them:

| Variable | Used by |
| --- | --- |
| `SIMPLEREDIS_LIVE_REDIS`, `_DRAGONFLY`, `_VALKEY` | `simpleredis` |
| `SIMPLEREDIS_LIVE_<ENGINE>_AUTH` | The same, with a password |
| `SIMPLEREDIS_LIVE_<ENGINE>_TLS` | The same, with TLS. It also needs the test certificates: see how `ci.yml` creates them |
| `WINDOWCOUNTER_LIVE_*` | `windowcounter` |
| `TOKENBUCKET_LIVE_*` | `tokenbucket` |
| `LAYEREDCACHE_LIVE_*` | `layeredcache` |

`Test-Integration.ps1` starts a real Traefik v3.8.3 and loads the plugins of `e2e/`, so the packages run in Traefik's own Yaegi. It needs Docker:

```powershell
./Test-Integration.ps1
./Test-Integration.ps1 -Suite reclaim
./Test-Integration.ps1 -Suite simpleredis,ratelimit -Engine redis   # or dragonfly, valkey
```

What each suite is for is in [the test suites notes](../knowledge/devdocs/std_go_test-suites.md).

## CI

Every pull request runs the linter, the unit tests with and without the race detector, the live tests on Redis, Dragonfly and Valkey, and the Traefik tests. See [`ci.yml`](../.github/workflows/ci.yml). The [benchmarks](benchmarks.md) are compiled but not run.

## Release

Push a version tag, such as `v1.0.0`. GoReleaser creates the GitHub release, with the source and an SBOM.
