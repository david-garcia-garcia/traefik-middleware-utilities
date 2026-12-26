# Shared writer for the responses a middleware sends itself

Origin of the ask: owner, chat 2026-12-26.

Move the response writer of crowdsec-bouncer-traefik-plugin (`pkg/answerwriter`, PR #290) into this library, so other
middlewares can reuse it. traefik-geoblock also writes its own ban page, with no time limit.

## Desired
1. A package with the writer, its finish step, and the response controller helper, with the behavior it has in the plugin.
2. A timeout of zero or less means no deadline, instead of a response that is cut at once.
3. Docs say that it is only for responses the middleware writes itself, never for the next handler.
4. Proven compiled and under Yaegi.

## Out of scope
A limit of simultaneous responses. Reading WAF responses. The setting and its default, which stay in each middleware.
