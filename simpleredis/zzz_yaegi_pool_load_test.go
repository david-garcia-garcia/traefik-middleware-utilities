package simpleredis

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/traefik/yaegi/interp"
	"github.com/traefik/yaegi/stdlib"
)

// poolloadprobeSrc is interpreted: the borrows, the abandons and the give-backs all run under Yaegi, as
// in a Traefik plugin, because that is where the cost of the pool's critical sections decides whether a
// saturated pool keeps serving.
const poolloadprobeSrc = `package poolloadprobe

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// Saturate measures what PoolSize closed-loop workers get through, then offers mult times that rate
// open loop for durMs and reports what came back. Each Get runs under a deadline of budgetMs minus a
// random share of up to jitterPct percent, so with jitter waiters give up out of arrival order. It ends
// with PoolSize concurrent Gets that must all succeed, so a lost or leaked turn shows up as rest=fail.
func Saturate(host string, mult, durMs, budgetMs, jitterPct int) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, MaxRetries: -1})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	poolSize := client.PoolSize()
	budget := time.Duration(budgetMs) * time.Millisecond

	// Capacity: PoolSize workers, never more than PoolSize borrows, so no waiting.
	var mu sync.Mutex
	served := 0
	var wg sync.WaitGroup
	measure := 400 * time.Millisecond
	stopAt := time.Now().Add(measure)
	for w := 0; w < poolSize; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(stopAt) {
				if _, err := client.Get(context.Background(), "hit"); err == nil {
					mu.Lock()
					served++
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	capacity := served * 1000 / int(measure/time.Millisecond)
	if capacity == 0 {
		return "capacity=0"
	}

	// Overload: open loop at mult x capacity, launched in 1ms ticks.
	rate := capacity * mult
	perTick := rate / 1000
	if perTick < 1 {
		perTick = 1
	}
	ok, poolWait, expired, other := 0, 0, 0, 0
	otherText := "none"
	var latencies []time.Duration
	start := time.Now()
	offered := 0
	for tick := 0; tick < durMs; tick++ {
		if d := time.Until(start.Add(time.Duration(tick) * time.Millisecond)); d > 0 {
			time.Sleep(d)
		}
		for i := 0; i < perTick; i++ {
			offered++
			deadline := budget - time.Duration(rand.Intn(jitterPct+1))*budget/100
			wg.Add(1)
			go func(issued time.Time, deadline time.Duration) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), deadline)
				_, err := client.Get(ctx, "hit")
				cancel()
				lat := time.Since(issued)
				mu.Lock()
				latencies = append(latencies, lat)
				switch {
				case err == nil:
					ok++
				case simpleredis.IsPoolWait(err):
					poolWait++
				case errors.Is(err, context.DeadlineExceeded) || err.Error() == simpleredis.RedisTimeout:
					expired++
				default:
					other++
					otherText = err.Error()
				}
				mu.Unlock()
			}(time.Now(), deadline)
		}
	}
	wg.Wait()
	elapsed := time.Since(start)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p99 := latencies[len(latencies)*99/100]
	maxLat := latencies[len(latencies)-1]

	// At rest: every turn must be back.
	rest := "ok"
	restErrs := make(chan error, poolSize)
	for w := 0; w < poolSize; w++ {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err := client.Get(ctx, "hit")
			restErrs <- err
		}()
	}
	for w := 0; w < poolSize; w++ {
		if err := <-restErrs; err != nil {
			rest = "fail"
		}
	}

	return fmt.Sprintf("capacity=%d offered=%d elapsedms=%d ok=%d poolwait=%d expired=%d other=%d p99ms=%d maxms=%d overfrees=%d rest=%s othertext=%q",
		capacity, offered, elapsed.Milliseconds(), ok, poolWait, expired, other,
		p99.Milliseconds(), maxLat.Milliseconds(), client.OverFrees(), rest, otherText)
}
`

// evalPackageProbe imports pkg from goPath in a fresh interp with stdlib only (no unsafe) and evaluates
// expr, which must return a string.
func evalPackageProbe(t *testing.T, goPath, pkg, expr string) string {
	t.Helper()
	interpreter := interp.New(interp.Options{GoPath: goPath})
	if err := interpreter.Use(stdlib.Symbols); err != nil {
		t.Fatalf("use stdlib: %v", err)
	}
	if _, err := interpreter.Eval(`import "` + pkg + `"`); err != nil {
		t.Fatalf("import %s: %v", pkg, err)
	}
	evaluated, err := interpreter.Eval(expr)
	if err != nil {
		t.Fatalf("eval %s: %v", expr, err)
	}
	return evaluated.Interface().(string)
}

// poolLoadResult is what Saturate reports.
type poolLoadResult struct {
	capacity, offered, elapsedMs, ok, poolWait, expired, other, p99Ms, maxMs int
	overFrees                                                                int64
	rest, otherText                                                          string
}

