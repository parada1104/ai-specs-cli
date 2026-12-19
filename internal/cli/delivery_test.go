package cli

// `ai-specs delivery record|show` (ROB-6 S2, C3): the CLI's write and read of the delivery
// section. The verb functions are called directly here; their route lives in cli.go.

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const (
	deliveryShaA = "0123456789abcdef0123456789abcdef01234567"
	deliveryShaB = "fedcba9876543210fedcba9876543210fedcba98"
)

// deliveryFixture is a repository with one commit and no delivery state yet.
func deliveryFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gitTest(t, root, "init", "-q", "-b", "development")
	gitTest(t, root, "config", "user.email", "delivery@example.invalid")
	gitTest(t, root, "config", "user.name", "delivery")
	flowWrite(t, root, "README.md", "base\n")
	gitTest(t, root, "add", "-A")
	gitTest(t, root, "commit", "-q", "-m", "base")
	return root
}

// deliveryRecord runs `delivery record` in-process.
func deliveryRecord(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runDeliveryRecord(append([]string{"--root", root}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// deliveryShow runs `delivery show` in-process.
func deliveryShow(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runDeliveryShow(append([]string{"--root", root}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// deliveryStateBytes reads the ledger file, or reports that it does not exist.
func deliveryStateBytes(t *testing.T, root string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(targetLedger(root))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

// deliveryItems decodes the delivery section of the ledger file.
func deliveryItems(t *testing.T, root string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(targetLedger(root))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	var file struct {
		Delivery struct {
			Items []map[string]any `json:"items"`
		} `json:"delivery"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("state.json: %v\n%s", err, data)
	}
	return file.Delivery.Items
}

// S2/C3: one record call writes the given fields and nothing else, and reports itself.
func TestDeliveryRecordWritesTheProvidedFields(t *testing.T) {
	root := deliveryFixture(t)
	code, stdout, stderr := deliveryRecord(t, root, "--branch", "feat/x",
		"--pr-url", "https://github.com/acme/app/pull/7", "--provider", "github",
		"--base", "development", "--approved-sha", deliveryShaA, "--merged-sha", deliveryShaB)
	if code != 0 || stderr != "" {
		t.Fatalf("record = (%d, %q, %q), want a silent success", code, stdout, stderr)
	}
	if stdout != "delivery: recorded feat/x\n" {
		t.Fatalf("stdout = %q, want the one recorded line", stdout)
	}
	items := deliveryItems(t, root)
	if len(items) != 1 || items[0]["branch"] != "feat/x" || items[0]["pr_url"] != "https://github.com/acme/app/pull/7" ||
		items[0]["provider"] != "github" || items[0]["base_branch"] != "development" ||
		items[0]["approved_head_sha"] != deliveryShaA || items[0]["merged_sha"] != deliveryShaB {
		t.Fatalf("delivery items = %v", items)
	}
}

// S2/C3: a later record upserts only what it provides; updated_at is refreshed.
func TestDeliveryRecordUpsertsOnlyTheGivenFields(t *testing.T) {
	root := deliveryFixture(t)
	if code, _, stderr := deliveryRecord(t, root, "--branch", "feat/x", "--provider", "gitlab"); code != 0 {
		t.Fatalf("first record = (%d, %q)", code, stderr)
	}
	if code, _, stderr := deliveryRecord(t, root, "--branch", "feat/x", "--merged-sha", deliveryShaB); code != 0 {
		t.Fatalf("second record = (%d, %q)", code, stderr)
	}
	items := deliveryItems(t, root)
	if len(items) != 1 || items[0]["provider"] != "gitlab" || items[0]["merged_sha"] != deliveryShaB ||
		items[0]["approved_head_sha"] != "" {
		t.Fatalf("upsert = %v, want the provider kept and merged_sha set", items)
	}
}

// S2/C3: every rejected input exits 2 with the exact message and leaves state.json unchanged.
func TestDeliveryRecordRejectsInputWithoutWriting(t *testing.T) {
	hint := "Run 'ai-specs delivery record --help' for usage.\n"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing branch", []string{"--provider", "github"},
			"ERROR: missing required option: --branch\n" + hint},
		{"no field", []string{"--branch", "feat/x"},
			"ERROR: delivery record needs at least one of --pr-url, --provider, --base, --approved-sha, --merged-sha, --tracker-item\n" + hint},
		{"unknown provider", []string{"--branch", "feat/x", "--provider", "codeberg"},
			"ERROR: --provider must be one of github, gitlab, bitbucket\n" + hint},
		{"short sha", []string{"--branch", "feat/x", "--approved-sha", deliveryShaA[:39]},
			"ERROR: --approved-sha must be a full commit SHA: 40 or 64 hex characters\n" + hint},
		{"non-hex sha", []string{"--branch", "feat/x", "--merged-sha", "z" + deliveryShaA[1:]},
			"ERROR: --merged-sha must be a full commit SHA: 40 or 64 hex characters\n" + hint},
		{"empty pr url", []string{"--branch", "feat/x", "--pr-url", ""},
			"ERROR: --pr-url requires a non-empty value\n" + hint},
		{"unknown flag", []string{"--branch", "feat/x", "--nope"},
			"ERROR: unknown flag: --nope\n" + hint},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := deliveryFixture(t)
			// A stored record makes state.json exist, so "unchanged" is a byte comparison.
			if code, _, stderr := deliveryRecord(t, root, "--branch", "feat/seed", "--provider", "github"); code != 0 {
				t.Fatalf("seed = (%d, %q)", code, stderr)
			}
			before, existed := deliveryStateBytes(t, root)

			code, stdout, stderr := deliveryRecord(t, root, tc.args...)
			if code != 2 || stdout != "" || stderr != tc.want {
				t.Fatalf("record = (%d, %q, %q), want (2, \"\", %q)", code, stdout, stderr, tc.want)
			}
			after, existed2 := deliveryStateBytes(t, root)
			if existed != existed2 || after != before {
				t.Fatalf("a rejected record changed state.json:\nbefore=%s\nafter=%s", before, after)
			}
		})
	}
}

// S2/C3: a rejected first write leaves no state.json behind at all.
func TestDeliveryRecordRejectedFirstWriteCreatesNothing(t *testing.T) {
	root := deliveryFixture(t)
	if code, _, _ := deliveryRecord(t, root, "--branch", "feat/x", "--provider", "codeberg"); code != 2 {
		t.Fatalf("record with an unknown provider exit = %d, want 2", code)
	}
	if _, existed := deliveryStateBytes(t, root); existed {
		t.Fatal("a rejected record created state.json")
	}
}

// S2/C3: show prints one line per field, `none` for an unset field, and exits 0.
func TestDeliveryShowPrintsTheRecord(t *testing.T) {
	root := deliveryFixture(t)
	if code, _, stderr := deliveryRecord(t, root, "--branch", "feat/x", "--provider", "github", "--merged-sha", deliveryShaB); code != 0 {
		t.Fatalf("record = (%d, %q)", code, stderr)
	}
	code, stdout, stderr := deliveryShow(t, root, "--branch", "feat/x")
	if code != 0 || stderr != "" {
		t.Fatalf("show = (%d, %q, %q), want a silent success", code, stdout, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	wantKeys := []string{"branch", "pr_url", "provider", "base_branch", "approved_head_sha", "merged_sha", "updated_at"}
	if len(lines) != len(wantKeys) {
		t.Fatalf("show printed %d lines, want %d: %q", len(lines), len(wantKeys), stdout)
	}
	for i, key := range wantKeys {
		if !strings.HasPrefix(lines[i], key+": ") {
			t.Fatalf("line %d = %q, want the %s field", i, lines[i], key)
		}
	}
	if lines[0] != "branch: feat/x" || lines[1] != "pr_url: none" || lines[2] != "provider: github" ||
		lines[4] != "approved_head_sha: none" || lines[5] != "merged_sha: "+deliveryShaB {
		t.Fatalf("show = %q", stdout)
	}
}

// S2/C3: --json prints one object with the contract keys.
func TestDeliveryShowJSONPrintsTheContractObject(t *testing.T) {
	root := deliveryFixture(t)
	if code, _, stderr := deliveryRecord(t, root, "--branch", "feat/x", "--base", "development"); code != 0 {
		t.Fatalf("record = (%d, %q)", code, stderr)
	}
	code, stdout, stderr := deliveryShow(t, root, "--branch", "feat/x", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("show --json = (%d, %q, %q)", code, stdout, stderr)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
		t.Fatalf("--json printed %q: %v", stdout, err)
	}
	if len(obj) != 7 || obj["branch"] != "feat/x" || obj["base_branch"] != "development" || obj["merged_sha"] != "" {
		t.Fatalf("json = %v, want the seven contract keys", obj)
	}
}

// S2/C3: an absent record exits non-zero with a clear message, never an empty success.
func TestDeliveryShowAbsentRecordFailsClearly(t *testing.T) {
	root := deliveryFixture(t)
	code, stdout, stderr := deliveryShow(t, root, "--branch", "feat/none")
	if code != 1 || stdout != "" || stderr != "delivery show: no delivery record for branch feat/none\n" {
		t.Fatalf("absent show = (%d, %q, %q)", code, stdout, stderr)
	}
}

// S2/C3: --branch is required for both verbs.
func TestDeliveryShowRequiresTheBranch(t *testing.T) {
	root := deliveryFixture(t)
	code, stdout, stderr := deliveryShow(t, root)
	if code != 2 || stdout != "" ||
		stderr != "ERROR: missing required option: --branch\nRun 'ai-specs delivery show --help' for usage.\n" {
		t.Fatalf("show without --branch = (%d, %q, %q)", code, stdout, stderr)
	}
}
