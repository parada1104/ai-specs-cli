package cli

// The `changes` family's surface: the shared in-process runner, the root help and
// the answer for a subcommand it does not have.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runChangesCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, t.TempDir(), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func changesWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The root help announces the changes family, and both parity goldens still
// match the Go help after the harness normalizations (tests/parity/parity.py
// N2 collapses the hub command-substitution region, N14 drops the worktree-gate
// line the frozen legacy goldens predate).
func TestChangesRootHelpMatchesTheParityGoldens(t *testing.T) {
	code, stdout, stderr := runChangesCLI(t, "help")
	if code != 0 || stderr != "" {
		t.Fatalf("help: exit = %d, stderr = %q; want 0/empty", code, stderr)
	}
	if !strings.Contains(stdout, "changes status") {
		t.Fatalf("root help %q does not announce the changes family", stdout)
	}
	snapshot := parityHelpSnapshot(stdout)
	for _, variant := range []string{"gate-present", "gate-absent"} {
		path := filepath.Join("..", "..", "tests", "parity", "goldens", variant, "surface-verbs.json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var doc struct {
			Steps []struct {
				Args   []string `json:"argv"`
				Stdout string   `json:"stdout"`
			} `json:"steps"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		if len(doc.Steps) == 0 || len(doc.Steps[0].Args) == 0 || doc.Steps[0].Args[0] != "help" {
			t.Fatalf("%s: first step is not the help verb", path)
		}
		if goldenHelpToday(doc.Steps[0].Stdout) != snapshot {
			t.Errorf("%s help golden no longer matches the binary output", path)
		}
	}
}

// parityHelpSnapshot is the Go side of the harness normalizations of the help leg:
// the verbs the frozen goldens predate are dropped, and the hub region collapsed.
func parityHelpSnapshot(stdout string) string {
	for _, newer := range []string{
		"  worktree-gate [gate args...]  Run the worktree gate (arguments passed through unchanged)\n",
		"  changes status --root <repo-root>  Report the phase of this branch and what comes next (read-only)\n",
		"  changes next --root <repo-root>  Print the one next step\n",
		"  changes target --root <repo-root>  Record the branch this worktree integrates into (--set overrides)\n",
		"  delivery record|show --root <repo-root> --branch <b>  Record or show a branch's delivery/PR record (ledger section)\n",
		"  deps [install [name...]] [--root <dir>] [--yes]  List the host tools recipes need; install them after a yes\n",
		"  setup [--agents <list>|none] [--list]  Install the global ai-specs skill in your coding agents\n",
	} {
		stdout = strings.ReplaceAll(stdout, newer, "")
	}
	const hubPrefix = "  hub [path] Interactive status + command menu (also bare "
	const helpAnchor = "\n  help Show this help"
	if start := strings.Index(stdout, hubPrefix); start >= 0 {
		if end := strings.Index(stdout[start:], helpAnchor); end >= 0 {
			stdout = stdout[:start] + hubPrefix + "<HELP_CMD_SUBST>" + stdout[start+end:]
		}
	}
	return stdout
}

// goldenHelpToday applies to the frozen golden what changed after it froze: the
// planning verbs that left with plan-build-flow and the two lines reworded then.
func goldenHelpToday(golden string) string {
	for old, now := range map[string]string{
		"  migrate --to odd|sdd [--apply] [--json]  Migrate planning artifacts between OpenSpec and ODD (dry run by default)\n": "",
		"  specs promote <slug> --root <planning-root>  Compose change delta specs into canonical specs\n":                      "",
		"  gates premerge <slug> --root <planning-root>  Check the pre-merge archive/artifact gates\n":                          "",
		"  changes archive [<change>] --root <planning-root>  Move a change folder into the dated archive\n":                    "",
		"Run the declared test commands and record the HEAD receipt the gates read":                                             "Run the declared test commands and record a receipt for HEAD",
		"Grade a write: infer the tier, refuse only a proven refutation (pre-tool-use hook)":                                    "Does nothing; kept for projects that have not synced since plan-build-flow was retired",
	} {
		golden = strings.ReplaceAll(golden, old, now)
	}
	return golden
}

// --- changes start --none is retired (change-ledger-v2 T10/S9) --------------

// changesCeremonyValue reads the legacy declaration key through git, so a test
// asserts the stored state and not only the printed result.
func changesCeremonyValue(t *testing.T, root, branch string) (string, bool) {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "config", "--get", "branch."+branch+".aiSpecsCeremony").Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// The retired declaration verb is an ordinary unknown subcommand: the family
// answers it like any other misspelt verb, with no message of its own, no
// argument grammar and no side effect.
func TestChangesStartIsAnUnknownSubcommand(t *testing.T) {
	root := t.TempDir()
	gitTest(t, root, "init", "-b", "feat/thing")

	code, stdout, stderr := runChangesCLI(t, "changes", "start", "--none", "--root", root)

	want := "ai-specs changes: unknown subcommand 'start'\nRun 'ai-specs changes --help' for usage.\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Fatalf("changes start = (%d, %q, %q), want (2, %q, %q)", code, stdout, stderr, "", want)
	}
	if value, found := changesCeremonyValue(t, root, "feat/thing"); found {
		t.Errorf("git config branch.feat/thing.aiSpecsCeremony = %q; want nothing written", value)
	}
}

// The retired verb keeps no route of its own: it resolves to the family
// remainder, the same arm that serves every unknown subcommand.
func TestChangesStartHasNoRoute(t *testing.T) {
	if got := Route([]string{"changes", "start"}).kind; got != routeChanges {
		t.Fatalf("route = %v, want routeChanges", got)
	}
}

// A verb that left with the plan-build-flow recipe says so once and exits 2, so
// instructions that still name it do not read like a typo.
func TestRetiredPlanningVerbsSayTheyAreGone(t *testing.T) {
	_, help, _ := runChangesCLI(t, "help")
	_, family, _ := runChangesCLI(t, "changes", "--help")
	for _, tc := range []struct {
		verb string
		args []string
	}{
		{"migrate", []string{"migrate", "--to", "odd", "--apply"}},
		{"specs", []string{"specs"}},
		{"specs", []string{"specs", "promote", "thing", "--root", "."}},
		{"gates", []string{"gates"}},
		{"gates", []string{"gates", "premerge", "--root", "."}},
		{"changes archive", []string{"changes", "archive", "thing"}},
		{"changes finish", []string{"changes", "finish", "--root", "."}},
		{"changes workstream", []string{"changes", "workstream", "--reason", "x"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			code, stdout, stderr := runChangesCLI(t, tc.args...)
			want := "ai-specs " + tc.verb + ": retired with the plan-build-flow recipe; nothing replaces it. " +
				"Run 'ai-specs sync' to refresh the project's instructions.\n"
			if code != 2 || stdout != "" || stderr != want {
				t.Fatalf("%v = (%d, %q, %q), want (2, \"\", %q)", tc.args, code, stdout, stderr, want)
			}
			if strings.Contains(help, "  "+tc.verb+" ") || strings.Contains(family, "  "+strings.TrimPrefix(tc.verb, "changes ")+" ") {
				t.Errorf("help still advertises %q", tc.verb)
			}
		})
	}
}
