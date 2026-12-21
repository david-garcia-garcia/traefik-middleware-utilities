package simpleredis

import (
	"fmt"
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
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// Saturate measures what PoolSize closed-loop workers get through, then offers mult times that rate
// open loop for durMs and reports what came back. Each Get runs under a deadline of budgetMs minus a
// random share of up to jitterPct percent, so with jitter waiters give up out of arrival order. It ends with
// PoolSize concurrent Gets that must all succeed, so a lost or leaked turn shows up as rest=fail.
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
	ok, poolWait, ctxErr, other := 0, 0, 0, 0
	var latencies []time.Duration
	start := time.Now()
	offered := 0
	for tick := 0; tick < durMs; tick++ {
		if d := time.Until(start.Add(time.Duration(tick) * time.Millisecond)); d > 0 {
			time.Sleep(d)
		}
		for i := 0; i < perTick; i++ {
			offered++
			wg.Add(1)
			deadline := budget - time.Duration(rand.Intn(jitterPct+1))*budget/100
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
				case ctx.Err() != nil:
					ctxErr++
				default:
					other++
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
			rest = "fail:" + err.Error()
		}
	}

	return fmt.Sprintf("capacity=%d offered=%d elapsedms=%d ok=%d poolwait=%d ctx=%d other=%d p99ms=%d maxms=%d overfrees=%d rest=%s",
		capacity, offered, elapsed.Milliseconds(), ok, poolWait, ctxErr, other,
		p99.Milliseconds(), maxLat.Milliseconds(), client.OverFrees(), rest)
}
`

// evalPoolload evaluates expr in a GOPATH interp with stdlib only (no unsafe).
func evalPoolload(t *testing.T, goPath, expr string) string {
	t.Helper()
	interpreter := interp.New(interp.Options{GoPath: goPath})
	if err := interpreter.Use(stdlib.Symbols); err != nil {
		t.Fatalf("use stdlib: %v", err)
	}
	if _, err := interpreter.Eval(`import "poolloadprobe"`); err != nil {
		t.Fatalf("import poolloadprobe: %v", err)
	}
	evaluated, err := interpreter.Eval(expr)
	if err != nil {
		t.Fatalf("eval %s: %v", expr, err)
	}
	return evaluated.Interface().(string)
}

// poolLoadResult is what Saturate reports.
type poolLoadResult struct {
	capacity, offered, elapsedMs, ok, poolWait, ctxErr, other, p99Ms, maxMs int
	overFrees                                                               int64
	rest                                                                    string
}

func runPoolLoad(t *testing.T, mult, durMs, budgetMs, jitterPct int) poolLoadResult {
	t.Helper()
	fake, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	// Each GET holds its socket 2ms, so the default 8 sockets serve about 4000/s whatever the CPU.
	fake.mu.Lock()
	fake.getDelay = 2 * time.Millisecond
	fake.mu.Unlock()
	goPath := t.TempDir()
	writeGopathSimpleredis(t, goPath)
	writeGopathFile(t, goPath, "poolloadprobe", "probe.go", poolloadprobeSrc)
	expr := fmt.Sprintf(`poolloadprobe.Saturate(%q, %d, %d, %d, %d)`, addr, mult, durMs, budgetMs, jitterPct)
	got := evalPoolload(t, goPath, expr)
	t.Log(got)
	var r poolLoadResult
	if _, err := fmt.Sscanf(got, "capacity=%d offered=%d elapsedms=%d ok=%d poolwait=%d ctx=%d other=%d p99ms=%d maxms=%d overfrees=%d rest=%s",
		&r.capacity, &r.offered, &r.elapsedMs, &r.ok, &r.poolWait, &r.ctxErr, &r.other, &r.p99Ms, &r.maxMs, &r.overFrees, &r.rest); err != nil {
		t.Fatalf("probe result %q: %v", got, err)
	}
	return r
}

// TestYaegiLoad_SaturatedPoolKeepsServing offers six times the pool's capacity to an interpreted client
// on two Ps and fails if the pool collapses: goodput must hold at least a quarter of the measured
// capacity, every call must come back near its own deadline, the run must not drag past its length,
// and the pool must come back whole.
//
// Before abandons were O(1), each waiter that gave up searched the queue under the pool lock, twice
// (pool timer and request context). Interpreted and CPU-bound, those searches held the lock long enough
// that give-backs queued behind them and more waiters ran out of time: with this load the old code
// served 4 to 12 percent, p99 was 7 to 11 seconds, and a 3 second run took 10 to 14 seconds. The new
// code served 53 to 58 percent with the slowest call under 450ms.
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
	// Two Ps: the collapse needs the interpreted pool code to compete for CPU, as in a Traefik with a CPU
	// limit, and the result must not depend on how many cores the runner has.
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
			r := runPoolLoad(t, mult, durMs, budgetMs, tc.jitterPct)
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
			if r.other != 0 {
				t.Errorf("%d calls failed with something other than a pool wait or their deadline", r.other)
			}
			if r.overFrees != 0 {
				t.Errorf("OverFrees = %d, want 0", r.overFrees)
			}
			if r.rest != "ok" {
				t.Errorf("at rest PoolSize concurrent Gets: %s, want every turn back", r.rest)
			}
		})
	}
}
