package sync

// C1/C3 (ROB-10): the brief's Useful Commands section renders the commands that
// testcmd.Resolve reads from [project]; a subrepo command carries its scope label,
// an invalid declaration renders no command line, and no {config.test_command}
// placeholder reaches AGENTS.md.

import (
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/toml"
)

func renderUsefulCommands(t *testing.T, manifestSrc string) string {
	t.Helper()
	manifest, err := toml.Parse([]byte(manifestSrc))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return string(RenderAgentsMarkdown(manifest, map[string]any{"enabled": []any{}}))
}

func TestUsefulCommandsRendersRootAndSubrepoCommandsWithScopeLabel(t *testing.T) {
	got := renderUsefulCommands(t, "[project]\nname = 'x'\nsubrepos = [\"web\", \"api\"]\n"+
		"test_command = \"./tests/validate.sh\"\n\n[project.test_commands]\n\"web\" = \"npm test\"\n"+
		"\"api\" = [\"go test ./...\", \"golangci-lint run\"]\n\n[agents]\nenabled = ['claude']\n")
	for _, want := range []string{
		"- Full validation: `./tests/validate.sh`",
		"- Tests (web): `npm test`",
		"- Tests (api): `go test ./...`",
		"- Tests (api): `golangci-lint run`",
	} {
		if !strings.Contains(got, want+"\n") {
			t.Errorf("brief lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "{config.") {
		t.Errorf("a {config.*} placeholder reached AGENTS.md:\n%s", got)
	}
}

func TestUsefulCommandsRootWithoutValidateSHIsFocusedTests(t *testing.T) {
	got := renderUsefulCommands(t, "[project]\nname = 'x'\ntest_command = \"make test\"\n\n[agents]\nenabled = ['claude']\n")
	if !strings.Contains(got, "- Focused tests: `make test`\n") {
		t.Errorf("brief lacks the focused-tests line:\n%s", got)
	}
}

// TestUsefulCommandsInvalidDeclarationRendersNothing: a subrepo key that is not in
// [project].subrepos is an invalid declaration; the section keeps its heading and no
// test command line is rendered, instead of crashing the render.
func TestUsefulCommandsInvalidDeclarationRendersNothing(t *testing.T) {
	got := renderUsefulCommands(t, "[project]\nname = 'x'\nsubrepos = [\"web\"]\n\n"+
		"[project.test_commands]\n\"api\" = \"go test ./...\"\n\n[agents]\nenabled = ['claude']\n")
	if !strings.Contains(got, "## Useful Commands\n") {
		t.Fatalf("Useful Commands heading missing:\n%s", got)
	}
	for _, unwanted := range []string{"go test ./...", "- Tests (", "- Focused tests:", "- Full validation:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("invalid declaration leaked %q into the brief:\n%s", unwanted, got)
		}
	}
}
