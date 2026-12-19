package cli

// Tracker coverage reconciliation (ledger-profunda): `changes tracker --coverage`
// reconciles every local branch and open row against the tracker store and
// distinguishes link / skip / no-obligation / missing, flags stale open rows whose
// branch is gone, and reports the advisory ceiling. Read-only: it never writes,
// backfills, or closes anything. This is the entrypoint-owned store reader the
// S14 contract allows; nothing outside internal/cli reaches the store.

import (
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/gates"
	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/runner"
)

// Coverage states, one per local branch.
const (
	coverageLink         = "link"
	coverageSkip         = "skip"
	coverageNoObligation = "no-obligation"
	coverageMissing      = "missing"
	coverageUnknown      = "unknown"
)

// trackerCoverageUnit is one reconciled unit: a local branch or a stale row.
type trackerCoverageUnit struct {
	Branch string `json:"branch"`
	State  string `json:"state"`
	Action string `json:"action,omitempty"`
}

// trackerCoverageReport is the reconciliation's one machine shape.
type trackerCoverageReport struct {
	Units           []trackerCoverageUnit `json:"units"`
	Stale           []trackerCoverageUnit `json:"stale"`
	Ceiling         bool                  `json:"ceiling"`
	EmptyState      []string              `json:"empty_state,omitempty"`
	MissingProvider []string              `json:"missing_provider,omitempty"`
	DeliveryCount   int                   `json:"delivery_count"`
	Counts          map[string]int        `json:"counts"`
}

