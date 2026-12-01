package cli

// `ai-specs changes tracker` (change-ledger-v2 T9, S6/S7): the one verb that
// records the tracker answer for this worktree. The provider call stays with the
// agent (creating the card/item); the CLI only records the item id, the decline,
// or the adjudication, once, and reports the checkpoint it grades.

import (
	"bytes"
	"os"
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
	want := "provider: trello-mcp-workflow\nmode: ask\nverdict: allow (opt-out)\nrecorded: skip\n"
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
	want := `{"provider":"trello-mcp-workflow","mode":"ask","item":"card-9",` +
		`"url":"https://example.test/card/9","decision":"allow","recorded":"link"}` + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("link = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if store := trackerLoadStore(t, common); len(store.Items) != 1 || store.Items[0].ItemID != "card-9" {
		t.Fatalf("store = %+v, want the one card-9 row", store.Items)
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
	want := "provider: trello-mcp-workflow\nmode: ask\nverdict: allow (adjudicated)\nrecorded: decide\n"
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
	want := `{"provider":"trello-mcp-workflow","mode":"ask","decision":"ask","reason":"conflict",` +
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
	want := `{"provider":"trello-mcp-workflow","mode":"off","decision":"dormant"}` + "\n"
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

// S16: a worktree that is not a change owes nothing, so the verb opens no row.
func TestChangesTrackerWorkstreamOwesNothing(t *testing.T) {
	repo, common, branch := trackerGateFixtureRepo(t)
	bindTrackerLedger(t, common, branch, false)
	gitTest(t, repo, "checkout", "-q", "-b", "audit/spike")
	home := t.TempDir()
	before := readLedgerBytes(t, common)

	code, stdout, stderr := runChangesTrackerCLI(t, home,
		"tracker", "--root", repo, "--checkpoint", "apply-start", "--link", "card-9")
	want := "owed: nothing (workstream)\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("workstream = (%d, %q, %q), want (0, %q, %q)", code, stdout, stderr, want, "")
	}
	if after := readLedgerBytes(t, common); !bytes.Equal(before, after) {
		t.Fatalf("a workstream recorded a ledger row")
	}
}
