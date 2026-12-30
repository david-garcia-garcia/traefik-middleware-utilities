package backendbackoff

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// BenchmarkYaegiAllow measures interpreted new-key admission against a full table of live keys.
func BenchmarkYaegiAllow(b *testing.B) {
	b.Run("new-key-full-table", func(b *testing.B) {
		yaegitest.Bench(b, nil, fmt.Sprintf(`gatebench.SetupFullTable(%d)`, maxMemorySources), `gatebench.NewKeyLoop(%d)`, gatebenchSrc)
	})
}

// gatebenchSrc is the interpreted probe: Setup fills the store; NewKeyLoop Allows never-seen keys.
const gatebenchSrc = `package gatebench

import (
	"strconv"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
)

// benchGate and benchNewKeys are the state SetupFullTable leaves for the timed loop.
var (
	benchGate    *backendbackoff.Gate
	benchNewKeys int
)

// SetupFullTable fills the store with count live keys on a frozen clock for NewKeyLoop.
func SetupFullTable(count int) string {
	gate, err := backendbackoff.New(backendbackoff.Config{
		FailureRatio: 0.30,
		TripFailures: 5,
		BaseCooldown: time.Second,
		MaxCooldown:  10 * time.Second,
		Jitter:       0,
		TTL:          time.Minute,
	})
	if err != nil {
		return "new:" + err.Error()
	}
	now := time.Unix(1700000000, 0)
	gate.SetNowForTest(func() time.Time { return now })
	benchGate = gate
	return NewKeyLoop(count)
}

// NewKeyLoop runs count Allow calls, each on a never-seen key, so every one evicts a live key.
func NewKeyLoop(count int) string {
	for i := 0; i < count; i++ {
		benchNewKeys++
		p, _, err := benchGate.Allow("new:" + strconv.Itoa(benchNewKeys))
		if err != nil {
			return "allow:" + err.Error()
		}
		if !p.Allowed() {
			return "denied"
		}
	}
	return "ok"
}
`
