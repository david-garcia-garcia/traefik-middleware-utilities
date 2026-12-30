package answerwriter

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

const (
	smallPage = 8
	// largePage does not fit in the socket buffers of a client that does not read.
	largePage = 32 << 20
)

// answerServer is a server whose handler answers with a page and records what Finish returned.
type answerServer struct {
	addr string
	// ended waits for the next request to end and returns its Finish.
	ended func() string
}

// startServer starts a server, HTTP/2 over TLS or plain HTTP/1.1, whose handler answers a page of size bytes. With after above zero, an
// outer handler sleeps that long and then writes a second page.
type startServer func(t *testing.T, http2 bool, size int, timeout, after time.Duration) answerServer

// probeSrc is compiledServer for the interpreter: the same handler and server, both interpreted.
const probeSrc = `package answerprobe

import (
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/answerwriter"
)

var ended = make(chan string, 1)

func Serve(http2 bool, size int, timeout, after time.Duration) string {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		answer := answerwriter.New(rw, timeout)
		if err := http.NewResponseController(answer).SetReadDeadline(time.Time{}); err != nil {
			ended <- "controller: " + err.Error()
			return
		}
		answer.WriteHeader(http.StatusForbidden)
		_, _ = answer.Write(make([]byte, size))
		ended <- answer.Finish()
		if after > 0 {
			time.Sleep(after)
			_, _ = rw.Write(make([]byte, size))
		}
	}))
	if http2 {
		srv.EnableHTTP2 = true
		srv.StartTLS()
	} else {
		srv.Start()
	}
	return srv.Listener.Addr().String()
}

func Ended() string {
	select {
	case cut := <-ended:
		return cut
	case <-time.After(10 * time.Second):
		return "the request is still held after its deadline"
	}
}
`

func compiledServer(t *testing.T, http2 bool, size int, timeout, after time.Duration) answerServer {
	t.Helper()
	ended := make(chan string, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		answer := New(rw, timeout)
		if err := http.NewResponseController(answer).SetReadDeadline(time.Time{}); err != nil {
			ended <- "controller: " + err.Error()
			return
		}
		answer.WriteHeader(http.StatusForbidden)
		_, _ = answer.Write(make([]byte, size))
		ended <- answer.Finish()
		if after > 0 {
			time.Sleep(after)
			_, _ = rw.Write(make([]byte, size))
		}
	}))
	if http2 {
		srv.EnableHTTP2 = true
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	return answerServer{addr: srv.Listener.Addr().String(), ended: func() string {
		select {
		case cut := <-ended:
			return cut
		case <-time.After(10 * time.Second):
			return "the request is still held after its deadline"
		}
	}}
}

func interpretedServer(t *testing.T, http2 bool, size int, timeout, after time.Duration) answerServer {
	t.Helper()
	program := yaegitest.Start(t, []string{
		fmt.Sprintf(`answerprobe.Serve(%t, %d, %d, %d)`, http2, size, timeout, after),
		`answerprobe.Ended()`,
	}, probeSrc)
	return answerServer{addr: program.Next(), ended: program.Next}
}

// forEachRuntime runs test with the package compiled and interpreted by Yaegi.
func forEachRuntime(t *testing.T, test func(t *testing.T, start startServer)) {
	t.Helper()
	t.Run("compiled", func(t *testing.T) { test(t, compiledServer) })
	t.Run("yaegi", func(t *testing.T) { test(t, interpretedServer) })
}

// wantCut waits for one request to end and checks what Finish returned.
func wantCut(t *testing.T, server answerServer, want string) {
	t.Helper()
	if cut := server.ended(); cut != want {
		t.Fatalf("Finish() = %q, want %q", cut, want)
	}
}

// TestServer_HTTP1StalledClientIsCut covers a client that sends its request and never reads.
func TestServer_HTTP1StalledClientIsCut(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, start startServer) {
		t.Helper()
		server := start(t, false, largePage, 300*time.Millisecond, 0)
		conn, err := net.Dial("tcp", server.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if _, err := fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		wantCut(t, server, CutTimeout)
	})
}

// TestServer_MiddlewareInFrontWritesAfterTheDeadline has an outer handler write past the deadline of a
// finished response, as Traefik's errors middleware does when it replaces a page.
func TestServer_MiddlewareInFrontWritesAfterTheDeadline(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, start startServer) {
		t.Helper()
		const timeout = 300 * time.Millisecond
		for _, http2 := range []bool{false, true} {
			server := start(t, http2, smallPage, timeout, 2*timeout)
			client := &http.Client{Transport: &http.Transport{
				TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402 the httptest certificate
				ForceAttemptHTTP2: true,
			}}
			scheme := "http://"
			if http2 {
				scheme = "https://"
			}
			res, err := client.Get(scheme + server.addr)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			_ = res.Body.Close()
			client.CloseIdleConnections()
			if err != nil || len(body) != 2*smallPage || (res.ProtoMajor == 2) != http2 {
				t.Fatalf("%s: %d bytes, %v", res.Proto, len(body), err)
			}
			wantCut(t, server, "")
		}
	})
}

// TestServer_HTTP2ClosedWindowSmallPage keeps the stream window at 0: even a few bytes cannot leave, and
// only the flush inside the deadline ends the request.
func TestServer_HTTP2ClosedWindowSmallPage(t *testing.T) {
	forEachRuntime(t, func(t *testing.T, start startServer) {
		t.Helper()
		server := start(t, true, smallPage, 300*time.Millisecond, 0)
		conn := http2ClosedWindowRequest(t, server.addr)
		defer func() { _ = conn.Close() }()
		wantCut(t, server, CutTimeout)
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
