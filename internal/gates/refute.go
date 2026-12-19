package gates

// The objective refutations of a `none` change (plan-build-openspec-odd-align
// S16/S17). The CLI cannot prove an ODD small task, so the absence of a plan is
// a valid declaration: it is only refuted by contradictions of the diff itself.
// Three refutations exist, all keyed on something explicit and project-owned:
//
//   - R-a: the branch changes a canonical spec (odd/specs/** or openspec/specs/**)
//     while the change carries no delta. That is a promotion bypass. A pure
//     move (same blob) between the two trees, or under artifact_scope =
//     "subrepo" between the superproject and a submodule, is no change.
//   - R-b: the branch changes a path the project declares as high-risk. In
//     openspec a plan is the only place plan-build keeps verification evidence,
//     so the change must carry one; in odd the evidence is the `Risk: item N`
//     trailer of a commit in the range.
//   - R-c: the branch changes a path under a project-declared embedded asset
//     root without adding or modifying the declared checksum file. Only the
//     release build can verify the digests, so the gate grades the pairing of
//     the asset change and the regenerated sums in the same diff.
//
// Nothing here counts files, commits or lines: ODD forbids those heuristics.

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/toml"
)

// VCSRecipeID is the recipe whose config declares the project base branch for
// every VCS provider (github, gitlab, bitbucket).
const VCSRecipeID = "vcs-flow"

// WorktreeFlowRecipeID is the recipe whose config declares the integration branch.
const WorktreeFlowRecipeID = "worktree-flow"

// IntegrationBranch is the integration line the project declares:
// [recipes.worktree-flow.config] integration_branch in ai-specs/ai-specs.toml, ""
// when it declares none. The base ref resolution below is the other name the repo
// already has, so a caller that wants "the branch changes merge into" reads both.
func IntegrationBranch(root string) string {
	manifest, err := config.LoadManifest(planbuild.ManifestPathFor(root))
	if err != nil {
		return ""
	}
	_, _, cfg := config.RecipeConfigState(manifest, WorktreeFlowRecipeID)
	value, ok := config.LookupNestedConfig(cfg, "integration_branch")
	if !ok {
		return ""
	}
	if declared, isString := value.(string); isString {
		return strings.TrimSpace(declared)
	}
	return ""
}

// HighRiskPaths reads the project's explicit high-risk list from
// [recipes.plan-build-flow.config] high_risk_paths in ai-specs/ai-specs.toml at
// the trusted base revision the diff is graded against, never the working tree,
// so a candidate cannot delete a pattern to stop being graded by it. The key is
// not declared in the recipe's recipe.toml: that schema is frozen by a test and
// an array of path patterns has no shape the wizard can offer. Any other shape
// than an array of strings yields no list, so no declaration means no R-b
// refusal.
func HighRiskPaths(root, base string) []string {
	text, ok := planbuild.FileAt(root, base, planbuild.ManifestRelPath)
	if !ok {
		return nil
	}
	manifest, err := toml.Parse([]byte(text))
	if err != nil {
		return nil
	}
	_, _, cfg := config.RecipeConfigState(manifest, planbuild.RecipeID)
	value, ok := config.LookupNestedConfig(cfg, "high_risk_paths")
	if !ok {
		return nil
	}
	raw, isArray := value.([]any)
	if !isArray {
		return nil
	}
	paths := make([]string, 0, len(raw))
	for _, item := range raw {
		if pattern, isString := item.(string); isString && pattern != "" {
			paths = append(paths, pattern)
		}
	}
	return paths
}

// BaseRef is the ref the diff is graded against: --base when given, otherwise
// the manifest's [recipes.vcs-flow.config] base_branch (default development)
// as it resolves here, trying origin/<base>, <base>, then the common integration
// branch names. Empty when nothing resolves.
func BaseRef(root string, flag *string) string {
	if flag != nil && *flag != "" {
		return *flag
	}
	base := "development"
	if manifest, err := config.LoadManifest(planbuild.ManifestPathFor(root)); err == nil {
		if _, _, cfg := config.RecipeConfigState(manifest, VCSRecipeID); cfg != nil {
			if value, ok := config.LookupNestedConfig(cfg, "base_branch"); ok {
				if declared, isString := value.(string); isString && declared != "" {
					base = declared
				}
			}
		}
	}
	candidates := []string{"origin/" + base, base}
	for _, fallback := range []string{"main", "master"} {
		candidates = append(candidates, "origin/"+fallback, fallback)
	}
	for _, candidate := range candidates {
		if !validGitRef(candidate) {
			continue
		}
		if planbuild.RefExists(root, candidate) {
			return candidate
		}
	}
	return ""
}

