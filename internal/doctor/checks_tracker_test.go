package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"ai-specs.dev/ai-specs/internal/project"
	"ai-specs.dev/worktree-gate/shared"
)

func writeTrackingDeclaration(t *testing.T, root string) {
	t.Helper()
	writeManifest(t, root, "[tracking]\ntracker = \"trello\"\n")
}

// writeExecutableFile writes an executable test script.
func writeExecutableFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestTrackerRecipeIDFallback(t *testing.T) {
	if got := trackerRecipeID(t.TempDir()); got != legacyTrackerRecipeID {
		t.Fatalf("non-git root recipe id = %q, want %q", got, legacyTrackerRecipeID)
	}
}

func TestTrackerLedgerNotInPlay(t *testing.T) {
	d := New(t.TempDir(), t.TempDir())
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{})
}

func TestTrackerLedgerMissingInstalledCLI(t *testing.T) {
	root := t.TempDir()
	writeTrackingDeclaration(t, root)

	d := New(root, t.TempDir())
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{ERROR, "tracker-ledger",
			"ai-specs CLI is missing or not executable; the tracker ledger is failing open",
			"reinstall ai-specs via install.sh"},
	})
}

func TestTrackerLedgerWarnFromBinary(t *testing.T) {
	root := t.TempDir()
	writeTrackingDeclaration(t, root)
	home := t.TempDir()
	gate := filepath.Join(home, "dist", "ai-specs")
	if err := os.MkdirAll(filepath.Dir(gate), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutableFile(t, gate, "#!/bin/sh\n"+
		"[ \"$1\" = worktree-gate ] && [ \"$2\" = --ledger ] || exit 2\n"+
		"printf '%s' '{\"reason\":\"witness-missing\",\"doctor\":{\"severity\":\"WARN\",\"message\":\"witness missing; run ai-specs sync\"}}'\n")

	d := New(root, home)
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{WARN, "tracker-ledger", "witness missing; run ai-specs sync", "ai-specs sync"},
	})
}

// The verdict's own guidance wins: the generic "run ai-specs sync" repairs no ledger file.
func TestTrackerLedgerPrintsTheGuidanceOfTheVerdict(t *testing.T) {
	root := t.TempDir()
	writeTrackingDeclaration(t, root)
	home := t.TempDir()
	gate := filepath.Join(home, "dist", "ai-specs")
	if err := os.MkdirAll(filepath.Dir(gate), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutableFile(t, gate, "#!/bin/sh\n[ \"$1\" = worktree-gate ] || exit 2\n"+
		"printf '%s' '{\"reason\":\"store-corrupt\",\"doctor\":{\"severity\":\"ERROR\",\"message\":\"cannot read /x/state.json\",\"guidance\":\"restore /x/state.json\"}}'\n")

	d := New(root, home)
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{{ERROR, "tracker-ledger", "cannot read /x/state.json", "restore /x/state.json"}})
}

func TestTrackerLedgerUnreadableVerdict(t *testing.T) {
	root := t.TempDir()
	writeTrackingDeclaration(t, root)
	home := t.TempDir()
	gate := filepath.Join(home, "dist", "ai-specs")
	if err := os.MkdirAll(filepath.Dir(gate), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutableFile(t, gate, "#!/bin/sh\nprintf '%s' 'not json'\n")

	d := New(root, home)
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{ERROR, "tracker-ledger",
			"tracker ledger verdict was not machine-readable; failing open",
			"run ai-specs upgrade"},
	})
}

func TestTrackerLedgerGuidance(t *testing.T) {
	cases := []struct {
		reason   string
		severity Severity
		want     string
	}{
		{"witness-missing", WARN, "ai-specs sync"},
		{"ambiguous", INFO, `add [[bindings]] capability="tracker"`},
		{"declared-not-bound", WARN, "enable the provider recipe or remove the tracking declaration"},
		{"conflict", WARN, "adjudicate at the next checkpoint"},
		{"unbound", INFO, "enable one tracker recipe or ignore"},
		{"something-else", WARN, ""},
		{"witness-missing", ERROR, "run ai-specs sync"},
	}
	for _, tc := range cases {
		if got := trackerLedgerGuidance(tc.reason, tc.severity); got != tc.want {
			t.Errorf("trackerLedgerGuidance(%q, %v) = %q, want %q", tc.reason, tc.severity, got, tc.want)
		}
	}
}

