// Ported from tests/test_session_context_recipe.py: the session-context recipe
// observed through recipe add, sync and the catalog declaration.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The Go module carries no TOML dependency and this package may not import
// internal parsers, so catalog declarations are read with these narrow helpers.

// tomlSection returns the body of the table whose header line is header.
func tomlSection(t *testing.T, text, header string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "\n"+header+"\n")
	if !ok && strings.HasPrefix(text, header+"\n") {
		rest, ok = strings.TrimPrefix(text, header+"\n"), true
	}
	if !ok {
		t.Fatalf("table %s not declared", header)
	}
	if i := strings.Index(rest, "\n["); i >= 0 {
		rest = rest[:i+1]
	}
	return rest
}

var capabilityID = regexp.MustCompile(`(?m)^\[\[capabilities\]\]\nid = "([^"]+)"`)

// capabilityIDs lists the id of every [[capabilities]] entry, in order.
func capabilityIDs(text string) []string {
	var ids []string
	for _, m := range capabilityID.FindAllStringSubmatch(text, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

var (
	providesSkills   = regexp.MustCompile(`(?s)(?m)^skills = \[(.*?)\]`)
	providesCommands = regexp.MustCompile(`(?s)(?m)^commands = \[(.*?)\]`)
	providedEntry    = regexp.MustCompile(`\{\s*id = "([^"]+)",\s*(?:source|path) = "([^"]+)"\s*\}`)
)

// providedPairs reads the (id, source-or-path) pairs of a [provides] array.
func providedPairs(t *testing.T, text string, array *regexp.Regexp) [][2]string {
	t.Helper()
	m := array.FindStringSubmatch(tomlSection(t, text, "[provides]"))
	if m == nil {
		t.Fatalf("provides array %s not declared", array)
	}
	var pairs [][2]string
	for _, e := range providedEntry.FindAllStringSubmatch(m[1], -1) {
		pairs = append(pairs, [2]string{e[1], e[2]})
	}
	return pairs
}

// recipeFixture is an isolated install root plus a minimal claude project.
type recipeFixture struct {
	home, project string
}

func newRecipeFixture(t *testing.T) recipeFixture {
	t.Helper()
	return recipeFixture{
		home:    isolatedHomeIn(t, TempDir(t), true),
		project: TempProject(t, "fixture", "claude"),
	}
}

func (f recipeFixture) recipeAdd(t *testing.T, id string) Result {
	t.Helper()
	result := RunWith(t, f.project, Options{Home: f.home}, "recipe", "add", id)
	if result.Code != 0 {
		t.Fatalf("recipe add %s failed: %s", id, result.Output())
	}
	return result
}

func (f recipeFixture) sync(t *testing.T) Result {
	t.Helper()
	return RunWith(t, f.project, Options{Home: f.home}, "sync")
}

func (f recipeFixture) cache(t *testing.T) string {
	t.Helper()
	return CacheProjectDir(t, f.project, f.home)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestSessionContextRecipeValidatesAndDeclaresCapabilities(t *testing.T) {
	f := newRecipeFixture(t)
	result := f.recipeAdd(t, "session-context")
	if want := "Recipe 'session-context' added to the manifest."; !strings.Contains(result.Stdout, want) {
		t.Errorf("session-context must pass schema validation and add by its exact id; stdout missing %q:\n%s", want, result.Stdout)
	}

	raw := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "session-context", "recipe.toml"))
	if !regexp.MustCompile(`(?m)^id = "session-context"$`).MatchString(tomlSection(t, raw, "[recipe]")) {
		t.Errorf("recipe.id is not session-context")
	}
	caps := capabilityIDs(raw)
	slices.Sort(caps)
	if want := []string{"conflict-policy", "session-bootstrap"}; !slices.Equal(caps, want) {
		t.Errorf("capability ids = %v, want %v", caps, want)
	}
	skills := providedPairs(t, raw, providesSkills)
	ids := make([]string, 0, len(skills))
	for _, skill := range skills {
		ids = append(ids, skill[0])
		if skill[1] != "bundled" {
			t.Errorf("skill %s source = %q, want bundled", skill[0], skill[1])
		}
	}
	slices.Sort(ids)
	if want := []string{"context-precedence", "session-bootstrap"}; !slices.Equal(ids, want) {
		t.Errorf("skill ids = %v, want %v", ids, want)
	}
}

func TestSessionContextBootstrapSkillIsToolAgnostic(t *testing.T) {
	text := ReadFile(t, filepath.Join(repoRoot, "catalog", "recipes", "session-context", "skills", "session-bootstrap", "SKILL.md"))
	for _, vendor := range []string{"Engram", "Trello", "Obsidian"} {
		if strings.Contains(text, vendor) {
			t.Errorf("session-bootstrap still names %s", vendor)
		}
	}
	for _, capability := range []string{"memory", "tracker", "canonical-store"} {
		if !strings.Contains(text, capability) {
			t.Errorf("session-bootstrap does not mention %q", capability)
		}
	}
}

func TestSessionContextMaterializeProducesBundledSkillsAndDoc(t *testing.T) {
	f := newRecipeFixture(t)
	f.recipeAdd(t, "session-context")
	result := f.sync(t)
	if result.Code != 0 {
		t.Fatalf("sync exit %d: %s", result.Code, result.Output())
	}

	base := filepath.Join(f.cache(t), ".recipe", "session-context", "skills")
	for _, id := range []string{"session-bootstrap", "context-precedence"} {
		if md := filepath.Join(base, id, "SKILL.md"); !isFile(md) {
			t.Errorf("missing bundled skill %s", md)
		}
	}
	if vault := filepath.Join(base, "vault-context"); exists(vault) {
		t.Errorf("vault-context should no longer be bundled in session-context: %s", vault)
	}
	if doc := filepath.Join(f.project, "ai-specs", "recipes", "session-context", "README.md"); exists(doc) {
		t.Errorf("README must not be materialized at %s", doc)
	}
}
