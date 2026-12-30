[Documentation](README.md) › Quick start

# Quick start

Write a middleware that limits requests per client IP. The count is in Redis, so every Traefik instance shares it, and it survives a Traefik reload.

- [Create the module](#create-the-module)
- [Write the middleware](#write-the-middleware)
- [Run it in Traefik](#run-it-in-traefik)
- [Before production](#before-production)

You need Go 1.21 or later, and Docker to run it.

## Create the module

```bash
mkdir iplimit && cd iplimit
go mod init github.com/example/iplimit
go get github.com/david-garcia-garcia/traefik-middleware-utilities@v1.0.18
```

Traefik reads the plugin's name and type from a `.traefik.yml` file at the root of the module:

```yaml
displayName: iplimit
type: middleware
runtimeVersion: v2
import: github.com/example/iplimit
summary: Limits requests per client IP.
testData:
  redis: redis:6379
  limit: 5
```

`runtimeVersion: v2` chooses the interpreter these packages need. It exists since Traefik v3.8.0: see [Writing for Yaegi](yaegi.md#which-yaegi).

## Write the middleware

This is the whole plugin. Save it as `iplimit.go`:

```go
// Package iplimit is a Traefik middleware that limits requests per client IP.
package iplimit

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/windowcounter"
)

// table keeps the counter when Traefik reloads its configuration.
var table = reclaim.New(reclaim.Config{Grace: reclaim.DefaultGrace})

// Config is what the user writes in the Traefik configuration.
type Config struct {
	Redis string `json:"redis,omitempty"`
	Limit int64  `json:"limit,omitempty"`
}

// CreateConfig returns the defaults.
func CreateConfig() *Config {
	return &Config{Redis: "redis:6379", Limit: 100}
}

type middleware struct {
	next    http.Handler
	counter *windowcounter.Limiter
	prefix  string
	limit   int64
}

// New is called by Traefik for every middleware, again on every reload.
func New(ctx context.Context, next http.Handler, cfg *Config, name string) (http.Handler, error) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// The function runs only when nothing is stored for this key.
	counter, err := reclaim.OpenTyped[*windowcounter.Limiter](ctx, table, "counter:"+cfg.Redis, logger, func() (any, reclaim.Hooks, error) {
		client, err := simpleredis.New(simpleredis.Config{Host: cfg.Redis, Logger: logger})
		if err != nil {
			return nil, reclaim.Hooks{}, err
		}
		limiter, err := windowcounter.New(client, time.Second) // send the count to Redis every second
		if err != nil {
			return nil, reclaim.Hooks{}, err
		}
		return limiter, reclaim.Hooks{
			Sleep: limiter.Sleep,
			Wake:  limiter.Wake,
			Close: func() {
				limiter.Close()
				client.Close()
			},
		}, nil
	})
	if err != nil {
		return nil, err
	}
	return &middleware{next: next, counter: counter, prefix: name + ":", limit: cfg.Limit}, nil
}

func (m *middleware) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	ip, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		ip = req.RemoteAddr
	}
	status, err := m.counter.Take(req.Context(), m.prefix+ip, m.limit, time.Minute)
	if err == nil && !status.Allowed {
		seconds := int(math.Ceil(status.RetryAfter.Seconds()))
		rw.Header().Set("Retry-After", strconv.Itoa(seconds))
		http.Error(rw, "too many requests", http.StatusTooManyRequests)
		return
	}
	// On an error there is no decision. This middleware lets the request through.
	m.next.ServeHTTP(rw, req)
}
```

Three things in it apply to most middlewares:

- **The counter comes from a table, not from `New`.** Traefik calls `New` again on every reload. The [reclaim table](reclaim.md) returns the counter that already exists instead of a new one.
- **The key has a prefix.** Two middlewares that use the same Redis must not count on the same key by accident.
- **`simpleredis.New` does not connect.** The first command does, so Traefik starts even when Redis is not ready.

Traefik does not download the dependencies of a plugin. They have to be in its `vendor` folder:

```bash
go mod tidy
go mod vendor
```

## Run it in Traefik

Save this as `docker-compose.yml` in the same folder. It loads the folder as a local plugin:

```yaml
services:
  traefik:
    image: traefik:v3.8.3
    command:
      - --entrypoints.web.address=:80
      - --providers.docker=true
      - --providers.docker.exposedbydefault=false
      - --experimental.localplugins.iplimit.modulename=github.com/example/iplimit
    ports:
      - "8000:80"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./:/plugins-local/src/github.com/example/iplimit:ro

  whoami:
    image: traefik/whoami
    labels:
      - traefik.enable=true
      - traefik.http.routers.app.rule=PathPrefix(`/`)
      - traefik.http.routers.app.middlewares=limit
      - traefik.http.middlewares.limit.plugin.iplimit.redis=redis:6379
      - traefik.http.middlewares.limit.plugin.iplimit.limit=5

  redis:
    image: redis:7-alpine
```

Start it and send more requests than the limit:

```bash
docker compose up -d
for i in 1 2 3 4 5 6 7; do curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8000/; done
```

The first five answer `200` and the others `429`, with a `Retry-After` header.

No setting is needed to allow unsafe code: these packages do not use it.

## Before production

> [!WARNING]
>
> **Do not run Traefik middlewares as Yaegi plugins in production.**
>
> Traefik interprets plugins at request time, which is much slower than compiled code: see the [benchmarks](benchmarks.md). For production traffic, compile the middleware into the Traefik binary: see [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins). The code is the same.

- **The client IP is the right one.** Behind a load balancer, `RemoteAddr` is the address of the load balancer. Check that a proxy you trust set `X-Forwarded-For` before you read it: see [Match IP addresses](ip-lookup.md#trusted-proxies).
- **You have decided what happens without Redis.** This example keeps limiting on its own: see [When Redis is down](rate-limiting.md#when-redis-is-down).
- **A reload is tested.** See [Test your middleware](testing.md).
