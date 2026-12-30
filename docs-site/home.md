---
title: Home
hide:
  - navigation
  - toc
---

<div class="hero" markdown>

<img class="hero__logo" src="assets/logo.svg" alt="" width="160" height="160">

<p class="hero__eyebrow">Go packages for Traefik middlewares</p>

# Write the middleware, not the plumbing

<p class="hero__lead">A Redis client, rate limiters, caches, a backoff gate and state that survives a reload. They run inside a Traefik plugin, where the usual Go libraries do not, and also compiled into Traefik.</p>

<div class="hero__actions" markdown>
[Get started](quick-start.md){ .md-button .md-button--primary }
[Which package do I need?](how-it-works.md#which-package-for-what){ .md-button }
</div>

</div>

## See a request go through

<p class="section-lead">One middleware you could build. Use one package or all of them.</p>

![Animated diagram. A request goes through an address check, a cache, a rate limit and a backend health check before reaching the backend. Refused requests get 429 or 503.](assets/diagrams/request.svg){ data-diagram=1 }

## What is in the box

<div class="grid cards components" markdown>

-   :lucide-refresh-cw:{ .lg } **Survive a reload**

    ---

    Traefik rebuilds every middleware when its configuration changes. Keep what they were using.

    - One value per key: a connection pool, a counter, a cache.
    - It sleeps, wakes up and closes when you expect.

    <p class="component__setting">Package <code>reclaim</code></p>

    [:lucide-arrow-right: Survive a reload](reclaim.md)

-   :lucide-database:{ .lg } **Talk to Redis**

    ---

    <p class="pills"><span>Redis</span><span>Dragonfly</span><span>Valkey</span></p>

    - Connection pool, retries, timeouts, TLS and ACL users.
    - Standard library only, no unsafe code.

    <p class="component__setting">Package <code>simpleredis</code></p>

    [:lucide-arrow-right: Redis client](simpleredis.md)

-   :lucide-gauge:{ .lg } **Limit requests**

    ---

    Traefik's token bucket, or a count over the last minute.

    - In memory, or shared by every Traefik instance.
    - You get what `Retry-After` and the `X-RateLimit` headers need.
    - One of them keeps limiting while Redis is down.

    <p class="component__setting">Packages <code>tokenbucket</code> and <code>windowcounter</code></p>

    [:lucide-arrow-right: Rate limiting](rate-limiting.md)

-   :lucide-layers:{ .lg } **Cache answers**

    ---

    In memory, or in memory in front of Redis.

    - What one instance stores, the others find.
    - A Redis outage does not make every request wait.

    <p class="component__setting">Packages <code>lru</code> and <code>layeredcache</code></p>

    [:lucide-arrow-right: Caching](caching.md)

-   :lucide-heart-pulse:{ .lg } **Give a backend a break**

    ---

    Stop sending traffic to a backend that fails, and find out when it is back.

    - One probe at a time, and a longer wait after each failure.
    - One state per backend.

    <p class="component__setting">Package <code>backendbackoff</code></p>

    [:lucide-arrow-right: Back off a failing backend](backend-backoff.md)

-   :lucide-shield-check:{ .lg } **Match and answer**

    ---

    The two ends of a middleware that blocks.

    - Find an address in lists of IPv4 and IPv6 ranges.
    - Send a ban page that a slow client cannot hold open.

    <p class="component__setting">Packages <code>iplookup</code> and <code>answerwriter</code></p>

    [:lucide-arrow-right: Match IP addresses](ip-lookup.md) · [Write your own responses](answer-writer.md)

</div>

## Where to go next

<div class="grid cards next" markdown>

-   :lucide-rocket:{ .lg } **[Quick start](quick-start.md)**

    A complete middleware, running in Traefik.

-   :lucide-code:{ .lg } **[Writing for Yaegi](yaegi.md)**

    What plugins can and cannot do.

-   :lucide-flask-conical:{ .lg } **[Test your middleware](testing.md)**

    Simulate reloads in `go test`.

-   :lucide-timer:{ .lg } **[Benchmarks](benchmarks.md)**

    What each check costs.

</div>
