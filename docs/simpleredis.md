[Documentation](README.md) › Redis client

# Redis client

Package `simpleredis` talks to Redis, Dragonfly and Valkey using only the standard library. Use it instead of `go-redis`, which needs `useUnsafe` to run as a plugin.

```go
client, err := simpleredis.New(simpleredis.Config{Host: "redis:6379"})
if err != nil {
	return err
}

if err := client.Set(ctx, "greeting", []byte("hello"), 60); err != nil { // 60 seconds
	return err
}
value, err := client.Get(ctx, "greeting")
if simpleredis.IsMiss(err) {
	return nil // no such key
}
if err != nil {
	return err
}
```

Create the client in Traefik's `New`, and keep it in a [reclaim table](reclaim.md). `New` does not connect: the first command does. On a request, pass `req.Context()` to the commands.

## Commands

| Method | What it does |
| --- | --- |
| `Get`, `MGet` | Read one key, or several at once. In `MGet` a missing key is `nil` |
| `Set` | Write a key with a duration in seconds |
| `SetNX` | Write it only if it does not exist. Returns whether this call wrote it |
| `MSetEX`, `MSetEXAt` | Write up to 1024 keys that expire together, after some seconds or at a Unix time |
| `Del` | Delete a key |
| `Incr`, `IncrBy` | Add to a counter and return the result. They do not change its expiry |
| `Expire`, `ExpireAt` | Set the expiry, in seconds or as a Unix time |
| `Eval` | Run a Lua script |
| `Close` | Close the connections. Later commands fail and do not reconnect |

`Eval` takes the SHA-1 of the script, so that the script itself is sent only when the server does not know it. Compute it once, with `simpleredis.ScriptSHA1Hex(script)`. List in `keys` every key the script touches: Dragonfly rejects the others.

> [!NOTE]
> A command whose reply is lost can be sent twice. `Incr` can then count twice, and `SetNX` can return `false` for a key it has just written. Set `MaxRetries: -1` when you cannot accept that.

## Settings

Only `Host` is required. They cannot be changed after `New`.

| Field | Default | What it does |
| --- | --- | --- |
| `Host` | | `host:port` |
| `User`, `Pass` | | Login. `User` is only for ACL users. The password is sent exactly as written: a newline at the end of a secret file makes it fail |
| `Database` | | Database number, as text |
| `TLS` | off | A `*tls.Config`. See [TLS](#tls) |
| `PoolSize` | 8 | Connections open at the same time |
| `MaxIdleConns` | 8, or `PoolSize` if smaller | Connections kept when they are not in use |
| `PoolTimeout` | 200 ms | How long a command waits for a free connection |
| `IdleTimeout` | 30 s | An idle connection older than this is not reused |
| `DialTimeout` | 200 ms | Limit for one connection attempt, TLS included |
| `CommandTimeout` | 900 ms | Limit for the whole command: connecting, login and retries included |
| `MaxRetries` | 1 | Extra attempts. `-1` for none |
| `MinRetryBackoff`, `MaxRetryBackoff` | 8 ms, 512 ms | Wait between attempts. `-1` for none |
| `Logger` | none | A `*slog.Logger`. Passwords, keys and values are never logged |

When you raise `PoolSize`, raise `MaxIdleConns` with it. Otherwise connections are opened and closed all the time under load.

`Eval` and `MSetEX` can need a second or third command when the server does not know the script or the command. Each one has its own `CommandTimeout`.

## Errors

Compare with these functions or with `errors.Is`, not with the text:

| Check | Meaning |
| --- | --- |
| `simpleredis.IsMiss(err)` | The key does not exist |
| `simpleredis.IsUnreachable(err)` | It could not connect, the connection broke, or no connection was free |
| `simpleredis.IsPoolWait(err)` | Only the last case: every connection was in use for `PoolTimeout` |
| `errors.Is(err, simpleredis.ErrTimeout)` | The server did not answer in time. `IsUnreachable` is false here |
| `errors.Is(err, simpleredis.ErrNoAuth)` | Wrong user or password |
| `errors.Is(err, simpleredis.ErrTLS)` | The certificate or the TLS version was rejected. It is not retried |
| `errors.Is(err, simpleredis.ErrUnsupportedReply)` | A reply this client does not decode, such as nested arrays |

## TLS

```go
client, err := simpleredis.New(simpleredis.Config{
	Host: "redis.example.com:6380",
	User: "traefik",
	Pass: password,
	TLS:  &tls.Config{MinVersion: tls.VersionTLS12},
})
```

The certificate is checked against the host name in `Host`. Set `RootCAs` for your own certificate authority, `ServerName` when the certificate has another name, and `Certificates` when the server asks for a client certificate.

## Limits

- It does not support Redis Cluster.
- It does not support Unix sockets.
