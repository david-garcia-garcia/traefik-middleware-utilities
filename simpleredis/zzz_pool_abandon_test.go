package simpleredis

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
)

// TestTurnAbandonSettlesWithoutTouchingQueue proves an abandon only settles its waiter: the entry
// stays on turnWaiters until a give-back reaches it, so the abandon does not depend on queue length.
func TestTurnAbandonSettlesWithoutTouchingQueue(t *testing.T) {
	_, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	sr := newTestRedis(t, Config{Host: addr, PoolSize: 1, MaxIdleConns: 1, PoolTimeout: 5 * time.Second})
	if !holdTurnForTest(sr) {
		t.Fatal("no free turn on a new client")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err, _, _ := sr.borrowSocket(ctx, false)
		done <- err
	}()
	waitQueuedTurnWaiters(t, sr, 1)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("borrowSocket = %v, want context.Canceled", err)
	}
	if waiting, entries := queuedTurnWaiters(sr), turnQueueLen(sr); waiting != 0 || entries != 1 {
		t.Fatalf("after abandon: waiting=%d entries=%d, want 0 waiting and 1 settled entry left for the give-back", waiting, entries)
	}
	sr.freeInUseTurn()
	assertTurnsFullAndNoOverFrees(t, sr)
}

// TestTurnGiveBackSkipsAbandonedWaiters proves a give-back passes over waiters that abandoned and
// hands the turn to the oldest waiter still waiting, in FIFO order, without losing a turn.
func TestTurnGiveBackSkipsAbandonedWaiters(t *testing.T) {
	_, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	sr := newTestRedis(t, Config{Host: addr, PoolSize: 1, MaxIdleConns: 1, PoolTimeout: 5 * time.Second})
	if !holdTurnForTest(sr) {
		t.Fatal("no free turn on a new client")
	}

	// Queue A B C D E; A, C and E abandon; B then D must get the turn.
	const waiters = 5
	order := make(chan int, waiters)
	errs := make(chan error, waiters)
	cancels := make([]context.CancelFunc, waiters)
	for i := 0; i < waiters; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancels[i] = cancel
		go func(id int) {
			conn, err, _, _ := sr.borrowSocket(ctx, false)
			if err != nil {
				errs <- err
				return
			}
			order <- id
			sr.release(conn, true)
		}(i)
		waitQueuedTurnWaiters(t, sr, i+1)
	}
	defer func() {
		for _, cancel := range cancels {
			cancel()
		}
	}()
	for _, id := range []int{0, 2, 4} {
		cancels[id]()
	}
	for i := 0; i < 3; i++ {
		select {
		case err := <-errs:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("abandoned waiter = %v, want context.Canceled", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("an abandoned waiter never returned")
		}
	}
	if waiting := queuedTurnWaiters(sr); waiting != 2 {
		t.Fatalf("waiting = %d after three abandons, want 2", waiting)
	}

	sr.freeInUseTurn()
	for _, want := range []int{1, 3} {
		select {
		case got := <-order:
			if got != want {
				t.Fatalf("turn went to waiter %d, want %d (FIFO over the live waiters)", got, want)
			}
		case err := <-errs:
			t.Fatalf("live waiter borrow = %v, want a socket", err)
		case <-time.After(2 * time.Second):
			t.Fatalf("live waiter %d never got the turn", want)
		}
	}
	waitTurnsFull(t, sr)
	assertTurnsFullAndNoOverFrees(t, sr)
}

// TestTurnDeepQueueAbandonKeepsHandoff abandons thousands of queued borrows on PoolTimeout while one
// turn is held, then proves the next borrow still gets the next give-back and the queue drains to empty.
func TestTurnDeepQueueAbandonKeepsHandoff(t *testing.T) {
	_, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	sr := newTestRedis(t, Config{Host: addr, PoolSize: 1, MaxIdleConns: 1, PoolTimeout: 30 * time.Millisecond})
	if !holdTurnForTest(sr) {
		t.Fatal("no free turn on a new client")
	}
	depth := 4000
	if raceDetectorOn {
		depth = 1000
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	poolWaits := 0
	for i := 0; i < depth; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err, _, _ := sr.borrowSocket(context.Background(), false)
			if IsPoolWait(err) {
				mu.Lock()
				poolWaits++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if poolWaits != depth {
		t.Fatalf("pool waits = %d, want %d (every queued borrow gives up while the turn is held)", poolWaits, depth)
	}
	if waiting := queuedTurnWaiters(sr); waiting != 0 {
		t.Fatalf("waiting = %d after every borrow gave up, want 0", waiting)
	}

	got := make(chan error, 1)
	go func() {
		conn, err, _, _ := sr.borrowSocket(context.Background(), false)
		if err == nil {
			sr.release(conn, true)
		}
		got <- err
	}()
	waitQueuedTurnWaiters(t, sr, 1)
	sr.freeInUseTurn()
	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("borrow behind %d abandoned entries = %v, want a socket", depth, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("borrow behind %d abandoned entries never got the turn", depth)
	}
	waitTurnsFull(t, sr)
	assertTurnsFullAndNoOverFrees(t, sr)
}

// BenchmarkTurnAbandon measures abandoning a queue of depth waiters on a saturated client: each
// operation cancels depth queued borrows and waits for all of them to return. ns/abandon must stay
// flat as depth grows; a search of the queue on every abandon makes it grow with depth.
func BenchmarkTurnAbandon(b *testing.B) {
	for _, depth := range []int{64, 1024, 8192} {
		b.Run("depth="+strconv.Itoa(depth), func(b *testing.B) {
			_, addr := startFakeRedis(b, map[string]string{"hit": "t"})
			sr := newTestRedis(b, Config{Host: addr, PoolSize: 1, MaxIdleConns: 1, PoolTimeout: time.Minute})
			if !holdTurnForTest(sr) {
				b.Fatal("no free turn on a new client")
			}
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				b.StopTimer()
				ctx, cancel := context.WithCancel(context.Background())
				var wg sync.WaitGroup
				wg.Add(depth)
				for i := 0; i < depth; i++ {
					go func() {
						defer wg.Done()
						_, _, _, _ = sr.borrowSocket(ctx, false)
					}()
				}
				for queuedTurnWaiters(sr) != depth {
					time.Sleep(100 * time.Microsecond)
				}
				b.StartTimer()
				cancel()
				wg.Wait()
				b.StopTimer()
				// Drop the settled entries so the next round starts from an empty queue.
				sr.freeInUseTurn()
				if !holdTurnForTest(sr) {
					b.Fatal("turn not free after draining the queue")
				}
				b.StartTimer()
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*depth), "ns/abandon")
		})
	}
}
