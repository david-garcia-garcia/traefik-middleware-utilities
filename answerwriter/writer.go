// Package answerwriter writes the responses a middleware sends itself, under a write deadline.
// Without one, a client that stops reading keeps the request, its goroutine, and the page in memory
// until the operating system gives the connection up, which may never happen.
// A request the middleware passes on must not use this package: the deadline would cut long downloads
// and streams, and Write hides the client's errors.
package answerwriter

import (
	"errors"
	"net/http"
	"os"
	"time"
)

// What Finish returns for a response that did not reach the client whole.
const (
	CutTimeout = "timeout" // the write deadline had passed
	CutClosed  = "closed"  // the client left before it
)

// Writer is the http.ResponseWriter for one response the middleware writes itself.
// The write deadline is set when the response starts, not when the request arrives.
type Writer struct {
	client   http.ResponseWriter
	timeout  time.Duration
	started  bool
	deadline time.Time // zero without a timeout, or when the client writer has no write deadlines
	writeErr error
}

// New wraps client. timeout bounds the response from its first byte; zero or less sets no deadline.
func New(client http.ResponseWriter, timeout time.Duration) *Writer {
	return &Writer{client: client, timeout: timeout}
}

// Unwrap is the client writer, for http.ResponseController.
func (w *Writer) Unwrap() http.ResponseWriter {
	return w.client
}

// Controller is http.NewResponseController(rw).
//
// Deprecated: call http.NewResponseController, which unwraps a Writer.
func Controller(rw http.ResponseWriter) *http.ResponseController {
	return http.NewResponseController(rw)
}

// Header is the header map of the client response.
func (w *Writer) Header() http.Header {
	return w.client.Header()
}

// WriteHeader starts the response. The deadline is set after the status: a Traefik router writeTimeout
// sets its own on that call and would replace an earlier one. status is the final one, not a 1xx.
func (w *Writer) WriteHeader(status int) {
	if w.started {
		return
	}
	w.started = true
	w.client.WriteHeader(status)
	if w.timeout <= 0 {
		return
	}
	deadline := time.Now().Add(w.timeout)
	if http.NewResponseController(w.client).SetWriteDeadline(deadline) == nil {
		w.deadline = deadline
	}
}

// Write never fails: Finish reports a client that did not get the response, and what is written after
// that is dropped.
func (w *Writer) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if w.writeErr == nil {
		_, w.writeErr = w.client.Write(p)
	}
	return len(p), nil
}

// Finish flushes the response inside the deadline, so it can tell whether the client got it: net/http
// would otherwise send a small one after the handler returned. Then it clears the deadline it set, which
// would cut what a middleware in front may still write, such as the page of Traefik's errors middleware.
// After a failure the deadline stays: that connection or stream is not reused.
// It returns CutTimeout or CutClosed, or empty when the response is complete or nothing was written.
func (w *Writer) Finish() string {
	if !w.started {
		return ""
	}
	ctrl := http.NewResponseController(w.client)
	if w.writeErr == nil {
		w.writeErr = ctrl.Flush()
	}
	if w.writeErr == nil || errors.Is(w.writeErr, http.ErrNotSupported) {
		if !w.deadline.IsZero() {
			_ = ctrl.SetWriteDeadline(time.Time{})
		}
		return ""
	}
	// HTTP/2 reports an expired deadline as a closed stream, so the clock decides, not the error.
	if errors.Is(w.writeErr, os.ErrDeadlineExceeded) || (!w.deadline.IsZero() && !time.Now().Before(w.deadline)) {
		return CutTimeout
	}
	return CutClosed
}
