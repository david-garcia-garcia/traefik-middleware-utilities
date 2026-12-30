[README](../README.md) › Documentation

# Documentation

Pick the page for what your middleware has to do.

## Get started

| Page | What it covers |
| --- | --- |
| [Quick start](quick-start.md) | A complete rate limiting middleware, from an empty folder to a running Traefik |
| [How it works](how-it-works.md) | What each package does for a request, and how they fit together |
| [Writing for Yaegi](yaegi.md) | What the plugin interpreter allows, and the traps these packages already avoid |

## State and storage

| Page | Package | What it covers |
| --- | --- | --- |
| [Survive a reload](reclaim.md) | `reclaim` | Keep a client, a counter or a cache when Traefik reloads |
| [Redis client](simpleredis.md) | `simpleredis` | Commands, pool, timeouts, TLS and errors |
| [Caching](caching.md) | `lru`, `layeredcache` | In memory, or in memory in front of Redis |

## Traffic

| Page | Package | What it covers |
| --- | --- | --- |
| [Rate limiting](rate-limiting.md) | `tokenbucket`, `windowcounter` | Which one to choose, and what happens without Redis |
| [Back off a failing backend](backend-backoff.md) | `backendbackoff` | Stop sending traffic, then probe until it recovers |
| [Match IP addresses](ip-lookup.md) | `iplookup` | CIDR lists for allowlists and trusted proxies |
| [Write your own responses](answer-writer.md) | `answerwriter` | Ban pages and errors that a slow client cannot hold open |

## Testing and reference

| Page | What it covers |
| --- | --- |
| [Test your middleware](testing.md) | Simulate Traefik reloads in `go test` with `traefikemulator` |
| [Benchmarks](benchmarks.md) | What one rate-limit check costs, compiled and in Yaegi |
| [Work on this repository](development.md) | Layout, test suites and CI |

Every exported type and function is described on [pkg.go.dev](https://pkg.go.dev/github.com/david-garcia-garcia/traefik-middleware-utilities).

## Work on this site

The pages are the Markdown files of this folder. Preview or check them with [uv](https://docs.astral.sh/uv/), from the repository root:

```bash
uv run --no-project --with-requirements docs-site/requirements.txt python docs-site/site.py serve
uv run --no-project --with-requirements docs-site/requirements.txt python docs-site/site.py build
```

`build` fails on a broken link. The animated diagrams are drawn by [`docs-site/diagrams.py`](../docs-site/diagrams.py): change that file and run it, not the SVG.
