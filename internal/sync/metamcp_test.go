package sync

// Fake MetaMCP management API for the managed mcp-gateway tests: better-auth
// cookie session on /api/auth/sign-in/email, tRPC procedures under
// /trpc/frontend/, bodies in plain JSON, results wrapped in
// {"result":{"data":{"success":...,"data":...}}}.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	fakeAdminEmail    = "admin@example.test"
	fakeAdminPassword = "s3cret-pass"
)

type fakeCall struct {
	proc string
	body map[string]any
}

type fakeMetaMCP struct {
	t          *testing.T
	srv        *httptest.Server
	servers    []map[string]any
	namespaces []map[string]any // each has "servers": []string of uuids
	endpoints  []map[string]any
	apiKeys    []map[string]any
	calls      []fakeCall
	signIns    int
	badHeaders []string // management calls that carried an API-key header
	n          atomic.Int32
}

func newFakeMetaMCP(t *testing.T) *fakeMetaMCP {
	t.Helper()
	f := &fakeMetaMCP{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeMetaMCP) uuid(prefix string) string { return fmt.Sprintf("%s-%d", prefix, f.n.Add(1)) }

// seedServer registers a server the way an operator would (no ai-specs marker).
func (f *fakeMetaMCP) seedServer(name, description string) string {
	row := map[string]any{"uuid": f.uuid("srv"), "name": name, "description": description,
		"type": "STREAMABLE_HTTP", "url": "https://seed.example/mcp", "args": []any{}, "env": map[string]any{}, "headers": map[string]any{}}
	f.servers = append(f.servers, row)
	return row["uuid"].(string)
}

func (f *fakeMetaMCP) server(name string) map[string]any {
	for _, s := range f.servers {
		if s["name"] == name {
			return s
		}
	}
	return nil
}

func (f *fakeMetaMCP) namespace(name string) map[string]any {
	for _, n := range f.namespaces {
		if n["name"] == name {
			return n
		}
	}
	return nil
}

func (f *fakeMetaMCP) endpoint(name string) map[string]any {
	for _, e := range f.endpoints {
		if e["name"] == name {
			return e
		}
	}
	return nil
}

func (f *fakeMetaMCP) members(ns string) []string {
	row := f.namespace(ns)
	if row == nil {
		return nil
	}
	return append([]string(nil), row["servers"].([]string)...)
}

// count returns how many times a procedure was called.
func (f *fakeMetaMCP) count(proc string) int {
	n := 0
	for _, c := range f.calls {
		if c.proc == proc {
			n++
		}
	}
	return n
}

// mutations is the number of create/update/delete calls so far.
func (f *fakeMetaMCP) mutations() int {
	n := 0
	for _, c := range f.calls {
		if strings.HasSuffix(c.proc, ".create") || strings.HasSuffix(c.proc, ".update") || strings.HasSuffix(c.proc, ".delete") {
			n++
		}
	}
	return n
}

func (f *fakeMetaMCP) lastBody(proc string) map[string]any {
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].proc == proc {
			return f.calls[i].body
		}
	}
	return nil
}

func (f *fakeMetaMCP) reply(w http.ResponseWriter, data any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"data": map[string]any{"success": true, "data": data}}})
}

func (f *fakeMetaMCP) fail(w http.ResponseWriter, msg string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"data": map[string]any{"success": false, "message": msg}}})
}

func (f *fakeMetaMCP) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/auth/sign-in/email" {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.signIns++
		if body["email"] != fakeAdminEmail || body["password"] != fakeAdminPassword {
			http.Error(w, `{"message":"Invalid email or password"}`, http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
		_, _ = w.Write([]byte(`{"user":{"email":"` + fakeAdminEmail + `"}}`))
		return
	}
	proc, ok := strings.CutPrefix(r.URL.Path, "/trpc/frontend/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if c, err := r.Cookie("session"); err != nil || c.Value != "ok" {
		http.Error(w, `{"error":{"message":"UNAUTHORIZED"}}`, http.StatusUnauthorized)
		return
	}
	if r.Header.Get("x-api-key") != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer sk_mt_") {
		f.badHeaders = append(f.badHeaders, proc)
	}
	in := map[string]any{}
	if r.Method == http.MethodGet {
		_ = json.Unmarshal([]byte(r.URL.Query().Get("input")), &in)
	} else {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
	}
	// The real API serves queries as GET and mutations as POST; a POSTed query
	// is refused with METHOD_NOT_SUPPORTED.
	query := strings.HasSuffix(proc, ".list") || strings.HasSuffix(proc, ".get")
	if query != (r.Method == http.MethodGet) {
		http.Error(w, `{"error":{"code":"METHOD_NOT_SUPPORTED"}}`, http.StatusMethodNotAllowed)
		return
	}
	f.calls = append(f.calls, fakeCall{proc, in})
	f.dispatch(w, proc, in)
}

