// Package mcpbridge connects an agent's stdio MCP client to a Streamable HTTP
// MCP server. ai-specs resolves the variables of the server entry (URL, headers,
// OAuth client) itself, so the agent needs neither the variables nor direnv, and
// its generated configuration carries no secret.
//
// Every message is forwarded once. A rejected session or token is renewed, but a
// tools/call is never sent a second time: the agent gets an error and decides.
package mcpbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	maxMessageBytes = 64 << 20
	drainGrace      = 5 * time.Second
	bridgeErrorCode = -32001
)

// TokenSource supplies the bearer token of an OAuth server. renew asks for a new
// token because the server rejected stale.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
	Renew(ctx context.Context, stale string) (string, error)
}

// Bridge is one stdio client connected to one HTTP server.
type Bridge struct {
	Name    string
	URL     string
	Headers map[string]string
	// Auth is nil for servers that authenticate with headers only.
	Auth TokenSource
	// Variables names the environment variables the entry uses; only their
	// names appear in messages.
	Variables []string
	// MayNeedLogin marks an entry without credentials: a rejection may mean the
	// server wants the OAuth login nobody did yet.
	MayNeedLogin bool
	Client       *http.Client
	Log          io.Writer

	outMu sync.Mutex
	out   io.Writer

	mu          sync.Mutex
	session     string
	protocol    string
	initialize  []byte
	initialized []byte
	listening   context.CancelFunc

	renewMu sync.Mutex
}

type envelope struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func (e envelope) isRequest() bool  { return e.Method != "" && hasID(e.ID) }
func (e envelope) isResponse() bool { return e.Method == "" && hasID(e.ID) }
func hasID(id json.RawMessage) bool { return len(id) > 0 && string(id) != "null" }

// sameID compares two request ids by value: a server may escape a string its own
// way.
func sameID(a, b json.RawMessage) bool {
	if string(a) == string(b) {
		return true
	}
	var x, y string
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && x == y
}

// replayable reports whether a rejected message may be sent again after renewing
// the session or the token. A tool call never is.
func (e envelope) replayable() bool { return e.Method != "tools/call" }

