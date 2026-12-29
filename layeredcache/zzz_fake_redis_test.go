package layeredcache

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
)

// fakeRedis is an in-process RESP server for GET, SET with EX, and DEL. It records expiries but does not apply them.
type fakeRedis struct {
	listener net.Listener

	mu       sync.Mutex
	store    map[string]string
	seconds  map[string]string
	gets     int
	commands int
	conns    []net.Conn
	down     bool
	getHeld  chan struct{}
	getAllow chan struct{}
}

// wrongTypeKey is a key whose GET gets an error reply.
const wrongTypeKey = "wrong-type"

// oversizedKey is a key whose value is above the size the client accepts.
const oversizedKey = "oversized"

// startFakeRedis listens on a local TCP port until the test ends.
func startFakeRedis(tb testing.TB) (fake *fakeRedis, addr string) {
	tb.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	fake = &fakeRedis{listener: listener, store: map[string]string{}, seconds: map[string]string{}}
	tb.Cleanup(fake.kill)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			fake.mu.Lock()
			fake.conns = append(fake.conns, conn)
			fake.mu.Unlock()
			go fake.serve(conn)
		}
	}()
	return fake, listener.Addr().String()
}

// kill stops listening and drops every connection.
func (f *fakeRedis) kill() {
	_ = f.listener.Close()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, conn := range f.conns {
		_ = conn.Close()
	}
}

// holdNextGet makes the next GET compute its reply and then wait. held closes once it waits; release lets it answer.
func (f *fakeRedis) holdNextGet() (held <-chan struct{}, release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	heldCh, allowCh := make(chan struct{}), make(chan struct{})
	f.getHeld, f.getAllow = heldCh, allowCh
	return heldCh, func() { close(allowCh) }
}

// setDown makes every command close its connection without a reply, until setDown(false).
func (f *fakeRedis) setDown(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
}

// commandCount is how many commands arrived, answered or not.
func (f *fakeRedis) commandCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.commands
}

// receive counts one command and reports the last setDown.
func (f *fakeRedis) receive() (down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands++
	return f.down
}

// put stores a value as another Traefik instance would.
func (f *fakeRedis) put(key, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store[key] = value
}

// stored returns the value and the EX seconds of a key.
func (f *fakeRedis) stored(key string) (value, seconds string, found bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, found = f.store[key]
	return value, f.seconds[key], found
}

// getCount is how many GETs were served.
func (f *fakeRedis) getCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gets
}

// connCount is how many connections were accepted.
func (f *fakeRedis) connCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.conns)
}

// serve answers one connection until it closes.
func (f *fakeRedis) serve(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		args, err := readCommand(reader)
		if err != nil {
			return
		}
		if f.receive() {
			return
		}
		reply, wait := f.reply(args)
		if wait != nil {
			<-wait
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

// reply runs one command. wait is non-nil when the reply must be held.
func (f *fakeRedis) reply(args []string) (reply string, wait <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch args[0] {
	case "GET":
		f.gets++
		if args[1] == oversizedKey {
			return "$1073741824\r\n", nil
		}
		if args[1] == wrongTypeKey {
			return "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n", nil
		}
		reply = "$-1\r\n"
		if value, found := f.store[args[1]]; found {
			reply = fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
		}
		if f.getHeld != nil {
			close(f.getHeld)
			wait = f.getAllow
			f.getHeld, f.getAllow = nil, nil
		}
		return reply, wait
	case "SET":
		if len(args) != 5 || args[3] != "EX" {
			return "-ERR syntax error\r\n", nil
		}
		f.store[args[1]] = args[2]
		f.seconds[args[1]] = args[4]
		return "+OK\r\n", nil
	case "DEL":
		delete(f.store, args[1])
		return ":1\r\n", nil
	default:
		return "-ERR unknown command\r\n", nil
	}
}

// readCommand reads one RESP array of bulk strings.
func readCommand(reader *bufio.Reader) ([]string, error) {
	count, err := readLength(reader)
	if err != nil {
		return nil, err
	}
	args := make([]string, count)
	for i := range args {
		length, err := readLength(reader)
		if err != nil {
			return nil, err
		}
		body := make([]byte, length+2)
		if _, err := io.ReadFull(reader, body); err != nil {
			return nil, err
		}
		args[i] = string(body[:length])
	}
	return args, nil
}

// readLength reads the integer of a "*N" or "$N" line.
func readLength(reader *bufio.Reader) (int, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(line[1 : len(line)-2])
}
