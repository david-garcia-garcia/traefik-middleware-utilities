package simpleredis

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// BenchmarkYaegiGet measures interpreted Get against the same fake server the compiled benchmarks use.
func BenchmarkYaegiGet(b *testing.B) {
	_, addr := startFakeRedis(b, map[string]string{"hit": "t"})
	yaegitest.Bench(b, nil, "", fmt.Sprintf(`loopprobe.GetLoop(%q, %%d)`, addr), loopprobeSrc)
}

const loopprobeSrc = `package loopprobe

import (
	"context"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// GetLoop builds one client with New and runs count Get calls.
func GetLoop(host string, count int) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host})
	if err != nil {
		return "new:" + err.Error()
	}
	for i := 0; i < count; i++ {
		if _, err := client.Get(context.Background(), "hit"); err != nil {
			return "get:" + err.Error()
		}
	}
	return "ok"
}
`
