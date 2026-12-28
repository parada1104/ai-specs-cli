package cli

// `ai-specs changes tracker` (change-ledger-v2 T9, S6/S7): the one verb that
// records the tracker answer for this worktree. The provider call stays with the
// agent (creating the card/item); the CLI only records the item id, the decline,
// or the adjudication, once, and reports the checkpoint it grades.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/worktree-gate/ledger"
)

// runChangesTrackerCLI drives the verb through the public dispatcher with a
// shared home, so a test can follow it with the gate the answer was recorded for.
func runChangesTrackerCLI(t *testing.T, home string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"changes"}, args...), home, nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func readLedgerBytes(t *testing.T, common string) []byte {
	t.Helper()
	body, err := os.ReadFile(ledger.StorePath(common))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// S6: --skip records the decline once, and the same checkpoint is no longer
// asked. A workstream owes nothing, so the gate stays silent and writes nothing.
func TestChangesTrackerSkipRecordsOnceAndTheGateStopsAsking(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "pre-merge", "--skip")
	want := "provider: trello\nmode: ask\nverdict: allow (opt-out)\nrecorded: skip\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("skip = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}

	before := readLedgerBytes(t, common)
	code, stdout, stderr = runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("gate after skip = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("the answered checkpoint rewrote the ledger:\nbefore %s\nafter %s", before, after)
	}
}

// S6: --link records the provider item the agent created, and the report names
// it. The JSON shape is the verb's machine answer.
func TestChangesTrackerLinkBindsAndReportsTheItem(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "pre-merge",
		"--link", "card-9", "--url", "https://example.test/card/9", "--json")
	want := `{"provider":"tracker-flow","mode":"ask","item":"card-9",` +
		`"url":"https://example.test/card/9","decision":"allow","recorded":"link"}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("link = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 1 || store.Items[0].ItemID != "card-9" {
		t.Fatalf("store = %+v, want the one card-9 row", store.Items)
	}
}

// ledger-unbound S4: --link on the declared integration branch is refused before any
// write. A row there never closes, because cleanup never removes the integration
// branch, so it stayed open on development forever (row 75e8185cf0fc26a1).
func TestChangesTrackerLinkRefusesTheIntegrationBranch(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"" + branch + "\"\n"
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(),
		"tracker", "--root", repo, "--checkpoint", "pr-review", "--link", "card-9")
	want := trackerIntegrationRefusal("link", branch)
	if code != 2 || stdout != "" || stderr != want {
		t.Fatalf("link on integration = (%d, %q, %q), want (2, \"\", %q)", code, stdout, stderr, want)
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("the refused link rewrote the ledger:\nbefore %s\nafter %s", before, after)
	}
}

// S7: a disagreement is reported with the offered decisions and one
// recommendation, and --decide records the adjudication once, so the checkpoint
// is not asked again. The markdown evidence is gone (T10), so the disagreement a
// host can show is the ledger's own: a lifecycle row with no provider item grades
// needs-item, and an adjudication settles that checkpoint.
func TestChangesTrackerDecideRecordsOnceAndTheCheckpointIsNotAskedAgain(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	trackerAddOpenRow(t, common, branch, "", "2026-09-13T12:00:00Z")
	home := t.TempDir()

	code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	if code != 0 || stdout != "" {
		t.Fatalf("gate = (%d, %q), want the ask on stderr", code, stdout)
	}
	for _, want := range []string{
		"  local: (unavailable)\n",
		"  code: (unavailable)\n",
		"  choices: exempt, continue\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("gate stderr = %q, want line %q", stderr, want)
		}
	}

	code, stdout, stderr = runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "pre-merge", "--decide", "continue")
	want := "provider: trello\nmode: ask\nverdict: allow (adjudicated)\nrecorded: decide\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("decide = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}

	before := readLedgerBytes(t, common)
	code, stdout, stderr = runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("gate after decide = (%d, %q, %q), want silence", code, stdout, stderr)
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("the adjudicated checkpoint rewrote the ledger")
	}
}

// S7 + T10: the conflict payload keeps the four sides — all unavailable now that
// the markdown evidence is gone — and the six decisions with the fact-based
// recommendation. Two open rows for one identity are a conflict for a human.
func TestChangesTrackerReportsTheConflictPayloadWithoutMarkdownEvidence(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, true)
	trackerAddOpenRow(t, common, branch, "card-2", "2026-09-13T13:00:00Z")
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--json")
	want := `{"provider":"tracker-flow","mode":"ask","decision":"ask","reason":"conflict",` +
		`"decisions":["local","remote","code","git","exempt","continue"],` +
		`"recommended":{"choice":"continue","why":"no evidence side is available"}}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("conflict = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
}

