package ledger

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The integration target per worktree (change-ledger-v2 T8b, S1): the branch a
// worktree's branch integrates into. It is a recorded fact of this ledger, never a
// guess made when something is about to be removed: inferred from the branch it was
// cut from when the first row is written or when `ai-specs changes target` runs, and
// overridden only by that verb's --set. The project's toml stays the default for a
// branch with no record and is never rewritten.

const (
	TargetInferred = "inferred"
	TargetOverride = "override"
)

// WorktreeTarget is one target decision for commonDir+branch. A later decision for
// the same branch closes the earlier one, and cleanup closes the open one when it
// retires the branch, so a reused branch name never inherits an old target.
type WorktreeTarget struct {
	CommonDir string `json:"common_dir"`
	Branch    string `json:"branch"`
	Target    string `json:"target"`
	Source    string `json:"source"`
	From      string `json:"from,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// Born is the branch incarnation the decision belongs to (BranchBirth): a name
	// deleted and recreated outside cleanup never inherits its predecessor's target.
	Born   string `json:"born,omitempty"`
	At     string `json:"at"`
	Closed string `json:"closed,omitempty"`
}

// TargetFor returns the open target decision for commonDir+branch that belongs to
// the branch's current incarnation.
func (s WorktreeStore) TargetFor(commonDir, branch string) (WorktreeTarget, bool) {
	for i := len(s.Targets) - 1; i >= 0; i-- {
		t := s.Targets[i]
		if t.Closed == "" && t.CommonDir == commonDir && t.Branch == branch {
			return t, t.current()
		}
	}
	return WorktreeTarget{}, false
}

// OpenTargets returns every open decision of a current incarnation, for callers
// that must protect each recorded target from removal.
func (s WorktreeStore) OpenTargets() []WorktreeTarget {
	var open []WorktreeTarget
	for _, t := range s.Targets {
		if t.Closed == "" && t.current() {
			open = append(open, t)
		}
	}
	return open
}

// current reports whether the decision still belongs to the branch that bears the
// name: an unreadable birth now (an expired reflog) cannot disprove it, a different
// one does.
func (t WorktreeTarget) current() bool {
	if t.Born == "" {
		return true
	}
	born := BranchBirth(t.CommonDir, t.Branch)
	return born == "" || born == t.Born
}

// BranchBirth identifies a branch incarnation by the first entry of its reflog (the
// commit and the time git created it); "" when there is no reflog to read. Deleting
// a branch deletes its reflog, so a recreated name gets a new birth.
func BranchBirth(commonDir, branch string) string {
	line := firstReflogLine(commonDir, branch)
	fields := strings.Fields(strings.SplitN(line, "\t", 2)[0])
	if len(fields) < 5 {
		return ""
	}
	return fields[1] + " " + fields[len(fields)-2]
}

func firstReflogLine(commonDir, branch string) string {
	if commonDir == "" || branch == "" {
		return ""
	}
	f, err := os.Open(filepath.Join(commonDir, "logs", "refs", "heads", filepath.FromSlash(branch)))
	if err != nil {
		return ""
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadString('\n')
	return strings.TrimRight(line, "\n")
}

// closeTargets closes the open decisions for commonDir+branch and reports whether
// any was open.
func (s *WorktreeStore) closeTargets(commonDir, branch, at string) bool {
	closed := false
	for i := range s.Targets {
		t := &s.Targets[i]
		if t.Closed == "" && t.CommonDir == commonDir && t.Branch == branch {
			t.Closed = at
			closed = true
		}
	}
	return closed
}

// recordInferredTarget records the inferred target when the branch has no open
// decision and git recorded where it was cut from. It reports whether it recorded.
func (s *WorktreeStore) recordInferredTarget(commonDir, branch, at string) bool {
	if _, ok := s.TargetFor(commonDir, branch); ok {
		return false
	}
	target, from, ok := InferTarget(commonDir, branch)
	if !ok {
		return false
	}
	s.closeTargets(commonDir, branch, at)
	s.Targets = append(s.Targets, WorktreeTarget{CommonDir: commonDir, Branch: branch,
		Target: target, Source: TargetInferred, From: from, Born: BranchBirth(commonDir, branch), At: at})
	return true
}

// InferTarget reads the start point git recorded when branch was created (the first
// entry of its reflog, "branch: Created from <start>") and maps it to a branch name:
// a local branch as is, a remote-tracking ref with its remote (origin/epic/x), so the
// proof runs against exactly the ref the branch was cut from. HEAD, a commit id,
// a start point that no longer names a branch, and the branch itself (a checkout of
// its own remote counterpart) infer nothing.
func InferTarget(commonDir, branch string) (target, from string, ok bool) {
	if commonDir == "" || branch == "" {
		return "", "", false
	}
	_, msg, found := strings.Cut(firstReflogLine(commonDir, branch), "\t")
	from, found2 := strings.CutPrefix(msg, "branch: Created from ")
	from = strings.TrimSpace(from)
	if !found || !found2 || from == "" {
		return "", "", false
	}
	target = branchOfStart(commonDir, from)
	if target == "" || target == branch {
		return "", from, false
	}
	return target, from, true
}

func branchOfStart(commonDir, start string) string {
	name := strings.TrimPrefix(start, "refs/heads/")
	if refExists(commonDir, "refs/heads/"+name) {
		return name
	}
	remoteRef := strings.TrimPrefix(start, "refs/remotes/")
	if remote, rest, ok := strings.Cut(remoteRef, "/"); ok && remote != "" && rest != "" &&
		refExists(commonDir, "refs/remotes/"+remoteRef) {
		return remoteRef
	}
	return ""
}

func refExists(commonDir, ref string) bool {
	return exec.Command("git", "--git-dir", commonDir, "rev-parse", "--verify", "--quiet", ref).Run() == nil
}

// RecordTarget records one target decision under the store lock. An inferred
// decision never replaces an open one; an override replaces any open decision that
// differs from it. It reports whether the ledger changed.
func RecordTarget(loc StoreLocation, t WorktreeTarget, now time.Time) (bool, StoreReport, error) {
	var report StoreReport
	t.CommonDir, t.Branch, t.Target = strings.TrimSpace(t.CommonDir), strings.TrimSpace(t.Branch), strings.TrimSpace(t.Target)
	if t.CommonDir == "" || t.Branch == "" || t.Target == "" {
		return false, report, fmt.Errorf("%w: target identity unavailable", ErrInvalidWrite)
	}
	if t.Source != TargetInferred && t.Source != TargetOverride {
		return false, report, fmt.Errorf("%w: target source %q", ErrInvalidWrite, t.Source)
	}
	applied := false
	err := withStoreLock(loc.Path, func() error {
		file, loadReport, err := loc.Load()
		report = loadReport
		if err != nil {
			return err
		}
		if open, ok := file.Worktree.TargetFor(t.CommonDir, t.Branch); ok {
			if t.Source == TargetInferred || (open.Source == t.Source && open.Target == t.Target && open.Reason == t.Reason) {
				return nil
			}
		}
		t.At = rfc3339Stamp(now)
		t.Born = BranchBirth(t.CommonDir, t.Branch)
		file.Worktree.closeTargets(t.CommonDir, t.Branch, t.At)
		file.Worktree.Targets = append(file.Worktree.Targets, t)
		saveReport, err := loc.Save(file, SectionWorktree)
		report.BackupFailed = saveReport.BackupFailed
		if err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, report, err
}
