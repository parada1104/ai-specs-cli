package sync

// auth_env of the managed mcp-gateway: it defaults to METAMCP_ENDPOINT_KEY, and
// sync copies the key of an already bootstrapped gateway into ai-specs.env.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
)

const fakeEndpointKey = "sk_mt_test-placeholder-endpoint"

// defaultAuthProject is a managed project with no auth_env of its own.
func defaultAuthProject(t *testing.T, fake *fakeMetaMCP, config string) string {
	t.Helper()
	managedEnv(t)
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	t.Setenv("METAMCP_ENDPOINT_KEY", "")
	root := t.TempDir()
	path := filepath.Join(root, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nurl = '" +
		fake.srv.URL + "'\n" + config
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func seedEndpointKey(fake *fakeMetaMCP) {
	fake.apiKeys = []map[string]any{{"uuid": "k1", "name": "ai-specs-endpoint", "key": fakeEndpointKey}}
}

func TestGatewayManagedAuthEnvDefaults(t *testing.T) {
	for name, config := range map[string]string{"absent": "", "empty": "auth_env = ''\n"} {
		t.Run(name, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			seedEndpointKey(fake)
			root := defaultAuthProject(t, fake, config)
			merged, _, errOut := mustManaged(t, root, fake)
			doc, err := mcpJSONDumpsIndent2(merged)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(doc, `"x-api-key": "${METAMCP_ENDPOINT_KEY}"`) || strings.Contains(doc+errOut, fakeEndpointKey) {
				t.Fatalf("entry = %s\nstderr = %s", doc, errOut)
			}
		})
	}
}

// A second project on a running gateway gets the existing key at sync.
func TestGatewayManagedStoresTheExistingEndpointKey(t *testing.T) {
	fake := newFakeMetaMCP(t)
	seedEndpointKey(fake)
	root := defaultAuthProject(t, fake, "")
	_, out, errOut := mustManaged(t, root, fake)

	if got := LoadHarnessEnv(root)["METAMCP_ENDPOINT_KEY"]; got != fakeEndpointKey {
		t.Fatalf("METAMCP_ENDPOINT_KEY in ai-specs.env = %q\nstdout = %s\nstderr = %s", got, out, errOut)
	}
	if !strings.Contains(out, "METAMCP_ENDPOINT_KEY") || !strings.Contains(out, HarnessEnvPath(root)) {
		t.Fatalf("stdout does not name the variable and the file: %q", out)
	}
	if strings.Contains(out+errOut, fakeEndpointKey) {
		t.Fatalf("the key was printed:\n%s%s", out, errOut)
	}
	if fake.count("frontend.apiKeys.create") != 0 {
		t.Fatal("sync created a key")
	}
}

// sync adds its line and leaves the rest of the user's file alone.
func TestGatewayManagedKeepsTheRestOfTheEnvFile(t *testing.T) {
	fake := newFakeMetaMCP(t)
	seedEndpointKey(fake)
	root := defaultAuthProject(t, fake, "")
	before := "# my notes\nexport OTHER=\"a b\"\nMETAMCP_ENDPOINT_KEY=\nLAST=1"
	if err := os.WriteFile(HarnessEnvPath(root), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	mustManaged(t, root, fake)

	raw, _ := os.ReadFile(HarnessEnvPath(root))
	if !strings.HasPrefix(string(raw), before+"\n") {
		t.Fatalf("ai-specs.env = %q", raw)
	}
	if got := LoadHarnessEnv(root)["METAMCP_ENDPOINT_KEY"]; got != fakeEndpointKey {
		t.Fatalf("METAMCP_ENDPOINT_KEY = %q", got)
	}
}

func TestGatewayManagedKeepsAnEndpointKeyAlreadySet(t *testing.T) {
	for _, source := range []string{"process", "ai-specs.env", "credentials"} {
		t.Run(source, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			seedEndpointKey(fake)
			root := defaultAuthProject(t, fake, "")
			envFile := ""
			switch source {
			case "process":
				t.Setenv("METAMCP_ENDPOINT_KEY", "mine")
			case "ai-specs.env":
				envFile = "METAMCP_ENDPOINT_KEY=mine\n"
				if err := os.WriteFile(HarnessEnvPath(root), []byte(envFile), 0o600); err != nil {
					t.Fatal(err)
				}
			case "credentials":
				if err := (credentials.Store{Dir: credentials.DefaultDir()}).Set("METAMCP_ENDPOINT_KEY", "mine"); err != nil {
					t.Fatal(err)
				}
			}
			mustManaged(t, root, fake)

			raw, _ := os.ReadFile(HarnessEnvPath(root))
			if string(raw) != envFile || fake.count("frontend.apiKeys.list") != 0 {
				t.Fatalf("ai-specs.env = %q, apiKeys.list calls = %d", raw, fake.count("frontend.apiKeys.list"))
			}
		})
	}
}

// Without a key to copy, sync warns and carries on.
func TestGatewayManagedWarnsWithoutAnEndpointKey(t *testing.T) {
	fake := newFakeMetaMCP(t)
	fake.apiKeys = []map[string]any{{"uuid": "k1", "name": "someone-else", "key": fakeEndpointKey}}
	root := defaultAuthProject(t, fake, "")
	_, out, errOut := mustManaged(t, root, fake)

	if !strings.Contains(errOut, "ai-specs credentials set METAMCP_ENDPOINT_KEY") || !strings.Contains(errOut, "MetaMCP UI") {
		t.Fatalf("stderr = %q, want how to set the variable", errOut)
	}
	if strings.Contains(out+errOut, fakeEndpointKey) {
		t.Fatalf("another key was printed:\n%s%s", out, errOut)
	}
	if _, err := os.Stat(HarnessEnvPath(root)); !os.IsNotExist(err) {
		t.Fatalf("ai-specs.env was written: %v", err)
	}
	if fake.count("frontend.apiKeys.create") != 0 {
		t.Fatal("sync created a key")
	}
}
