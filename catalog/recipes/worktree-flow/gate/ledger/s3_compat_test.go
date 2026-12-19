package ledger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadBindingV1ProviderCompatibility(t *testing.T) {
	legacy := writeWitness(t, `{"v":1,"capability":"tracker","state":"bound","recipe_id":"tracker-flow","candidates":[],"written_at":"2026-12-14T23:41:37Z"}`)
	gotLegacy := ReadBinding(legacy)
	if !gotLegacy.Active() || gotLegacy.RecipeID != "tracker-flow" || gotLegacy.Provider != "" {
		t.Fatalf("legacy v1 binding = %+v, want active tracker-flow with empty provider", gotLegacy)
	}

	withProvider := writeWitness(t, `{"v":1,"capability":"tracker","provider":"linear","state":"bound","recipe_id":"tracker-flow","candidates":[],"written_at":"2026-12-19T00:00:00Z"}`)
	gotProvider := ReadBinding(withProvider)
	if !gotProvider.Active() || gotProvider.RecipeID != "tracker-flow" || gotProvider.Provider != "linear" {
		t.Fatalf("binding with provider = %+v, want active tracker-flow linear", gotProvider)
	}
}

func TestLoadV2StateBackwardCompatWithoutTrackerProvider(t *testing.T) {
	common := t.TempDir()
	path := StorePath(common)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyJSON := `{
  "v": 2,
  "worktree": {
    "items": [
      {
        "id": "abcdef0123456789",
        "identity": {"common_dir": "` + common + `", "branch": "feat/rob-15", "change": ""},
        "status": "open",
        "decisions": [{"at": "2026-12-14T23:00:00Z", "checkpoint": "apply-start", "kind": "open", "choice": "", "note": ""}]
      }
    ],
    "targets": []
  },
  "tracker": {
    "items": [
      {
        "id": "abcdef0123456789",
        "identity": {"common_dir": "` + common + `", "branch": "feat/rob-15", "change": ""},
        "item_id": "ROB-15",
        "provider_id": "tracker-flow",
        "native_type": "item",
        "url": "https://linear.app/test/issue/ROB-15",
        "state": "",
        "provider": {},
        "exemption": "",
        "conflict": null,
        "decisions": [{"at": "2026-12-14T23:00:00Z", "checkpoint": "apply-start", "kind": "link", "choice": "", "note": ""}]
      }
    ],
    "opt_outs": []
  },
  "plan": {"items": []},
  "delivery": {"items": []}
}
`
	if err := os.WriteFile(path, []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	loc := LedgerAt(common)
	file, _, err := loc.Load()
	if err != nil {
		t.Fatalf("Load legacy v2 state.json: %v", err)
	}
	if len(file.Tracker.Items) != 1 {
		t.Fatalf("tracker items = %d, want 1", len(file.Tracker.Items))
	}
	item := file.Tracker.Items[0]
	if item.ProviderID != "tracker-flow" || item.TrackerProvider != "" || string(item.Provider) != "{}" || item.ItemID != "ROB-15" {
		t.Fatalf("legacy item = %+v, provider=%q", item, string(item.Provider))
	}
	// Re-linking with tracker_provider updates only tracker_provider while keeping provider_id and provider map intact.
	out, err := ApplyWrite(loc, ApplyWriteRequest{
		Identity:        item.Identity,
		Checkpoint:      CheckpointApplyStart,
		ProviderID:      "tracker-flow",
		TrackerProvider: "linear",
		Request: WriteRequest{
			Kind:       WriteLink,
			ItemID:     "ROB-15",
			URL:        "https://linear.app/test/issue/ROB-15",
			NativeType: "issue",
			State:      "In Progress",
		},
	}, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC))
	if err != nil || !out.Applied {
		t.Fatalf("ApplyWrite = (%+v, %v), want applied", out, err)
	}
	reloaded, _, err := loc.Load()
	if err != nil {
		t.Fatal(err)
	}
	updated := reloaded.Tracker.Items[0]
	if updated.ProviderID != "tracker-flow" || updated.TrackerProvider != "linear" || updated.NativeType != "issue" || updated.State != "In Progress" || string(updated.Provider) != "{}" {
		t.Fatalf("updated item = %+v, provider=%q", updated, string(updated.Provider))
	}
}