// Refutations returns the R-a and R-b blockers of one change's diff, each
// prefixed with its rule id and carrying its exits, plus one note per refutation
// that could not be applied. A note is never a blocker: with no diff to grade a
// legitimate small change still passes, but the guardian says which rule it did
// not evaluate instead of staying silent (S16).
func Refutations(repoRoot, mode, change string, base *string) (blockers, notes []string) {
	explicit := base != nil && *base != ""
	baseRef := BaseRef(repoRoot, base)
	if baseRef == "" {
		if explicit {
			return nil, []string{unresolvedBaseNote(*base)}
		}
		return nil, []string{"R-a and R-b were not applied: no base ref resolves in this root (not a git " +
			"repository, or none of the project's base branch names exists), so there is no diff to grade. " +
			"Run the guardian from the repository root and fetch the base branch, or pass `--base <ref>` " +
			"naming a ref that resolves."}
	}
	diff, ok := planbuild.DiffEntries(repoRoot, baseRef)
	if !ok {
		if explicit {
			return nil, []string{unresolvedBaseNote(*base)}
		}
		return nil, []string{fmt.Sprintf("R-a and R-b were not applied: `git diff` against `%s` produced "+
			"no usable answer (a shallow clone, or no such history in this root), so there is no diff to "+
			"grade. Fetch the base branch, or pass `--base <ref>` naming a ref that resolves.", baseRef)}
	}
	blockers = append(blockers, canonicalSpecRefutation(repoRoot, mode, change, diff, "R-a")...)
	blockers = append(blockers, highRiskRefutation(repoRoot, mode, change, baseRef, diff, "R-b", "")...)
	blockers = append(blockers, assetSumsRefutation(repoRoot, baseRef, diff, "R-c")...)
	return blockers, nil
}

// CanonicalSpecRefusal is R1's message body for a hand write to a canonical
// spec, naming the missing delta and the promotion exit. change is empty when
// no branch can be paired. The rule id is carried by the Refutation, not by the
// text, so `--explain` and the refusal cannot disagree about it.
func CanonicalSpecRefusal(mode, change, specPath string) string {
	changes := "openspec/changes/"
	if mode == planbuild.ModeOdd {
		changes = "odd/changes/"
	}
	if change == "" {
		return fmt.Sprintf("`%s` is written by promotion, not by hand, and the current branch "+
			"cannot be resolved (detached HEAD), so no delta can back it. Run the write from the "+
			"change's branch, or promote the delta instead of editing the canonical tree.", specPath)
	}
	return fmt.Sprintf("`%s` is written by promotion, not by hand, and the change `%s` carries "+
		"no delta under `%s%s/specs/`. Write the delta there and run `ai-specs specs promote`, or "+
		"promote from the change folder that owns the rule. Writing under `%s` is never blocked.",
		specPath, change, changes, change, changes)
}

// unresolvedBaseNote names a base the caller supplied that does not resolve.
func unresolvedBaseNote(base string) string {
	return fmt.Sprintf("R-a and R-b were not applied: the explicit `--base %s` does not resolve to a "+
		"commit in this root, so there is no diff to grade. Pass a ref that exists "+
		"(`git rev-parse --verify %s`) or omit `--base` to use the project's base branch.", base, base)
}

// canonicalSpecRefutation is R-a/R1: a changed canonical spec with no delta this
// diff contributes, so an archive left by an earlier change proves nothing.
func canonicalSpecRefutation(repoRoot, mode, change string, diff []planbuild.DiffEntry, rule string) []string {
	first, count := changedCanonicalSpec(diff, linkedCanonicalDiff(repoRoot, diff))
	if first == "" || deltaInDiff(mode, change, diff) || changeArchived(repoRoot, mode, change) {
		return nil
	}
	delta := repoRelative(repoRoot, filepath.Join(planbuild.ChangeFolder(repoRoot, mode, change), "specs"))
	return []string{fmt.Sprintf("%s: the branch modifies the canonical spec `%s`%s but the change `%s` "+
		"carries no delta — changing a canonical spec without a delta is a promotion bypass. "+
		"Write the delta under `%s/` and run `ai-specs specs promote`.",
		rule, first, andMore(count), change, delta)}
}

