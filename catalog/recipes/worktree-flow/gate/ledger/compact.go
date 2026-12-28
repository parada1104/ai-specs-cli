package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ArchiveVersion is the schema version written to monthly ledger archive files.
const ArchiveVersion = 1

// ArchiveFile holds closed rows and targets compacted out of state.json into
// <git-common-dir>/ai-specs/ledger/archive/YYYY-MM.json.
type ArchiveFile struct {
	V        int              `json:"v"`
	Month    string           `json:"month"`
	Worktree []WorktreeItem   `json:"worktree,omitempty"`
	Tracker  []Item           `json:"tracker,omitempty"`
	Targets  []WorktreeTarget `json:"targets,omitempty"`
}

// CompactReport summarizes one compaction pass (or dry-run).
type CompactReport struct {
	DryRun          bool     `json:"dry_run"`
	WorktreeMoved   int      `json:"worktree_moved"`
	TrackerMoved    int      `json:"tracker_moved"`
	TargetsMoved    int      `json:"targets_moved"`
	WorktreeKept    int      `json:"worktree_kept"`
	TrackerKept     int      `json:"tracker_kept"`
	TargetsKept     int      `json:"targets_kept"`
	ArchivesWritten []string `json:"archives_written,omitempty"`
	BytesBefore     int      `json:"bytes_before"`
	BytesAfter      int      `json:"bytes_after"`
	OverCeiling     bool     `json:"over_ceiling"`
}

// ArchiveDir returns the monthly archive directory beside state.json.
func ArchiveDir(storePath string) string {
	return filepath.Join(filepath.Dir(storePath), "archive")
}

// Compact moves closed lifecycle rows (and their matching tracker rows) plus closed
// integration targets out of state.json into monthly archive files under
// <store-dir>/archive/YYYY-MM.json under the store lock.
//
// Open rows, unmatched tracker rows, opt-outs, plan, and delivery sections are
// preserved in full. The operation is idempotent: re-running when nothing is
// closed leaves state.json and archive files untouched.
func Compact(loc StoreLocation, dryRun bool, now time.Time) (CompactReport, StoreReport, error) {
	var report CompactReport
	var storeReport StoreReport

	err := withStoreLock(loc.Path, func() error {
		if raw, err := os.ReadFile(loc.Path); err == nil {
			report.BytesBefore = len(raw)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return &StoreCorruptError{Path: loc.Path, Err: err}
		}

		file, loadReport, err := loc.Load()
		storeReport = loadReport
		if err != nil {
			return err
		}

		closedIDs := make(map[string]string) // id -> archive YYYY-MM
		openIDs := make(map[string]bool)
		var keepWorktree []WorktreeItem
		byMonth := make(map[string]*ArchiveFile)

		monthFor := func(month string) *ArchiveFile {
			af, ok := byMonth[month]
			if !ok {
				af = &ArchiveFile{V: ArchiveVersion, Month: month}
				byMonth[month] = af
			}
			return af
		}

		for _, wt := range file.Worktree.Items {
			if wt.Status == StatusClosed && !file.Worktree.abandonedOnLiveBranch(wt) {
				month := archiveMonthForWorktree(wt, now)
				closedIDs[wt.ID] = month
				af := monthFor(month)
				af.Worktree = append(af.Worktree, wt)
				report.WorktreeMoved++
				continue
			}
			openIDs[wt.ID] = true
			keepWorktree = append(keepWorktree, wt)
		}

		var keepTargets []WorktreeTarget
		for _, tgt := range file.Worktree.Targets {
			if tgt.Closed != "" {
				month := archiveMonthFromStamp(tgt.Closed, now)
				af := monthFor(month)
				af.Targets = append(af.Targets, tgt)
				report.TargetsMoved++
				continue
			}
			keepTargets = append(keepTargets, tgt)
		}

		var keepTracker []Item
		for _, item := range file.Tracker.Items {
			if month, isClosed := closedIDs[item.ID]; isClosed && !openIDs[item.ID] {
				af := monthFor(month)
				af.Tracker = append(af.Tracker, item)
				report.TrackerMoved++
				continue
			}
			keepTracker = append(keepTracker, item)
		}

		report.DryRun = dryRun
		report.WorktreeKept = len(keepWorktree)
		report.TrackerKept = len(keepTracker)
		report.TargetsKept = len(keepTargets)

		compacted := file
		compacted.Worktree.Items = keepWorktree
		compacted.Worktree.Targets = keepTargets
		compacted.Tracker.Items = keepTracker
		if compacted.Worktree.Items == nil {
			compacted.Worktree.Items = []WorktreeItem{}
		}
		if compacted.Tracker.Items == nil {
			compacted.Tracker.Items = []Item{}
		}
		if compacted.Tracker.OptOuts == nil {
			compacted.Tracker.OptOuts = []ScopedOptOut{}
		}
		if compacted.Plan.Items == nil {
			compacted.Plan.Items = []PlanItem{}
		}
		if compacted.Delivery.Items == nil {
			compacted.Delivery.Items = []DeliveryRecord{}
		}

		encoded, err := encodeLedgerFile(compacted)
		if err != nil {
			return err
		}
		report.BytesAfter = len(encoded)
		report.OverCeiling = compacted.Tracker.OverCeiling()

		if report.WorktreeMoved == 0 && report.TrackerMoved == 0 && report.TargetsMoved == 0 {
			report.BytesAfter = report.BytesBefore
			return nil
		}

		months := make([]string, 0, len(byMonth))
		for m := range byMonth {
			months = append(months, m)
		}
		sort.Strings(months)

		archiveDir := ArchiveDir(loc.Path)
		for _, m := range months {
			targetPath := filepath.Join(archiveDir, m+".json")
			report.ArchivesWritten = append(report.ArchivesWritten, targetPath)
		}

		if dryRun {
			return nil
		}

		// Write monthly archive files first so a failed archive write never drops rows from state.json.
		for _, m := range months {
			targetPath := filepath.Join(archiveDir, m+".json")
			if err := mergeAndWriteArchive(targetPath, byMonth[m]); err != nil {
				return err
			}
		}

		saveReport, err := loc.Save(compacted, SectionWorktree, SectionTracker)
		storeReport.BackupFailed = saveReport.BackupFailed
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return CompactReport{}, storeReport, err
	}
	return report, storeReport, nil
}

func archiveMonthForWorktree(wt WorktreeItem, now time.Time) string {
	for i := len(wt.Decisions) - 1; i >= 0; i-- {
		if wt.Decisions[i].Kind == DecisionClose && wt.Decisions[i].At != "" {
			return archiveMonthFromStamp(wt.Decisions[i].At, now)
		}
	}
	return now.UTC().Format("2006-01")
}

func archiveMonthFromStamp(stamp string, now time.Time) string {
	stamp = strings.TrimSpace(stamp)
	if len(stamp) >= 7 {
		if parsed, err := time.Parse(time.RFC3339, stamp); err == nil {
			return parsed.UTC().Format("2006-01")
		}
		if parsed, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
			return parsed.UTC().Format("2006-01")
		}
		if parsed, err := time.Parse("2006-01", stamp[:7]); err == nil {
			return parsed.UTC().Format("2006-01")
		}
	}
	return now.UTC().Format("2006-01")
}

