package tokenbucket

import (
	"math"
	"time"
)

// maxDurationNanos is the largest time.Duration as a float; a float duration at or above it saturates.
const maxDurationNanos = float64(math.MaxInt64)

// Status is the outcome of one Allow: whether the consume is allowed, plus the bucket values a caller needs to write
// rate-limit response headers. The library never writes HTTP and never sleeps.
type Status struct {
	// Allowed is true when the wait in microseconds is at most maxDelay truncated to whole microseconds.
	Allowed bool
	// Limit is burst.
	Limit int64
	// Remaining is the whole tokens the store keeps after this Allow (after the refund when denied), never above Limit.
	Remaining int64
	// Period is burst / rate, the time to refill an empty bucket. It is derived: the library has no configured period.
	Period time.Duration
	// Reset is the time until the bucket is full again.
	Reset time.Duration
	// RetryAfter is the wait when denied (the full wait, not wait minus maxDelay), and zero when allowed.
	RetryAfter time.Duration
	// Delay is the wait when allowed, which the caller sleeps to keep Traefik's delayed admit, and zero when denied.
	// Delay + RetryAfter is the wait the store computed.
	Delay time.Duration
}

// newStatus builds the Status of one Allow from the tokens the store keeps after it and the wait in microseconds. Memory and
// Redis both call it, so every field is computed the same way on both stores.
//
// Period comes precomputed from the clock. The fields are computed in locals and returned as one literal: setting fields on a
// Status after its literal stalled the compiled return copy (BenchmarkMemoryAllow/hot-key, about 41 vs 35 ns).
func newStatus(clock clockConfig, tokens, waitMicro float64) Status {
	burst := float64(clock.burst)
	// Admit uses whole microseconds, same units as consumeOne refund and Lua ARGV.
	allowed := waitMicro <= float64(clock.maxDelay.Microseconds())
	// Remaining is floor(tokens) clamped to [0, burst]: the clamp holds when Redis's 14-digit tokens text or float64(burst)
	// rounds above burst; int64 truncation is floor for tokens >= 1; NaN fails both comparisons and stays 0.
	remaining := int64(0)
	if tokens >= burst {
		remaining = clock.burst
	} else if tokens >= 1 {
		remaining = int64(tokens)
	}
	// Reset is the time to refill burst - tokens, saturating and never negative.
	reset := durationFromNanos((burst - tokens) * float64(time.Second) / clock.rate)
	// The same wait is a delay on admit and a retry-after on deny, saturating and never negative.
	wait := durationFromNanos(waitMicro * float64(time.Microsecond))
	// One literal per outcome: the wait goes to Delay or RetryAfter.
	if allowed {
		return Status{Allowed: true, Limit: clock.burst, Remaining: remaining, Period: clock.period, Reset: reset, Delay: wait}
	}
	return Status{Limit: clock.burst, Remaining: remaining, Period: clock.period, Reset: reset, RetryAfter: wait}
}

// refillPeriod is burst / rate as a duration, the time to refill an empty bucket, computed once per limiter. It multiplies
// before dividing so a whole result stays exact (5 tokens at 10/s is 500ms); dividing by limitPerMicro gives 499.999999ms.
func refillPeriod(rate float64, burst int64) time.Duration {
	return durationFromNanos(float64(burst) * float64(time.Second) / rate)
}

// durationFromNanos converts float nanoseconds to a duration: zero when not positive (or NaN), the maximum duration when
// larger than a duration can hold. newStatus inlines the same rule.
func durationFromNanos(nanos float64) time.Duration {
	if nanos >= maxDurationNanos {
		return math.MaxInt64
	}
	if nanos > 0 {
		return time.Duration(nanos)
	}
	return 0
}
