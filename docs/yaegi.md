[Documentation](README.md) › Writing for Yaegi

# Writing for Yaegi

Traefik loads local and catalog plugins through [Yaegi](https://github.com/traefik/yaegi), a Go interpreter. When you build a middleware into your own Traefik binary, the same source is compiled.

## Which Yaegi

Traefik v3.8.0 and later have two versions of the interpreter, and each plugin chooses one in its `.traefik.yml`. These packages need v2:

```yaml
runtimeVersion: v2
```

> [!IMPORTANT]
> Without that line Traefik uses the old interpreter (v0.16), and these packages are neither written nor tested for it. If your plugin has to load there, or in Traefik v3.7 and earlier, stay on the last release of this module that supports it.

Traefik still calls v2 experimental.

## Rules

- **Prefer the standard library.** Every import is interpreted too, and has to be in the `vendor` folder.
- **No cgo and no assembly.**
- **No `unsafe`** in your code or its dependencies, unless whoever runs Traefik allows it. `go-redis` imports it: with Traefik v3.8.3, a plugin that uses `go-redis` v9.7.0 is refused, and it loads when `useUnsafe` is true in both `.traefik.yml` and the Traefik configuration. [`simpleredis`](simpleredis.md) does not need that.
- **Test it interpreted.** A test that passes compiled proves nothing about Yaegi.

Generics, `select`, and your own types behind standard library interfaces work as in compiled Go. In the old interpreter they did not.

## Logs

What a v2 plugin writes to its standard output appears in Traefik's log at the DEBUG level, inside Traefik's own log lines. With a higher `log.level` it does not appear.

## What it costs

Interpreted code is slower, and it shows most where there is no network: see [Benchmarks](benchmarks.md).

> [!WARNING]
> For production traffic, compile your middleware into Traefik: see [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins).
