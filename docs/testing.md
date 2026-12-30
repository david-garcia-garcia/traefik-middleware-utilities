[Documentation](README.md) › Test your middleware

# Test your middleware

Package `traefikemulator` does in `go test` what Traefik does with middlewares: it builds them, and on a new configuration it cancels them and builds them again. It needs neither Traefik nor Docker.

```go
func TestKeepsWorkingAfterReload(t *testing.T) {
	next := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})
	emulator := traefikemulator.New(func(ctx context.Context, next http.Handler, config any, name string) (http.Handler, error) {
		return New(ctx, next, config.(*Config), name)
	})
	t.Cleanup(emulator.Stop)

	routes := []traefikemulator.Route{{Name: "app", Next: next, Config: CreateConfig()}}
	for reload := 0; reload < 3; reload++ {
		if failed := emulator.Apply(routes); failed != nil {
			t.Fatal(failed)
		}
		rec := httptest.NewRecorder()
		if !emulator.Serve("app", rec, httptest.NewRequest(http.MethodGet, "/", nil)) {
			t.Fatal("the route was not built")
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d after %d reloads", rec.Code, reload)
		}
	}
}
```

| Method | What it does |
| --- | --- |
| `Apply` | A new configuration: cancels the previous one, then builds every route. Returns the errors by route, or `nil` |
| `Serve` | Sends a request to a route. False when the route was not built |
| `Handler` | The middleware of a route |
| `Stop` | Cancels everything |

As in Traefik, a route that fails to build does not affect the others.

## Move the clock

The limiters, the gate and the caches have `SetNowForTest`. Use it to cross a window or a wait without sleeping:

```go
now := time.Now()
gate.SetNowForTest(func() time.Time { return now })
// ...
now = now.Add(2 * time.Second)
```

## Test it in Yaegi too

The emulator runs compiled code, so it does not find the [problems that only exist in Yaegi](yaegi.md). For those, load your plugin in a real Traefik, as in the [quick start](quick-start.md#run-it-in-traefik). This repository does it with three small plugins you can copy: see [`e2e/`](../e2e).
