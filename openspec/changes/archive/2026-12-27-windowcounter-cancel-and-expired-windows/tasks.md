# Tasks

- [x] 1.1 `readCountLocked` returns a caller cancel instead of storing an outage; Take and Peek return it.
- [x] 1.2 `pruneLocked` drops expired windows with their delta, except one whose EVAL is in flight.
- [x] 2.1 Unit tests on the fake: cancel during the GET of the current and previous window, Take and Peek; caller deadline; long outage; expiry during an in-flight flush.
- [x] 2.2 The randomized index test accounts for deltas dropped with an expired window.
- [x] 2.3 Interpreted caller cancel under Yaegi.
- [x] 3.1 Spec, devdocs, and `README.md`.
