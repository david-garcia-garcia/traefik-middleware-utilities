package backendbackoff

import (
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

func TestYaegi_AllowThenReportTrips(t *testing.T) {
	got := yaegitest.Eval(t, `tripprobe.TripAfterFailures()`, tripprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi trip: %q, want ok", got)
	}
}

func TestYaegi_TrippedThenProbe(t *testing.T) {
	got := yaegitest.Eval(t, `tripprobe.TrippedThenProbe()`, tripprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi tripped then probe: %q, want ok", got)
	}
}

const tripprobeSrc = `package tripprobe

import (
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
)

func TripAfterFailures() string {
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
	for i := 0; i < 5; i++ {
		p, _, allowErr := gate.Allow("k")
		if allowErr != nil {
			return "allow:" + allowErr.Error()
		}
		if !p.Allowed() {
			return "early"
		}
		if _, reportErr := gate.Report(p, false); reportErr != nil {
			return "report:" + reportErr.Error()
		}
	}
	p, _, err := gate.Allow("k")
	if err != nil {
		return "deny:" + err.Error()
	}
	if p.Allowed() {
		return "not-denied"
	}
	return "ok"
}

func TrippedThenProbe() string {
	now := time.Unix(1700000000, 0)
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
	gate.SetNowForTest(func() time.Time { return now })
	for i := 0; i < 5; i++ {
		p, _, allowErr := gate.Allow("k")
		if allowErr != nil {
			return "allow:" + allowErr.Error()
		}
		if p.Probe() {
			return "closed-probe"
		}
		if _, reportErr := gate.Report(p, false); reportErr != nil {
			return "report:" + reportErr.Error()
		}
	}
	tripped, err := gate.Tripped("k")
	if err != nil {
		return "tripped:" + err.Error()
	}
	if !tripped {
		return "not-tripped"
	}
	now = now.Add(time.Second)
	p, _, err := gate.Allow("k")
	if err != nil {
		return "probe:" + err.Error()
	}
	if !p.Allowed() || !p.Probe() {
		return "not-probe"
	}
	if _, err := gate.Report(p, true); err != nil {
		return "close:" + err.Error()
	}
	tripped, err = gate.Tripped("k")
	if err != nil {
		return "tripped:" + err.Error()
	}
	if tripped {
		return "still-tripped"
	}
	return "ok"
}
`