// runChangesTrackerCoverage reconciles and prints; it never mutates the store.
func runChangesTrackerCoverage(request changesTrackerArgs, root string, stdout, stderr io.Writer) int {
	report, err := trackerCoverage(root)
	if err != nil {
		fmt.Fprintf(stderr, "changes tracker: coverage: %s\n", err)
		return 1
	}
	if request.asJSON {
		encoded, err := json.Marshal(report)
		if err != nil {
			fmt.Fprintf(stderr, "changes tracker: cannot encode the report: %s\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s\n", encoded)
		return 0
	}
	for _, unit := range report.Units {
		line := unit.State + ": " + unit.Branch
		if unit.Action != "" {
			line += " — " + unit.Action
		}
		fmt.Fprintln(stdout, line)
	}
	for _, unit := range report.Stale {
		fmt.Fprintf(stdout, "stale: %s — verify merge independently before any close: %s\n", unit.Branch, unit.Action)
	}
	if report.Ceiling {
		fmt.Fprintln(stdout, "ceiling: exceeded — run ai-specs changes tracker --compact to archive closed rows and targets")
	}
	if len(report.EmptyState) > 0 {
		fmt.Fprintf(stdout, "empty-state: %d open row(s) with empty state (%s)\n", len(report.EmptyState), strings.Join(report.EmptyState, ", "))
	}
	if len(report.MissingProvider) > 0 {
		fmt.Fprintf(stdout, "missing-provider: %d open row(s) without tracker_provider (%s)\n", len(report.MissingProvider), strings.Join(report.MissingProvider, ", "))
	}
	fmt.Fprintf(stdout, "coverage: link=%d skip=%d no-obligation=%d missing=%d unknown=%d\n",
		report.Counts[coverageLink], report.Counts[coverageSkip],
		report.Counts[coverageNoObligation], report.Counts[coverageMissing], report.Counts[coverageUnknown])
	return 0
}

// trackerCoverage classifies every local branch and open row against the store.
func trackerCoverage(root string) (trackerCoverageReport, error) {
	ident := ledger.DeriveIdentity(ledger.IdentityOptions{Dir: root})
	if ident.CommonDir == "" {
		return trackerCoverageReport{}, fmt.Errorf("no git common dir at '%s'", root)
	}
	file, _, err := ledger.LedgerAt(ident.CommonDir).Load()
	if err != nil {
		return trackerCoverageReport{}, err
	}
	view := file.View()
	report := trackerCoverageReport{
		Ceiling:       view.Tracker.OverCeiling(),
		DeliveryCount: len(file.Delivery.Items),
		Counts:        map[string]int{coverageLink: 0, coverageSkip: 0, coverageNoObligation: 0, coverageMissing: 0, coverageUnknown: 0},
	}
	out, ok := coverageGit(root, "for-each-ref", "--format=%(refname:strip=2)", "refs/heads")
	if !ok {
		return trackerCoverageReport{}, fmt.Errorf("cannot list the local branches at '%s'", root)
	}
	integration := gates.IntegrationBranch(root)
	scope := gates.LoadProductScope(root)
	present := map[string]bool{}
	for _, branch := range strings.Split(out, "\n") {
		branch = strings.TrimSpace(branch)
		if branch == "" || branch == integration {
			continue
		}
		present[branch] = true
		unit := coverageState(view, root, integration, branch, ident.CommonDir, scope)
		report.Counts[unit.State]++
		report.Units = append(report.Units, unit)
	}
	sort.Slice(report.Units, func(i, j int) bool { return report.Units[i].Branch < report.Units[j].Branch })
	deliveryByBranch := map[string]ledger.DeliveryRecord{}
	for _, rec := range file.Delivery.Items {
		deliveryByBranch[rec.Branch] = rec
	}
	seen := map[string]bool{}
	openIDs := map[string]string{}
	for _, item := range view.Worktree.Items {
		if item.Status != ledger.StatusOpen || item.Identity.CommonDir != ident.CommonDir {
			continue
		}
		branch := item.Identity.Branch
		openIDs[item.ID] = branch
		if present[branch] || seen[branch] {
			continue
		}
		seen[branch] = true
		target := integration
		if override, ok := view.Worktree.TargetFor(ident.CommonDir, branch); ok {
			target = override.Target
		}
		proven := false
		if rec, ok := deliveryByBranch[branch]; ok && rec.MergedSHA != "" && target != "" {
			proven = runner.ProveCommitInBase(root, rec.MergedSHA, target).Merged
		}
		qRoot, qBranch := trackerGateQuote(root), trackerGateQuote(branch)
		action := fmt.Sprintf("ai-specs changes tracker --root %s --branch %s --close", qRoot, qBranch)
		if !proven {
			action = fmt.Sprintf("ai-specs changes tracker --root %s --branch %s --close --merged-sha <sha> (or --abandon --reason '<reason>')", qRoot, qBranch)
		}
		report.Stale = append(report.Stale, trackerCoverageUnit{
			Branch: branch, State: "stale",
			Action: action,
		})
	}
	sort.Slice(report.Stale, func(i, j int) bool { return report.Stale[i].Branch < report.Stale[j].Branch })
	for _, item := range view.Tracker.Items {
		branch, isOpen := openIDs[item.ID]
		if !isOpen {
			continue
		}
		if strings.TrimSpace(item.State) == "" {
			report.EmptyState = append(report.EmptyState, branch)
		}
		if strings.TrimSpace(item.TrackerProvider) == "" {
			report.MissingProvider = append(report.MissingProvider, branch)
		}
	}
	sort.Strings(report.EmptyState)
	sort.Strings(report.MissingProvider)
	return report, nil
}

// coverageState classifies one branch: a linked row proves link, a lifecycle
// opt-out proves skip, no product divergence means nothing was owed, and product
// work with neither record is missing.
func coverageState(view ledger.View, root, integration, branch, common string, scope gates.ProductScope) trackerCoverageUnit {
	open := view.OpenItemsForBranch(common, branch)
	if len(open) > 1 {
		return trackerCoverageUnit{Branch: branch, State: coverageUnknown, Action: "resolve multiple open tracker rows"}
	}
	if len(open) == 1 {
		for _, decision := range open[0].Decisions {
			if decision.Kind == ledger.DecisionOptOut && decision.Scope == ledger.ScopeLifecycle {
				return trackerCoverageUnit{Branch: branch, State: coverageSkip}
			}
		}
		if open[0].ProviderBacked() {
			return trackerCoverageUnit{Branch: branch, State: coverageLink}
		}
	} else {
		base := ledger.IdentityKey(common, branch, "")
		for _, opt := range view.Tracker.OptOuts {
			if opt.Scope == ledger.ScopeLifecycle && (opt.Key == base || strings.HasPrefix(opt.Key, base+"\x1f")) {
				return trackerCoverageUnit{Branch: branch, State: coverageSkip}
			}
		}
	}
	diverges, known := branchProductDiverges(root, integration, branch, scope)
	if !known {
		return trackerCoverageUnit{Branch: branch, State: coverageUnknown, Action: "inspect the branch and integration history"}
	}
	if !diverges {
		current, ok := coverageGit(root, "symbolic-ref", "--quiet", "--short", "HEAD")
		if !ok {
			return trackerCoverageUnit{Branch: branch, State: coverageUnknown, Action: "inspect the worktree"}
		}
		if strings.TrimSpace(current) == branch {
			status, ok := coverageGit(root, "status", "--porcelain", "--untracked-files=normal")
			if !ok || strings.TrimSpace(status) != "" {
				return trackerCoverageUnit{Branch: branch, State: coverageUnknown, Action: "inspect uncommitted work in the matching worktree"}
			}
		} else {
			worktrees, ok := coverageGit(root, "worktree", "list", "--porcelain")
			if !ok || strings.Contains("\n"+worktrees, "\nbranch refs/heads/"+branch+"\n") {
				return trackerCoverageUnit{Branch: branch, State: coverageUnknown, Action: "inspect the linked worktree"}
			}
		}
		return trackerCoverageUnit{Branch: branch, State: coverageNoObligation}
	}
	return trackerCoverageUnit{
		Branch: branch, State: coverageMissing,
		Action: "from the matching branch worktree, run ai-specs changes tracker --root <worktree> --link <item-id> or --skip",
	}
}

// branchProductDiverges reports whether the branch carries product-path changes
// since its merge base with integration. A branch with no merge base or no
// readable diff proves nothing, so its coverage remains unknown.
func branchProductDiverges(root, integration, branch string, scope gates.ProductScope) (bool, bool) {
	if integration == "" {
		return false, false
	}
	if _, ok := coverageGit(root, "show-ref", "--verify", "--quiet", "refs/heads/"+integration); ok {
		integration = "refs/heads/" + integration
	} else {
		integration = "refs/remotes/" + integration
	}
	branchRef := "refs/heads/" + branch
	base, ok := coverageGit(root, "merge-base", integration, branchRef)
	if !ok {
		return false, false
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return false, false
	}
	tip, ok := coverageGit(root, "rev-parse", "--verify", branchRef+"^{commit}")
	if !ok || strings.TrimSpace(tip) == base {
		return false, false
	}
	out, ok := coverageGit(root, "diff", "--name-only", base, branchRef)
	if !ok {
		return false, false
	}
	slug := branch[strings.LastIndex(branch, "/")+1:]
	for _, rel := range strings.Split(out, "\n") {
		rel = strings.TrimSpace(rel)
		if scope.Path(rel) {
			return true, true
		}
		if rel == "odd/tasks/"+slug+".md" || strings.HasPrefix(rel, "odd/changes/"+slug+"/") || strings.HasPrefix(rel, "openspec/changes/"+slug+"/") {
			if _, exists := coverageGit(root, "cat-file", "-e", branchRef+":"+rel); exists {
				return true, true
			}
		}
	}
	return false, true
}

// coverageGit runs one read-only git probe; ok is false when it fails.
func coverageGit(root string, args ...string) (string, bool) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}
