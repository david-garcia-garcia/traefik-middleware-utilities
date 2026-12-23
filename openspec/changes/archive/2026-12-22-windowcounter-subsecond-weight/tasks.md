# Tasks

## 1. Weight

- [x] 1.1 `weightAt` takes the elapsed time as a `time.Duration`; `slidingAt` passes it from the clock without rounding to seconds. The retry-after search still steps whole seconds.

## 2. Tests

- [x] 2.1 `windowcounter/zzz_repro_subsecond_weight_test.go`: a steady rate under the limit is never denied for 1s, 2s, 3s, and 10s windows, exact and buffered; the weight falls within a second for Take and Peek.
- [x] 2.2 `TestStatus_RetrySecondIsTheFirstAdmittingSecond` also covers calls made partway through a second.
- [x] 2.3 `TestYaegi_SteadyRateUnderTheLimitIsNeverDenied`, and the same probe against live Redis and Dragonfly.

## 3. Docs

- [x] 3.1 `knowledge/devdocs/std_go_windowcounter.md` states that `elapsed` keeps the fraction of a second.