// Run serves the client on in/out until in closes.
func (b *Bridge) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	b.out = out
	if b.Client == nil {
		b.Client = newHTTPClient()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Reading happens aside: a signal must end the bridge while stdin is quiet.
	type input struct {
		line []byte
		err  error
	}
	lines := make(chan input)
	go func() {
		reader := bufio.NewReaderSize(in, 64<<10)
		for {
			line, err := readLine(reader)
			select {
			case lines <- input{line, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	var pending sync.WaitGroup
	var readErr error
	for ctx.Err() == nil {
		var line []byte
		var err error
		select {
		case next := <-lines:
			line, err = next.line, next.err
		case <-ctx.Done():
			continue
		}
		if msg := bytes.TrimSpace(line); len(msg) > 0 {
			env, perr := parseEnvelope(msg)
			switch {
			case perr != nil:
				b.reply(json.RawMessage("null"), -32700, "invalid JSON-RPC message")
			case env.isRequest() && env.Method != "initialize":
				pending.Add(1)
				go func() { defer pending.Done(); b.handle(ctx, env, msg) }()
			default:
				// initialize and notifications keep the client's order.
				b.handle(ctx, env, msg)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
	}
	done := make(chan struct{})
	go func() { pending.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(drainGrace):
	case <-ctx.Done():
	}
	b.stopListening()
	b.closeSession()
	return readErr
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxMessageBytes {
			return nil, errors.New("message exceeds the size limit")
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, err
	}
}

func parseEnvelope(msg []byte) (envelope, error) {
	var env envelope
	if len(msg) > 0 && msg[0] == '[' {
		return env, errors.New("batches are not supported")
	}
	err := json.Unmarshal(msg, &env)
	return env, err
}

// handle forwards one client message and turns a failure into a JSON-RPC error
// for requests, or a log line for notifications.
func (b *Bridge) handle(ctx context.Context, env envelope, msg []byte) {
	if env.Method == "initialize" {
		b.mu.Lock()
		b.initialize, b.session, b.protocol = append([]byte(nil), msg...), "", ""
		b.mu.Unlock()
	}
	err := b.forward(ctx, env, msg)
	if err == nil {
		if env.Method == "notifications/initialized" {
			b.mu.Lock()
			b.initialized = append([]byte(nil), msg...)
			b.mu.Unlock()
			b.listen(ctx)
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	if env.isRequest() {
		b.reply(env.ID, bridgeErrorCode, b.Name+": "+err.Error())
		return
	}
	b.logf("%s", err)
}

// forward sends one message, renewing a rejected token or session once.
func (b *Bridge) forward(ctx context.Context, env envelope, msg []byte) error {
	token, session, err := b.send(ctx, env, msg, b.write)
	var status *statusError
	if !errors.As(err, &status) {
		return err
	}
	switch {
	case status.code == http.StatusUnauthorized && b.Auth != nil:
		if _, rerr := b.Auth.Renew(ctx, token); rerr != nil {
			return rerr
		}
		if !env.replayable() {
			return errors.New("the server rejected the login before running the tool; the login was renewed, call the tool again")
		}
	case status.code == http.StatusNotFound && session != "" && env.Method != "initialize":
		if rerr := b.renewSession(ctx, session); rerr != nil {
			return rerr
		}
		if !env.replayable() {
			return errors.New("the server had closed the session before running the tool; the session was renewed, call the tool again")
		}
	default:
		return b.explain(status)
	}
	_, _, err = b.send(ctx, env, msg, b.write)
	if errors.As(err, &status) {
		return b.explain(status)
	}
	return err
}

func (b *Bridge) explain(status *statusError) error {
	if status.code != http.StatusUnauthorized && status.code != http.StatusForbidden {
		return status
	}
	if b.Auth != nil {
		return fmt.Errorf("%w; run: ai-specs mcp login %s", status, b.Name)
	}
	if b.MayNeedLogin {
		return fmt.Errorf("%w; if the server uses OAuth, run: ai-specs mcp login %s", status, b.Name)
	}
	if len(b.Variables) > 0 {
		return fmt.Errorf("%w; check the value of %s (process environment, ai-specs.env or ai-specs credentials)", status, strings.Join(b.Variables, ", "))
	}
	return status
}

type statusError struct{ code int }

func (e *statusError) Error() string {
	return fmt.Sprintf("the server answered HTTP %d %s", e.code, http.StatusText(e.code))
}

// send posts one message and hands every message of the answer to deliver. It
// returns the token and session it used, so a rejection renews exactly those.
func (b *Bridge) send(ctx context.Context, env envelope, msg []byte, deliver func([]byte)) (token, session string, err error) {
	resp, token, session, err := b.request(ctx, http.MethodPost, msg, "", env.Method == "initialize")
	if err != nil {
		return token, session, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if body := rpcErrorBody(resp, env); body != nil {
			deliver(body)
			return token, session, nil
		}
		return token, session, &statusError{resp.StatusCode}
	}
	answered := !env.isRequest()
	take := func(data []byte) {
		if got, perr := parseEnvelope(data); perr == nil && got.isResponse() && sameID(got.ID, env.ID) {
			answered = true
			if env.Method == "initialize" {
				b.adopt(resp.Header.Get("Mcp-Session-Id"), got.Result)
			}
		}
		deliver(data)
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		err = readEvents(resp.Body, func(_ string, data []byte) { take(data) })
	} else {
		var body []byte
		body, err = io.ReadAll(io.LimitReader(resp.Body, maxMessageBytes))
		if body = bytes.TrimSpace(body); err == nil && len(body) > 0 && env.isRequest() {
			if !json.Valid(body) {
				return token, session, errors.New("the server did not answer with JSON; check that the URL is an MCP endpoint")
			}
			take(body)
		}
	}
	if !answered {
		if err != nil {
			return token, session, fmt.Errorf("the connection dropped before the answer arrived: %w", scrub(err))
		}
		return token, session, errors.New("the server closed the answer without a result")
	}
	return token, session, nil
}

// rpcErrorBody returns the JSON-RPC error a server sent with an HTTP error
// status, when it answers this request. 401 and 404 stay HTTP errors: they mean
// login and session to the transport.
func rpcErrorBody(resp *http.Response, env envelope) []byte {
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound || !env.isRequest() {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil
	}
	got, err := parseEnvelope(bytes.TrimSpace(body))
	if err != nil || len(got.Error) == 0 || !sameID(got.ID, env.ID) {
		return nil
	}
	return body
}

// request sends one HTTP request. handshake leaves out the session and protocol
// headers, which belong to the session an initialize replaces.
func (b *Bridge) request(ctx context.Context, method string, body []byte, lastEvent string, handshake bool) (resp *http.Response, token, session string, err error) {
	req, err := http.NewRequestWithContext(ctx, method, b.URL, bytes.NewReader(body))
	if err != nil {
		return nil, "", "", errors.New("the server URL is not valid")
	}
	for name, value := range b.Headers {
		req.Header.Set(name, value)
	}
	switch method {
	case http.MethodPost:
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	case http.MethodGet:
		req.Header.Set("Accept", "text/event-stream")
	}
	if lastEvent != "" {
		req.Header.Set("Last-Event-ID", lastEvent)
	}
	if !handshake {
		b.mu.Lock()
		session = b.session
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		if b.protocol != "" {
			req.Header.Set("MCP-Protocol-Version", b.protocol)
		}
		b.mu.Unlock()
	}
	if b.Auth != nil {
		if token, err = b.Auth.Token(ctx); err != nil {
			return nil, "", session, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err = b.Client.Do(req)
	if err != nil {
		return nil, token, session, fmt.Errorf("cannot reach the server: %w", scrub(err))
	}
	if resp.StatusCode >= 300 && resp.StatusCode <= 399 {
		resp.Body.Close()
		return nil, token, session, errors.New("the server redirects to another address; configure the final URL")
	}
	return resp, token, session, nil
}

// adopt records what the server negotiated in its initialize answer.
func (b *Bridge) adopt(session string, result json.RawMessage) {
	var negotiated struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(result, &negotiated)
	b.mu.Lock()
	b.session, b.protocol = session, negotiated.ProtocolVersion
	b.mu.Unlock()
}

// renewSession repeats the client's own handshake after the server forgot stale.
// The stale session stays in place until the new one exists: whoever uses it
// meanwhile, or after a failed attempt, is rejected and comes back here.
func (b *Bridge) renewSession(ctx context.Context, stale string) error {
	b.renewMu.Lock()
	defer b.renewMu.Unlock()
	b.mu.Lock()
	current, initialize, initialized := b.session, b.initialize, b.initialized
	b.mu.Unlock()
	if current != stale {
		return nil // another request already renewed it
	}
	if initialize == nil {
		return errors.New("the server closed the session")
	}
	env, err := parseEnvelope(initialize)
	if err != nil {
		return err
	}
	discard := func([]byte) {}
	if _, _, err := b.send(ctx, env, initialize, discard); err != nil {
		return fmt.Errorf("the session expired and could not be renewed: %w", err)
	}
	if initialized != nil {
		note, _ := parseEnvelope(initialized)
		if _, _, err := b.send(ctx, note, initialized, discard); err != nil {
			return fmt.Errorf("the session expired and could not be renewed: %w", err)
		}
		b.listen(ctx)
	}
	return nil
}

// listen opens the optional stream for messages the server starts itself.
func (b *Bridge) listen(ctx context.Context) {
	b.stopListening()
	ctx, cancel := context.WithCancel(ctx)
	b.mu.Lock()
	b.listening = cancel
	b.mu.Unlock()
	go func() {
		last, wait := "", time.Second
		for ctx.Err() == nil {
			resp, _, _, err := b.request(ctx, http.MethodGet, nil, last, false)
			switch {
			case err != nil:
			case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
				resp.Body.Close()
			case resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream"):
				resp.Body.Close()
				return // the server does not offer the stream
			default:
				_ = readEvents(resp.Body, func(id string, data []byte) {
					if id != "" {
						last = id
					}
					wait = time.Second
					b.write(data)
				})
				resp.Body.Close()
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			wait = min(wait*2, 30*time.Second)
		}
	}()
}

func (b *Bridge) stopListening() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listening != nil {
		b.listening()
		b.listening = nil
	}
}

func (b *Bridge) closeSession() {
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	if session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if resp, _, _, err := b.request(ctx, http.MethodDelete, nil, "", false); err == nil {
		resp.Body.Close()
	}
}

// write emits one message as one line.
func (b *Bridge) write(data []byte) {
	var line bytes.Buffer
	if err := json.Compact(&line, data); err != nil || line.Len() == 0 {
		b.logf("ignored a message that is not JSON")
		return
	}
	line.WriteByte('\n')
	b.outMu.Lock()
	defer b.outMu.Unlock()
	_, _ = b.out.Write(line.Bytes())
}

func (b *Bridge) reply(id json.RawMessage, code int, message string) {
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": message},
	})
	if err == nil {
		b.write(raw)
	}
}

func (b *Bridge) logf(format string, args ...any) {
	if b.Log != nil {
		fmt.Fprintf(b.Log, "ai-specs mcp %s: %s\n", b.Name, fmt.Sprintf(format, args...))
	}
}

// newHTTPClient never follows a redirect: the entry's headers may hold a
// credential meant only for the configured address. Tool calls may take long, so
// only connecting is bounded.
func newHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// scrub drops the URL net/http puts in its errors: it may carry a resolved value.
func scrub(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}