// A rejected answer is a usage error: exit 2 and the store stays byte-identical.
func TestChangesTrackerInvalidDecideLeavesTheLedgerUntouched(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, true)
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "pre-merge", "--decide", "bogus")
	want := "ERROR: invalid --decide choice: bogus (allowed: local | remote | code | git | exempt | continue)\n" +
		"Run 'ai-specs changes tracker --help' for usage.\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Fatalf("decide bogus = (%d, %q, %q), want (2, %q, %q)", code, stdout, stderr, "", want)
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("a rejected decision rewrote the ledger")
	}
}

// With the tracker off, an answer cannot be recorded: each action is refused with exit
// 1 and the store stays byte-identical, instead of reporting an unperformed record.
// The bare report still answers `mode: off`.
func TestChangesTrackerOffRefusesEveryAnswer(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	home := t.TempDir()
	t.Setenv("TRACKER_LEDGER_MODE", "off")
	before := readLedgerBytes(t, common)

	for _, action := range [][]string{{"--link", "card-9"}, {"--skip"}, {"--decide", "local"}} {
		args := append([]string{"tracker", "--root", repo, "--checkpoint", "pre-merge"}, action...)
		code, stdout, stderr := runChangesTrackerCLI(t, home, args...)
		want := "changes tracker: ledger_mode is off, so " + action[0] + " was not recorded; " +
			"enable the tracker ledger (ledger_mode always or ask) first\n"
		if code != 1 || stdout != "" || stderr != want {
			t.Fatalf("%v under off = (%d, %q, %q), want (1, %q, %q)", action, code, stdout, stderr, "", want)
		}
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("an answer under off rewrote the ledger")
	}
	code, stdout, stderr := runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--json")
	want := `{"provider":"tracker-flow","mode":"off","decision":"dormant"}` + "\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("report under off = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
}

// Every grammar refusal is a usage error: exit 2, nothing on stdout.
func TestChangesTrackerRejectsUsageErrors(t *testing.T) {
	repo, _, _ := trackerGateFixtureRepo(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing root", []string{"tracker"},
			"ERROR: missing required option: --root\n"},
		{"two actions", []string{"tracker", "--root", repo, "--skip", "--decide", "local"},
			"ERROR: --skip cannot be combined with --decide\n"},
		{"url without link", []string{"tracker", "--root", repo, "--url", "https://example.test/1"},
			"ERROR: --url belongs to --link: a URL describes one linked item\n"},
		{"decide without value", []string{"tracker", "--root", repo, "--decide"},
			"ERROR: --decide requires a value\n"},
		{"invalid checkpoint", []string{"tracker", "--root", repo, "--checkpoint", "bogus"},
			"ERROR: invalid --checkpoint: bogus (allowed: work-start | apply-start | pr-review | pre-merge | archive-close)\n"},
		{"unknown flag", []string{"tracker", "--root", repo, "--bogus"},
			"ERROR: unknown flag: --bogus\n"},
		{"positional", []string{"tracker", "--root", repo, "card-1"},
			"ERROR: unexpected positional argument: card-1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), tc.args...)
			want := tc.want + "Run 'ai-specs changes tracker --help' for usage.\n"
			if code != 2 || stdout != "" || stderr != want {
				t.Fatalf("verb = (%d, %q, %q), want (2, %q, %q)", code, stdout, stderr, "", want)
			}
		})
	}
}

// S16: a read-only workstream query owes nothing and opens no row, while an
// explicit --link / --skip on a fresh worktree still records in the ledger (S5/B2).
func TestChangesTrackerWorkstreamOwesNothing(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "audit/spike")
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "apply-start")
	want := "owed: nothing (workstream)\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("workstream = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("a workstream recorded a ledger row")
	}
}

