package reclaim

import (
	"fmt"
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

// TestYaegi_OpenHooksRunSleepWakeClose proves Open Hooks funcs run under the interpreter.
func TestYaegi_OpenHooksRunSleepWakeClose(t *testing.T) {
	got := yaegitest.Eval(t, `hookprobe.RunHooks()`, hookprobeRunSrc)
	var sleeps, wakes, closes int
	if _, err := fmt.Sscanf(got, "%d %d %d", &sleeps, &wakes, &closes); err != nil {
		t.Fatalf("hook counts %q: %v", got, err)
	}
	if sleeps < 1 || wakes < 1 || closes < 1 {
		t.Fatalf("hook counts %q, want each at least 1", got)
	}
}

// TestYaegi_WatchPublishedDeliveredToFuncAny proves Watch delivers Published to func(any) under Yaegi.
func TestYaegi_WatchPublishedDeliveredToFuncAny(t *testing.T) {
	got := yaegitest.Eval(t, `aliasprobe.RunWatchPublished()`, aliasWatchYaegiSrc)
	if got != "ok" {
		t.Fatalf("Watch Published under Yaegi: %q, want ok", got)
	}
}

// TestYaegi_OpenTypedCallExpressionReturnsT proves OpenTyped as a call expression under Yaegi.
func TestYaegi_OpenTypedCallExpressionReturnsT(t *testing.T) {
	got := yaegitest.Eval(t, `hookprobe.RunOpenTyped()`, hookprobeTypedSrc)
	if got != "ok" {
		t.Fatalf("OpenTyped call expression: %q, want ok", got)
	}
}

// TestYaegi_GraceExpireDoesNotHang drops many last holders at once with a positive grace: every grace timer must close its
// value.
func TestYaegi_GraceExpireDoesNotHang(t *testing.T) {
	got := yaegitest.Eval(t, `graceprobe.ConcurrentExpire()`, graceExpireHangSrc)
	if got != "ok" {
		t.Fatalf("yaegi grace expire: %q, want ok", got)
	}
}

const aliasWatchYaegiSrc = `package aliasprobe

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

type client struct{ id string }

// RunWatchPublished stores Published in atomic.Value via func(any) and SetAlias.
func RunWatchPublished() string {
	tab := reclaim.New(reclaim.Config{Grace: 0})
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	var dest atomic.Value
	ctx := context.Background()
	tab.Watch(ctx, "alias:shared", (*client)(nil), func(published any) {
		notice, ok := published.(reclaim.Published)
		if !ok {
			return
		}
		dest.Store(&reclaim.Box{Value: notice.Value})
	})
	c := &client{id: "A"}
	if _, err := tab.OpenWithHooks(ctx, "owner", logger, func() (any, reclaim.Hooks, error) {
		return c, reclaim.Hooks{}, nil
	}); err != nil {
		return "open:" + err.Error()
	}
	if err := tab.SetAlias("owner", "alias:shared", "p", "g"); err != nil {
		return "alias:" + err.Error()
	}
	prev := dest.Load()
	boxed, ok := prev.(*reclaim.Box)
	if !ok || boxed.Value != c {
		return "value"
	}
	return "ok"
}
`

const hookprobeRunSrc = `package hookprobe

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

// RunHooks drives one incarnation through sleep, wake, and close via Open Hooks.
func RunHooks() string {
	var sleeps, wakes, closes atomic.Int32
	tab := reclaim.New(reclaim.Config{Grace: 20 * time.Millisecond})
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx, cancel := context.WithCancel(context.Background())
	_, err := tab.Open(ctx, "k", logger, func() (any, error) {
		return 1, nil
	}, reclaim.Hooks{
		Sleep:                  func() { sleeps.Add(1) },
		Wake:                   func() { wakes.Add(1) },
		Close:                  func() { closes.Add(1) },
		EnforceCloseBeforeOpen: true,
	})
	if err != nil {
		return "open:" + err.Error()
	}
	cancel()
	waitCount(&sleeps)
	ctx2, cancel2 := context.WithCancel(context.Background())
	_, err = tab.Open(ctx2, "k", logger, func() (any, error) {
		return nil, fmt.Errorf("create ran again")
	}, reclaim.Hooks{})
	if err != nil {
		return "reopen:" + err.Error()
	}
	waitCount(&wakes)
	cancel2()
	waitCount(&closes)
	return fmt.Sprintf("%d %d %d", sleeps.Load(), wakes.Load(), closes.Load())
}

func waitCount(hookCount *atomic.Int32) {
	deadline := time.Now().Add(2 * time.Second)
	for hookCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
}
`

const hookprobeTypedSrc = `package hookprobe

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

type item struct {
	n int
}

// RunOpenTyped calls OpenTyped as a call expression in this package, which can name item.
func RunOpenTyped() string {
	tab := reclaim.New(reclaim.Config{Grace: 20 * time.Millisecond})
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stored, err := reclaim.OpenTyped[*item](ctx, tab, "k", logger, func() (any, reclaim.Hooks, error) {
		return &item{n: 7}, reclaim.Hooks{}, nil
	})
	if err != nil {
		return "open:" + err.Error()
	}
	if stored == nil || stored.n != 7 {
		return "value"
	}
	again, err := reclaim.OpenTyped[*item](ctx, tab, "k", logger, func() (any, reclaim.Hooks, error) {
		return &item{n: 8}, reclaim.Hooks{}, nil
	})
	if err != nil {
		return "bind:" + err.Error()
	}
	if again != stored {
		return "identity"
	}
	return "ok"
}
`

const graceExpireHangSrc = `package graceprobe

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

// ConcurrentExpire drops many keys at once so a missed grace timer cannot hide in a serial loop.
func ConcurrentExpire() string {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	tab := reclaim.New(reclaim.Config{Grace: time.Millisecond})
	for round := 0; round < 8; round++ {
		var wg sync.WaitGroup
		var misses atomic.Int32
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				var closes atomic.Int32
				ctx, cancel := context.WithCancel(context.Background())
				_, err := tab.Open(ctx, fmt.Sprintf("c%d-%d", round, n), logger, func() (any, error) {
					return n, nil
				}, reclaim.Hooks{
					Close: func() { closes.Add(1) },
				})
				if err != nil {
					misses.Add(1)
					return
				}
				cancel()
				deadline := time.Now().Add(2 * time.Second)
				for closes.Load() == 0 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if closes.Load() == 0 {
					misses.Add(1)
				}
			}(i)
		}
		wg.Wait()
		if misses.Load() > 0 {
			return fmt.Sprintf("concurrent-miss:round=%d misses=%d", round, misses.Load())
		}
	}
	return "ok"
}
`
