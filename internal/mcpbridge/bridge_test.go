package mcpbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJSONAndSSEAnswers(t *testing.T) {
	big := strings.Repeat("x", 200<<10)
	cases := map[string]func(w http.ResponseWriter, id string){
		"json": func(w http.ResponseWriter, id string) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "{\n  \"jsonrpc\": \"2.0\",\n  \"id\": "+id+",\n  \"result\": {}\n}\n")
		},
		"sse": func(w http.ResponseWriter, id string) {
			sse(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":"+id+",\"result\":{}}\n\n")
		},
		"sse multi-line CRLF with comments": func(w http.ResponseWriter, id string) {
			sse(w, ": keepalive\r\n\r\n", "id: 4\r\ndata: {\"jsonrpc\":\"2.0\",\r\ndata:\"id\":"+id+",\r\n", "data: \"result\":{}}\r\n\r\n")
		},
		"sse without final blank line": func(w http.ResponseWriter, id string) {
			sse(w, "data: {\"jsonrpc\":\"2.0\",\"id\":"+id+",\"result\":{}}\n")
		},
		"large json": func(w http.ResponseWriter, id string) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+id+`,"result":{"text":"`+big+`"}}`)
		},
		"large sse": func(w http.ResponseWriter, id string) {
			sse(w, `data: {"jsonrpc":"2.0","id":`+id+`,"result":{"text":"`+big+`"}}`+"\n\n")
		},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			srv := serve(t, func(w http.ResponseWriter, r *http.Request) { reply(w, string(readRPC(r).ID)) })
			c := start(t, &Bridge{URL: srv.URL})
			c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
			m := c.result("1")
			if strings.HasPrefix(name, "large") && !strings.Contains(m.raw, big) {
				t.Fatalf("the large answer was truncated: %d bytes", len(m.raw))
			}
			c.close()
		})
	}
}

func TestLargeClientMessageIsForwardedWhole(t *testing.T) {
	big := strings.Repeat("y", 300<<10)
	var got atomic.Int64
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got.Store(int64(len(body)))
		answer(w, rpc{ID: json.RawMessage("1")})
	})
	c := start(t, &Bridge{URL: srv.URL})
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"v":"` + big + `"}}`
	c.send(line)
	c.result("1")
	c.close()
	if got.Load() != int64(len(line)) {
		t.Fatalf("server got %d bytes, want %d", got.Load(), len(line))
	}
}

func TestNotificationsBeforeTheAnswerArriveInOrder(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		m := readRPC(r)
		sse(w, `data: {"jsonrpc":"2.0","method":"notifications/progress","params":{"n":1}}`+"\n\n",
			`data: {"jsonrpc":"2.0","id":"s1","method":"sampling/createMessage"}`+"\n\n",
			"data: "+resultJSON(m.ID)+"\n\n")
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`)
	if m := c.recv(); m.Method != "notifications/progress" {
		t.Fatalf("first = %s", m.raw)
	}
	if m := c.recv(); m.Method != "sampling/createMessage" {
		t.Fatalf("second = %s", m.raw)
	}
	c.result("1")
	c.close()
}

func TestConcurrentRequestsAnsweredOutOfOrderKeepTheirIDs(t *testing.T) {
	secondDone := make(chan struct{})
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		m := readRPC(r)
		if string(m.ID) == `"first"` {
			select {
			case <-secondDone:
			case <-r.Context().Done():
			}
		}
		answer(w, m)
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.send(`{"jsonrpc":"2.0","id":"first","method":"tools/call"}`)
	c.send(`{"jsonrpc":"2.0","id":0,"method":"tools/call"}`)
	c.result("0")
	close(secondDone)
	c.result(`"first"`)
	c.send(`{"jsonrpc":"2.0","id":"0","method":"tools/list"}`)
	c.result(`"0"`)
	c.send(`{"jsonrpc":"2.0","id":9007199254740993,"method":"tools/list"}`)
	c.result("9007199254740993")
	c.close()
}

// A server may spell the same string id with other JSON escapes (Python escapes
// non-ASCII by default). The agent must get one answer, not a result plus an error.
func TestEscapedStringIDIsAnsweredOnce(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":"caf\u00e9","result":{}}`)
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.send(`{"jsonrpc":"2.0","id":"café","method":"tools/list"}`)
	if m := c.recv(); m.Error != nil {
		t.Fatalf("first message = %s", m.raw)
	}
	c.close()
	c.silent()
}

