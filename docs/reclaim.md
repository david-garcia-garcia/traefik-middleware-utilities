[Documentation](README.md) › Survive a reload

# Survive a reload

Every time its configuration changes, Traefik cancels the running middlewares and calls `New` again. Whatever `New` creates is lost: connections, counters, caches. Package `reclaim` keeps one value per key across that.

![Animated diagram. Traefik calls New again on a reload, the new middleware opens the same key, and gets the value the previous one was using.](../assets/diagrams/reload.svg)

## Use it

Create one table for the whole plugin, and open your value in `New`:

```go
var table = reclaim.New(reclaim.Config{Grace: reclaim.DefaultGrace})

limiter, err := reclaim.OpenTyped[*windowcounter.Limiter](ctx, table, "window:"+hash, logger, func() (any, reclaim.Hooks, error) {
	created, err := windowcounter.New(client, time.Second)
	if err != nil {
		return nil, reclaim.Hooks{}, err
	}
	return created, reclaim.Hooks{
		Sleep: created.Sleep,
		Wake:  created.Wake,
		Close: created.Close,
	}, nil
})
if err != nil {
	return nil, err
}
```

- **`ctx` is the one Traefik passes to `New`.** Not `req.Context()` and not `context.Background()`: its cancellation is how the table knows that a middleware is gone.
- **The key decides what is shared.** Put in it everything that changes the value, for example a hash of the settings. A different setting is then a different key: the new value is created, and the old one closes when its grace ends.
- **`logger` is required.** The table writes its events with it, at debug level.

`OpenTyped` returns your type. `table.Open` and `table.OpenWithHooks` do the same and return `any`.

## Life of a value

| Moment | What runs |
| --- | --- |
| The first `Open` of a key | Your function creates the value |
| Another `Open`, while it is in use | Nothing: it returns the same value |
| The last middleware that used it is canceled | `Sleep` |
| `Open` before the grace period ends | `Wake`, and the same value is returned |
| The grace period ends | `Close`, and the key is forgotten |

The grace period is 10 seconds with `reclaim.DefaultGrace`. With `Grace: 0` nothing is kept: a reload always creates a new value.

## Hooks

All of them are optional, and belong to the value: a later `Open` does not replace them.

- `Sleep` releases what is expensive to keep idle, such as a timer. The value must be able to come back.
- `Wake` undoes it. `Open` waits for it, so keep it fast.
- `Close` runs once, always after `Sleep`. Do not repeat there what `Sleep` did, and do not block.
- `EnforceCloseBeforeOpen: true` makes a new `Open` wait until `Close` has finished. Set it when the value holds something that cannot be held twice, such as a file lock or a port.

What to pass for the values of this module:

| Value | Hooks |
| --- | --- |
| `windowcounter.Limiter` | `Sleep`, `Wake` and `Close` |
| `backendbackoff.Gate` | `Close` |
| `simpleredis.SimpleRedis` | `Close` |
| `tokenbucket.Memory`, `tokenbucket.Redis`, `lru.Cache`, `layeredcache.Cache` | None |

## Events

Search the log for these messages, which carry the `key`:

| Message | Level | Meaning |
| --- | --- | --- |
| `reclaim_put` | debug | Created |
| `reclaim_bind` | debug | Another middleware uses it |
| `reclaim_orphan` | debug | Nobody uses it: asleep |
| `reclaim_reclaim` | debug | Woken by a new middleware |
| `reclaim_dispose` | debug | Closed |
| `reclaim_hook_panic` | error | One of your hooks panicked. The table keeps working, the hook is broken |

## Good to know

- Prefix the keys when one table stores more than one type.
- Do not use the returned value when `err` is not nil.
- `Reset` is for tests only.

## Learn more

- [Test your middleware](testing.md): simulate a reload in `go test`.
