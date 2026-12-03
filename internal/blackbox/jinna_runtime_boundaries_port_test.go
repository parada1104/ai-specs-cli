// Ported from tests/test_jinna_runtime_boundaries.py: the Jinna recipe docs keep
// the local/live runtime boundary and the no-fallback wording.
package blackbox

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var jinnaBoundaryPhrases = []string{
	"ai-specs sync",
	"ai-specs doctor",
	"do not contact openproject",
	"jinna health",
	"jinna whoami",
	"opt-in",
	"30-second mcp timeout",
	"not the remote openproject api sla",
	"slow",
	"unavailable",
	"automatic retries",
	"proxy",
	"endpoint switching",
	"write replay",
}

var jinnaBoundarySpace = regexp.MustCompile(`\s+`)

func jinnaBoundaryDocs() (readme, skill string) {
	dir := filepath.Join(repoRoot, "catalog", "recipes", "jinna-mcp-recipe")
	return filepath.Join(dir, "README.md"), filepath.Join(dir, "skills", "jinna-mcp-recipe", "SKILL.md")
}

// jinnaBoundaryNormalized matches case- and whitespace-insensitively so markdown
// wrapping cannot hide a regression.
func jinnaBoundaryNormalized(t *testing.T, path string) string {
	t.Helper()
	return jinnaBoundarySpace.ReplaceAllString(strings.ToLower(ReadFile(t, path)), " ")
}

func TestJinnaRuntimeBoundariesPortDocsKeepTheLocalLiveRuntimeBoundary(t *testing.T) {
	readme, skill := jinnaBoundaryDocs()
	for _, path := range []string{readme, skill} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			text := jinnaBoundaryNormalized(t, path)
			for _, phrase := range jinnaBoundaryPhrases {
				if !strings.Contains(text, phrase) {
					t.Errorf("%s must state the boundary: %q", filepath.Base(path), phrase)
				}
			}
		})
	}
}

func TestJinnaRuntimeBoundariesPortDocsPreserveTheNoFallbackWording(t *testing.T) {
	readme, skill := jinnaBoundaryDocs()
	for path, wording := range map[string]string{
		readme: "never proxies, automatically switches, or replays failed writes",
		skill:  "do not automatically proxy, switch, or replay writes",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if !strings.Contains(jinnaBoundaryNormalized(t, path), wording) {
				t.Errorf("%s must keep %q", filepath.Base(path), wording)
			}
		})
	}
}