func uuidList(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func (f *fakeMetaMCP) dispatch(w http.ResponseWriter, proc string, in map[string]any) {
	switch proc {
	case "frontend.apiKeys.list":
		f.reply(w, map[string]any{"apiKeys": f.apiKeys})
	case "frontend.mcpServers.list":
		f.reply(w, f.servers)
	case "frontend.mcpServers.create":
		row := map[string]any{"uuid": f.uuid("srv"), "args": []any{}, "env": map[string]any{}, "headers": map[string]any{}}
		for k, v := range in {
			row[k] = v
		}
		f.servers = append(f.servers, row)
		f.reply(w, row)
	case "frontend.mcpServers.update":
		for _, s := range f.servers {
			if s["uuid"] == in["uuid"] {
				for k, v := range in {
					s[k] = v
				}
				f.reply(w, s)
				return
			}
		}
		f.fail(w, "server not found")
	case "frontend.mcpServers.delete":
		for i, s := range f.servers {
			if s["uuid"] == in["uuid"] {
				f.servers = append(f.servers[:i], f.servers[i+1:]...)
				for _, ns := range f.namespaces {
					var keep []string
					for _, u := range ns["servers"].([]string) {
						if u != in["uuid"] {
							keep = append(keep, u)
						}
					}
					ns["servers"] = keep
				}
				f.reply(w, nil)
				return
			}
		}
		f.fail(w, "server not found")
	case "frontend.namespaces.list":
		rows := []map[string]any{}
		for _, ns := range f.namespaces {
			rows = append(rows, map[string]any{"uuid": ns["uuid"], "name": ns["name"]})
		}
		f.reply(w, rows)
	case "frontend.namespaces.get":
		for _, ns := range f.namespaces {
			if ns["uuid"] == in["uuid"] {
				servers := []map[string]any{}
				for _, u := range ns["servers"].([]string) {
					servers = append(servers, map[string]any{"uuid": u})
				}
				f.reply(w, map[string]any{"uuid": ns["uuid"], "name": ns["name"], "servers": servers})
				return
			}
		}
		f.fail(w, "namespace not found")
	case "frontend.namespaces.create":
		row := map[string]any{"uuid": f.uuid("ns"), "name": in["name"], "servers": []string{}}
		if in["mcpServerUuids"] != nil {
			row["servers"] = uuidList(in["mcpServerUuids"])
		}
		f.namespaces = append(f.namespaces, row)
		f.reply(w, map[string]any{"uuid": row["uuid"], "name": row["name"]})
	case "frontend.namespaces.update":
		for _, ns := range f.namespaces {
			if ns["uuid"] == in["uuid"] {
				if in["mcpServerUuids"] != nil {
					ns["servers"] = uuidList(in["mcpServerUuids"])
				}
				f.reply(w, map[string]any{"uuid": ns["uuid"], "name": ns["name"]})
				return
			}
		}
		f.fail(w, "namespace not found")
	case "frontend.endpoints.list":
		// The API answers endpoint rows in snake_case.
		rows := []map[string]any{}
		for _, e := range f.endpoints {
			row := map[string]any{"uuid": e["uuid"], "name": e["name"]}
			if ns, ok := e["namespaceUuid"]; ok {
				row["namespace_uuid"] = ns
			}
			rows = append(rows, row)
		}
		f.reply(w, rows)
	case "frontend.endpoints.create", "frontend.endpoints.update":
		for _, k := range []string{"enableClientMaxRate", "enableMaxRate"} {
			if _, ok := in[k].(bool); !ok {
				f.fail(w, k+" is required")
				return
			}
		}
		if proc == "frontend.endpoints.create" {
			row := map[string]any{"uuid": f.uuid("ep"), "enableApiKeyAuth": true}
			for k, v := range in {
				row[k] = v
			}
			f.endpoints = append(f.endpoints, row)
			f.reply(w, row)
			return
		}
		for _, e := range f.endpoints {
			if e["uuid"] == in["uuid"] {
				for k, v := range in {
					e[k] = v
				}
				f.reply(w, e)
				return
			}
		}
		f.fail(w, "endpoint not found")
	default:
		http.NotFound(w, nil)
	}
}

// S8: the management API is reached with one better-auth session per sync,
// never with an API key; credentials come from variable names.
func TestGatewayManagedSessionAuth(t *testing.T) {
	t.Run("one sign-in per sync and cookie reused", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		root := managedProject(t, fake, "")
		if _, _, _, err := runManaged(t, root, fake); err != nil {
			t.Fatalf("sync: %v", err)
		}
		if fake.signIns != 1 {
			t.Fatalf("sign-ins = %d, want 1", fake.signIns)
		}
		if len(fake.calls) < 5 {
			t.Fatalf("expected several management calls on one session, got %d", len(fake.calls))
		}
		if len(fake.badHeaders) != 0 {
			t.Fatalf("management calls carried an API key header: %v", fake.badHeaders)
		}
	})
	t.Run("custom variable names", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		t.Setenv("METAMCP_ADMIN_EMAIL", "")
		t.Setenv("METAMCP_ADMIN_PASSWORD", "")
		t.Setenv("GW_MAIL", fakeAdminEmail)
		t.Setenv("GW_PASS", fakeAdminPassword)
		root := managedProject(t, fake, "admin_email_env = 'GW_MAIL'\nadmin_password_env = 'GW_PASS'\n")
		if _, _, _, err := runManaged(t, root, fake); err != nil {
			t.Fatalf("sync: %v", err)
		}
	})
	t.Run("credentials from ai-specs.env", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		t.Setenv("METAMCP_ADMIN_EMAIL", "")
		t.Setenv("METAMCP_ADMIN_PASSWORD", "")
		managedEnv(t)
		t.Setenv("METAMCP_ADMIN_EMAIL", "")
		t.Setenv("METAMCP_ADMIN_PASSWORD", "")
		root := managedProject(t, fake, "")
		env := "METAMCP_ADMIN_EMAIL=" + fakeAdminEmail + "\nMETAMCP_ADMIN_PASSWORD=" + fakeAdminPassword + "\nFS_TOKEN=tok\n"
		if err := os.WriteFile(HarnessEnvPath(root), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := runManaged(t, root, fake); err != nil {
			t.Fatalf("sync: %v", err)
		}
	})
	t.Run("missing credentials name the variables, no call", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		t.Setenv("METAMCP_ADMIN_EMAIL", "")
		t.Setenv("METAMCP_ADMIN_PASSWORD", "")
		root := managedProject(t, fake, "")
		_, _, _, err := runManaged(t, root, fake)
		if err == nil || !strings.Contains(err.Error(), "METAMCP_ADMIN_EMAIL") || !strings.Contains(err.Error(), "METAMCP_ADMIN_PASSWORD") {
			t.Fatalf("error = %v, want both variable names", err)
		}
		if fake.signIns != 0 || len(fake.calls) != 0 {
			t.Fatalf("calls made without credentials: signIns=%d calls=%d", fake.signIns, len(fake.calls))
		}
	})
	t.Run("wrong password fails without echoing it", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		t.Setenv("METAMCP_ADMIN_PASSWORD", "nope-nope")
		root := managedProject(t, fake, "")
		_, _, stderr, err := runManaged(t, root, fake)
		if err == nil || !strings.Contains(err.Error(), "sign-in") {
			t.Fatalf("error = %v, want a sign-in failure", err)
		}
		if strings.Contains(err.Error()+stderr, "nope-nope") {
			t.Fatalf("password leaked: %v / %s", err, stderr)
		}
		if len(fake.calls) != 0 {
			t.Fatalf("management calls after failed sign-in: %v", fake.calls)
		}
	})
}
