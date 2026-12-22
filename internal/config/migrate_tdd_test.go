package config

// C2 (ROB-10): MigrateTDDFlowTestCommand moves [recipes.tdd-flow.config].test_command
// to [project].test_command. Each rule is pinned on the manifest bytes: a migrated,
// dropped, refused or untouched manifest is compared byte-for-byte.

import (
	"strings"
	"testing"
)

func TestMigrateTDDFlowTestCommandMovesTheValueToProject(t *testing.T) {
	body := "[project]\nname = 'x'\n\n[recipes.tdd-flow]\nenabled = true\n\n" +
		"[recipes.tdd-flow.config]\ntest_command = \"./tests/validate.sh\"\n"
	path := writeVCSManifest(t, body)
	action, err := MigrateTDDFlowTestCommand(path)
	if err != nil || action != "migrated" {
		t.Fatalf("MigrateTDDFlowTestCommand = (%q, %v), want migrated", action, err)
	}
	want := "[project]\nname = 'x'\ntest_command = \"./tests/validate.sh\"\n\n" +
		"[recipes.tdd-flow]\nenabled = true\n\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

func TestMigrateTDDFlowTestCommandMatchesQuotedHeaders(t *testing.T) {
	path := writeVCSManifest(t, "[project]\nname = 'x'\n\n[recipes.\"tdd-flow\"]\nenabled = true\n\n"+
		"[recipes.\"tdd-flow\".config]\ntest_command = \"make test\"\n")
	action, err := MigrateTDDFlowTestCommand(path)
	if err != nil || action != "migrated" {
		t.Fatalf("MigrateTDDFlowTestCommand = (%q, %v), want migrated", action, err)
	}
	want := "[project]\nname = 'x'\ntest_command = \"make test\"\n\n[recipes.\"tdd-flow\"]\nenabled = true\n\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

func TestMigrateTDDFlowTestCommandCreatesTheProjectTable(t *testing.T) {
	path := writeVCSManifest(t, "[recipes.tdd-flow]\nenabled = true\n\n"+
		"[recipes.tdd-flow.config]\ntest_command = \"make test\"\n")
	action, err := MigrateTDDFlowTestCommand(path)
	if err != nil || action != "migrated" {
		t.Fatalf("MigrateTDDFlowTestCommand = (%q, %v), want migrated", action, err)
	}
	want := "[recipes.tdd-flow]\nenabled = true\n\n[project]\ntest_command = \"make test\"\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

// TestMigrateTDDFlowTestCommandDropsAnEqualRecipeValue: the same value on both sides
// only loses the recipe key; [project] is left as it was.
func TestMigrateTDDFlowTestCommandDropsAnEqualRecipeValue(t *testing.T) {
	path := writeVCSManifest(t, "[project]\ntest_command = \"./tests/validate.sh\"\n\n"+
		"[recipes.tdd-flow]\nenabled = true\n\n[recipes.tdd-flow.config]\ntest_command = './tests/validate.sh'\n")
	action, err := MigrateTDDFlowTestCommand(path)
	if err != nil || action != "dropped" {
		t.Fatalf("MigrateTDDFlowTestCommand = (%q, %v), want dropped", action, err)
	}
	want := "[project]\ntest_command = \"./tests/validate.sh\"\n\n[recipes.tdd-flow]\nenabled = true\n\n"
	if got := readVCSManifest(t, path); got != want {
		t.Fatalf("ai-specs.toml:\n%s\nwant:\n%s", got, want)
	}
}

// TestMigrateTDDFlowTestCommandRefusesADifferentProjectValue: two different values
// are refused with the exact message, and the manifest keeps its bytes.
func TestMigrateTDDFlowTestCommandRefusesADifferentProjectValue(t *testing.T) {
	body := "[project]\ntest_command = \"make test\"\n\n[recipes.tdd-flow]\nenabled = true\n\n" +
		"[recipes.tdd-flow.config]\ntest_command = \"./tests/validate.sh\"\n"
	path := writeVCSManifest(t, body)
	action, err := MigrateTDDFlowTestCommand(path)
	want := "[project].test_command already set to a different value"
	if err == nil || err.Error() != want || action != "" {
		t.Fatalf("MigrateTDDFlowTestCommand = (%q, %v), want refusal %q", action, err, want)
	}
	if got := readVCSManifest(t, path); got != body {
		t.Fatalf("refused migration changed ai-specs.toml:\n%s", got)
	}
}

// TestMigrateTDDFlowTestCommandNoOpWhenAbsent: without the recipe value nothing is
// rewritten, whether or not [project] or the recipe section exists.
func TestMigrateTDDFlowTestCommandNoOpWhenAbsent(t *testing.T) {
	for _, body := range []string{
		"",
		"[project]\nname = 'x'\n",
		"[recipes.tdd-flow]\nenabled = true\n",
	} {
		path := writeVCSManifest(t, body)
		action, err := MigrateTDDFlowTestCommand(path)
		if err != nil || action != "" {
			t.Fatalf("%q: MigrateTDDFlowTestCommand = (%q, %v), want no-op", body, action, err)
		}
		if got := readVCSManifest(t, path); got != body {
			t.Fatalf("%q: no-op changed ai-specs.toml to:\n%s", body, got)
		}
		if strings.Contains(body, "test_command") {
			t.Fatal("fixture must not carry test_command")
		}
	}
}