// runPoolLoad runs Saturate against a fake that holds each GET getDelay.
func runPoolLoad(t *testing.T, getDelay time.Duration, mult, durMs, budgetMs, jitterPct int) poolLoadResult {
	t.Helper()
	fake, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	fake.mu.Lock()
	fake.getDelay = getDelay
	fake.mu.Unlock()
	goPath := t.TempDir()
	writeGopathSimpleredis(t, goPath)
	writeGopathFile(t, goPath, "poolloadprobe", "probe.go", poolloadprobeSrc)
	got := evalPackageProbe(t, goPath, "poolloadprobe",
		fmt.Sprintf(`poolloadprobe.Saturate(%q, %d, %d, %d, %d)`, addr, mult, durMs, budgetMs, jitterPct))
	t.Log(got)
	var r poolLoadResult
	if _, err := fmt.Sscanf(got, "capacity=%d offered=%d elapsedms=%d ok=%d poolwait=%d expired=%d other=%d p99ms=%d maxms=%d overfrees=%d rest=%s othertext=%q",
		&r.capacity, &r.offered, &r.elapsedMs, &r.ok, &r.poolWait, &r.expired, &r.other, &r.p99Ms, &r.maxMs, &r.overFrees, &r.rest, &r.otherText); err != nil {
		t.Fatalf("probe result %q: %v", got, err)
	}
	return r
}

// TestYaegiLoad_SaturatedPoolKeepsServing offers six times the pool's capacity to an interpreted client
// on two Ps, with deadlines in arrival order and out of it.
//
// Always, the pool must stay whole under that load: no call fails with anything but a pool wait or its
// deadline, nothing is over-freed, and PoolSize concurrent Gets succeed afterwards.
//
// With SIMPLEREDIS_LOAD_STRICT=1 it also fails if the pool collapses: goodput under a quarter of the
// measured capacity, a call returning more than 750ms past its deadline, or the 3 second run dragging
// past 4.5 seconds. Those bounds need two cores the load does not saturate; on a slower or busier
// machine any implementation degrades, so they are not enforced in CI. TestYaegi_PoolAbandonCostIsFlatWithQueueDepth
// is the CI guard for the cause.
//
// Measured on a desktop CPU, before abandons were O(1): 4 to 16 percent served, slowest call 7.9 to
// 13.4 seconds, the 3 second run taking 9.3 to 14.4 seconds. After: 41 to 62 percent served, slowest
// call under 450ms, the run taking 3.2 to 3.3 seconds.
//
// The deadlines stay above PoolTimeout (200ms) so a waiter has budget left for its command when it gets
// a turn. With deadlines below PoolTimeout, or two commands under one deadline, the FIFO hands turns to
// waiters about to expire and goodput falls with either implementation; that is a separate limit of the
// FIFO, not of the abandon, and this test does not cover it.
func TestYaegiLoad_SaturatedPoolKeepsServing(t *testing.T) {
	if testing.Short() {
		t.Skip("load test: runs without -short")
	}
	if raceDetectorOn {
		t.Skip("race is inside github.com/traefik/yaegi/interp, not this client; the run without -race covers this")
	}
	strict := os.Getenv("SIMPLEREDIS_LOAD_STRICT") == "1"
	// Two Ps: the collapse needs the interpreted pool code to compete for CPU, as in a Traefik with a CPU
	// limit.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))

	cases := []struct {
		name      string
		jitterPct int
	}{
		// One deadline for all: waiters give up in arrival order, on the pool timer.
		{name: "in-order", jitterPct: 0},
		// Deadlines from 125ms to 250ms: waiters give up out of arrival order, many on the request context.
		{name: "out-of-order", jitterPct: 50},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const mult, durMs, budgetMs = 6, 3000, 250
			r := runPoolLoad(t, 2*time.Millisecond, mult, durMs, budgetMs, tc.jitterPct)
			if r.other != 0 {
				t.Errorf("%d calls failed with something other than a pool wait or their deadline (last: %s)", r.other, r.otherText)
			}
			if r.overFrees != 0 {
				t.Errorf("OverFrees = %d, want 0", r.overFrees)
			}
			if r.rest != "ok" {
				t.Errorf("at rest PoolSize concurrent Gets: %s, want every turn back", r.rest)
			}
			if !strict {
				return
			}
			if minOK := r.capacity * durMs / 1000 / 4; r.ok < minOK {
				t.Errorf("served %d of %d offered, want at least %d (a quarter of the measured %d/s over %dms): the saturated pool collapsed",
					r.ok, r.offered, minOK, r.capacity, durMs)
			}
			if limit := budgetMs + 750; r.maxMs > limit {
				t.Errorf("slowest call took %dms, want at most %dms (deadline %dms + 750ms)", r.maxMs, limit, budgetMs)
			}
			if limit := durMs + 1500; r.elapsedMs > limit {
				t.Errorf("the %dms run took %dms, want at most %dms: calls are returning long after their deadline", durMs, r.elapsedMs, limit)
			}
		})
	}
}