// S5 (B2): --link on a fresh worktree (no plan, no delta, no edits yet) must
// persist the item in the tracker ledger instead of silently returning owed: nothing.
func TestChangesTrackerLinkRecordsOnFreshWorktree(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "feat/fresh-worktree")
	home := t.TempDir()

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "apply-start",
		"--link", "card-42", "--url", "https://example.test/card/42", "--json")
	want := `{"provider":"tracker-flow","mode":"ask","item":"card-42",` +
		`"url":"https://example.test/card/42","decision":"allow","recorded":"link"}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("fresh worktree link = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 1 || store.Items[0].ItemID != "card-42" {
		t.Fatalf("store = %+v, want the one card-42 row", store.Items)
	}
}

func declareTrackerIntegrationBranch(t *testing.T, repo, branch string) {
	t.Helper()
	manifest := "[recipes.worktree-flow]\nenabled = true\n[recipes.worktree-flow.config]\nintegration_branch = \"" + branch + "\"\n"
	if err := os.MkdirAll(filepath.Join(repo, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

// trackerIntegrationRefusal is the refusal of an answer on the declared integration branch.
func trackerIntegrationRefusal(action, branch string) string {
	return "changes tracker: refusing to --" + action + " on the integration branch " + branch +
		": it owes the tracker ledger nothing, and a row there never closes because cleanup " +
		"never removes that branch; answer from the change worktree's --root instead\n"
}

// ledger-unbound S8 (L7): the declared integration branch owes the ledger nothing, so
// the read-only report says so, and an explicit answer is refused (exit 2) rather than
// silently dropped; nothing is recorded either way.
func TestChangesTrackerIntegrationBranchOwesNothing(t *testing.T) {
	for _, tc := range []struct {
		args           []string
		code           int
		stdout, stderr func(branch string) string
	}{
		{[]string{"--checkpoint", "work-start"}, 0,
			func(string) string { return "owed: nothing (integration branch)\n" }, func(string) string { return "" }},
		{[]string{"--checkpoint", "pre-merge", "--skip"}, 2,
			func(string) string { return "" }, func(b string) string { return trackerIntegrationRefusal("skip", b) }},
		{[]string{"--checkpoint", "pre-merge", "--decide", "continue"}, 2,
			func(string) string { return "" }, func(b string) string { return trackerIntegrationRefusal("decide", b) }},
	} {
		repo, common, branch := trackerGateFixtureRepo(t)
		bindTrackerLedger(t, common, branch, false)
		declareTrackerIntegrationBranch(t, repo, branch)
		before := readLedgerBytes(t, common)

		code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), append([]string{"tracker", "--root", repo}, tc.args...)...)
		if code != tc.code || stdout != tc.stdout(branch) || stderr != tc.stderr(branch) {
			t.Fatalf("%v = (%d, %q, %q), want (%d, %q, %q)", tc.args, code, stdout, stderr,
				tc.code, tc.stdout(branch), tc.stderr(branch))
		}
		if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
			t.Fatalf("%v rewrote the ledger on the integration branch", tc.args)
		}
	}
}

// ledger-unbound S8: the gate host is silent on the integration branch in the modes
// that would otherwise ask or report a missing item, and a branch that is not the
// declared one is still reported.
func TestTrackerCardGateIntegrationBranchIsNotAskedForAnItem(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	declareTrackerIntegrationBranch(t, repo, branch)
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	for _, mode := range []string{"ask", "warn", "always"} {
		t.Setenv("TRACKER_LEDGER_MODE", mode)
		code, stdout, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
		if code != 0 || stdout != "" || stderr != "" {
			t.Fatalf("%s on the integration branch = (%d, %q, %q), want silence", mode, code, stdout, stderr)
		}
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("grading the integration branch rewrote the ledger")
	}

	// Another branch than the declared one (here the resolved base) is still graded.
	declareTrackerIntegrationBranch(t, repo, "development")
	t.Setenv("TRACKER_LEDGER_MODE", "warn")
	_, _, stderr := runTrackerGateHost(t, home, "--root", repo, "--checkpoint", "pre-merge")
	if !strings.Contains(stderr, "needs-item at pre-merge for "+branch) {
		t.Fatalf("a branch that is not the declared integration branch must still report needs-item, got %q", stderr)
	}
}

// The human `provider:` line names the tracker itself; --json keeps the recipe id.
func TestChangesTrackerShowsTheRealProvider(t *testing.T) {
	for _, tc := range []struct {
		name       string
		recipe     string // the recipe the witness binds
		configured string // the provider in the project's manifest, "" for none
		item, row  string // the linked item and the tracker_provider its row recorded
		want       string
	}{
		{"no item, configured provider", "tracker-flow", "linear", "", "", "provider: linear\nmode: "},
		{"no item, recipe default", "tracker-flow", "", "", "", "provider: trello\nmode: "},
		{"no item, unknown provider falls back", "tracker-flow", "other", "", "", "provider: tracker-flow\nmode: "},
		{"linked item", "tracker-flow", "jira", "J-1", "jira", "provider: jira\nmode: "},
		{"the row wins over a changed config", "tracker-flow", "linear", "T-1", "trello", "provider: trello\nmode: "},
		{"a row without tracker_provider falls back", "tracker-flow", "linear", "T-1", "", "provider: tracker-flow\nmode: "},
		{"another recipe adds its line", "my-linear", "", "L-1", "linear", "provider: linear\nrecipe: my-linear\nmode: "},
		{"another recipe without provider says it once", "my-board", "", "B-1", "", "provider: my-board\nmode: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, common, branch := trackerGateFixtureRepo(t)
			bindTrackerLedger(t, common, branch, tc.item != "")
			witness := ledger.WitnessPath(common)
			body, err := os.ReadFile(witness)
			if err != nil {
				t.Fatal(err)
			}
			changesWrite(t, witness, strings.ReplaceAll(string(body), "tracker-flow", tc.recipe))
			if tc.configured != "" {
				changesWrite(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"),
					"[recipes.tracker-flow]\nenabled = true\n[recipes.tracker-flow.config]\nprovider = \""+tc.configured+"\"\n")
			}
			if tc.item != "" {
				file, _, err := ledger.StoreAt(ledger.StorePath(common)).Load()
				if err != nil {
					t.Fatal(err)
				}
				row := &file.Tracker.Items[0]
				row.ItemID, row.ProviderID, row.TrackerProvider = tc.item, tc.recipe, tc.row
				if _, err := ledger.StoreAt(ledger.StorePath(common)).Save(file, ledger.SectionTracker); err != nil {
					t.Fatal(err)
				}
			}
			home := t.TempDir()
			code, stdout, stderr := runChangesTrackerCLI(t, home, "tracker", "--root", repo)
			if code != 0 || !strings.HasPrefix(stdout, tc.want) {
				t.Fatalf("report = (%d, %q, %q), want it to start with %q", code, stdout, stderr, tc.want)
			}
			_, stdout, _ = runChangesTrackerCLI(t, home, "tracker", "--root", repo, "--json")
			if want := `{"provider":"` + tc.recipe + `","mode":`; !strings.HasPrefix(stdout, want) || strings.Contains(stdout, "recipe") {
				t.Fatalf("json = %q, want it to start with %q and gain no key", stdout, want)
			}
		})
	}
}

// A link keeps writing both ids to the ledger.
func TestChangesTrackerLinkKeepsBothProviderIDs(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	code, stdout, stderr := runChangesTrackerCLI(t, t.TempDir(), "tracker", "--root", repo, "--link", "T-1")
	if code != 0 || !strings.HasPrefix(stdout, "provider: trello\nmode: ask\nitem: T-1\n") {
		t.Fatalf("link = (%d, %q, %q)", code, stdout, stderr)
	}
	if row := trackerLoadStore(t, common).Items[0]; row.ProviderID != "tracker-flow" || row.TrackerProvider != "trello" {
		t.Fatalf("row = provider_id %q, tracker_provider %q", row.ProviderID, row.TrackerProvider)
	}
}