func TestSessionAndProtocolHeadersAfterInitializeAndDeleteAtEOF(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var m rpc
		if r.Method == http.MethodPost {
			m = readRPC(r)
		}
		mu.Lock()
		seen = append(seen, strings.Join([]string{r.Method, m.Method, r.Header.Get("Mcp-Session-Id"), r.Header.Get("MCP-Protocol-Version"), r.Header.Get("X-Key")}, "|"))
		mu.Unlock()
		switch r.Method {
		case http.MethodPost:
			if r.Header.Get("Accept") != "application/json, text/event-stream" || r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(http.StatusNotAcceptable)
				return
			}
			if m.Method == "initialize" {
				w.Header().Set("Mcp-Session-Id", "abc")
			}
			if m.Method == "tools/list" {
				time.Sleep(200 * time.Millisecond) // stdin is closed while this is pending
				mu.Lock()
				seen = append(seen, "answered")
				mu.Unlock()
			}
			answer(w, m)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	c := start(t, &Bridge{URL: srv.URL, Headers: map[string]string{"X-Key": "k"}})
	c.handshake()
	deadline := time.Now().Add(waitFor)
	for {
		mu.Lock()
		n := len(seen)
		mu.Unlock()
		if n >= 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.close()
	c.result("1")
	mu.Lock()
	defer mu.Unlock()
	want := []string{
		"POST|initialize|||k",
		"POST|notifications/initialized|abc|2025-06-18|k",
		"GET||abc|2025-06-18|k", // 405: no stream, no retry
		"POST|tools/list|abc|2025-06-18|k",
		"answered",
		"DELETE||abc|2025-06-18|k",
	}
	if strings.Join(seen, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s\nwant:\n%s", strings.Join(seen, "\n"), strings.Join(want, "\n"))
	}
}

func TestServerStreamDeliversAndResumesWithLastEventID(t *testing.T) {
	var gets atomic.Int32
	resumed := make(chan string, 1)
	s := &sessions{}
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			s.ServeHTTP(w, r)
			return
		}
		switch gets.Add(1) {
		case 1:
			sse(w, "id: ev-1\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/one\"}\n\n")
		case 2:
			resumed <- r.Header.Get("Last-Event-ID")
			sse(w, "id: ev-2\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/two\"}\n\n")
			<-r.Context().Done()
		}
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.handshake()
	if m := c.recv(); m.Method != "notifications/one" {
		t.Fatalf("got %s", m.raw)
	}
	if m := c.recv(); m.Method != "notifications/two" {
		t.Fatalf("got %s", m.raw)
	}
	if got := <-resumed; got != "ev-1" {
		t.Fatalf("Last-Event-ID = %q, want ev-1", got)
	}
	c.close()
}

// A proxy answering 502/503 while the server restarts is not "no stream offered".
func TestServerStreamSurvivesATransientError(t *testing.T) {
	var gets atomic.Int32
	s := &sessions{}
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			s.ServeHTTP(w, r)
			return
		}
		switch gets.Add(1) {
		case 1:
			sse(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/one\"}\n\n")
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			sse(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/two\"}\n\n")
			<-r.Context().Done()
		}
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.handshake()
	c.recv()
	if m := c.recv(); m.Method != "notifications/two" {
		t.Fatalf("got %s", m.raw)
	}
	c.close()
}

func TestExpiredSessionRetriesListOnceAfterANewHandshake(t *testing.T) {
	s := &sessions{}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	s.forget()
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.result("1")
	c.close()
	c.silent() // the second initialize answer is not shown to the agent
	if s.count("initialize") != 2 || s.count("tools/list") != 2 || s.count("notifications/initialized") != 2 {
		t.Fatalf("calls = %v", s.calls)
	}
}

