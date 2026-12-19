package ledger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompactMovesClosedRowsAndTargetsIdempotently(t *testing.T) {
	dir := t.TempDir()
	storePath := StorePath(dir)
	loc := StoreAt(storePath)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	file := EmptyLedger()
	// 40 closed rows split across two months + 2 open rows.
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("closed-%02d", i)
		branch := fmt.Sprintf("feat/closed-%02d", i)
		month := "2026-11"
		if i >= 20 {
			month = "2026-12"
		}
		stamp := fmt.Sprintf("%s-%02dT10:00:00Z", month, (i%20)+1)
		file.Worktree.Items = append(file.Worktree.Items, WorktreeItem{
			ID:       id,
			Identity: ItemIdentity{CommonDir: dir, Branch: branch, Change: branch},
			Status:   StatusClosed,
			Decisions: []WorktreeDecision{
				{At: stamp, Checkpoint: CheckpointArchiveClose, Kind: DecisionClose, Choice: "merged-sha", Note: "merged_sha=abc"},
			},
		})
		file.Tracker.Items = append(file.Tracker.Items, Item{
			ID:              id,
			Identity:        ItemIdentity{CommonDir: dir, Branch: branch, Change: branch},
			ItemID:          fmt.Sprintf("ITEM-%02d", i),
			ProviderID:      "tracker-flow",
			TrackerProvider: "generic",
			NativeType:      "item",
			State:           "done",
			Provider:        json.RawMessage(`{}`),
			Decisions:       []Decision{},
		})
		file.Worktree.Targets = append(file.Worktree.Targets, WorktreeTarget{
			CommonDir: dir, Branch: branch, Target: "development", Source: TargetInferred,
			At: stamp, Closed: stamp,
		})
	}
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("open-%02d", i)
		branch := fmt.Sprintf("feat/open-%02d", i)
		file.Worktree.Items = append(file.Worktree.Items, WorktreeItem{
			ID:        id,
			Identity:  ItemIdentity{CommonDir: dir, Branch: branch, Change: branch},
			Status:    StatusOpen,
			Decisions: []WorktreeDecision{},
		})
		file.Tracker.Items = append(file.Tracker.Items, Item{
			ID:         id,
			Identity:   ItemIdentity{CommonDir: dir, Branch: branch, Change: branch},
			ItemID:     fmt.Sprintf("OPEN-%02d", i),
			ProviderID: "tracker-flow",
			NativeType: "item",
			State:      "in-progress",
			Provider:   json.RawMessage(`{}`),
			Decisions:  []Decision{},
		})
		file.Worktree.Targets = append(file.Worktree.Targets, WorktreeTarget{
			CommonDir: dir, Branch: branch, Target: "development", Source: TargetInferred,
			At: "2026-12-18T10:00:00Z",
		})
	}
	file.Tracker.OptOuts = []ScopedOptOut{{Key: "k1", Checkpoint: CheckpointApplyStart, Scope: ScopeLifecycle, Choice: "continue", At: "2026-12-01T00:00:00Z"}}
	file.Plan.Items = []PlanItem{{Identity: PlanIdentity{CommonDir: dir, Branch: "feat/open-00"}}}
	file.Delivery.Items = []DeliveryRecord{{Branch: "feat/open-00", PRURL: "https://example.test/pr/1"}}

	if _, err := loc.Save(file, SectionWorktree, SectionTracker, SectionPlan, SectionDelivery); err != nil {
		t.Fatalf("seed save: %v", err)
	}

	// Dry-run reports counts without writing archives or mutating state.json.
	dry, _, err := Compact(loc, true, now)
	if err != nil {
		t.Fatalf("dry-run compact: %v", err)
	}
	if !dry.DryRun || dry.WorktreeMoved != 40 || dry.TrackerMoved != 40 || dry.TargetsMoved != 40 {
		t.Fatalf("unexpected dry-run report: %+v", dry)
	}
	if dry.WorktreeKept != 2 || dry.TrackerKept != 2 || dry.TargetsKept != 2 {
		t.Fatalf("unexpected dry-run kept counts: %+v", dry)
	}
	if _, err := os.Stat(ArchiveDir(storePath)); !os.IsNotExist(err) {
		t.Fatalf("dry-run must not create archive dir, stat err=%v", err)
	}

	// Real compact writes monthly archives and leaves only open rows in state.json.
	rep, _, err := Compact(loc, false, now)
	if err != nil {
		t.Fatalf("compact: %v", err)
	}
	if rep.WorktreeMoved != 40 || rep.TrackerMoved != 40 || rep.TargetsMoved != 40 {
		t.Fatalf("unexpected compact report: %+v", rep)
	}
	if rep.OverCeiling {
		t.Fatalf("expected OverCeiling=false after compacting to 2 rows")
	}
	if len(rep.ArchivesWritten) != 2 {
		t.Fatalf("expected 2 monthly archives, got %v", rep.ArchivesWritten)
	}
	if rep.BytesAfter >= rep.BytesBefore {
		t.Fatalf("expected BytesAfter (%d) < BytesBefore (%d)", rep.BytesAfter, rep.BytesBefore)
	}

	after, _, err := loc.Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(after.Worktree.Items) != 2 || len(after.Tracker.Items) != 2 || len(after.Worktree.Targets) != 2 {
		t.Fatalf("expected 2 open rows/targets kept, got wt=%d tr=%d tg=%d",
			len(after.Worktree.Items), len(after.Tracker.Items), len(after.Worktree.Targets))
	}
	if len(after.Tracker.OptOuts) != 1 || len(after.Plan.Items) != 1 || len(after.Delivery.Items) != 1 {
		t.Fatalf("expected opt_outs/plan/delivery preserved, got opt=%d plan=%d del=%d",
			len(after.Tracker.OptOuts), len(after.Plan.Items), len(after.Delivery.Items))
	}

	for _, month := range []string{"2026-11", "2026-12"} {
		raw, err := os.ReadFile(filepath.Join(ArchiveDir(storePath), month+".json"))
		if err != nil {
			t.Fatalf("read archive %s: %v", month, err)
		}
		var af ArchiveFile
		if err := json.Unmarshal(raw, &af); err != nil {
			t.Fatalf("decode archive %s: %v", month, err)
		}
		if af.V != ArchiveVersion || af.Month != month {
			t.Fatalf("bad archive header: %+v", af)
		}
		if len(af.Worktree) != 20 || len(af.Tracker) != 20 || len(af.Targets) != 20 {
			t.Fatalf("archive %s counts = wt:%d tr:%d tg:%d, want 20 each", month, len(af.Worktree), len(af.Tracker), len(af.Targets))
		}
	}

	// Idempotent second run is a clean no-op.
	second, _, err := Compact(loc, false, now)
	if err != nil {
		t.Fatalf("second compact: %v", err)
	}
	if second.WorktreeMoved != 0 || second.TrackerMoved != 0 || second.TargetsMoved != 0 {
		t.Fatalf("expected no-op second compact, got %+v", second)
	}
	if len(second.ArchivesWritten) != 0 {
		t.Fatalf("expected no archives written on second compact, got %v", second.ArchivesWritten)
	}
}
