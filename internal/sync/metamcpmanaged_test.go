package sync

// Managed mode of the mcp-gateway recipe (odd/tasks/mcp-gateway-managed.md
// S1-S8): sync registers the project's [mcp.*] servers in a MetaMCP gateway,
// reconciles the project namespace and endpoint, and renders only the endpoint.

import (
	"bytes"
	"encoding/json"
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

// S4: whole-value ${VAR} references resolve to values (ai-specs.env first,
// then the process); an unresolved one stays literal with one warning.
func TestGatewayManagedResolvesEnvValues(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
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
