package sync

// Managed mode of the mcp-gateway recipe (odd/tasks/mcp-gateway-managed.md
// S1-S8): sync registers the project's [mcp.*] servers in a MetaMCP gateway,
// reconciles the project namespace and endpoint, and renders only the endpoint.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

const managedOwner = "ai-specs mcp-gateway: scope=project project=my-app"

const managedDefaultMCP = `
[mcp.fs]
command = 'npx'
args = ['-y', 'fs-server']

[mcp.fs.env]
TOKEN = '${FS_TOKEN}'
LITERAL = 'plain'

[mcp.docs]
url = 'https://docs.example/mcp'

[mcp.docs.headers]
Authorization = 'Bearer abc'
`

func managedEnv(t *testing.T) {
	t.Helper()
	t.Setenv("METAMCP_ADMIN_EMAIL", fakeAdminEmail)
	t.Setenv("METAMCP_ADMIN_PASSWORD", fakeAdminPassword)
	t.Setenv("FS_TOKEN", "tok-from-process")
}

func managedManifest(fake *fakeMetaMCP, config, mcp string) string {
	return "[project]\nname = 'My App'\n" + mcp +
		"\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" +
		fake.srv.URL + "'\nauth_env = 'GW_KEY'\n" + config
}

func writeManaged(t *testing.T, root string, fake *fakeMetaMCP, config, mcp string) {
	t.Helper()
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(managedManifest(fake, config, mcp)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func managedProject(t *testing.T, fake *fakeMetaMCP, config string) string {
	t.Helper()
	root := t.TempDir()
	writeManaged(t, root, fake, config, managedDefaultMCP)
	return root
}

func runManaged(t *testing.T, root string, fake *fakeMetaMCP) (*mcpObj, string, string, error) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := toml.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	merged := mcpReadServers(manifest)
	var stdout, stderr bytes.Buffer
	home := os.Getenv("AI_SPECS_HOME")
	if home == "" {
		home = t.TempDir()
	}
	handled, err := applyGatewayManaged(merged, manifest, root, home, &stdout, &stderr)
	if err == nil && !handled {
		t.Fatalf("managed path not taken")
	}
	return merged, stdout.String(), stderr.String(), err
}

func mustManaged(t *testing.T, root string, fake *fakeMetaMCP) (*mcpObj, string, string) {
	t.Helper()
	merged, out, errOut, err := runManaged(t, root, fake)
	if err != nil {
		t.Fatalf("sync: %v\nstderr: %s", err, errOut)
	}
	return merged, out, errOut
}

func assertChanges(t *testing.T, stdout string, want string) {
	t.Helper()
	if !strings.Contains(stdout, "mcp-gateway managed: "+want+" change(s)") {
		t.Fatalf("stdout %q does not report %s change(s)", stdout, want)
	}
}

// S1: a project without the recipe, with it disabled, or in endpoint mode sees
// no change and no HTTP call.
func TestGatewayManagedIsInertInEndpointMode(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	for name, body := range map[string]string{
		"absent":   "",
		"disabled": "\n[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + fake.srv.URL + "'\n",
		"endpoint": "\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'endpoint'\nprovider = 'composio'\nurl = '" + fake.srv.URL + "'\nauth_env = 'K'\n",
		"default":  "\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nprovider = 'executor'\nurl = '" + fake.srv.URL + "'\n",
	} {
		t.Run(name, func(t *testing.T) {
			manifest := gatewayManifest(t, "\n[mcp.fs]\ncommand = 'x'\n"+body)
			merged := mcpReadServers(manifest)
			before, _ := mcpJSONDumpsIndent2(merged)
			var stdout, stderr bytes.Buffer
			handled, err := applyGatewayManaged(merged, manifest, t.TempDir(), t.TempDir(), &stdout, &stderr)
			after, _ := mcpJSONDumpsIndent2(merged)
			if err != nil || handled || before != after || stdout.Len() != 0 || stderr.Len() != 0 {
				t.Fatalf("not inert: handled=%v err=%v stdout=%q stderr=%q", handled, err, stdout.String(), stderr.String())
			}
			if gatewayManagedActive(manifest) {
				t.Fatalf("gatewayManagedActive = true")
			}
			if len(fake.calls) != 0 || fake.signIns != 0 {
				t.Fatalf("HTTP calls made: %d / %d", len(fake.calls), fake.signIns)
			}
		})
	}
}

// S2: managed needs metamcp; an unknown mode names the accepted values.
func TestGatewayManagedRequiresMetamcp(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	cases := []struct{ name, config, want string }{
		{"executor", "mode = 'managed'\nprovider = 'executor'\n", `mcp-gateway: mode "managed" requires provider "metamcp"`},
		{"default provider", "mode = 'managed'\n", `mcp-gateway: mode "managed" requires provider "metamcp"`},
		{"unknown mode", "mode = 'sideways'\nprovider = 'metamcp'\n", `mcp-gateway: unknown mode "sideways" (valid: endpoint, managed)`},
		{"metamcp needs managed", "mode = 'endpoint'\nprovider = 'metamcp'\n", `mcp-gateway: provider "metamcp" requires mode "managed"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := gatewayManifest(t, "\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nurl = '"+fake.srv.URL+"'\n"+tc.config)
			merged := mcpReadServers(manifest)
			_, err := applyGatewayManaged(merged, manifest, t.TempDir(), t.TempDir(), &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil {
				err = applyGatewayRecipeMCP(merged, manifest, &bytes.Buffer{})
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if len(fake.calls) != 0 || fake.signIns != 0 {
				t.Fatalf("HTTP calls made before validation")
			}
		})
	}
}

// S3: project servers are registered as <slug>-<name>, STDIO with command,
// args and env, HTTP with url and headers; no server is created for an
// include_globals name (the gateway's globals are the operator's).
func TestGatewayManagedRegistersOnlyProjectServers(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	fake.seedServer("deepwiki", "registered by hand")
	root := managedProject(t, fake, "")
	mustManaged(t, root, fake)

	if got := fake.count("frontend.mcpServers.create"); got != 2 {
		t.Fatalf("server creates = %d, want 2", got)
	}
	fs := fake.server("my-app-fs")
	if fs == nil || fs["type"] != "STDIO" || fs["command"] != "npx" || fs["description"] != managedOwner {
		t.Fatalf("my-app-fs = %v", fs)
	}
	if !reflect.DeepEqual(fs["args"], []any{"-y", "fs-server"}) {
		t.Fatalf("args = %v", fs["args"])
	}
	docs := fake.server("my-app-docs")
	if docs == nil || docs["type"] != "STREAMABLE_HTTP" || docs["url"] != "https://docs.example/mcp" || docs["description"] != managedOwner {
		t.Fatalf("my-app-docs = %v", docs)
	}
	if !reflect.DeepEqual(docs["headers"], map[string]any{"Authorization": "Bearer abc"}) {
		t.Fatalf("headers = %v", docs["headers"])
	}
	for _, c := range fake.calls {
		if c.proc == "frontend.mcpServers.create" && c.body["name"] == "deepwiki" {
			t.Fatalf("the operator's server was created by sync")
		}
	}
	if len(fake.servers) != 3 {
		t.Fatalf("servers = %d, want 2 project + 1 pre-existing", len(fake.servers))
	}
}

// S3/S6: a member the operator added by hand is untouchable. It survives a
// re-sync, a drift restore and a project-server deletion, and every namespace
// update carries it back.
func TestGatewayManagedPreservesForeignNamespaceMembers(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	foreignUUID := fake.seedServer("deepwiki", "operator, by hand")
	before, _ := json.Marshal(fake.server("deepwiki"))
	root := managedProject(t, fake, "")
	mustManaged(t, root, fake)

	// The operator adds the global to the project namespace in the UI.
	fake.namespace("my-app")["servers"] = append(fake.members("my-app"), foreignUUID)
	fake.calls = nil
	_, out, _ := mustManaged(t, root, fake)
	assertChanges(t, out, "0")
	if !slices.Contains(fake.members("my-app"), foreignUUID) {
		t.Fatalf("foreign member dropped by a re-sync: %v", fake.members("my-app"))
	}

	// Drift: the namespace loses our servers; the restore keeps the foreign one.
	fake.namespace("my-app")["servers"] = []string{foreignUUID}
	fake.calls = nil
	_, out, _ = mustManaged(t, root, fake)
	assertChanges(t, out, "1")
	if body := fake.lastBody("frontend.namespaces.update"); body == nil || !slices.Contains(uuidList(body["mcpServerUuids"]), foreignUUID) {
		t.Fatalf("namespaces.update %v did not carry the foreign member", body)
	}

	// Deleting a project server must not touch the foreign member.
	onlyFS := managedDefaultMCP[:strings.Index(managedDefaultMCP, "[mcp.docs]")]
	writeManaged(t, root, fake, "", onlyFS)
	fake.calls = nil
	_, out, _ = mustManaged(t, root, fake)
	assertChanges(t, out, "2")
	if !slices.Contains(fake.members("my-app"), foreignUUID) {
		t.Fatalf("foreign member dropped by a project deletion: %v", fake.members("my-app"))
	}
	for _, c := range fake.calls {
		if strings.HasPrefix(c.proc, "frontend.mcpServers.") && c.proc != "frontend.mcpServers.list" &&
			(c.body["uuid"] == foreignUUID || c.body["name"] == "deepwiki") {
			t.Fatalf("foreign member touched by %s", c.proc)
		}
	}
	if after, _ := json.Marshal(fake.server("deepwiki")); string(after) != string(before) {
		t.Fatalf("foreign row changed:\n%s\n%s", before, after)
	}
}

// S4: whole-value ${VAR} references resolve to values (process env, then
// ai-specs.env, then the global credentials store); an unresolved one stays
// literal with one warning.
func TestGatewayManagedResolvesEnvValues(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	t.Setenv("FS_TOKEN", "") // blank in the process: ai-specs.env supplies it
	t.Setenv("PROC_ONLY", "from-process")
	t.Setenv("MISSING_VAR", "")
	mcp := `
[mcp.a]
command = 'npx'
[mcp.a.env]
FROM_FILE = '${FS_TOKEN}'
FROM_PROC = '$PROC_ONLY'
GONE = '${MISSING_VAR}'
MIXED = 'x-${FS_TOKEN}'

[mcp.b]
command = 'uvx'
[mcp.b.env]
GONE_TOO = '${MISSING_VAR}'
`
	root := t.TempDir()
	writeManaged(t, root, fake, "", mcp)
	if err := os.WriteFile(HarnessEnvPath(root), []byte("FS_TOKEN=tok-from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged, out, errOut := mustManaged(t, root, fake)

	env, _ := fake.server("my-app-a")["env"].(map[string]any)
	want := map[string]any{"FROM_FILE": "tok-from-file", "FROM_PROC": "from-process", "GONE": "${MISSING_VAR}", "MIXED": "x-${FS_TOKEN}"}
	if !reflect.DeepEqual(env, want) {
		t.Fatalf("env sent = %v, want %v", env, want)
	}
	if strings.Count(errOut, "MISSING_VAR") != 1 {
		t.Fatalf("stderr = %q, want exactly one warning naming MISSING_VAR", errOut)
	}
	doc, _ := mcpJSONDumpsIndent2(merged)
	for _, v := range []string{"tok-from-file", "from-process", fakeAdminPassword} {
		if strings.Contains(doc+out+errOut, v) {
			t.Fatalf("value %q leaked into the render or output", v)
		}
	}
}

// S5: namespace = project servers + include_globals found, endpoint bound to it
// with API-key auth; a re-sync with nothing changed reports zero changes.
func TestGatewayManagedReconcilesNamespaceAndEndpoint(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	root := managedProject(t, fake, "")

	_, out, _ := mustManaged(t, root, fake)
	assertChanges(t, out, "4")
	want := []string{fake.server("my-app-fs")["uuid"].(string), fake.server("my-app-docs")["uuid"].(string)}
	got := fake.members("my-app")
	slices.Sort(want)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("namespace members = %v, want %v", got, want)
	}
	ep := fake.endpoint("my-app")
	if ep == nil || ep["namespaceUuid"] != fake.namespace("my-app")["uuid"] {
		t.Fatalf("endpoint = %v", ep)
	}
	if body := fake.lastBody("frontend.endpoints.create"); body["createMcpServer"] != false {
		t.Fatalf("endpoints.create must pass createMcpServer:false, got %v", body)
	}

	// Idempotent: nothing changed, nothing mutated.
	fake.calls = nil
	_, out, _ = mustManaged(t, root, fake)
	assertChanges(t, out, "0")
	if fake.mutations() != 0 {
		t.Fatalf("idempotent re-sync mutated: %v", fake.calls)
	}

	// A changed server updates only that server.
	writeManaged(t, root, fake, "", strings.Replace(managedDefaultMCP, "fs-server", "fs-server2", 1))
	fake.calls = nil
	_, out, _ = mustManaged(t, root, fake)
	assertChanges(t, out, "1")
	if fake.count("frontend.mcpServers.update") != 1 || fake.mutations() != 1 {
		t.Fatalf("calls = %v", fake.calls)
	}

	// Drifted membership is restored in the namespace.
	fake.namespace("my-app")["servers"] = []string{}
	fake.calls = nil
	_, out, _ = mustManaged(t, root, fake)
	assertChanges(t, out, "1")
	if len(fake.members("my-app")) != 2 || fake.count("frontend.namespaces.update") != 1 {
		t.Fatalf("members = %v calls = %v", fake.members("my-app"), fake.calls)
	}
}

// S6: a project server that leaves the manifest leaves the namespace and is
// deleted; other projects' servers, operator servers and unmarked servers are
// never touched.
func TestGatewayManagedDeletesRemovedServers(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	fake.seedServer("deepwiki", "operator")
	fake.seedServer("my-app-manual", "mine, by hand")
	fake.seedServer("other-fs", "ai-specs mcp-gateway: scope=project project=other")
	root := managedProject(t, fake, "")
	mustManaged(t, root, fake)
	docsUUID := fake.server("my-app-docs")["uuid"].(string)

	onlyFS := managedDefaultMCP[:strings.Index(managedDefaultMCP, "[mcp.docs]")]
	writeManaged(t, root, fake, "", onlyFS)
	fake.calls = nil
	_, out, _ := mustManaged(t, root, fake)

	if fake.server("my-app-docs") != nil {
		t.Fatalf("my-app-docs still registered")
	}
	if body := fake.lastBody("frontend.mcpServers.delete"); body == nil || body["uuid"] != docsUUID || fake.count("frontend.mcpServers.delete") != 1 {
		t.Fatalf("delete calls = %v", fake.calls)
	}
	if slices.Contains(fake.members("my-app"), docsUUID) {
		t.Fatalf("deleted server still a member: %v", fake.members("my-app"))
	}
	for _, name := range []string{"deepwiki", "my-app-manual", "other-fs", "my-app-fs"} {
		if fake.server(name) == nil {
			t.Fatalf("%s was deleted", name)
		}
	}
	assertChanges(t, out, "2") // namespace membership + server deletion

	// The manifest keeps nothing: every project server goes.
	writeManaged(t, root, fake, "", "")
	mustManaged(t, root, fake)
	if fake.server("my-app-fs") != nil || fake.server("deepwiki") == nil || fake.server("my-app-manual") == nil || fake.server("other-fs") == nil {
		t.Fatalf("servers after emptying the manifest: %v", fake.servers)
	}
}

const managedRenderManifest = `[project]
name = 'My App'

[agents]
enabled = ['claude']
` + managedDefaultMCP

// S7: managed mode renders only the endpoint: its url under /metamcp/<slug>/mcp
// and the x-api-key header carrying the variable reference, never a value.
func TestGatewayManagedRendersOnlyTheEndpoint(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	root := managedProject(t, fake, "")
	merged, _, _ := mustManaged(t, root, fake)

	if !reflect.DeepEqual(merged.keys, []string{"gateway"}) {
		t.Fatalf("recipe MCP keys = %v, want only the gateway entry", merged.keys)
	}
	entry := merged.vals["gateway"].(*mcpObj)
	if entry.vals["type"] != "http" || entry.vals["url"] != fake.srv.URL+"/metamcp/my-app/mcp" {
		t.Fatalf("entry = %v", entry.vals)
	}
	headers := entry.vals["headers"].(*mcpObj)
	if !reflect.DeepEqual(headers.keys, []string{"x-api-key"}) || headers.vals["x-api-key"] != "${GW_KEY}" {
		t.Fatalf("headers = %v", headers.vals)
	}

	doc, _ := mcpJSONDumpsIndent2(merged)
	recipePath := filepath.Join(t.TempDir(), "recipe-mcp.json")
	if err := os.WriteFile(recipePath, []byte(doc+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.WriteFile(tomlPath, []byte(managedRenderManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	render := func(exclude bool) map[string]any {
		target := filepath.Join(root, ".mcp.json")
		var out, errB bytes.Buffer
		rc := RenderMCPFile(tomlPath, "claude", target, "mcpServers",
			RenderMCPOptions{RecipeMCPPath: recipePath, ExcludeManifestServers: exclude}, &out, &errB)
		if rc != 0 {
			t.Fatalf("render rc=%d %s", rc, errB.String())
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Servers map[string]any `json:"mcpServers"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatal(err)
		}
		return parsed.Servers
	}
	if got := render(true); len(got) != 1 || got["gateway"] == nil {
		t.Fatalf("excluded render = %v, want only gateway", got)
	}
	if got := render(false); len(got) < 3 {
		t.Fatalf("default render must keep the manifest servers, got %v", got)
	}
}

func TestGatewayManagedActive(t *testing.T) {
	fake := newFakeMetaMCP(t)
	if !gatewayManagedActive(gatewayManifest(t, managedManifest(fake, "", "")[len("[project]\nname = 'My App'\n"):])) {
		t.Fatal("managed + metamcp must be active")
	}
}

func TestGatewayManagedInterpolatesHTTPURLAndHeaders(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	// Blank process values fall through to ai-specs.env (process env > ai-specs.env > credentials).
	t.Setenv("OPENPROJECT_BASE_URL", "")
	t.Setenv("OPENPROJECT_API_TOKEN", "")
	t.Setenv("BARE_HOST", "https://bare.example.com")
	t.Setenv("WHOLE_HDR", "whole-secret-value")
	t.Setenv("MISSING_HTTP_VAR", "")

	mcp := `
[mcp.jinna_remote]
type = 'http'
url = '${OPENPROJECT_BASE_URL}/mcp'

[mcp.jinna_remote.headers]
Authorization = 'Bearer ${OPENPROJECT_API_TOKEN}'
X-Whole = '$WHOLE_HDR'
X-Partial-Missing = 'Bearer ${OPENPROJECT_API_TOKEN} ${MISSING_HTTP_VAR}'

[mcp.bare_http]
type = 'http'
url = '$BARE_HOST/mcp'

[mcp.bare_http.headers]
X-Missing-Again = 'prefix-${MISSING_HTTP_VAR}'
`
	root := t.TempDir()
	writeManaged(t, root, fake, "", mcp)
	if err := os.WriteFile(HarnessEnvPath(root), []byte(
		"OPENPROJECT_BASE_URL=https://jinna.nnodes.com\n"+
			"OPENPROJECT_API_TOKEN=file-super-secret-token\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}

	merged, out, errOut := mustManaged(t, root, fake)

	remote := fake.server("my-app-jinna_remote")
	if remote == nil || remote["type"] != "STREAMABLE_HTTP" {
		t.Fatalf("my-app-jinna_remote = %v", remote)
	}
	if remote["url"] != "https://jinna.nnodes.com/mcp" {
		t.Fatalf("url = %v, want https://jinna.nnodes.com/mcp", remote["url"])
	}
	wantHeaders := map[string]any{
		"Authorization":     "Bearer file-super-secret-token",
		"X-Whole":           "whole-secret-value",
		"X-Partial-Missing": "Bearer file-super-secret-token ${MISSING_HTTP_VAR}",
	}
	if !reflect.DeepEqual(remote["headers"], wantHeaders) {
		t.Fatalf("headers = %v, want %v", remote["headers"], wantHeaders)
	}

	bare := fake.server("my-app-bare_http")
	if bare == nil || bare["url"] != "https://bare.example.com/mcp" {
		t.Fatalf("bare_http = %v", bare)
	}
	if !reflect.DeepEqual(bare["headers"], map[string]any{"X-Missing-Again": "prefix-${MISSING_HTTP_VAR}"}) {
		t.Fatalf("bare_http headers = %v", bare["headers"])
	}

	if strings.Count(errOut, "MISSING_HTTP_VAR") != 1 {
		t.Fatalf("stderr = %q, want exactly one deduplicated warning for MISSING_HTTP_VAR", errOut)
	}
	doc, _ := mcpJSONDumpsIndent2(merged)
	for _, secret := range []string{"file-super-secret-token", "proc-secret-token", "whole-secret-value", fakeAdminPassword} {
		if strings.Contains(doc+out+errOut, secret) {
			t.Fatalf("secret %q leaked into output or rendered doc", secret)
		}
	}
}

func TestGatewayManagedInterpolatesHTTPURLSlashNormalization(t *testing.T) {
	cases := []struct {
		name        string
		template    string
		env         map[string]string
		wantURL     string
		wantWarning string
	}{
		{
			name:     "single trailing slash on base URL",
			template: "${OPENPROJECT_BASE_URL}/mcp",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com/"},
			wantURL:  "https://jinna.nnodes.com/mcp",
		},
		{
			name:     "multiple trailing slashes on base URL",
			template: "${OPENPROJECT_BASE_URL}/mcp",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com///"},
			wantURL:  "https://jinna.nnodes.com/mcp",
		},
		{
			name:     "subpath with trailing slash",
			template: "${OPENPROJECT_BASE_URL}/mcp",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com/openproject/"},
			wantURL:  "https://jinna.nnodes.com/openproject/mcp",
		},
		{
			name:     "without trailing slash unchanged",
			template: "${OPENPROJECT_BASE_URL}/mcp",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com"},
			wantURL:  "https://jinna.nnodes.com/mcp",
		},
		{
			name:     "query string with embedded URL preserved intact",
			template: "${OPENPROJECT_BASE_URL}/mcp?next=https://other.example/cb",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com/"},
			wantURL:  "https://jinna.nnodes.com/mcp?next=https://other.example/cb",
		},
		{
			name:     "segment variable with leading slash",
			template: "https://jinna.nnodes.com/${MCP_PATH}",
			env:      map[string]string{"MCP_PATH": "/mcp"},
			wantURL:  "https://jinna.nnodes.com/mcp",
		},
		{
			name:     "bare variable syntax with trailing slash",
			template: "$OPENPROJECT_BASE_URL/mcp",
			env:      map[string]string{"OPENPROJECT_BASE_URL": "https://jinna.nnodes.com/"},
			wantURL:  "https://jinna.nnodes.com/mcp",
		},
		{
			name:     "scheme-only variable not corrupted",
			template: "${SCHEME}/mcp",
			env:      map[string]string{"SCHEME": "https://"},
			wantURL:  "https:///mcp",
		},
		{
			name:     "double slash after scheme not treated as segment slash",
			template: "https://${HOST_PART}/mcp",
			env:      map[string]string{"HOST_PART": "/weird-host/"},
			wantURL:  "https:///weird-host/mcp",
		},
		{
			name:        "missing variable preserves placeholder and warns once",
			template:    "${OPENPROJECT_BASE_URL}/mcp",
			env:         map[string]string{"OPENPROJECT_BASE_URL": ""},
			wantURL:     "${OPENPROJECT_BASE_URL}/mcp",
			wantWarning: "OPENPROJECT_BASE_URL",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			t.Setenv("OPENPROJECT_BASE_URL", "")
			t.Setenv("MCP_PATH", "")
			t.Setenv("SCHEME", "")
			t.Setenv("HOST_PART", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			mcp := "\n[mcp.svc]\ntype = 'http'\nurl = '" + tc.template + "'\n" +
				"\n[mcp.svc.headers]\nX-Raw-Base = '${OPENPROJECT_BASE_URL}/raw'\n"
			root := t.TempDir()
			writeManaged(t, root, fake, "", mcp)
			_, _, errOut := mustManaged(t, root, fake)

			srv := fake.server("my-app-svc")
			if srv == nil {
				t.Fatalf("my-app-svc not registered")
			}
			if srv["url"] != tc.wantURL {
				t.Fatalf("url = %q, want %q", srv["url"], tc.wantURL)
			}
			if tc.wantWarning != "" {
				if strings.Count(errOut, tc.wantWarning) != 1 {
					t.Fatalf("stderr = %q, want exactly one warning for %s", errOut, tc.wantWarning)
				}
			}
			// Headers must still use gatewayInterpolateString without slash trimming.
			if base := tc.env["OPENPROJECT_BASE_URL"]; base != "" {
				headers, _ := srv["headers"].(map[string]any)
				if got := headers["X-Raw-Base"]; got != base+"/raw" {
					t.Fatalf("header X-Raw-Base = %q, want %q (headers must not trim slashes)", got, base+"/raw")
				}
			}
		})
	}
}

func TestGatewayManagedRedactsTrimmedURLSecretOnRejection(t *testing.T) {
	managedEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/auth/sign-in/email":
			http.SetCookie(w, &http.Cookie{Name: "better-auth.session_token", Value: "tok", Path: "/"})
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"user":{"email":"admin@example.test"}}`))
		case strings.HasSuffix(r.URL.Path, "frontend.mcpServers.list"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"result":{"data":{"success":true,"data":[]}}}`))
		case strings.HasSuffix(r.URL.Path, "frontend.mcpServers.create"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			rawURL, _ := body["url"].(string)
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"message": "rejected url: " + rawURL},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	t.Setenv("OPENPROJECT_BASE_URL", "https://user:url-secret-tok@jinna.nnodes.com/")
	root := t.TempDir()
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestText := "[project]\nname = 'My App'\n" +
		"\n[mcp.jinna_remote]\ntype = 'http'\nurl = '${OPENPROJECT_BASE_URL}/mcp'\n" +
		"\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" +
		srv.URL + "'\nauth_env = 'GW_KEY'\n"
	if err := os.WriteFile(path, []byte(manifestText), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out, errOut, err := runManaged(t, root, nil)
	if err == nil {
		t.Fatalf("expected createServer refusal error")
	}
	combined := err.Error() + out + errOut
	if strings.Contains(combined, "url-secret-tok") {
		t.Fatalf("rejected MetaMCP response leaked trimmed URL secret: %s", combined)
	}
	if !strings.Contains(err.Error(), "[REDACTED]") {
		t.Fatalf("error = %q, want [REDACTED] placeholder", err.Error())
	}
}

func TestGatewayManagedRedactsEchoedCredentialsOnRejection(t *testing.T) {
	managedEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/auth/sign-in/email":
			http.SetCookie(w, &http.Cookie{Name: "better-auth.session_token", Value: "tok", Path: "/"})
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"user":{"email":"admin@example.test"}}`))
		case strings.HasSuffix(r.URL.Path, "frontend.mcpServers.list"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"result":{"data":{"success":true,"data":[]}}}`))
		case strings.HasSuffix(r.URL.Path, "frontend.mcpServers.create"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			headers, _ := body["headers"].(map[string]any)
			auth, _ := headers["Authorization"].(string)
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"message": "rejected invalid header: " + auth},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	mcp := `
[mcp.jinna_remote]
type = 'http'
url = '${OPENPROJECT_BASE_URL}/mcp'

[mcp.jinna_remote.headers]
Authorization = 'Bearer ${OPENPROJECT_API_TOKEN}'
`
	root := t.TempDir()
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestText := "[project]\nname = 'My App'\n" + mcp +
		"\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" +
		srv.URL + "'\nauth_env = 'GW_KEY'\n"
	if err := os.WriteFile(path, []byte(manifestText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(HarnessEnvPath(root), []byte(
		"OPENPROJECT_BASE_URL=https://jinna.nnodes.com\n"+
			"OPENPROJECT_API_TOKEN=echoed-super-secret-token\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, errOut, err := runManaged(t, root, nil)
	if err == nil {
		t.Fatalf("expected createServer refusal error")
	}
	combined := err.Error() + out + errOut
	if strings.Contains(combined, "echoed-super-secret-token") {
		t.Fatalf("rejected MetaMCP response leaked resolved token: %s", combined)
	}
	if !strings.Contains(err.Error(), "[REDACTED]") {
		t.Fatalf("error = %q, want [REDACTED] placeholder", err.Error())
	}

	t.Run("non-HTML-escaped JSON echoing quoted ampersand cookie on create and update", func(t *testing.T) {
		cookieVal := `sid="tok-1"&next=2`
		// Build standard JSON (like Node JSON.stringify) with \" escaped and & literal.
		rawJSONBody := `{"error":{"message":"bad cookie: sid=\"tok-1\"&next=2"}}`
		for _, mode := range []string{"create", "update"} {
			t.Run(mode, func(t *testing.T) {
				srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch {
					case r.URL.Path == "/api/auth/sign-in/email":
						http.SetCookie(w, &http.Cookie{Name: "better-auth.session_token", Value: "tok", Path: "/"})
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte(`{"user":{"email":"admin@example.test"}}`))
					case strings.HasSuffix(r.URL.Path, "frontend.mcpServers.list"):
						w.WriteHeader(http.StatusOK)
						if mode == "update" {
							_, _ = w.Write([]byte(`{"result":{"data":{"success":true,"data":[{"uuid":"u-1","name":"my-app-jinna_remote","description":"ai-specs mcp-gateway: scope=project project=my-app","type":"STREAMABLE_HTTP","url":"https://old.example/mcp","headers":{}}]}}}`))
						} else {
							_, _ = w.Write([]byte(`{"result":{"data":{"success":true,"data":[]}}}`))
						}
					case strings.HasSuffix(r.URL.Path, "frontend.mcpServers."+mode):
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(rawJSONBody))
					default:
						w.WriteHeader(http.StatusNotFound)
					}
				}))
				t.Cleanup(srv2.Close)

				rRoot := t.TempDir()
				p := filepath.Join(rRoot, "ai-specs", "ai-specs.toml")
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				m := "[project]\nname = 'My App'\n" +
					"\n[mcp.jinna_remote]\ntype = 'http'\nurl = 'https://jinna.nnodes.com/mcp'\n[mcp.jinna_remote.headers]\nCookie = '${COOKIE_SECRET}'\n" +
					"\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + srv2.URL + "'\nauth_env = 'GW_KEY'\n"
				if err := os.WriteFile(p, []byte(m), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("COOKIE_SECRET", cookieVal)
				_, out2, errOut2, err2 := runManaged(t, rRoot, nil)
				if err2 == nil {
					t.Fatalf("%s: expected refusal error", mode)
				}
				combined2 := err2.Error() + out2 + errOut2
				if strings.Contains(combined2, "tok-1") || strings.Contains(combined2, cookieVal) {
					t.Fatalf("%s leaked quoted ampersand cookie: %s", mode, combined2)
				}
				if !strings.Contains(err2.Error(), "[REDACTED]") {
					t.Fatalf("%s error = %q, want [REDACTED]", mode, err2.Error())
				}
			})
		}
	})
}

