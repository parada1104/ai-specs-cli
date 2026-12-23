package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	waitFor    = 8 * time.Second
	initLine   = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
	initedLine = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

type lineWriter chan string

func (w lineWriter) Write(p []byte) (int, error) {
	w <- string(p)
	return len(p), nil
}

// client is the agent side of one bridge: lines in, lines out, over pipes.
type client struct {
	t     *testing.T
	in    *io.PipeWriter
	lines lineWriter
	done  chan error
	log   *safeBuffer
}

func start(t *testing.T, b *Bridge) *client {
	t.Helper()
	return startContext(t, context.Background(), b)
}

func startContext(t *testing.T, ctx context.Context, b *Bridge) *client {
	t.Helper()
	reader, writer := io.Pipe()
	c := &client{t: t, in: writer, lines: make(lineWriter, 1024), done: make(chan error, 1), log: &safeBuffer{}}
	if b.Name == "" {
		b.Name = "srv"
	}
	b.Log = c.log
	go func() { c.done <- b.Run(ctx, reader, c.lines) }()
	t.Cleanup(func() { _ = writer.Close() })
	return c
}

func (c *client) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	raw string
}

func (c *client) recv() message {
	c.t.Helper()
	select {
	case line := <-c.lines:
		if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
			c.t.Fatalf("output is not exactly one line: %.200q", line)
		}
		m := message{raw: line}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			c.t.Fatalf("output is not JSON: %v: %.200q", err, line)
		}
		return m
	case <-time.After(waitFor):
		c.t.Fatalf("no message from the bridge; log: %s", c.log.String())
		return message{}
	}
}

// result reads one message and requires it to be the successful answer to id.
func (c *client) result(id string) message {
	c.t.Helper()
	m := c.recv()
	if string(m.ID) != id || m.Error != nil || m.Result == nil {
		c.t.Fatalf("want the result of id %s, got %.300s", id, m.raw)
	}
	return m
}

func (c *client) failure(id string, contains ...string) message {
	c.t.Helper()
	m := c.recv()
	if string(m.ID) != id || m.Error == nil {
		c.t.Fatalf("want an error for id %s, got %.300s", id, m.raw)
	}
	for _, part := range contains {
		if !strings.Contains(m.Error.Message, part) {
			c.t.Fatalf("error %q does not contain %q", m.Error.Message, part)
		}
	}
	return m
}

func (c *client) handshake() {
	c.t.Helper()
	c.send(initLine)
	c.result("0")
	c.send(initedLine)
	// The bridge reads one line ahead: the second blank line is read only once
	// the notification has been forwarded.
	c.send("")
	c.send("")
}

func (c *client) close() {
	c.t.Helper()
	_ = c.in.Close()
	select {
	case err := <-c.done:
		if err != nil {
			c.t.Fatalf("Run: %v", err)
		}
	case <-time.After(waitFor):
		c.t.Fatal("Run did not return after stdin closed")
	}
}

func (c *client) silent() {
	c.t.Helper()
	select {
	case line := <-c.lines:
		c.t.Fatalf("unexpected extra message: %.300s", line)
	default:
	}
}

// rpc is one request the mock server received.
type rpc struct {
	ID     json.RawMessage
	Method string
}

func readRPC(r *http.Request) rpc {
	var m rpc
	_ = json.NewDecoder(r.Body).Decode(&m)
	return m
}

func resultJSON(id json.RawMessage) string {
	return `{"jsonrpc":"2.0","id":` + string(id) + `,"result":{"protocolVersion":"2025-06-18"}}`
}

func answer(w http.ResponseWriter, m rpc) {
	if len(m.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, resultJSON(m.ID))
}

func sse(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	for _, chunk := range chunks {
		_, _ = io.WriteString(w, chunk)
		w.(http.Flusher).Flush()
	}
}

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

// sessions is a strict server: initialize opens a session, an unknown session is
// 404 and a missing one is 400.
type sessions struct {
	mu          sync.Mutex
	n           int
	valid       string
	initializes int
	calls       map[string]int
	// hook may answer a request itself; it runs without the lock.
	hook func(w http.ResponseWriter, r *http.Request, m rpc, initialization int) bool
}

func (s *sessions) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.valid = ""
}

func (s *sessions) count(method string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[method]
}

func (s *sessions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	m := readRPC(r)
	s.mu.Lock()
	if s.calls == nil {
		s.calls = map[string]int{}
	}
	s.calls[m.Method]++
	if m.Method == "initialize" {
		s.initializes++
	}
	initialization := s.initializes
	s.mu.Unlock()
	if s.hook != nil && s.hook(w, r, m, initialization) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	got := r.Header.Get("Mcp-Session-Id")
	switch {
	case m.Method == "initialize":
		s.n++
		s.valid = "session-" + strconv.Itoa(s.n)
		w.Header().Set("Mcp-Session-Id", s.valid)
	case got == "":
		w.WriteHeader(http.StatusBadRequest)
		return
	case got != s.valid:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	answer(w, m)
}

// tokens is a TokenSource that hands out token-1, token-2, ...
type tokens struct {
	mu     sync.Mutex
	n      int
	renews int
	fail   error
}

func (s *tokens) Token(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return "token-" + strconv.Itoa(s.n+1), nil
}

func (s *tokens) Renew(_ context.Context, stale string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return "", s.fail
	}
	if stale == "token-"+strconv.Itoa(s.n+1) {
		s.n++
		s.renews++
	}
	return "token-" + strconv.Itoa(s.n+1), nil
}

func (s *tokens) renewals() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.renews
}
