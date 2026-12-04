package blackbox

import "testing"

// TestDocPortRecipeOnlyMcp pins that MCP servers contributed by an enabled
// recipe count for the MCP readiness check and the per-agent MCP config check.
func TestDocPortRecipeOnlyMcp(t *testing.T) {
	t.Run("recipe-only project is not reported as having no MCP", func(t *testing.T) {
		f := docPortNew(t, "claude")
		PopulateCatalog(t, f.home, "demo-recipe", docPortMcpRecipe+"[[provides.mcp]]\nid = \"demo\"\ncommand = \"npx\"\n")
		f.appendManifest("\n[recipes.demo-recipe]\nenabled = true\n")
		res := f.doctor()
		if rows := docPortNamed(res.Stdout, "mcp"); len(rows) != 0 {
			t.Errorf("recipe MCP must suppress the mcp WARN: %+v\n%s", rows, res.Stdout)
		}
		docPortWantRow(t, res.Stdout, "ERROR", "mcp-claude", ".mcp.json missing")
	})

	t.Run("no manifest and no recipe MCP still warns", func(t *testing.T) {
		f := docPortNew(t, "claude")
		res := f.doctor()
		docPortWantRow(t, res.Stdout, "WARN", "mcp", "no [mcp.*] entries declared")
		if rows := docPortNamed(res.Stdout, "mcp-claude"); len(rows) != 0 {
			t.Errorf("no MCP means no per-agent check: %+v", rows)
		}
	})
}