// highRiskRefutation is R-b/R2: a changed path the project declares as
// high-risk, answered per mode — a plan this diff contributes in openspec, a
// Risk trailer in odd.
func highRiskRefutation(repoRoot, mode, change, base string, diff []planbuild.DiffEntry, rule, pending string) []string {
	patterns := HighRiskPaths(repoRoot, base)
	if len(patterns) == 0 {
		return nil
	}
	matches := func(rel string) bool {
		for _, pattern := range patterns {
			if matchesHighRisk(pattern, rel) {
				return true
			}
		}
		return false
	}
	first, count := firstMatch(diff, func(entry planbuild.DiffEntry) bool { return matches(entry.Path) })
	// The pending write is graded before it happens, so a clean branch cannot
	// write a declared high-risk path without its evidence.
	if first == "" && pending != "" && matches(pending) {
		first, count = pending, 1
	}
	if first == "" {
		return nil
	}
	found := fmt.Sprintf("%s: the branch modifies the high-risk path `%s`%s, declared by the project in "+
		"ai-specs/ai-specs.toml", rule, first, andMore(count))
	if mode == planbuild.ModeOdd {
		if planbuild.CommitsWithRiskTrailer(repoRoot, base) {
			return nil
		}
		return []string{found + fmt.Sprintf(", but no commit of `%s..HEAD` carries a `Risk: item N (<reason>)` "+
			"trailer — the trailer is the verification evidence an ODD high-risk change must carry, and a "+
			"bare `Risk: none` does not satisfy it. N is one of: 1 data or irreversible effects that "+
			"cannot be rebuilt, 2 security, 3 contracts others already consume, 4 concurrency, "+
			"5 delivery or environment, 6 no test would catch a regression. "+
			"Add the trailer to one commit of the range and retry.",
			base)}
	}
	// A plan from an earlier change never counts: only a plan this diff adds or
	// modifies is evidence, or a committed archive would answer for every change.
	if planInDiff(change, diff) {
		return nil
	}
	plan := repoRelative(repoRoot, planbuild.TasksPath(repoRoot, planbuild.ModeOpenspec, change))
	return []string{found + fmt.Sprintf(", but the change `%s` carries no plan — in openspec the plan is "+
		"where the verification evidence of a high-risk change lives. Write `%s` (tier light) and retry.",
		change, plan)}
}

// isCanonicalSpec reports whether a repository-relative path is a canonical spec
// of either mode.
func isCanonicalSpec(rel string) bool {
	return canonicalTree(rel) != ""
}

// canonicalTree names the canonical spec tree a path lives in, or "" outside both.
func canonicalTree(rel string) string {
	for _, tree := range []string{"odd/specs/", "openspec/specs/"} {
		if strings.HasPrefix(rel, tree) {
			return tree
		}
	}
	return ""
}

// changedCanonicalSpec names the first canonical spec whose content the diff
// changes, and how many there are. A pure move between the two canonical trees
// changes no rule, so it is left out: an added spec whose blob a spec deleted from
// the other tree carries. Each deletion answers for one addition, so a copy of the
// moved spec, a changed byte (a new blob) or a deletion with no counterpart still
// count.
//
// linked is the diff of the submodules whose pointer this diff moves (see
// linkedCanonicalDiff). A spec this diff deletes or adds that one of them adds or
// deletes with the same blob moved between repositories and is left out too, one
// for one. linked is never graded itself: each repository grades its own diff.
func changedCanonicalSpec(diff, linked []planbuild.DiffEntry) (string, int) {
	deleted := map[string][]int{} // tree + blob -> deleted entries not yet paired
	for i, entry := range diff {
		if tree := canonicalTree(entry.Path); tree != "" && entry.Status == "D" && entry.Blob != "" {
			deleted[tree+entry.Blob] = append(deleted[tree+entry.Blob], i)
		}
	}
	moved := map[int]bool{}
	for i, entry := range diff {
		tree := canonicalTree(entry.Path)
		if tree == "" || entry.Status != "A" || entry.Blob == "" {
			continue
		}
		other := "odd/specs/"
		if tree == other {
			other = "openspec/specs/"
		}
		if pending := deleted[other+entry.Blob]; len(pending) > 0 {
			moved[i], moved[pending[0]] = true, true
			deleted[other+entry.Blob] = pending[1:]
		}
	}
	// Only the submodules' net balance per blob can answer: their own moves
	// between canonical trees add and delete the same blob and leave nothing over.
	net := map[string]int{} // blob -> linked canonical additions minus deletions
	for _, entry := range linked {
		if canonicalTree(entry.Path) == "" || entry.Blob == "" {
			continue
		}
		switch entry.Status {
		case "A":
			net[entry.Blob]++
		case "D":
			net[entry.Blob]--
		}
	}
	for i, entry := range diff {
		if moved[i] || canonicalTree(entry.Path) == "" || entry.Blob == "" {
			continue
		}
		switch {
		case entry.Status == "D" && net[entry.Blob] > 0:
			net[entry.Blob]--
			moved[i] = true
		case entry.Status == "A" && net[entry.Blob] < 0:
			net[entry.Blob]++
			moved[i] = true
		}
	}
	first, count := "", 0
	for i, entry := range diff {
		if moved[i] || canonicalTree(entry.Path) == "" {
			continue
		}
		if count == 0 {
			first = entry.Path
		}
		count++
	}
	return first, count
}

