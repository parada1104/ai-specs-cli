package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `recipe add mcp-gateway` with no input names the endpoint key variable.
func TestRecipeAddGatewayWritesTheDefaultAuthEnv(t *testing.T) {
	project := t.TempDir()
	manifest := filepath.Join(project, "ai-specs", "ai-specs.toml")
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("[project]\nname = 'x'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runRecipeAdd([]string{"recipe", "add", "mcp-gateway", project}, "../..",
		strings.NewReader(""), &stdout, &stderr, "", false)
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || !strings.Contains(string(raw), "\nauth_env = \"METAMCP_ENDPOINT_KEY\"\n") {
		t.Fatalf("code = %d, stderr = %s\nmanifest:\n%s", code, stderr.String(), raw)
	}
}
