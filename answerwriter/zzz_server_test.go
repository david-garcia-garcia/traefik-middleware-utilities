package answerwriter

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/traefik/yaegi/interp"
	"github.com/traefik/yaegi/stdlib"
)

const (
	smallPage = 8
	// largePage does not fit in the socket buffers of a client that does not read.
	largePage = 32 << 20
)

// answerHandler answers every request with a page of size bytes and sends what Finish returned to ended.
type answerHandler func(size int, timeout time.Duration, ended chan string) http.Handler

// probeSrc is the handler of every server test. The Yaegi run interprets it with the package.
const probeSrc = `package answerprobe

import (
	"net/http"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/answerwriter"
)

func Handler(size int, timeout time.Duration, ended chan string) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		answer := answerwriter.New(rw, timeout)
		if err := answerwriter.Controller(answer).SetReadDeadline(time.Time{}); err != nil {
			ended <- "controller: " + err.Error()
			return
		}
		answer.WriteHeader(http.StatusForbidden)
		_, _ = answer.Write(make([]byte, size))
		ended <- answer.Finish()
	})
}
`

func compiledHandler(size int, timeout time.Duration, ended chan string) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		answer := New(rw, timeout)
		answer.WriteHeader(http.StatusForbidden)
		_, _ = answer.Write(make([]byte, size))
		ended <- answer.Finish()
	})
}

// forEachRuntime runs test with the package compiled and interpreted by Yaegi.
func forEachRuntime(t *testing.T, test func(t *testing.T, handler answerHandler)) {
	t.Helper()
	t.Run("compiled", func(t *testing.T) { test(t, compiledHandler) })
	t.Run("yaegi", func(t *testing.T) { test(t, interpretedHandler(t)) })
}

// interpretedHandler evaluates probeSrc in a GOPATH interp with stdlib only (no unsafe).
func interpretedHandler(t *testing.T) answerHandler {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	source, err := os.ReadFile(filepath.Join(filepath.Dir(self), "writer.go"))
	if err != nil {
		t.Fatal(err)
	}
	goPath := t.TempDir()
	for name, body := range map[string]string{
		"github.com/david-garcia-garcia/traefik-middleware-utilities/answerwriter/writer.go": string(source),
		"answerprobe/probe.go": probeSrc,
	} {
		path := filepath.Join(goPath, "src", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	interpreter := interp.New(interp.Options{GoPath: goPath})
	if err := interpreter.Use(stdlib.Symbols); err != nil {
		t.Fatal(err)
	}
	if _, err := interpreter.Eval(`import "answerprobe"`); err != nil {
		t.Fatal(err)
	}
	handler, err := interpreter.Eval("answerprobe.Handler")
	if err != nil {
		t.Fatal(err)
	}
	return handler.Interface().(func(int, time.Duration, chan string) http.Handler)
}

// wantCut waits for one request to end and checks what Finish returned.
func wantCut(t *testing.T, ended <-chan string, want string) {
	t.Helper()
	select {
	case cut := <-ended:
		if cut != want {
			t.Fatalf("Finish() = %q, want %q", cut, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the request is still held after its deadline")
	}
}

// TestServer_HTTP1StalledClientIsCut covers a client that sends its request and never reads.
func TestServer_HTTP1StalledClientIsCut(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, handler answerHandler) {
		t.Helper()
		ended := make(chan string, 1)
		srv := httptest.NewServer(handler(largePage, 300*time.Millisecond, ended))
		defer srv.Close()
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if _, err := fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		wantCut(t, ended, CutTimeout)
	})
}

// TestServer_MiddlewareInFrontWritesAfterTheDeadline has an outer handler write past the deadline of a
// finished response, as Traefik's errors middleware does when it replaces a page.
func TestServer_MiddlewareInFrontWritesAfterTheDeadline(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, handler answerHandler) {
		t.Helper()
		const timeout = 300 * time.Millisecond
		for _, http2 := range []bool{false, true} {
			ended := make(chan string, 1)
			inner := handler(smallPage, timeout, ended)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
				inner.ServeHTTP(rw, req)
				time.Sleep(2 * timeout)
				_, _ = rw.Write(make([]byte, smallPage))
			}))
			srv.EnableHTTP2 = http2
			srv.StartTLS()
			res, err := srv.Client().Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if err != nil || len(body) != 2*smallPage || (res.ProtoMajor == 2) != http2 {
				t.Fatalf("%s: %d bytes, %v", res.Proto, len(body), err)
			}
			wantCut(t, ended, "")
			srv.Close()
		}
	})
}

// TestServer_HTTP2ClosedWindowSmallPage keeps the stream window at 0: even a few bytes cannot leave, and
// only the flush inside the deadline ends the request.
func TestServer_HTTP2ClosedWindowSmallPage(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, handler answerHandler) {
		t.Helper()
		ended := make(chan string, 1)
		srv := httptest.NewUnstartedServer(handler(smallPage, 300*time.Millisecond, ended))
		srv.EnableHTTP2 = true
		srv.StartTLS()
		defer srv.Close()
		conn := http2ClosedWindowRequest(t, srv.Listener.Addr().String())
		defer func() { _ = conn.Close() }()
		wantCut(t, ended, CutTimeout)
	})
}

// http2ClosedWindowRequest sends one GET over HTTP/2 with an initial stream window of 0.
func http2ClosedWindowRequest(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}}) //nolint:gosec // G402 the httptest certificate
	if err != nil {
		t.Fatal(err)
	}
	const settings, headers, endStreamAndHeaders = 4, 1, 5
	frame := func(kind, flags byte, stream uint32, payload []byte) []byte {
		head := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))[1:] //nolint:gosec // G115 a few bytes
		head = append(head, kind, flags)
		return append(binary.BigEndian.AppendUint32(head, stream), payload...)
	}
	request := []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	request = append(request, frame(settings, 0, 0, []byte{0, 4, 0, 0, 0, 0})...)
	// Static table entries for GET, / and https, then the literal authority "x".
	request = append(request, frame(headers, endStreamAndHeaders, 1, []byte{0x82, 0x84, 0x87, 0x01, 0x01, 'x'})...)
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	return conn
}