func TestExpiredSessionDoesNotResendAToolCall(t *testing.T) {
	s := &sessions{}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	s.forget()
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`)
	c.failure("1", "session was renewed", "call the tool again")
	if s.count("tools/call") != 1 {
		t.Fatalf("tools/call sent %d times", s.count("tools/call"))
	}
	c.send(`{"jsonrpc":"2.0","id":2,"method":"tools/call"}`)
	c.result("2")
	c.close()
}

func TestSessionThatStaysGoneIsNotRetriedTwice(t *testing.T) {
	s := &sessions{}
	s.hook = func(w http.ResponseWriter, _ *http.Request, m rpc, _ int) bool {
		if m.Method == "tools/list" {
			w.WriteHeader(http.StatusNotFound)
			return true
		}
		return false
	}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.failure("1", "HTTP 404")
	c.close()
	if s.count("tools/list") != 2 || s.count("initialize") != 2 {
		t.Fatalf("calls = %v", s.calls)
	}
}

func TestConcurrentExpiredSessionsMakeOneHandshake(t *testing.T) {
	const n = 8
	var arrived atomic.Int32
	all := make(chan struct{})
	s := &sessions{}
	s.hook = func(_ http.ResponseWriter, r *http.Request, m rpc, _ int) bool {
		// Hold the first round until every request has used the old session.
		if m.Method == "tools/list" && r.Header.Get("Mcp-Session-Id") == "session-1" {
			if arrived.Add(1) == n {
				close(all)
			}
			select {
			case <-all:
			case <-r.Context().Done():
			}
		}
		return false
	}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	s.forget()
	for i := 1; i <= n; i++ {
		c.send(`{"jsonrpc":"2.0","id":` + string(rune('0'+i)) + `,"method":"tools/list"}`)
	}
	for i := 0; i < n; i++ {
		if m := c.recv(); m.Error != nil {
			t.Fatalf("answer %d: %s", i, m.raw)
		}
	}
	c.close()
	if got := s.count("initialize"); got != 2 {
		t.Fatalf("initialize sent %d times, want 2", got)
	}
}

// While the session is being renewed, other requests must wait for it instead of
// going out without a session id (a strict server answers 400).
func TestRequestDuringSessionRenewalKeepsWorking(t *testing.T) {
	renewing, release := make(chan struct{}), make(chan struct{})
	s := &sessions{}
	s.hook = func(_ http.ResponseWriter, _ *http.Request, m rpc, initialization int) bool {
		if m.Method == "initialize" && initialization == 2 {
			close(renewing)
			<-release
		}
		return false
	}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	s.forget()
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	<-renewing
	time.AfterFunc(300*time.Millisecond, func() { close(release) })
	c.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	for i := 0; i < 2; i++ {
		if m := c.recv(); m.Error != nil {
			t.Errorf("answer: %s", m.raw)
		}
	}
	c.close()
}

// One failed re-handshake must not leave the bridge without a session for good.
func TestFailedSessionRenewalIsRetried(t *testing.T) {
	s := &sessions{}
	s.hook = func(w http.ResponseWriter, _ *http.Request, m rpc, initialization int) bool {
		if m.Method == "initialize" && initialization == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		return false
	}
	c := start(t, &Bridge{URL: serve(t, s.ServeHTTP).URL})
	c.handshake()
	s.forget()
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.failure("1", "could not be renewed", "503")
	c.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	c.result("2")
	c.close()
}

func TestHeaderAuthRejectionNamesVariablesNeverValues(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "bad key SEEDED-HEADER-VALUE")
		})
		c := start(t, &Bridge{URL: srv.URL + "/mcp?k=SEEDED-URL-VALUE", Headers: map[string]string{"X-Key": "SEEDED-HEADER-VALUE"}, Variables: []string{"API_KEY", "HOST_URL"}})
		c.send(initLine)
		m := c.failure("0", "API_KEY, HOST_URL", "ai-specs.env")
		c.send(initedLine)
		c.close()
		assertNoSeeds(t, m.raw+c.log.String())
	}
}

func assertNoSeeds(t *testing.T, output string) {
	t.Helper()
	if strings.Contains(output, "SEEDED") {
		t.Fatalf("output leaks a seeded value: %s", output)
	}
}

func TestUnreachableServerDoesNotPrintTheURL(t *testing.T) {
	for _, address := range []string{
		"http://127.0.0.1:1/SEEDED-PATH?key=SEEDED-QUERY",
		"http://user:SEEDED-PASSWORD@127.0.0.1:1/",
		"seeded-scheme://h/SEEDED-PATH",
		"http://[SEEDED-bad/",
	} {
		c := start(t, &Bridge{URL: address, Headers: map[string]string{"X-Key": "SEEDED-HEADER\nbad"}})
		c.send(initLine)
		m := c.failure("0")
		c.close()
		assertNoSeeds(t, m.raw+c.log.String())
	}
}

func TestOAuthRejectionRenewsOnceAndReplaysOnlyNonToolCalls(t *testing.T) {
	var lists, calls atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		m := readRPC(r)
		if m.Method == "tools/call" {
			calls.Add(1)
		} else {
			lists.Add(1)
		}
		if r.Header.Get("Authorization") == "Bearer token-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		answer(w, m)
	})
	auth := &tokens{}
	c := start(t, &Bridge{URL: srv.URL, Auth: auth})
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.result("1")
	if lists.Load() != 2 || auth.renewals() != 1 {
		t.Fatalf("lists=%d renewals=%d", lists.Load(), auth.renewals())
	}
	c.close()

	auth = &tokens{}
	c = start(t, &Bridge{URL: srv.URL, Auth: auth})
	c.send(`{"jsonrpc":"2.0","id":2,"method":"tools/call"}`)
	m := c.failure("2", "login was renewed", "call the tool again")
	c.close()
	if calls.Load() != 1 || auth.renewals() != 1 || strings.Contains(m.raw, "token-") {
		t.Fatalf("calls=%d renewals=%d msg=%s", calls.Load(), auth.renewals(), m.raw)
	}
}

func TestOAuthStillRejectedAfterRenewalAsksToLogIn(t *testing.T) {
	var lists atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		lists.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	auth := &tokens{}
	c := start(t, &Bridge{URL: srv.URL, Auth: auth})
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	c.failure("1", "401", "ai-specs mcp login srv")
	c.close()
	if lists.Load() != 2 || auth.renewals() != 1 {
		t.Fatalf("lists=%d renewals=%d", lists.Load(), auth.renewals())
	}
}

func TestDroppedOrUnusableAnswersBecomeOneErrorAndAreNotResent(t *testing.T) {
	cases := map[string]struct {
		reply http.HandlerFunc
		want  string
		notes int
	}{
		"stream ends before the answer": {func(w http.ResponseWriter, _ *http.Request) {
			sse(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		}, "without a result", 1},
		"connection cut mid-stream": {func(w http.ResponseWriter, _ *http.Request) {
			sse(w, "data: {\"jsonrpc\":")
			panic(http.ErrAbortHandler)
		}, "dropped before the answer", 0},
		"html": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html>login</html>")
		}, "did not answer with JSON", 0},
		"accepted without answer": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
		}, "without a result", 0},
		"server error": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}, "HTTP 500", 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var hits atomic.Int32
			srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				tc.reply(w, r)
			})
			c := start(t, &Bridge{URL: srv.URL})
			c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`)
			for i := 0; i < tc.notes; i++ {
				c.recv()
			}
			c.failure("1", "srv: ", tc.want)
			c.close()
			c.silent()
			if hits.Load() != 1 {
				t.Fatalf("tool call sent %d times", hits.Load())
			}
		})
	}
}

