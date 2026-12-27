package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The delivery section (ROB-6 S2, C2): one record per branch inside the ledger file,
// never a file of its own.

const (
	deliverySHA  = "0123456789abcdef0123456789abcdef01234567"
	deliverySHA2 = "fedcba9876543210fedcba9876543210fedcba98"
)

var (
	deliveryNow   = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	deliveryLater = deliveryNow.Add(time.Hour)
)

// TestDeliveryRecordRoundTripsWithTheContractKeys pins the record's shape on disk:
// the section is "delivery", the record is keyed by branch, and its JSON keys are
// exactly the contract's seven.
func TestDeliveryRecordRoundTripsWithTheContractKeys(t *testing.T) {
	loc := StoreAt(ledgerPath(t))
	update := DeliveryUpdate{
		PRURL: "https://github.com/acme/app/pull/7", Provider: "github",
		BaseBranch: "development", ApprovedHeadSHA: deliverySHA, MergedSHA: deliverySHA2,
	}
	if _, err := RecordDelivery(loc, "feat/x", update, deliveryNow); err != nil {
		t.Fatalf("record: %v", err)
	}

	got, ok, err := ReadDelivery(loc, "feat/x")
	if err != nil || !ok {
		t.Fatalf("read = (%+v, %v, %v), want the record", got, ok, err)
	}
	if got.Branch != "feat/x" || got.PRURL != update.PRURL || got.Provider != "github" ||
		got.BaseBranch != "development" || got.ApprovedHeadSHA != deliverySHA ||
		got.MergedSHA != deliverySHA2 || got.UpdatedAt != rfc3339Stamp(deliveryNow) {
		t.Fatalf("record = %+v", got)
	}

	raw, err := os.ReadFile(loc.Path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Delivery struct {
			Items []map[string]any `json:"items"`
		} `json:"delivery"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("state.json: %v", err)
	}
	if len(file.Delivery.Items) != 1 {
		t.Fatalf("delivery items = %d, want 1: %s", len(file.Delivery.Items), raw)
	}
	keys := make([]string, 0, len(file.Delivery.Items[0]))
	for key := range file.Delivery.Items[0] {
		keys = append(keys, key)
	}
	want := map[string]bool{"branch": true, "pr_url": true, "provider": true, "base_branch": true,
		"approved_head_sha": true, "merged_sha": true, "updated_at": true}
	if len(keys) != len(want) {
		t.Fatalf("record keys = %v, want exactly %d contract keys", keys, len(want))
	}
	for _, key := range keys {
		if !want[key] {
			t.Fatalf("record carries unexpected key %q", key)
		}
	}
}

// TestDeliveryRecordUpsertsOnlyTheProvidedFields pins that a later write changes its
// own fields, keeps the rest, and refreshes updated_at; another branch is untouched.
func TestDeliveryRecordUpsertsOnlyTheProvidedFields(t *testing.T) {
	loc := StoreAt(ledgerPath(t))
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{PRURL: "https://h/pr/1", Provider: "gitlab"}, deliveryNow); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordDelivery(loc, "feat/other", DeliveryUpdate{Provider: "bitbucket"}, deliveryNow); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA2}, deliveryLater); err != nil {
		t.Fatal(err)
	}

	got, ok, err := ReadDelivery(loc, "feat/x")
	if err != nil || !ok {
		t.Fatalf("read = (%v, %v)", ok, err)
	}
	if got.PRURL != "https://h/pr/1" || got.Provider != "gitlab" || got.MergedSHA != deliverySHA2 ||
		got.ApprovedHeadSHA != "" || got.UpdatedAt != rfc3339Stamp(deliveryLater) {
		t.Fatalf("upsert = %+v, want the first fields kept, merged_sha set, updated_at refreshed", got)
	}
	other, ok, err := ReadDelivery(loc, "feat/other")
	if err != nil || !ok || other.Provider != "bitbucket" || other.MergedSHA != "" {
		t.Fatalf("other branch = (%+v, %v, %v), want it untouched", other, ok, err)
	}
}

// TestDeliveryRecordAcceptsFullSHAsOnly pins the SHA contract: 40 or 64 hex characters,
// and every rejected write leaves the ledger file byte-for-byte unchanged.
func TestDeliveryRecordAcceptsFullSHAsOnly(t *testing.T) {
	loc := StoreAt(ledgerPath(t))
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{ApprovedHeadSHA: strings.Repeat("ab", 32)}, deliveryNow); err != nil {
		t.Fatalf("a 64-character SHA was refused: %v", err)
	}
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA}, deliveryNow); err != nil {
		t.Fatalf("a 40-character SHA was refused: %v", err)
	}
	before, err := os.ReadFile(loc.Path)
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() error{
		"39 characters": func() error {
			_, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA[:39]}, deliveryLater)
			return err
		},
		"41 characters": func() error {
			_, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA + "0"}, deliveryLater)
			return err
		},
		"non-hex": func() error {
			_, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{ApprovedHeadSHA: "g" + deliverySHA[1:]}, deliveryLater)
			return err
		},
		"empty branch": func() error {
			_, err := RecordDelivery(loc, "", DeliveryUpdate{PRURL: "https://h/pr/2"}, deliveryLater)
			return err
		},
		"no field": func() error {
			_, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{}, deliveryLater)
			return err
		},
	} {
		if err := call(); err == nil {
			t.Fatalf("%s: the write was accepted", name)
		}
		after, err := os.ReadFile(loc.Path)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Fatalf("%s: a rejected write changed state.json:\nbefore=%s\nafter=%s", name, before, after)
		}
	}
}

// TestLedgerWithoutDeliverySectionLoadsUnchanged pins the upgrade: a state.json written
// before the section existed reads exactly as it did, and a delivery read finds nothing.
func TestLedgerWithoutDeliverySectionLoadsUnchanged(t *testing.T) {
	loc := StoreAt(ledgerPath(t))
	old := `{"v":2,"worktree":{"items":[]},"tracker":{"items":[],"opt_outs":[]},"plan":{"items":[]}}` + "\n"
	if err := os.MkdirAll(filepath.Dir(loc.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loc.Path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := mustMarshal(t, loadFile(t, loc).View()), mustMarshal(t, EmptyLedger().View()); got != want {
		t.Fatalf("old ledger view = %s, want %s", got, want)
	}
	if _, ok, err := ReadDelivery(loc, "feat/x"); err != nil || ok {
		t.Fatalf("delivery read on an old ledger = (%v, %v), want absent and no error", ok, err)
	}
}

// TestSectionWritesPreserveTheDeliverySection pins both directions of the ownership
// contract: a write of another section keeps the delivery record, and a delivery write
// keeps the other sections.
func TestSectionWritesPreserveTheDeliverySection(t *testing.T) {
	loc := openFixture("card-1").write(t, ledgerPath(t))
	// The in-memory file a worktree writer read before any delivery record existed.
	stale := loadFile(t, loc)
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA}, deliveryNow); err != nil {
		t.Fatal(err)
	}

	// That stale file knows nothing of delivery; its worktree write must keep the record.
	if _, err := loc.Save(stale, SectionWorktree); err != nil {
		t.Fatalf("save worktree: %v", err)
	}
	if got, ok, err := ReadDelivery(loc, "feat/x"); err != nil || !ok || got.MergedSHA != deliverySHA {
		t.Fatalf("a worktree write dropped the delivery record: (%+v, %v, %v)", got, ok, err)
	}

	// ApplyWrite is the production worktree write: the record survives it too.
	if _, err := ApplyWrite(loc, ApplyWriteRequest{
		Identity: ident(""), Checkpoint: CheckpointPreMerge, Request: WriteRequest{Kind: WriteClose},
	}, vtNow); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, ok, err := ReadDelivery(loc, "feat/x"); err != nil || !ok {
		t.Fatalf("a close dropped the delivery record: (%v, %v)", ok, err)
	}

	// The reverse: a delivery write keeps the worktree and tracker sections.
	before := mustMarshal(t, loadFile(t, loc).View())
	if _, err := RecordDelivery(loc, "feat/y", DeliveryUpdate{Provider: "github"}, deliveryLater); err != nil {
		t.Fatal(err)
	}
	after := loadFile(t, loc).View()
	if got := mustMarshal(t, View{Worktree: after.Worktree, Tracker: after.Tracker}); got != before {
		t.Fatalf("a delivery write changed the other sections:\nbefore=%s\nafter=%s", before, got)
	}
}

// TestWorktreeDeliveryProofMergesOnlyAlongsideOtherProofs pins the port's new positive
// proof: a delivery proof merges a candidate, and the safety order still precedes it.
func TestWorktreeDeliveryProofMergesOnlyAlongsideOtherProofs(t *testing.T) {
	if got := EvaluateWorktree(WorktreeObservation{DeliveryMerged: true, OwnCommits: true}); !got.Merged || got.Reason != WorktreeReasonMerged {
		t.Fatalf("delivery proof = %+v, want merged", got)
	}
	if got := EvaluateWorktree(WorktreeObservation{DeliveryMerged: true, Dirty: true}); got.Merged || got.Reason != WorktreeReasonDirty {
		t.Fatalf("dirty with a delivery proof = %+v, want dirty and not merged", got)
	}
	if got := EvaluateWorktree(WorktreeObservation{}); got.Merged {
		t.Fatalf("no proof = %+v, want unmerged", got)
	}
}

// Cleanup compares approved_head_sha with the lowercase tip git prints, so an
// uppercase SHA must be stored lowercase.
func TestDeliveryRecordStoresSHAsLowercase(t *testing.T) {
	loc := StoreAt(ledgerPath(t))
	upper := strings.ToUpper(deliverySHA)
	if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{ApprovedHeadSHA: upper, MergedSHA: strings.ToUpper(deliverySHA2)}, deliveryNow); err != nil {
		t.Fatalf("record: %v", err)
	}
	got, ok, err := ReadDelivery(loc, "feat/x")
	if err != nil || !ok {
		t.Fatalf("read = (%+v, %v, %v), want the record", got, ok, err)
	}
	if got.ApprovedHeadSHA != strings.ToLower(deliverySHA) || got.MergedSHA != strings.ToLower(deliverySHA2) {
		t.Errorf("stored SHAs = %q / %q, want lowercase", got.ApprovedHeadSHA, got.MergedSHA)
	}
}

// TestDeliveryRecordInvalidatesMergedSHAWhenThePROrTipChanges pins Checo R1-1: a branch
// reused after a squash merge gets a new PR or a new approved tip, and the old merged_sha
// proves nothing about it, so a write that changes pr_url or approved_head_sha without its
// own merged_sha clears it. A write that names the same values, or that gives merged_sha
// with the change, keeps the merge evidence it provides.
func TestDeliveryRecordInvalidatesMergedSHAWhenThePROrTipChanges(t *testing.T) {
	const deliverySHA3 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	first := DeliveryUpdate{PRURL: "https://h/pr/1", Provider: "github", ApprovedHeadSHA: deliverySHA, MergedSHA: deliverySHA2}
	for _, tc := range []struct {
		name       string
		update     DeliveryUpdate
		wantMerged string
	}{
		{"new approved tip", DeliveryUpdate{ApprovedHeadSHA: deliverySHA3}, ""},
		{"new pr url", DeliveryUpdate{PRURL: "https://h/pr/2"}, ""},
		{"new tip with its own merge", DeliveryUpdate{ApprovedHeadSHA: deliverySHA3, MergedSHA: deliverySHA3}, deliverySHA3},
		{"same approved tip", DeliveryUpdate{ApprovedHeadSHA: deliverySHA}, deliverySHA2},
		{"same approved tip in uppercase", DeliveryUpdate{ApprovedHeadSHA: strings.ToUpper(deliverySHA)}, deliverySHA2},
		{"same pr url", DeliveryUpdate{PRURL: "https://h/pr/1"}, deliverySHA2},
		{"other fields only", DeliveryUpdate{Provider: "gitlab", BaseBranch: "main"}, deliverySHA2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc := StoreAt(ledgerPath(t))
			if _, err := RecordDelivery(loc, "feat/x", first, deliveryNow); err != nil {
				t.Fatal(err)
			}
			stored, err := RecordDelivery(loc, "feat/x", tc.update, deliveryLater)
			if err != nil {
				t.Fatal(err)
			}
			got, ok, err := ReadDelivery(loc, "feat/x")
			if err != nil || !ok {
				t.Fatalf("read = (%v, %v)", ok, err)
			}
			if got.MergedSHA != tc.wantMerged || stored.MergedSHA != tc.wantMerged {
				t.Fatalf("merged_sha stored=%q returned=%q, want %q", got.MergedSHA, stored.MergedSHA, tc.wantMerged)
			}
			wantCleared := ""
			if tc.wantMerged == "" {
				wantCleared = deliverySHA2
			}
			if stored.ClearedMergedSHA != wantCleared {
				t.Fatalf("cleared = %q, want %q", stored.ClearedMergedSHA, wantCleared)
			}
		})
	}
}

// TestDeliveryRecordClearsAMergedSHAWrittenBeforeAnyTip pins L3: setting an approved tip
// or a PR on a record that only held merged_sha is a change, so the merge is cleared.
func TestDeliveryRecordClearsAMergedSHAWrittenBeforeAnyTip(t *testing.T) {
	for name, update := range map[string]DeliveryUpdate{
		"approved tip": {ApprovedHeadSHA: deliverySHA},
		"pr url":       {PRURL: "https://h/pr/1"},
	} {
		t.Run(name, func(t *testing.T) {
			loc := StoreAt(ledgerPath(t))
			if _, err := RecordDelivery(loc, "feat/x", DeliveryUpdate{MergedSHA: deliverySHA2}, deliveryNow); err != nil {
				t.Fatal(err)
			}
			got, err := RecordDelivery(loc, "feat/x", update, deliveryLater)
			if err != nil || got.MergedSHA != "" {
				t.Fatalf("record = (%+v, %v), want merged_sha cleared", got, err)
			}
		})
	}
}
