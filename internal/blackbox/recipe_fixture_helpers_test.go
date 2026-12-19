// Shared helpers for the recipe-level blackbox tests: narrow catalog-declaration
// readers and the isolated recipe fixture (moved out of the retired
// session-context recipe test).
package blackbox

import (
	"os"
	"regexp"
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
