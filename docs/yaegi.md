[Documentation](README.md) › Writing for Yaegi

# Writing for Yaegi

Traefik loads local and catalog plugins through [Yaegi](https://github.com/traefik/yaegi), a Go interpreter. When you build a middleware into your own Traefik binary, the same source is compiled. Code that has to work both ways must stay in the part of Go that Yaegi understands.

## Rules

If something works compiled and fails in Yaegi, the Yaegi failure wins.

- **Prefer the standard library.** Every import is interpreted too, and has to be in the `vendor` folder.
- **No cgo, no `unsafe`, no assembly.** No `//go:embed` either, unless you know that the Yaegi of your Traefik version supports it.
- **Keep the types simple.** Concrete types and explicit methods. Some generics and some `reflect` are not implemented.
- **Test it interpreted.** A test that passes compiled proves nothing about Yaegi.

## Traps we ran into

All of these were found with Yaegi v0.16.1, the version in Traefik v3.7.11.

| What you write | What happens | What to do |
| --- | --- | --- |
| `import "github.com/redis/go-redis/v9"` | It does not run, whatever the plugin settings are | [`simpleredis`](simpleredis.md) |
| A `go` method that does `select` on a ticker and a stop channel | It can miss the stop, and closing hangs | `time.AfterFunc` |
| A variable, alias or field with a generic type of another package | It does not resolve | Call the generic function directly, as in [`reclaim.OpenTyped`](reclaim.md) |
| A function parameter of type `func(context.Context) (any, error)` | It cannot be called | A function without arguments |
| `http.NewResponseController` on your own response writer | It does not see your `Unwrap` method | [`answerwriter.Controller`](answer-writer.md) |

## What it costs

Interpreted code is slower, and it shows most where there is no network. One check of an in-memory token bucket takes 72 ns compiled and 9.2 µs in Yaegi. With Redis it is 70 µs and 219 µs. All the numbers are in [Benchmarks](benchmarks.md).

> [!WARNING]
> For production traffic, compile your middleware into Traefik: see [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins).
