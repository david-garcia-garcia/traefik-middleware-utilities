[![Latest release](https://img.shields.io/github/v/release/david-garcia-garcia/traefik-middleware-utilities?sort=semver)](https://github.com/david-garcia-garcia/traefik-middleware-utilities/releases/latest)
[![Build](https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/david-garcia-garcia/traefik-middleware-utilities/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/docs-website-0d9488)](https://david-garcia-garcia.github.io/traefik-middleware-utilities/)
[![Go Report Card](https://goreportcard.com/badge/github.com/david-garcia-garcia/traefik-middleware-utilities)](https://goreportcard.com/report/github.com/david-garcia-garcia/traefik-middleware-utilities)
[![License](https://img.shields.io/badge/license-Apache%202.0-brightgreen.svg)](LICENSE)

# Traefik Middleware Utilities

<p align="center">
  <a href="https://david-garcia-garcia.github.io/traefik-middleware-utilities/"><img src="assets/docs-banner.svg" alt="Read the documentation" width="880"></a>
</p>

<p align="center">
  <a href="https://david-garcia-garcia.github.io/traefik-middleware-utilities/quick-start/"><b>Quick start</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-middleware-utilities/how-it-works/"><b>How it works</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-middleware-utilities/rate-limiting/"><b>Rate limiting</b></a> ·
  <a href="https://david-garcia-garcia.github.io/traefik-middleware-utilities/benchmarks/"><b>Benchmarks</b></a>
</p>

Go packages for writing Traefik middlewares. Traefik interprets plugins with [Yaegi](https://github.com/traefik/yaegi) instead of compiling them, and the usual libraries, such as the official Redis client, need permission to use unsafe code there. These do not, and they also work compiled into a custom Traefik binary. They are tested both ways. As a plugin they need Traefik v3.8.0 or later and `runtimeVersion: v2` in the `.traefik.yml` of the plugin.

[![Animated diagram. A request goes through an address check, a cache, a rate limit and a backend health check before reaching the backend. Refused requests get 429 or 503.](assets/diagrams/request.svg)](https://david-garcia-garcia.github.io/traefik-middleware-utilities/how-it-works/)

## Packages

<a name="reclaim-table"></a><a name="simpleredis"></a><a name="window-counter"></a><a name="token-bucket"></a><a name="rate-limiters-compared"></a><a name="benchmarks"></a><a name="backend-backoff"></a><a name="lru-cache"></a><a name="layered-cache"></a><a name="cidr-lookup"></a><a name="answer-writer"></a><a name="traefik-emulator"></a><a name="yaegi"></a><a name="layout"></a>

| Package | What it does |
| --- | --- |
| [`reclaim`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/reclaim/) | Keeps a client, a counter or a cache when Traefik reloads |
| [`simpleredis`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/simpleredis/) | Client for Redis, Dragonfly and Valkey, with the standard library only |
| [`tokenbucket`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/rate-limiting/#token-bucket) | Traefik's rate limit, in memory or in Redis |
| [`windowcounter`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/rate-limiting/#window-counter) | Hits per key in a sliding window |
| [`backendbackoff`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/backend-backoff/) | Stops the traffic to a backend that fails, then probes it |
| [`lru`, `layeredcache`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/caching/) | Cache in memory, or in memory in front of Redis |
| [`iplookup`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/ip-lookup/) | Finds an address in a list of ranges |
| [`answerwriter`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/answer-writer/) | Time limit for the responses a middleware writes itself |
| [`traefikemulator`](https://david-garcia-garcia.github.io/traefik-middleware-utilities/testing/) | Traefik reloads in `go test` |

When Redis is down, the exact `windowcounter` (`sync_rate` 0) returns the Redis error on every `Take`. The buffered one (`sync_rate` above 0) returns no error and keeps this instance's `limit`: see [When Redis is down](https://david-garcia-garcia.github.io/traefik-middleware-utilities/rate-limiting/#when-redis-is-down).

## Quick start

```bash
go get github.com/david-garcia-garcia/traefik-middleware-utilities
```

```go
client, err := simpleredis.New(simpleredis.Config{Host: "redis:6379"})
if err != nil {
	return err
}
counter, err := windowcounter.New(client, time.Second)
if err != nil {
	return err
}
status, err := counter.Take(req.Context(), "ip:"+ip, 100, time.Minute)
if err == nil && !status.Allowed {
	// answer 429, with Retry-After from status.RetryAfter
}
```

Next: [the complete middleware, running in Traefik](https://david-garcia-garcia.github.io/traefik-middleware-utilities/quick-start/).

> [!WARNING]
> **Do not run Traefik middlewares as Yaegi plugins in production.** Compile them into Traefik instead: see [Before production](https://david-garcia-garcia.github.io/traefik-middleware-utilities/quick-start/#before-production).

## Tests

```text
go test -short ./...          # unit tests (CI job Unit)
go test -race -short ./...    # the same with the race detector (CI job race)
go test ./...                 # also Go E2E on each live Redis, Dragonfly or Valkey that is set
./Test-Integration.ps1        # Pester in a real Traefik: reclaim, then SimpleRedis and the rate limiters on each engine
```

CI runs golangci-lint, Unit, the unit `race` job, Go E2E on Redis, Dragonfly and Valkey, Pester reclaim, and Pester SimpleRedis plus rate limiters on the same three engines. The variables and options are in [Work on this repository](https://david-garcia-garcia.github.io/traefik-middleware-utilities/development/).

The sources of the documentation are in [docs/](docs/README.md).

## More for Traefik

- [Geoblock and Geoenrich](https://github.com/david-garcia-garcia/traefik-geoblock): country, city and ASN on every request, and blocking by country
- [CrowdSec](https://github.com/david-garcia-garcia/crowdsec-bouncer-traefik-plugin): threat intelligence and automated blocking
- [ModSecurity CRS](https://github.com/david-garcia-garcia/traefik-modsecurity): web application firewall with the OWASP Core Rule Set
- [Traefik plugin catalog](https://david-garcia-garcia.github.io/traefik-plugin-catalog/): find other plugins, ranked by how well they are maintained

## License

Apache License 2.0, see [LICENSE](LICENSE).
