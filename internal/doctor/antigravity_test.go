package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDoctorAntigravityPluginChecks(t *testing.T) {
	t.Run("valid plugin bundle passes with no errors or warnings", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		writeManifest(t, root, "[agents]\nenabled = [\"antigravity\"]\n[recipes.demo]\nenabled = true\n[mcp.stdio]\ncommand = \"npx\"\n")
		writeCatalogRecipe(t, home, "demo", catalogRecipe("demo", "\n[[provides.hooks]]\nid = \"h1\"\nevent = \"pre-tool-use\"\nscript = \"hooks/h1.sh\"\n"))

		pluginDir := filepath.Join(root, ".agents", "plugins", "ai-specs")
		writeFile(t, filepath.Join(pluginDir, "plugin.json"), "{\"name\": \"ai-specs\"}\n")
		writeFile(t, filepath.Join(pluginDir, "mcp_config.json"), "{\"mcpServers\": {\"stdio\": {\"command\": \"npx\"}}}\n")
		writeFile(t, filepath.Join(pluginDir, "hooks.json"), "{\"ai-specs-h1\": {\"PreToolUse\": []}}\n")

		d := New(root, home)
		cacheDir := d.resolvedSkillsDir()
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			t.Fatal(err)
		}
		symlinkTo(t, cacheDir, filepath.Join(pluginDir, "skills"))

		d.checkEnabledAgents()
		for _, c := range d.Checks {
			if c.Severity == ERROR || c.Severity == WARN {
				t.Errorf("unexpected check %+v", c)
			}
		}
	})

	t.Run("skips mcp requirement when only oauth or env-ref url servers exist", func(t *testing.T) {
		root, home := t.TempDir(), t.TempDir()
		writeManifest(t, root, `
[agents]
enabled = ["antigravity"]
[mcp.env-url]
type = "http"
url = "${BASE_URL}/mcp"
[mcp.oauth-srv]
type = "http"
url = "https://oauth.example.com/mcp"
[mcp.oauth-srv.oauth]
client_id = "$CID"
[mcp.sse-srv]
type = "sse"
url = "https://sse.example.com/events"
`)
		pluginDir := filepath.Join(root, ".agents", "plugins", "ai-specs")
		writeFile(t, filepath.Join(pluginDir, "plugin.json"), "{\"name\": \"ai-specs\"}\n")
		d := New(root, home)
		cacheDir := d.resolvedSkillsDir()
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			t.Fatal(err)
		}
		symlinkTo(t, cacheDir, filepath.Join(pluginDir, "skills"))

		d.checkEnabledAgents()
		for _, c := range d.Checks {
			if c.Severity == ERROR || c.Severity == WARN {
				t.Errorf("unexpected check %+v", c)
			}
		}
	})
}