// linkedCanonicalDiff is the committed diff of every checked-out submodule whose
// pointer the diff moves, read only when the project keeps canonical specs per
// repository (artifact_scope = "subrepo") and repoRoot is its superproject. Under
// any other scope the superproject is the one artifact root, so a spec leaving it
// for a submodule is still a change. A submodule that cannot be read contributes
// nothing, so its side of a move is never assumed.
func linkedCanonicalDiff(repoRoot string, diff []planbuild.DiffEntry) []planbuild.DiffEntry {
	scope := planbuild.ResolveScope(repoRoot)
	if scope.Artifact != planbuild.ArtifactScopeSubrepo || !scope.Superproject {
		return nil
	}
	var linked []planbuild.DiffEntry
	for _, entry := range diff {
		if entry.OldCommit == "" {
			continue
		}
		if entries, ok := planbuild.SubmoduleDiffEntries(repoRoot, entry); ok {
			linked = append(linked, entries...)
		}
	}
	return linked
}

// changeArchived reports whether the change already has an archive entry. The
// archive happens before the pull request, inside `ai-specs changes finish`,
// which promotes and verifies the delta while it still exists; an archived
// change is closed, so its canonical edits were verified by that step and R-a
// has nothing left to prove. Only the entry's presence is read — never the
// manifest's content, which stays a human record.
func changeArchived(repoRoot, mode, change string) bool {
	entry := planbuild.ArchiveEntry(repoRoot, mode, change)
	if entry == "" {
		return false
	}
	info, err := os.Lstat(entry)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

// deltaInDiff reports whether the diff contributes a delta of the change: a path
// under its specs/ folder, active or archived, that this diff adds or modifies.
// A deleted or renamed-away delta proves nothing, and neither does one that
// merely sits in the tree.
func deltaInDiff(mode, change string, diff []planbuild.DiffEntry) bool {
	for _, entry := range diff {
		if !entry.Adds() || !strings.HasSuffix(entry.Path, ".md") {
			continue
		}
		if rest := changeRelative(mode, change, entry.Path); len(rest) >= 2 && rest[0] == "specs" {
			return true
		}
	}
	return false
}

// planInDiff reports whether the diff contributes the plan of the change, active
// or archived. A committed plan of an earlier change never counts (S17).
func planInDiff(change string, diff []planbuild.DiffEntry) bool {
	for _, entry := range diff {
		if !entry.Adds() {
			continue
		}
		if rest := changeRelative(planbuild.ModeOpenspec, change, entry.Path); len(rest) == 1 && rest[0] == "tasks.md" {
			return true
		}
	}
	return false
}

// changeRelative splits a diff path of the mode's change tree into the segments
// after the change folder, accepting the active folder, an archive entry named
// after the change and a dated archive entry of it. nil when the path belongs to
// another change.
func changeRelative(mode, change, rel string) []string {
	base := "openspec/changes/"
	if mode == planbuild.ModeOdd {
		base = "odd/changes/"
	}
	if !strings.HasPrefix(rel, base) {
		return nil
	}
	parts := strings.Split(strings.TrimPrefix(rel, base), "/")
	archived := parts[0] == "archive"
	if archived {
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return nil
	}
	if parts[0] != change {
		// A date-prefixed name is the archive convention only: beneath archive/ it
		// pairs with the change by suffix, while anywhere else it names a different
		// change and must never answer for this one (R1-001).
		if !archived {
			return nil
		}
		dated := datedArchiveRe.FindStringSubmatch(parts[0])
		if dated == nil || dated[2] != change {
			return nil
		}
	}
	return parts[1:]
}

// matchesHighRisk matches one repository-relative path against one declared
// pattern: a trailing `/**` covers everything under that prefix, anything else
// is a shell-style match of the whole path.
func matchesHighRisk(pattern, rel string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return strings.HasPrefix(rel, prefix+"/")
	}
	matched, err := path.Match(pattern, rel)
	return err == nil && matched
}

// firstMatch names the first matching path and how many matched in total.
func firstMatch(entries []planbuild.DiffEntry, match func(planbuild.DiffEntry) bool) (string, int) {
	first, count := "", 0
	for _, entry := range entries {
		if !match(entry) {
			continue
		}
		if count == 0 {
			first = entry.Path
		}
		count++
	}
	return first, count
}

// andMore names the paths a blocker does not list one by one.
func andMore(count int) string {
	if count < 2 {
		return ""
	}
	return fmt.Sprintf(" (and %d more)", count-1)
}

// validGitRef keeps a ref-shaped value from reaching git as an option.
func validGitRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return false
	}
	return !strings.ContainsAny(ref, " \t\r\n")
}
