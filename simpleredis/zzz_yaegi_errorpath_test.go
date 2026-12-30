package simpleredis

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

const errorpathprobeSrc = `package errorpathprobe

import (
	"context"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// DialRetry Gets a refusing host so the retry loop and backoff jitter run.
func DialRetry(host string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, MaxRetries: 1, MinRetryBackoff: time.Millisecond, MaxRetryBackoff: 4 * time.Millisecond})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	_, err = client.Get(context.Background(), "k")
	if err == nil {
		return "ok-unexpected"
	}
	if err.Error() != simpleredis.RedisUnreachable {
		return err.Error()
	}
	return "ok"
}

// StallTimeout Gets a peer that never replies.
func StallTimeout(host string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, MaxRetries: -1, CommandTimeout: 80 * time.Millisecond, DialTimeout: 40 * time.Millisecond})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	_, err = client.Get(context.Background(), "k")
	if err == nil {
		return "ok-unexpected"
	}
	if err.Error() != simpleredis.RedisTimeout {
		return err.Error()
	}
	return "ok"
}

// CancelMidCommand Gets with a short caller deadline.
func CancelMidCommand(host string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, PoolSize: 1, MaxIdleConns: 1, CommandTimeout: 5 * time.Second, MaxRetries: -1})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = client.Get(ctx, "hit")
	if err == nil {
		return "ok-unexpected"
	}
	if err.Error() != context.DeadlineExceeded.Error() {
		return err.Error()
	}
	return "ok"
}

// PoolWait Gets when this client's live cap is already held by another Get.
func PoolWait(host string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, PoolSize: 1, MaxIdleConns: 1, PoolTimeout: 40 * time.Millisecond, CommandTimeout: time.Second, MaxRetries: -1})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	started := make(chan struct{})
	go func() {
		close(started)
		_, _ = client.Get(context.Background(), "hit")
	}()
	<-started
	time.Sleep(20 * time.Millisecond)
	_, err = client.Get(context.Background(), "hit")
	if err == nil {
		return "ok-unexpected"
	}
	if err.Error() != simpleredis.RedisUnreachable {
		return "text:" + err.Error()
	}
	if !simpleredis.IsPoolWait(err) {
		return "IsPoolWait"
	}
	return "ok"
}

// TruncatedBulk Gets a short bulk then close.
func TruncatedBulk(host string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: host, MaxRetries: -1})
	if err != nil {
		return "new:" + err.Error()
	}
	defer client.Close()
	_, err = client.Get(context.Background(), "k")
	if err == nil {
		return "ok-unexpected"
	}
	if err.Error() == simpleredis.RedisIssue {
		return "issue"
	}
	if err.Error() != simpleredis.RedisUnreachable {
		return err.Error()
	}
	return "ok"
}
`

// TestYaegiErrorpath_DialRetry proves interpreted Get against a refusing host retries with backoff and does not panic.
func TestYaegiErrorpath_DialRetry(t *testing.T) {
	got := yaegitest.Eval(t, `errorpathprobe.DialRetry("127.0.0.1:1")`, errorpathprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi dial retry: %q, want ok", got)
	}
}

// TestYaegiErrorpath_StallTimeout proves interpreted Get against a stalling peer maps to redis:timeout.
func TestYaegiErrorpath_StallTimeout(t *testing.T) {
	addr := startStallRedis(t)
	got := yaegitest.Eval(t, fmt.Sprintf(`errorpathprobe.StallTimeout(%q)`, addr), errorpathprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi stall timeout: %q, want ok", got)
	}
}

// TestYaegiErrorpath_CancelMidCommand proves interpreted Get with a short caller deadline does not panic.
func TestYaegiErrorpath_CancelMidCommand(t *testing.T) {
	fake, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	fake.holdGetsForTest(t)
	got := yaegitest.Eval(t, fmt.Sprintf(`errorpathprobe.CancelMidCommand(%q)`, addr), errorpathprobeSrc)
	fake.waitHeldGets(t, 1)
	fake.releaseHeldGetsForTest()
	if got != "ok" {
		t.Fatalf("yaegi cancel-mid-command: %q, want ok", got)
	}
}

// TestYaegiErrorpath_PoolWait proves interpreted Get on a full pool returns redis:unreachable and IsPoolWait.
func TestYaegiErrorpath_PoolWait(t *testing.T) {
	fake, addr := startFakeRedis(t, map[string]string{"hit": "t"})
	fake.mu.Lock()
	fake.getDelay = 300 * time.Millisecond
	fake.mu.Unlock()
	got := yaegitest.Eval(t, fmt.Sprintf(`errorpathprobe.PoolWait(%q)`, addr), errorpathprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi pool wait: %q, want ok", got)
	}
}

// TestYaegiErrorpath_TruncatedBulk proves interpreted Get of a short bulk is redis:unreachable, not redis:issue?.
func TestYaegiErrorpath_TruncatedBulk(t *testing.T) {
	truncated := append([]byte("$100\r\n"), bytes.Repeat([]byte("x"), 40)...)
	addr := startRawReplyRedis(t, []rawReply{{payload: truncated, closeAfter: true}})
	got := yaegitest.Eval(t, fmt.Sprintf(`errorpathprobe.TruncatedBulk(%q)`, addr), errorpathprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi truncated bulk: %q, want ok", got)
	}
}
