package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/sync"
)

// S6: the declared mcp-gateway credential variable is checked in ai-specs.env.
func TestGatewayRecipeAuthEnv(t *testing.T) {
	enabled := func(config string) string {
		return "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\n" + config
	}
	missing := func(name string) []Check {
		return []Check{{WARN, "gateway-auth-env",
			"mcp-gateway auth_env " + name + " has no value in the environment, ai-specs.env or ai-specs credentials",
			"run ai-specs sync to copy the endpoint API key from the gateway (ai-specs gateway up first if it is not running)"}}
	}
	present := func(name string) []Check {
		return []Check{{OK, "gateway-auth-env", "mcp-gateway auth_env " + name + " has a value", ""}}
	}
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	if err := (credentials.Store{Dir: credentials.DefaultDir()}).Set("GW_STORED", "ck_x"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GW_PROCESS", "ck_x")
	t.Setenv("GW_KEY", "")
	t.Setenv("METAMCP_ENDPOINT_KEY", "")
	cases := []struct {
		name     string
		manifest string
		env      string
		want     []Check
	}{
		{"missing", enabled("auth_env = 'GW_KEY'\n"), "", missing("GW_KEY")},
		{"empty", enabled("auth_env = 'GW_KEY'\n"), "GW_KEY=\n", missing("GW_KEY")},
		{"present", enabled("auth_env = 'GW_KEY'\n"), "GW_KEY=ck_x\n", present("GW_KEY")},
		{"default name, missing", enabled(""), "", missing("METAMCP_ENDPOINT_KEY")},
		{"empty name, present", enabled("auth_env = ''\n"), "METAMCP_ENDPOINT_KEY=ck_x\n", present("METAMCP_ENDPOINT_KEY")},
		{"process environment", enabled("auth_env = 'GW_PROCESS'\n"), "", present("GW_PROCESS")},
		{"credentials store", enabled("auth_env = 'GW_STORED'\n"), "", present("GW_STORED")},
		{"authless", enabled("provider = 'executor'\n"), "", nil},
		{"disabled", "[recipes.mcp-gateway]\nenabled = false\n\n[recipes.mcp-gateway.config]\nauth_env = 'GW_KEY'\n", "", nil},
		{"absent", "[project]\nname = 'x'\n", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeManifest(t, root, tc.manifest)
			if tc.env != "" {
				path := sync.HarnessEnvPath(root)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.env), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			d := New(root, t.TempDir())
			d.checkGatewayAuthEnv()
			assertChecks(t, d, tc.want)
		})
	}
}
