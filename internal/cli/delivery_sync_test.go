package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

func installDeliveryShim(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDeliverySyncCLIHostsAndAutoTrackerLink(t *testing.T) {
	cases := []struct {
		provider  string
		cli       string
		origin    string
		jsonOut   string
		wantURL   string
		wantItem  string
		wantMerge string
	}{
		{
			provider:  "github",
			cli:       "gh",
			origin:    "https://github.com/acme/app.git",
			jsonOut:   `{"url":"https://github.com/acme/app/pull/42","baseRefName":"development","headRefOid":"` + deliveryShaA + `","mergeCommit":{"oid":"` + deliveryShaB + `"}}`,
			wantURL:   "https://github.com/acme/app/pull/42",
			wantItem:  "ROB-42",
			wantMerge: deliveryShaB,
		},
		{
			provider:  "gitlab",
			cli:       "glab",
			origin:    "https://gitlab.com/acme/app.git",
			jsonOut:   `{"web_url":"https://gitlab.com/acme/app/-/merge_requests/7","target_branch":"development","sha":"` + deliveryShaA + `","merge_commit_sha":"","squash_commit_sha":"` + deliveryShaB + `"}`,
			wantURL:   "https://gitlab.com/acme/app/-/merge_requests/7",
			wantItem:  "ROB-7",
			wantMerge: deliveryShaB,
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			root := deliveryFixture(t)
			gitTest(t, root, "remote", "add", "origin", tc.origin)
			gitTest(t, root, "checkout", "-qb", "feat/x")

			// Seed an open tracker row on feat/x so delivery sync links tracker_item_id automatically.
			loc, ok := deliveryHandle(root)
			if !ok {
				t.Fatal("deliveryHandle returned false")
			}
			ident := ledger.PlanIdentityReadAt(root, nil)
			if _, err := ledger.ApplyWrite(loc, ledger.ApplyWriteRequest{
				Identity:        ledger.ItemIdentity{CommonDir: ident.CommonDir, Branch: "feat/x"},
				Checkpoint:      ledger.CheckpointApplyStart,
				ProviderID:      "tracker-flow",
				TrackerProvider: "linear",
				Request: ledger.WriteRequest{
					Kind:       ledger.WriteBind,
					ItemID:     tc.wantItem,
					NativeType: "issue",
				},
			}, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)); err != nil {
				t.Fatalf("seed tracker row: %v", err)
			}

			binDir := t.TempDir()
			var shimBody string
			switch tc.cli {
			case "glab":
				shimBody = `if [ "$1" = "mr" ] && [ "$2" = "list" ]; then
  shift 2
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --state|--state=*) echo "ERROR: Unknown flag: --state." >&2; exit 2 ;;
      *) shift ;;
    esac
  done
fi
printf '%s\n' '` + tc.jsonOut + `'`
			default:
				shimBody = `printf '%s\n' '` + tc.jsonOut + `'`
			}
			installDeliveryShim(t, binDir, tc.cli, shimBody)
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

			var stdout, stderr bytes.Buffer
			code := runDeliverySync([]string{"--root", root, "--json"}, &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("delivery sync = (%d, %q, %q)", code, stdout.String(), stderr.String())
			}
			var rec ledger.DeliveryRecord
			if err := json.Unmarshal(stdout.Bytes(), &rec); err != nil {
				t.Fatalf("decode delivery sync json: %v\n%s", err, stdout.String())
			}
			if rec.Branch != "feat/x" || rec.Provider != tc.provider || rec.PRURL != tc.wantURL ||
				rec.BaseBranch != "development" || rec.ApprovedHeadSHA != deliveryShaA ||
				rec.MergedSHA != tc.wantMerge || rec.TrackerItemID != tc.wantItem {
				t.Fatalf("delivery sync record = %+v", rec)
			}

			// changes status exposes delivery line when a delivery record exists.
			statusCode, statusOut, statusErr := runChangesCLI(t, "changes", "status", "--root", root)
			if statusCode != 0 || statusErr != "" {
				t.Fatalf("changes status = (%d, %q, %q)", statusCode, statusOut, statusErr)
			}
			if !strings.Contains(statusOut, "delivery: pr: "+tc.wantURL) ||
				!strings.Contains(statusOut, "merged_sha: "+tc.wantMerge) ||
				!strings.Contains(statusOut, "approved_head_sha: "+deliveryShaA) {
				t.Fatalf("changes status missing delivery line:\n%s", statusOut)
			}
		})
	}
}

func TestDeliverySyncNamesWhyNothingWasRecorded(t *testing.T) {
	root := deliveryFixture(t)
	gitTest(t, root, "checkout", "-qb", "feat/x")
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	installDeliveryShim(t, binDir, "git", `exec "`+gitPath+`" "$@"`)
	t.Setenv("PATH", binDir)

	want := func(provider, message string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runDeliverySync([]string{"--root", root, "--provider", provider}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), message) {
			t.Fatalf("sync %s = (%d, %q), want %q", provider, code, stderr.String(), message)
		}
	}
	want("github", "gh is not installed, so nothing was queried. Run `ai-specs deps install`")
	want("bitbucket", "ai-specs delivery record --root "+root+" --branch feat/x --provider bitbucket")
	installDeliveryShim(t, binDir, "gh", "exit 1")
	want("github", "Run `gh auth login`")
	installDeliveryShim(t, binDir, "glab", `[ "$1" = "auth" ]`)
	want("gitlab", "glab returned no merge request for branch feat/x")
}

func TestDeliveryRecordExplicitTrackerItem(t *testing.T) {
	root := deliveryFixture(t)
	code, _, stderr := deliveryRecord(t, root, "--branch", "feat/y", "--tracker-item", "ROB-88")
	if code != 0 || stderr != "" {
		t.Fatalf("record --tracker-item = (%d, %q)", code, stderr)
	}
	code, stdout, stderr := deliveryShow(t, root, "--branch", "feat/y", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("show = (%d, %q, %q)", code, stdout, stderr)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
		t.Fatal(err)
	}
	if obj["tracker_item_id"] != "ROB-88" {
		t.Fatalf("tracker_item_id = %v, want ROB-88", obj["tracker_item_id"])
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "ai-specs", "ledger", "state.json")); err != nil {
		t.Fatal(err)
	}
}

func TestChangesStatusUsesProviderNounInsteadOfCard(t *testing.T) {
	cases := []struct {
		provider string
		want     string
	}{
		{"linear", "tracker:  no item bound, issue: none"},
		{"jinna", "tracker:  no item bound, work-package: none"},
		{"trello", "tracker:  no item bound, card: none"},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			root := workstreamRepo(t)
			changesWrite(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
				"[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n\n"+
					"[recipes.tracker-flow]\nenabled = true\n\n[recipes.tracker-flow.config]\nprovider = \""+tc.provider+"\"\n")
			workstreamGit(t, root, "add", "-A")
			workstreamGit(t, root, "commit", "-q", "-m", "docs: tracker provider")

			code, stdout, stderr := runChangesCLI(t, "changes", "status", "--root", root)
			if code != 0 || stderr != "" {
				t.Fatalf("status = (%d, %q, %q)", code, stdout, stderr)
			}
			if !strings.Contains(stdout, tc.want) {
				t.Fatalf("status output missing %q:\n%s", tc.want, stdout)
			}
		})
	}
}