func mergeAndWriteArchive(path string, incoming *ArchiveFile) error {
	existing := ArchiveFile{V: ArchiveVersion, Month: incoming.Month}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &existing); err != nil {
			return fmt.Errorf("ledger: corrupt archive file %s: %w", path, err)
		}
		if existing.V == 0 {
			existing.V = ArchiveVersion
		}
		if existing.Month == "" {
			existing.Month = incoming.Month
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("ledger: reading archive file %s: %w", path, err)
	}

	seenWT := make(map[string]bool, len(existing.Worktree))
	for _, wt := range existing.Worktree {
		seenWT[wt.ID] = true
	}
	for _, wt := range incoming.Worktree {
		if !seenWT[wt.ID] {
			seenWT[wt.ID] = true
			existing.Worktree = append(existing.Worktree, wt)
		}
	}

	seenTracker := make(map[string]bool, len(existing.Tracker))
	for _, item := range existing.Tracker {
		seenTracker[item.ID] = true
	}
	for _, item := range incoming.Tracker {
		if !seenTracker[item.ID] {
			seenTracker[item.ID] = true
			existing.Tracker = append(existing.Tracker, item)
		}
	}

	seenTargets := make(map[string]bool, len(existing.Targets))
	for _, tgt := range existing.Targets {
		seenTargets[targetArchiveKey(tgt)] = true
	}
	for _, tgt := range incoming.Targets {
		key := targetArchiveKey(tgt)
		if !seenTargets[key] {
			seenTargets[key] = true
			existing.Targets = append(existing.Targets, tgt)
		}
	}

	data, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func targetArchiveKey(t WorktreeTarget) string {
	return t.CommonDir + "\x1f" + t.Branch + "\x1f" + t.Target + "\x1f" + t.At + "\x1f" + t.Closed
}
