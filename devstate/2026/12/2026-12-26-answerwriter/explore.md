# Explore

## Concepts
- Source: `pkg/answerwriter/writer.go` of crowdsec-bouncer-traefik-plugin (PR #290), 94 lines, standard library only, nothing specific to CrowdSec.
- `answerwriter/` (new): one `Writer` per response. The middleware writes its page into it, then calls `Finish`.
- Call sites in this library: 0. Searched every non-test package for `http.ResponseWriter` and `http.ResponseController`; only the e2e probes and `traefikemulator` use the first.
- Reproduce: a server test with a client that never reads (HTTP/1.1) and one with a stream window of 0 (HTTP/2). Without the deadline both keep the request.

```
middleware -- New(rw, timeout) --> write page --> Finish() -- "" | timeout | closed --> middleware logs it
           `- next.ServeHTTP(rw)   (original writer, never the Writer)
```

## Decisions
- Chosen: move the package as it is, with the same names, so the plugin changes only its import.
- Chosen: zero or a negative timeout sets no deadline, and `Finish` then leaves the deadline of the server alone.
- Chosen: `Finish` returns the cut and the caller decides how to log it.
- Rejected: a default timeout in the library. The right value depends on the pages of each middleware.
- Rejected: a wrapper for the next handler. It would cut downloads and streams.
- Live contract: new spec for the package.

## Open questions
- Q: What does clearing the deadline protect?
  Rank: additive asked — new package; Desired 1
  Decision: resolved — not the next request of a kept-alive connection: `net/http` clears the write deadline after every request (Go 1.21.13 and 1.25.6, `server.go` `conn.serve`), and a server test passes without the clear. It protects a middleware in front that writes after this one returned, such as Traefik `errors`: a server test with an outer handler that writes past the deadline fails without the clear.
  By: explore
- Q: Which name does the package get?
  Rank: additive asked — new package; Desired 1
  Decision: resolved — `answerwriter`, the name it has in the plugin.
  By: explore
