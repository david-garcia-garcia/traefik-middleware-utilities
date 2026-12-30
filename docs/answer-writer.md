[Documentation](README.md) › Write your own responses

# Write your own responses

Package `answerwriter` is for the responses your middleware sends itself: a ban page, a challenge, an error. It sets a time limit, and tells you whether the client received them.

Without a limit, a client that stops reading keeps the request, its goroutine and the page in memory. Clients you have just blocked are the ones most likely to do it.

```go
answer := answerwriter.New(rw, 5*time.Second)
http.Error(answer, "blocked", http.StatusForbidden)
if cut := answer.Finish(); cut != "" {
	logger.Debug("the client did not receive the page", "cut", cut) // "timeout" or "closed"
}
```

- **Always call `Finish`.** It sends what is left, removes the time limit, and returns why the response was cut, or an empty text when it was not. `Write` never returns an error.
- Set the headers before the status, as usual.
- The time starts with the response, not with the request. 0 or less means no limit.

> [!WARNING]
> Give the next handler the original `rw`, never the `answerwriter.Writer`. The time limit would cut downloads and streams.

## Good to know

- `http.NewResponseController` works on a `Writer`.
- It does not limit how many responses are written at once.