func TestLedgerSeverity(t *testing.T) {
	cases := []struct {
		value any
		want  Severity
	}{
		{nil, OK},
		{"", OK},
		{"WARN", WARN},
		{"INFO", INFO},
		{"ERROR", ERROR},
		{"bogus", ERROR},
	}
	for _, tc := range cases {
		if got := ledgerSeverity(tc.value); got != tc.want {
			t.Errorf("ledgerSeverity(%v) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestTrackerLedgerUsesInstalledCLI(t *testing.T) {
	home := t.TempDir()
	want := filepath.Join(home, "dist", "ai-specs")
	if got := installedCLIPath(home); got != want {
		t.Fatalf("installedCLIPath = %q, want %q", got, want)
	}
	if got := (&Doctor{Home: home}).trackerLedgerCLI(); got != "" {
		t.Fatalf("missing installed CLI = %q, want empty", got)
	}
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutableFile(t, want, "#!/bin/sh\nexit 0\n")
	if got := (&Doctor{Home: home}).trackerLedgerCLI(); got != want {
		t.Fatalf("installed CLI = %q, want %q", got, want)
	}
}

// The tracker is declared only in the manifest's [tracking] table, and the two readers
// agree. openspec/config.yaml belonged to the retired planning flow.
func TestTrackerDeclarationHasOneSource(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
		yaml     bool
		want     bool
	}{
		{"the manifest table", "[tracking]\ntracker = \"trello\"\n", false, true},
		{"no declaration", "[project]\nname = \"demo\"\n", false, false},
		{"openspec/config.yaml alone", "[project]\nname = \"demo\"\n", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeManifest(t, root, tc.manifest)
			if tc.yaml {
				writeFile(t, filepath.Join(root, "openspec", "config.yaml"), "tracking:\n  provider: trello\n")
			}
			if got := project.TrackingDeclared(root); got != tc.want {
				t.Fatalf("project.TrackingDeclared = %v, want %v", got, tc.want)
			}
			if got := shared.TrackingDeclared(root); got != tc.want {
				t.Fatalf("shared.TrackingDeclared = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTrackerLedgerCoverageHealthChecks(t *testing.T) {
	root := t.TempDir()
	writeTrackingDeclaration(t, root)
	home := t.TempDir()
	gate := filepath.Join(home, "dist", "ai-specs")
	if err := os.MkdirAll(filepath.Dir(gate), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutableFile(t, gate, "#!/bin/sh\n"+
		"if [ \"$1\" = worktree-gate ]; then\n"+
		"  printf '%s' '{\"reason\":\"ok\",\"doctor\":{\"severity\":\"OK\",\"message\":\"tracker-ledger ok\"}}'\n"+
		"  exit 0\n"+
		"fi\n"+
		"if [ \"$1\" = changes ] && [ \"$2\" = tracker ]; then\n"+
		"  printf '%s' '{\"units\":[],\"stale\":[{\"branch\":\"feat/gone\",\"state\":\"stale\"}],\"ceiling\":true,\"empty_state\":[\"feat/open\"],\"missing_provider\":[\"feat/open\"],\"delivery_count\":0,\"counts\":{}}'\n"+
		"  exit 0\n"+
		"fi\n"+
		"exit 2\n")

	d := New(root, home)
	d.checkTrackerLedger()
	assertChecks(t, d, []Check{
		{OK, "tracker-ledger", "tracker-ledger ok", ""},
		{WARN, "tracker-ledger", "tracker ledger exceeds advisory ceiling (MaxItems=32 or MaxStoreBytes=64KB)", "run ai-specs changes tracker --compact"},
		{WARN, "tracker-ledger", "1 stale open ledger row(s) whose local branch is gone: feat/gone", "run ai-specs changes tracker --root . --coverage"},
		{INFO, "tracker-ledger", "delivery section is empty while stale open ledger row(s) exist", "run ai-specs delivery sync after creating PR/MRs"},
		{INFO, "tracker-ledger", "1 open tracker row(s) have empty state: feat/open", "re-link with ai-specs changes tracker --link <id> --state <state>"},
		{INFO, "tracker-ledger", "1 open tracker row(s) are missing tracker_provider: feat/open", "re-link with ai-specs changes tracker --link <id> after ai-specs sync"},
	})
}
