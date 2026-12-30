[Documentation](README.md) › Back off a failing backend

# Back off a failing backend

Package `backendbackoff` decides whether a request should be sent to a backend that has been failing. It stops the traffic for a while, lets one request try, and waits longer each time that one fails.

![Animated diagram. The gate is closed while the backend works, opens after several failures, and lets one probe through to decide whether to close again.](../assets/diagrams/backoff.svg)

## Use it

Ask before each attempt, and report how it went:

```go
gate, err := backendbackoff.New(backendbackoff.Config{})
if err != nil {
	return err
}

permit, retryAfter, err := gate.Allow("backend:" + host)
if err != nil {
	return err
}
if !permit.Allowed() {
	return unavailable(retryAfter) // answer 503, with Retry-After
}
ok := callBackend()
_, err = gate.Report(permit, ok)
```

- Each key has its own state. Use one per backend.
- You decide what a failure is: a 5xx, a timeout, a refused connection.
- Report only the attempts that were allowed.
- When the request is already canceled, do not call `Allow`. You would take a permit and not use it.

## Settings

An empty `Config` uses all the defaults.

| Field | Default | What it does |
| --- | --- | --- |
| `TripFailures` | 5 | Failures in a row that open the gate |
| `FailureRatio` | 0.30 | Share of failures the backend can keep without opening it. Above it, the gate opens sooner or later |
| `BaseCooldown` | 1 s | The first wait. It doubles each time a probe fails |
| `MaxCooldown` | 10 s | The longest wait |
| `Jitter` | 0.10 | Random part of the wait, so that instances do not all try at once. If you set any other field, set this one too: it is 0 otherwise |
| `TTL` | 60 s | A key that is not used for this long is forgotten |

## Log when it starts and ends

`permit.Probe()` is true for the request that tests a backend after a wait. `gate.Tripped(key)` says whether the gate is open or testing, without changing anything.

- Log "started" on the first refusal.
- Log "ended" when `Report` returns `applied` true for a probe that worked.
- If `Tripped` is false and you still think it is open, the key was forgotten after its `TTL`. Clear your flag and log nothing.

## Good to know

- The state is in memory. Each Traefik instance finds out by itself that a backend is down.
- Keep the gate in a [reclaim table](reclaim.md), with `Close` as its only hook, or a reload forgets what it knows.
- It holds up to 65,536 keys. One that is removed comes back as healthy.
- It is not Traefik's CircuitBreaker middleware, and it does not limit the rate of a healthy backend: for that, see [Rate limiting](rate-limiting.md).
