package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/sync"
)

// S6: the declared mcp-gateway credential variable is checked in ai-specs.env.
func TestGatewayRecipeAuthEnv(t *testing.T) {
	enabled := func(config string) string {
		return "[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\n" + config
	}
	cases := []struct {
		name     string
		manifest string
		env      string
		want     []Check
	}{
		{"missing", enabled("auth_env = 'GW_KEY'\n"), "", []Check{{WARN, "gateway-auth-env",
			"mcp-gateway auth_env GW_KEY is missing/empty in ai-specs.env",
			"add GW_KEY to ai-specs.env and run ai-specs configure-recipes"}}},
		{"empty", enabled("auth_env = 'GW_KEY'\n"), "GW_KEY=\n", []Check{{WARN, "gateway-auth-env",
			"mcp-gateway auth_env GW_KEY is missing/empty in ai-specs.env",
			"add GW_KEY to ai-specs.env and run ai-specs configure-recipes"}}},
		{"present", enabled("auth_env = 'GW_KEY'\n"), "GW_KEY=ck_x\n", []Check{{OK, "gateway-auth-env",
			"mcp-gateway auth_env GW_KEY is set in ai-specs.env", ""}}},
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
