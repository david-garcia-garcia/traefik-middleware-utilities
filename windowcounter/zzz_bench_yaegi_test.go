package windowcounter

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// BenchmarkYaegiTake measures interpreted Take against each live engine (WINDOWCOUNTER_LIVE_*) in every benchTakeModes mode:
// one hot key and 10k rotating keys, the interpreted twins of BenchmarkTake's hot-key and rotating-10k. Setup Takes every
// key once, untimed. It skips under
// -short or when no engine address is set.
func BenchmarkYaegiTake(b *testing.B) {
	for _, engine := range liveEngineAddrs(b) {
		engine := engine
		for _, mode := range benchTakeModes {
			mode := mode
			b.Run(engine.name+"/"+mode.name+"/hot-key", func(b *testing.B) {
				runYaegiLimiterBench(b, engine.addr, mode.syncRate, 1, "Loop")
			})
			b.Run(engine.name+"/"+mode.name+"/rotating-10k", func(b *testing.B) {
				runYaegiLimiterBench(b, engine.addr, mode.syncRate, benchRotatingKeys, "Loop")
			})
		}
	}
}

// BenchmarkYaegiPeek is the interpreted twin of BenchmarkPeek: exact Peek on one hot key and on 10k rotating keys.
func BenchmarkYaegiPeek(b *testing.B) {
	for _, engine := range liveEngineAddrs(b) {
		engine := engine
		b.Run(engine.name+"/sync-rate-0/hot-key", func(b *testing.B) {
			runYaegiLimiterBench(b, engine.addr, 0, 1, "PeekLoop")
		})
		b.Run(engine.name+"/sync-rate-0/rotating-10k", func(b *testing.B) {
			runYaegiLimiterBench(b, engine.addr, 0, benchRotatingKeys, "PeekLoop")
		})
	}
}

// runYaegiLimiterBench times the probe's loop function (Loop for Take, PeekLoop for Peek) with keyCount keys at syncRate
// against the engine at addr.
func runYaegiLimiterBench(b *testing.B, addr string, syncRate time.Duration, keyCount int, loopFunc string) {
	b.Helper()
	yaegitest.Bench(b, func() int64 { return liveBenchRoundTrips(b, addr) },
		fmt.Sprintf(`takebench.Setup(%q, %d, %d, %q)`, addr, syncRate.Milliseconds(), keyCount, benchRunPrefix()),
		"takebench."+loopFunc+"(%d)", takebenchSrc)
}

// BenchmarkYaegiFlush measures one interpreted buffered flush of 1000 dirty window keys against each live engine
// (WINDOWCOUNTER_LIVE_*). sync_rate is one hour, so the only flush is the one Sleep runs. The probe times the flushes alone:
// the Takes that dirty the keys before each one read Redis.
func BenchmarkYaegiFlush(b *testing.B) {
	for _, engine := range liveEngineAddrs(b) {
		addr := engine.addr
		b.Run(engine.name+"/dirty-keys-1000", func(b *testing.B) {
			program := yaegitest.Start(b, []string{
				fmt.Sprintf(`takebench.Setup(%q, %d, %d, %q)`, addr, time.Hour.Milliseconds(), benchFlushKeys, benchRunPrefix()),
				`takebench.FlushNanos(10)`,
			}, takebenchSrc)
			if got := program.Next(); got != "ok" {
				b.Fatalf("Setup = %q, want ok", got)
			}
			got := program.Next()
			perFlush, err := strconv.ParseFloat(got, 64)
			if err != nil {
				b.Fatalf("FlushNanos = %q, want a number", got)
			}
			b.ReportMetric(perFlush, "ns/op")
		})
	}
}

// takebenchSrc is the interpreted probe: Setup builds one limiter and Takes every key once, Loop Takes the keys in
// turn, PeekLoop Peeks them in turn.
const takebenchSrc = `package takebench

import (
	"context"
	"strconv"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/windowcounter"
)

// benchLimiter and benchKeys are the state Setup leaves for the loops.
var (
	benchLimiter *windowcounter.Limiter
	benchKeys    []string
)

// Setup builds a limiter with sync_rate syncRateMs and Takes keys prefix0..prefix(keyCount-1) once each.
func Setup(host string, syncRateMs int64, keyCount int, prefix string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host})
	if err != nil {
		return "client:" + err.Error()
	}
	limiter, err := windowcounter.New(client, time.Duration(syncRateMs)*time.Millisecond)
	if err != nil {
		return "new:" + err.Error()
	}
	benchLimiter = limiter
	benchKeys = make([]string, keyCount)
	for i := range benchKeys {
		benchKeys[i] = prefix + strconv.Itoa(i)
	}
	return Loop(keyCount)
}

// Loop runs count Take calls over the keys in turn.
func Loop(count int) string {
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := benchLimiter.Take(ctx, benchKeys[i%len(benchKeys)], int64(1)<<40, time.Minute); err != nil {
			return "take:" + err.Error()
		}
	}
	return "ok"
}

// PeekLoop runs count Peek calls over the keys in turn.
func PeekLoop(count int) string {
	ctx := context.Background()
	for i := 0; i < count; i++ {
		if _, err := benchLimiter.Peek(ctx, benchKeys[i%len(benchKeys)], int64(1)<<40, time.Minute); err != nil {
			return "peek:" + err.Error()
		}
	}
	return "ok"
}

// FlushNanos Takes every key once and flushes, count times, and returns the mean nanoseconds of a flush.
func FlushNanos(count int) string {
	var flushing time.Duration
	for i := 0; i < count; i++ {
		if got := Loop(len(benchKeys)); got != "ok" {
			return got
		}
		start := time.Now()
		benchLimiter.Sleep()
		flushing += time.Since(start)
		if _, err := benchLimiter.Outage(); err != nil {
			return "flush:" + err.Error()
		}
		benchLimiter.Wake()
	}
	return strconv.FormatInt(flushing.Nanoseconds()/int64(count), 10)
}
`
