package simpleredis

import (
	"fmt"
	"testing"
)

// abandoncostprobeSrc is interpreted, so the abandon runs under Yaegi as in a Traefik plugin, where a
// search of the queue per abandon is expensive enough to stall the pool.
const abandoncostprobeSrc = `package abandoncostprobe

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// AbandonCost holds the only turn of a PoolSize 1 client (the peer holds every GET), queues depth
// waiters that stay, then k more behind them, cancels only those k, and reports the mean nanoseconds
// from the cancel until all k have returned. The waiters that stay are cancelled afterwards.
func AbandonCost(host string, depth, k int) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, PoolSize: 1, MaxIdleConns: 1,
		PoolTimeout: time.Minute, CommandTimeout: time.Minute, MaxRetries: -1})
	if err != nil {
		return "new:" + err.Error()
	}
	go func() { _, _ = client.Get(context.Background(), "hit") }()
	time.Sleep(50 * time.Millisecond)

	stayCtx, cancelStay := context.WithCancel(context.Background())
	var stay sync.WaitGroup
	for i := 0; i < depth; i++ {
		stay.Add(1)
		go func() {
			defer stay.Done()
			_, _ = client.Get(stayCtx, "hit")
		}()
	}
	time.Sleep(time.Duration(50+depth/16) * time.Millisecond)

	leaveCtx, cancelLeave := context.WithCancel(context.Background())
	var leave sync.WaitGroup
	for i := 0; i < k; i++ {
		leave.Add(1)
		go func() {
			defer leave.Done()
			_, _ = client.Get(leaveCtx, "hit")
		}()
	}
	time.Sleep(100 * time.Millisecond)

	start := time.Now()
	cancelLeave()
	leave.Wait()
	elapsed := time.Since(start)

	cancelStay()
	stay.Wait()
	return fmt.Sprintf("ns=%d", elapsed.Nanoseconds()/int64(k))
}
`

// TestYaegi_PoolAbandonCostIsFlatWithQueueDepth proves, interpreted, that a borrow giving up costs the
// same whether 64 or 4096 borrows are queued ahead of it. The ratio of the two costs is measured on the
// same machine, so it does not depend on how fast that machine is; a deep cost under 20µs passes
// whatever the ratio, because a coarse clock can read the shallow run as zero. A give-up that searched the queue
// for itself made the deep queue tens of times dearer, and under load that search, held under the pool
// lock, is what stalled the give-backs (TestYaegiLoad_SaturatedPoolKeepsServing).
func TestYaegi_PoolAbandonCostIsFlatWithQueueDepth(t *testing.T) {
	if raceDetectorOn {
		t.Skip("race is inside github.com/traefik/yaegi/interp, not this client; the run without -race covers this")
	}
	fake, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	fake.holdGetsForTest(t)
	t.Cleanup(fake.releaseHeldGetsForTest)
	goPath := t.TempDir()
	writeGopathSimpleredis(t, goPath)
	writeGopathFile(t, goPath, "abandoncostprobe", "probe.go", abandoncostprobeSrc)

	const leaving = 1024
	cost := func(depth int) int64 {
		// Best of three: noise only ever adds time.
		best := int64(-1)
		for run := 0; run < 3; run++ {
			got := evalAbandonCost(t, goPath, fmt.Sprintf(`abandoncostprobe.AbandonCost(%q, %d, %d)`, addr, depth, leaving))
			var ns int64
			if _, err := fmt.Sscanf(got, "ns=%d", &ns); err != nil {
				t.Fatalf("probe result %q: %v", got, err)
			}
			if best < 0 || ns < best {
				best = ns
			}
		}
		return best
	}
	shallow, deep := cost(64), cost(4096)
	ratio := float64(deep) / float64(shallow)
	t.Logf("ns per give-up: %d behind 64 waiters, %d behind 4096 (ratio %.2f)", shallow, deep, ratio)
	// Both bounds must break: a coarse clock (Windows) can read a cheap shallow run as 0ns, which makes
	// the ratio meaningless, while an O(queue) give-up behind 4096 waiters measured tens of microseconds.
	if ratio > 4 && deep > 20_000 {
		t.Fatalf("a give-up behind 4096 waiters cost %.1fx one behind 64 (%dns vs %dns), want at most 4x: the give-up grows with the queue", ratio, deep, shallow)
	}
}

// evalAbandonCost evaluates expr in a GOPATH interp with stdlib only (no unsafe).
func evalAbandonCost(t *testing.T, goPath, expr string) string {
	t.Helper()
	return evalPackageProbe(t, goPath, "abandoncostprobe", expr)
}