func TestHTTPErrorWithAJSONRPCBodyIsPassedThrough(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		m := readRPC(r)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(m.ID)+`,"error":{"code":-32602,"message":"bad params"}}`)
	})
	c := start(t, &Bridge{URL: srv.URL})
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`)
	if m := c.failure("1", "bad params"); m.Error.Code != -32602 {
		t.Fatalf("code = %d", m.Error.Code)
	}
	c.close()
}

func TestRedirectIsRefusedAndNothingReachesTheOtherHost(t *testing.T) {
	var leaked atomic.Int32
	other := serve(t, func(http.ResponseWriter, *http.Request) { leaked.Add(1) })
	for _, status := range []int{301, 302, 303, 307, 308} {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/mcp", status)
		})
		c := start(t, &Bridge{URL: srv.URL, Headers: map[string]string{"X-Key": "SEEDED-KEY"}, Auth: &tokens{}})
		c.send(initLine)
		m := c.failure("0", "redirects", "configure the final URL")
		c.send(initedLine)
		c.close()
		assertNoSeeds(t, m.raw+c.log.String())
	}
	if leaked.Load() != 0 {
		t.Fatalf("%d requests followed the redirect", leaked.Load())
	}
}

func TestMalformedLinesGetAParseErrorAndTheBridgeGoesOn(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) { answer(w, readRPC(r)) })
	c := start(t, &Bridge{URL: srv.URL})
	for _, line := range []string{"not json", `{"jsonrpc":`, `[{"jsonrpc":"2.0","id":1,"method":"x"}]`} {
		c.send(line)
		if m := c.failure("null"); m.Error.Code != -32700 {
			t.Fatalf("code = %d for %s", m.Error.Code, line)
		}
	}
	c.send("")
	c.send("   \r")
	c.send(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\r")
	c.result("1")
	c.close()
	c.silent()
}

func TestLastLineWithoutNewlineIsServed(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) { answer(w, readRPC(r)) })
	var out safeBuffer
	b := &Bridge{Name: "srv", URL: srv.URL}
	if err := b.Run(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":1`) {
		t.Fatalf("out = %q", out.String())
	}
}

// `mcp run` turns SIGTERM and SIGINT into a cancelled context. With stdin still
// open the bridge must stop, or the signal is swallowed until SIGKILL.
func TestCancelledContextStopsTheBridge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := startContext(t, ctx, &Bridge{URL: "http://127.0.0.1:1"})
	cancel()
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run still reading stdin 2s after its context was cancelled")
	}
}