func TestGatewayManagedOmitsMissingEnvOptionalAndExpandsPresent(t *testing.T) {
	t.Run("missing optional omitted without warning", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		t.Setenv("OPENPROJECT_BASE_URL", "https://jinna.nnodes.com")
		t.Setenv("OPENPROJECT_API_TOKEN", "secret-tok")
		t.Setenv("OPENPROJECT_AUTH", "")

		mcp := `
[mcp.jinna]
command = 'npx'
args = ['mcp']
env_optional = ['OPENPROJECT_AUTH']

[mcp.jinna.env]
OPENPROJECT_BASE_URL = '$OPENPROJECT_BASE_URL'
OPENPROJECT_API_TOKEN = '$OPENPROJECT_API_TOKEN'
OPENPROJECT_AUTH = '$OPENPROJECT_AUTH'
`
		root := t.TempDir()
		writeManaged(t, root, fake, "", mcp)
		_, _, errOut := mustManaged(t, root, fake)

		srv := fake.server("my-app-jinna")
		if srv == nil {
			t.Fatalf("my-app-jinna not registered")
		}
		if _, leaked := srv["env_optional"]; leaked {
			t.Fatalf("env_optional leaked into MetaMCP server payload: %v", srv)
		}
		env, _ := srv["env"].(map[string]any)
		want := map[string]any{
			"OPENPROJECT_BASE_URL":  "https://jinna.nnodes.com",
			"OPENPROJECT_API_TOKEN": "secret-tok",
		}
		if !reflect.DeepEqual(env, want) {
			t.Fatalf("env = %v, want %v (OPENPROJECT_AUTH omitted)", env, want)
		}
		if strings.Contains(errOut, "OPENPROJECT_AUTH") {
			t.Fatalf("optional missing var must not warn, stderr = %q", errOut)
		}
	})

	t.Run("present optional expanded", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		t.Setenv("OPENPROJECT_BASE_URL", "https://jinna.nnodes.com")
		t.Setenv("OPENPROJECT_API_TOKEN", "secret-tok")
		t.Setenv("OPENPROJECT_AUTH", "bearer")

		mcp := `
[mcp.jinna]
command = 'npx'
args = ['mcp']
env_optional = ['OPENPROJECT_AUTH']

[mcp.jinna.env]
OPENPROJECT_BASE_URL = '$OPENPROJECT_BASE_URL'
OPENPROJECT_API_TOKEN = '$OPENPROJECT_API_TOKEN'
OPENPROJECT_AUTH = '$OPENPROJECT_AUTH'
`
		root := t.TempDir()
		writeManaged(t, root, fake, "", mcp)
		_, _, errOut := mustManaged(t, root, fake)

		env, _ := fake.server("my-app-jinna")["env"].(map[string]any)
		if env["OPENPROJECT_AUTH"] != "bearer" {
			t.Fatalf("env[OPENPROJECT_AUTH] = %v, want bearer", env["OPENPROJECT_AUTH"])
		}
		if strings.Contains(errOut, "OPENPROJECT_AUTH") {
			t.Fatalf("stderr unexpectedly warned: %q", errOut)
		}
	})

	t.Run("env_optional stripped from agent renders", func(t *testing.T) {
		root := t.TempDir()
		tomlPath := filepath.Join(root, "ai-specs", "ai-specs.toml")
		if err := os.MkdirAll(filepath.Dir(tomlPath), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := `[project]
name = 'My App'

[mcp.jinna]
command = 'jinna'
args = ['mcp']
env_optional = ['OPENPROJECT_AUTH']

[mcp.jinna.env]
OPENPROJECT_BASE_URL = '$OPENPROJECT_BASE_URL'
OPENPROJECT_AUTH = '$OPENPROJECT_AUTH'
`
		if err := os.WriteFile(tomlPath, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			agent, file, key string
		}{
			{"claude", ".mcp.json", "mcpServers"},
			{"opencode", "opencode.json", "mcp"},
			{"codex", "config.toml", "mcp_servers"},
		} {
			target := filepath.Join(root, tc.file)
			var out, errB bytes.Buffer
			if rc := RenderMCPFile(tomlPath, tc.agent, target, tc.key, RenderMCPOptions{}, &out, &errB); rc != 0 {
				t.Fatalf("%s render failed: rc=%d %s", tc.agent, rc, errB.String())
			}
			raw, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "env_optional") {
				t.Fatalf("%s output leaked raw env_optional:\n%s", tc.agent, string(raw))
			}
		}
	})
}
