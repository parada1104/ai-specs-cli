package sync

// mcp-gateway recipe (odd/tasks/mcp-gateway-recipe.md S1-S5, S7): one standard
// http [mcp.<server_name>] entry, derived from the recipe config and a provider
// table, handed to the existing MCP merge.

import (
	"bytes"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

const gatewayRecipeTOML = "../../catalog/recipes/mcp-gateway/recipe.toml"

func gatewayManifest(t *testing.T, body string) *toml.Table {
	t.Helper()
	m, err := toml.Parse([]byte("[project]\nname = 'gw'\n" + body))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

func gatewayEnabled(config string) string {
	return "\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\n" + config
}

// gatewayApply runs the recipe over the manifest's own servers, like
// BuildRecipeMCP's merged object.
func gatewayApply(t *testing.T, body string) (*mcpObj, string, error) {
	t.Helper()
	manifest := gatewayManifest(t, body)
	merged := mcpReadServers(manifest)
	var stderr bytes.Buffer
	err := applyGatewayRecipeMCP(merged, manifest, &stderr)
	return merged, stderr.String(), err
}

func gatewayEntry(t *testing.T, merged *mcpObj, name string) *mcpObj {
	t.Helper()
	entry, ok := merged.vals[name].(*mcpObj)
	if !ok {
		t.Fatalf("no %q entry in %v", name, merged.keys)
	}
	return entry
}

func TestGatewayRecipeIsInertWithoutTheRecipe(t *testing.T) {
	for name, body := range map[string]string{
		"absent":   "",
		"disabled": "\n[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nprovider = 'composio'\nauth_env = 'K'\n",
		"others":   "\n[recipes.tdd-flow]\nenabled = true\n\n[mcp.mine]\ncommand = 'x'\n",
	} {
		t.Run(name, func(t *testing.T) {
			manifest := gatewayManifest(t, body)
			merged := mcpReadServers(manifest)
			before, _ := mcpJSONDumpsIndent2(merged)
			var stderr bytes.Buffer
			if err := applyGatewayRecipeMCP(merged, manifest, &stderr); err != nil {
				t.Fatalf("error: %v", err)
			}
			after, _ := mcpJSONDumpsIndent2(merged)
			if before != after || stderr.Len() != 0 {
				t.Fatalf("not inert: before=%s after=%s stderr=%q", before, after, stderr.String())
			}
		})
	}
}

func TestGatewayRecipeConfigShape(t *testing.T) {
	recipe, err := schema.LoadRecipeToml(gatewayRecipeTOML)
	if err != nil {
		t.Fatalf("load recipe: %v", err)
	}
	fields := recipe.ConfigSchema.Fields
	want := []string{"admin_email_env", "admin_password_env", "auth_env", "image", "mode", "provider", "runtime", "server_name", "url"}
	got := make([]string, 0, len(fields))
	for name := range fields {
		got = append(got, name)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("config fields = %v, want %v", got, want)
	}
	mode := fields["mode"]
	if mode == nil || mode.Required || mode.Default != "endpoint" || !reflect.DeepEqual(mode.Enum, []string{"endpoint", "managed"}) {
		t.Fatalf("mode field = %+v, want optional with the endpoint/managed enum", mode)
	}
	for _, name := range []string{"admin_email_env", "admin_password_env"} {
		if f := fields[name]; f == nil || f.Required || f.Default == nil || f.Validation == nil {
			t.Fatalf("%s field = %+v, want optional with a default and a name regex", name, f)
		}
	}
	provider := fields["provider"]
	var ids []string
	for _, row := range gatewayProviders {
		ids = append(ids, row.id)
	}
	if provider == nil || !provider.Required || provider.Default != "executor" || !reflect.DeepEqual(provider.Enum, ids) {
		t.Fatalf("provider field = %+v, want required, default executor, enum %v", provider, ids)
	}
	if f := fields["server_name"]; f == nil || f.Required || f.Default != "gateway" || f.Validation == nil {
		t.Fatalf("server_name field = %+v", f)
	}
	for _, name := range []string{"url", "auth_env"} {
		if f := fields[name]; f == nil || f.Required || f.Default != nil {
			t.Fatalf("%s field = %+v, want optional with no default", name, f)
		}
	}
	if fields["auth_env"].Validation == nil || !strings.Contains(fields["auth_env"].HelpText, "ai-specs.env") {
		t.Fatalf("auth_env must validate a name and point at ai-specs.env: %+v", fields["auth_env"])
	}
	// S4: the administrator values live in the global credentials store; an
	// ai-specs.env or process value of the same name overrides it.
	for _, name := range []string{"admin_email_env", "admin_password_env"} {
		help := fields[name].HelpText
		if !strings.Contains(help, "ai-specs credentials") || strings.Contains(help, "lives in ai-specs.env") {
			t.Fatalf("%s help must point at the global credentials store: %q", name, help)
		}
	}
	rt := fields["runtime"]
	if rt == nil || rt.Required || rt.Default != nil || len(rt.Enum) != 0 || rt.Validation == nil {
		t.Fatalf("runtime field = %+v, want optional string with no default/enum and validation regex so wizard does not clash with endpoint mode", rt)
	}
	raw, err := os.ReadFile(gatewayRecipeTOML)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "[[provides.mcp]]") {
		t.Fatal("the entry is computed in Go, not declared through provides.mcp")
	}
}

func TestGatewayRecipeRendersOneHTTPEntry(t *testing.T) {
	merged, stderr, err := gatewayApply(t, gatewayEnabled("provider = 'executor-cloud'\nauth_env = 'EXECUTOR_TOKEN'\nserver_name = 'exec'\n"))
	if err != nil || stderr != "" {
		t.Fatalf("err=%v stderr=%q", err, stderr)
	}
	if !reflect.DeepEqual(merged.keys, []string{"exec"}) {
		t.Fatalf("servers = %v, want exactly [exec]", merged.keys)
	}
	got, _ := mcpJSONDumpsIndent2(gatewayEntry(t, merged, "exec"))
	want := "{\n  \"type\": \"http\",\n  \"url\": \"https://mcp.executor.sh/mcp\",\n  \"headers\": {\n    \"Authorization\": \"Bearer ${EXECUTOR_TOKEN}\"\n  }\n}"
	if got != want {
		t.Fatalf("entry = %s\nwant %s", got, want)
	}

	// Defaults: local Executor, default name, no auth declared -> no headers.
	merged, stderr, err = gatewayApply(t, "\n[recipes.mcp-gateway]\nenabled = true\n")
	if err != nil || stderr != "" {
		t.Fatalf("err=%v stderr=%q", err, stderr)
	}
	entry := gatewayEntry(t, merged, "gateway")
	if entry.vals["type"] != "http" || entry.vals["url"] != "http://127.0.0.1:4312/mcp" || entry.has("headers") {
		t.Fatalf("default entry = %v", entry.vals)
	}

	// The existing renderer takes it as-is: written to a target, then planned.
	desired := newMCPObj()
	desired.set("gateway", entry)
	doc, plan, err := mcpMergeIntoJSON(newMCPObj(), "mcpServers", desired, nil, nil, "claude")
	if err != nil || !reflect.DeepEqual(plan.managed, []string{"gateway"}) || !strings.Contains(doc, "http://127.0.0.1:4312/mcp") {
		t.Fatalf("merge: err=%v plan=%+v doc=%s", err, plan, doc)
	}
}

func TestGatewayProvidersTableDrivesTheHeader(t *testing.T) {
	cases := []struct{ provider, url, header, value string }{
		{"executor-cloud", "https://mcp.executor.sh/mcp", "Authorization", "Bearer ${K}"},
		{"composio", "https://connect.composio.dev/mcp", "x-consumer-api-key", "${K}"},
		{"executor", "http://127.0.0.1:4312/mcp", "Authorization", "Bearer ${K}"},
	}
	for _, c := range cases {
		merged, stderr, err := gatewayApply(t, gatewayEnabled("provider = '"+c.provider+"'\nauth_env = 'K'\n"))
		if err != nil || stderr != "" {
			t.Fatalf("%s: err=%v stderr=%q", c.provider, err, stderr)
		}
		entry := gatewayEntry(t, merged, "gateway")
		headers, _ := entry.vals["headers"].(*mcpObj)
		if entry.vals["url"] != c.url || headers == nil || !reflect.DeepEqual(headers.keys, []string{c.header}) || headers.vals[c.header] != c.value {
			t.Fatalf("%s: entry = %v", c.provider, entry.vals)
		}
	}

	// A config url wins over the row default; custom needs one.
	merged, _, err := gatewayApply(t, gatewayEnabled("provider = 'composio'\nurl = 'https://example.test/mcp'\n"))
	if err != nil || gatewayEntry(t, merged, "gateway").vals["url"] != "https://example.test/mcp" {
		t.Fatalf("url override: err=%v merged=%v", err, merged.keys)
	}
	if _, _, err := gatewayApply(t, gatewayEnabled("provider = 'custom'\n")); err == nil || err.Error() != "mcp-gateway: provider custom requires url" {
		t.Fatalf("custom without url: err=%v", err)
	}
	merged, _, err = gatewayApply(t, gatewayEnabled("provider = 'custom'\nurl = 'https://gw.test/mcp'\nauth_env = 'K'\n"))
	if err != nil || gatewayEntry(t, merged, "gateway").vals["url"] != "https://gw.test/mcp" {
		t.Fatalf("custom: err=%v", err)
	}

	// Unknown provider: error naming the valid ids.
	_, _, err = gatewayApply(t, gatewayEnabled("provider = 'nope'\n"))
	if err == nil {
		t.Fatal("unknown provider must fail")
	}
	for _, row := range gatewayProviders {
		if !strings.Contains(err.Error(), row.id) {
			t.Fatalf("error %q must name %q", err, row.id)
		}
	}

	// Auth-required provider without auth_env: warn naming the variable, no header.
	merged, stderr, err := gatewayApply(t, gatewayEnabled("provider = 'composio'\n"))
	if err != nil || !strings.Contains(stderr, "auth_env") || gatewayEntry(t, merged, "gateway").has("headers") {
		t.Fatalf("missing auth_env: err=%v stderr=%q", err, stderr)
	}
}

func TestGatewayRecipeYieldsToTheManifest(t *testing.T) {
	body := "\n[mcp.gateway]\ncommand = 'mine'\n" + gatewayEnabled("provider = 'composio'\nauth_env = 'K'\n")
	merged, stderr, err := gatewayApply(t, body)
	if err != nil {
		t.Fatal(err)
	}
	entry := gatewayEntry(t, merged, "gateway")
	if entry.vals["command"] != "mine" || entry.has("url") || entry.has("headers") {
		t.Fatalf("manifest entry was touched: %v", entry.vals)
	}
	if !strings.Contains(stderr, "gateway") || !strings.Contains(stderr, "manifest wins") {
		t.Fatalf("skip not reported: %q", stderr)
	}
}

func TestGatewayRecipeDisableRemovesOnlyItsEntry(t *testing.T) {
	existing, err := mcpParseJSONOrdered([]byte(`{"mcpServers": {"gateway": {"type": "http", "url": "http://127.0.0.1:4312/mcp"}, "other": {"command": "o"}, "mine": {"command": "m"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	// Recipe disabled: the desired set no longer carries the entry.
	merged, _, err := gatewayApply(t, "\n[recipes.mcp-gateway]\nenabled = false\n\n[mcp.other]\ncommand = 'o'\n")
	if err != nil {
		t.Fatal(err)
	}
	doc, plan, err := mcpMergeIntoJSON(existing.(*mcpObj), "mcpServers", merged, map[string]bool{"gateway": true, "other": true}, []string{"gateway", "other"}, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.removed, []string{"gateway"}) || !reflect.DeepEqual(plan.managed, []string{"other"}) {
		t.Fatalf("plan = %+v", plan)
	}
	if strings.Contains(doc, `"gateway"`) || !strings.Contains(doc, `"mine"`) || !strings.Contains(doc, `"other"`) {
		t.Fatalf("doc = %s", doc)
	}

	// A user-owned entry of the same name (never recorded) is not removed.
	existing, _ = mcpParseJSONOrdered([]byte(`{"mcpServers": {"gateway": {"command": "user"}}}`))
	doc, plan, err = mcpMergeIntoJSON(existing.(*mcpObj), "mcpServers", newMCPObj(), map[string]bool{}, nil, "claude")
	if err != nil || len(plan.removed) != 0 || !strings.Contains(doc, `"user"`) {
		t.Fatalf("user entry: err=%v plan=%+v doc=%s", err, plan, doc)
	}
}
