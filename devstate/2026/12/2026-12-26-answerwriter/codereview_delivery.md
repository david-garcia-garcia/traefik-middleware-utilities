# Delivery

## Motivation
Some middlewares answer a request themselves: a ban page, a challenge, an error. They write that page with no time limit unless the operator sets one in Traefik. A client that asks for the page and stops reading keeps the request, its goroutine and the page in memory.

crowdsec-bouncer-traefik-plugin solved this inside its own tree. traefik-geoblock writes a ban page and has no limit. The solution has several details that are easy to copy wrong, and some only fail under Yaegi.

Priority: P2 — a few clients can hold memory on a proxy that does not set `writeTimeout`, and a workaround exists

## Implementation
New package `answerwriter`, moved from the plugin. `New(rw, timeout)` returns a response writer. It sets a write deadline when the response starts. `Finish` flushes inside the deadline, clears it, and returns `timeout` or `closed` when the client did not get the whole response. The next handler keeps the original writer.

Two differences from the plugin's package:
- A timeout of zero or less sets no deadline. In the plugin it would cut the response at once.
- The reason written for clearing the deadline was wrong. `net/http` already clears it between requests. The clear is needed when a middleware in front writes later, and a test now covers that.

Tested on real servers, compiled and under Yaegi v0.16.1: an HTTP/1.1 client that never reads, an HTTP/2 client with a window of 0, and a handler in front that writes after the deadline. The tests fail when the flush or the clear is removed. This repository does not run the package inside Traefik; the plugin does.

Limits: it does not limit how many responses are written at once. From a Yaegi plugin the deadline works on Traefik v3.7.17 and later.

## What this changes
**Operators.** None.
**Admin users.** None.
**Developers.** New package `answerwriter`. Use it only for responses the middleware writes itself, and always call `Finish`.
**End users.** None.
