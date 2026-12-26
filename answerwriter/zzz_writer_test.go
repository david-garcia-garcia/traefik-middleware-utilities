package answerwriter

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// deadlineRecorder is a client writer that records the order of the calls a Writer makes on it.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	calls     []string
	deadlines []time.Time
	writeErr  error
}

func newDeadlineRecorder() *deadlineRecorder {
	return &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *deadlineRecorder) WriteHeader(status int) {
	r.calls = append(r.calls, "header")
	r.ResponseRecorder.WriteHeader(status)
}

func (r *deadlineRecorder) Write(p []byte) (int, error) {
	r.calls = append(r.calls, "write")
	if r.writeErr != nil {
		return 0, r.writeErr
	}
	return r.ResponseRecorder.Write(p)
}

func (r *deadlineRecorder) FlushError() error {
	r.calls = append(r.calls, "flush")
	return nil
}

func (r *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	call := "set"
	if deadline.IsZero() {
		call = "clear"
	}
	r.calls = append(r.calls, call)
	r.deadlines = append(r.deadlines, deadline)
	return nil
}

// TestWriter_FlushesInsideTheDeadlineThenClears pins the order: the deadline is set after the status
// (a Traefik router writeTimeout sets its own on that call), and cleared only after the flush.
func TestWriter_FlushesInsideTheDeadlineThenClears(t *testing.T) {
	client := newDeadlineRecorder()
	answer := New(client, time.Minute)
	http.Error(answer, "blocked", http.StatusForbidden)
	if cut := answer.Finish(); cut != "" {
		t.Fatalf("Finish() = %q", cut)
	}
	if got := strings.Join(client.calls, " "); got != "header set write flush clear" {
		t.Fatalf("calls = %q", got)
	}
	if client.Code != http.StatusForbidden || client.Body.String() != "blocked\n" {
		t.Fatalf("got %d %q", client.Code, client.Body.String())
	}
}

// TestWriter_FailedWriteKeepsTheDeadline proves a failed response is neither flushed nor cleared, the
// caller goes on without an error, and a failure before the deadline is a client that left.
func TestWriter_FailedWriteKeepsTheDeadline(t *testing.T) {
	client := newDeadlineRecorder()
	client.writeErr = errors.New("broken pipe")
	answer := New(client, time.Minute)
	page := make([]byte, 5000)
	for i := 0; i < 2; i++ {
		if n, err := answer.Write(page); n != len(page) || err != nil {
			t.Fatalf("write %d = %d, %v", i, n, err)
		}
	}
	if cut := answer.Finish(); cut != CutClosed {
		t.Fatalf("Finish() = %q, want %q", cut, CutClosed)
	}
	if got := strings.Join(client.calls, " "); got != "header set write" {
		t.Fatalf("calls = %q", got)
	}
}

// TestWriter_NothingWrittenSendsNothing covers a client that left during its upload.
func TestWriter_NothingWrittenSendsNothing(t *testing.T) {
	client := newDeadlineRecorder()
	if cut := New(client, time.Minute).Finish(); cut != "" || len(client.calls) != 0 {
		t.Fatalf("Finish() = %q, calls = %v", cut, client.calls)
	}
}

// TestWriter_NoDeadlineSupport writes the response as it is when the client writer has no deadline.
func TestWriter_NoDeadlineSupport(t *testing.T) {
	client := httptest.NewRecorder()
	answer := New(client, time.Minute)
	http.Error(answer, "blocked", http.StatusForbidden)
	if cut := answer.Finish(); cut != "" {
		t.Fatalf("Finish() = %q", cut)
	}
	if client.Code != http.StatusForbidden || client.Body.String() != "blocked\n" {
		t.Fatalf("got %d %q", client.Code, client.Body.String())
	}
}

// TestController_ReachesTheClientWriter proves a request-body deadline still reaches the client connection.
func TestController_ReachesTheClientWriter(t *testing.T) {
	client := newDeadlineRecorder()
	for _, rw := range []http.ResponseWriter{client, New(client, time.Minute)} {
		if err := Controller(rw).SetWriteDeadline(time.Now()); err != nil {
			t.Fatalf("%T: %v", rw, err)
		}
	}
}

// TestWriter_NoTimeoutSetsNoDeadline proves zero and negative timeouts neither cut the response at once
// nor touch a deadline the server set.
func TestWriter_NoTimeoutSetsNoDeadline(t *testing.T) {
	for _, timeout := range []time.Duration{0, -time.Second} {
		client := newDeadlineRecorder()
		answer := New(client, timeout)
		http.Error(answer, "blocked", http.StatusForbidden)
		if cut := answer.Finish(); cut != "" {
			t.Fatalf("%s: Finish() = %q", timeout, cut)
		}
		if got := strings.Join(client.calls, " "); got != "header write flush" {
			t.Fatalf("%s: calls = %q", timeout, got)
		}
	}
}
