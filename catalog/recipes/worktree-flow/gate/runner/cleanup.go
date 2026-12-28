package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
	"ai-specs.dev/worktree-gate/shared"
)

// cleanupConfig is intentionally independent from the pre-tool-use gate config.
// The cleanup command is destructive and therefore defaults to a fail-closed
// implementation when its verified binary is unavailable at the launcher.
type cleanupConfig struct {
	worktreesDir      string
	baseBranch        string
	integrationBranch string
	protected         map[string]struct{}
	dryRun            bool
	topology          string
	scopes            []string
	hints             *hostHints
}

type repoPass struct {
	root       string
	modulePath string
}

type worktreeRecord struct {
	path   string
	sha    string
	branch string
}

// protectedBranchSet returns the hard-coded names plus all configured branch
// names. A map makes membership checks cheap and removes duplicate aliases.
func protectedBranchSet(baseBranch, integrationBranch string) map[string]struct{} {
	protected := map[string]struct{}{
		"main":        {},
		"master":      {},
		"development": {},
		"staging":     {},
	}
	for _, name := range []string{baseBranch, integrationBranch} {
		if name = strings.TrimSpace(name); name != "" {
			protected[name] = struct{}{}
		}
	}
	return protected
}

func newCleanupConfig(superRoot string, worktreesDir, base, integration, topology string, dryRun bool, scopes []string) cleanupConfig {
	if worktreesDir == "" {
		worktreesDir = ".worktrees"
	}
	if topology == "" {
		topology = "auto"
	}
	if base == "" {
		base = integration
	}
	if integration == "" {
		integration = base
	}
	return cleanupConfig{
		worktreesDir:      filepath.Clean(worktreesDir),
		baseBranch:        base,
		integrationBranch: integration,
		protected:         protectedBranchSet(base, integration),
		dryRun:            dryRun,
		topology:          topology,
		scopes:            append([]string(nil), scopes...),
	}
}

func isProtectedBranch(protected map[string]struct{}, branch string) bool {
	_, ok := protected[strings.TrimSpace(branch)]
	return ok
}

func refuseProtected(kind, branch string) error {
	return fmt.Errorf("worktree-cleanup: refusing destructive cleanup of protected branch %q before %s", branch, kind)
}

// assertDeletable is called immediately before each destructive wrapper. Do
// not move this check to classification: callers can observe repository state
// between classification and deletion, and protected heads must stay protected
// even under that race.
func assertDeletable(kind, branch string, protected map[string]struct{}) error {
	if isProtectedBranch(protected, branch) {
		return refuseProtected(kind, branch)
	}
	return nil
}

func formatCleanupStatus(w io.Writer, format string, args ...interface{}) {
	fmt.Fprintf(w, format+"\n", args...)
}

func cleanupPath(root, dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(root, filepath.Clean(dir))
}

// parseWorktreePorcelain preserves branch names and paths exactly as Git emits
// them. Git worktree porcelain records are line-oriented for metadata; paths
// are only used after Git has already delimited the record.
func parseWorktreePorcelain(text string) []worktreeRecord {
	var records []worktreeRecord
	var current worktreeRecord
	flush := func() {
		if current.path != "" {
			records = append(records, current)
		}
		current = worktreeRecord{}
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			current.path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "HEAD "):
			current.sha = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch refs/heads/"):
			current.branch = strings.TrimPrefix(line, "branch refs/heads/")
		case line == "detached":
			current.branch = ""
		}
	}
	flush()
	return records
}

func worktreeRecords(root string) []worktreeRecord {
	return parseWorktreePorcelain(git(root, "worktree", "list", "--porcelain"))
}

func resolveBaseCandidatesCleanup(repoRoot, base string) []string {
	var candidates []string
	seen := map[string]struct{}{}
	emit := func(ref string) {
		if ref == "" {
			return
		}
		if _, ok := seen[ref]; ok {
			return
		}
		if gitMemo(repoRoot, "rev-parse", "--verify", "--quiet", ref) == "" {
			return
		}
		seen[ref] = struct{}{}
		candidates = append(candidates, ref)
	}

	// A tag with the same name would win over the branch and prove merges it never had.
	if gitMemo(repoRoot, "rev-parse", "--verify", "--quiet", "refs/tags/"+base) != "" {
		emit("refs/heads/" + base)
	} else {
		emit(base)
	}
	upstream := git(repoRoot, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", base+"@{u}")
	emit(upstream)
	configuredRemote := git(repoRoot, "config", "--get", "branch."+base+".remote")
	configuredResolved := false
	if configuredRemote != "" {
		ref := "refs/remotes/" + configuredRemote + "/" + base
		if gitMemo(repoRoot, "rev-parse", "--verify", "--quiet", ref) != "" {
			configuredResolved = true
			emit(ref)
		}
	}
	if !configuredResolved && git(repoRoot, "config", "--get", "remote.origin.url") != "" {
		emit("refs/remotes/origin/" + base)
	}
	return candidates
}

func candidateHasMergedTipCleanup(repoRoot, sha, candidate string) bool {
	return runGit(repoRoot, "merge-base", "--is-ancestor", sha, candidate) == nil
}

func candidateHasPatchEquivalenceCleanup(repoRoot, sha, candidate string) bool {
	if strings.TrimSpace(git(repoRoot, "rev-list", candidate+".."+sha)) == "" {
		return false
	}
	cherry := git(repoRoot, "cherry", candidate, sha)
	if cherry == "" {
		return false
	}
	for _, line := range strings.Split(cherry, "\n") {
		if strings.HasPrefix(line, "+") {
			return false
		}
	}
	// Matches the Bash reference exactly: the per-commit `git cherry` proof
	// stands on its own here. A reverted squash is already rejected at the
	// cherry step, because the individual commits' patch-ids no longer match
	// anything reachable. Standalone tree equivalence remains the third,
	// independent term of the local-proof chain in isMergedWithCandidates, as in
	// the reference.
	return true
}

func candidateHasCombinedPatchEquivalenceCleanup(repoRoot, sha, candidate string) bool {
	common := git(repoRoot, "merge-base", candidate, sha)
	if common == "" {
		return false
	}
	branchPatch := directPatchID(repoRoot, common, sha)
	candidatePatch := directPatchID(repoRoot, common, candidate)
	return branchPatch != "" && branchPatch == candidatePatch
}

func directPatchID(repoRoot, from, to string) string {
	// Use an OS pipe rather than a shell so repository paths and Git output are
	// never re-parsed by a command interpreter.
	cmd := newGitCommand(repoRoot, "diff", "--no-ext-diff", "--binary", from, to)
	patch, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	if err := cmd.Start(); err != nil {
		return ""
	}
	patchBytes, readErr := io.ReadAll(patch)
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil {
		return ""
	}
	pid := execPatchID(patchBytes)
	return pid
}

// candidateHasSquashCommitCleanup proves a host squash merge from git state
// alone, so it holds on any hosting provider, with or without a provider CLI: one non-merge
// commit the base gained since the fork point carries exactly the branch's
// combined patch (`git patch-id --stable` of merge-base..tip). That covers a
// squash committed straight onto the target and one landed behind a merge
// commit. A base commit carrying the inverse patch means the squash was
// reverted, so the work is not integrated and the proof fails closed; a squash
// edited while merging matches nothing and is left to provider evidence. A
// matching commit only counts once the base provably took it: see
// squashCommitIncorporated.
func candidateHasSquashCommitCleanup(repoRoot, sha, candidate string) bool {
	common := git(repoRoot, "merge-base", candidate, sha)
	if common == "" || common == sha {
		return false
	}
	forward := directPatchID(repoRoot, common, sha)
	reverse := directPatchID(repoRoot, sha, common)
	if forward == "" || reverse == "" {
		return false
	}
	var matches []string
	for _, c := range commitPatchIDs(repoRoot, common, candidate) {
		if c.patchID == reverse {
			return false
		}
		if c.patchID == forward {
			matches = append(matches, c.commit)
		}
	}
	for _, commit := range matches {
		if squashCommitIncorporated(repoRoot, common, sha, commit, candidate) {
			return true
		}
	}
	return false
}

// squashCommitIncorporated proves the base took commit's change. The history
// common..candidate also holds side-branch commits whose content a merge
// discarded (`git merge -s ours`), so a matching patch-id alone proves nothing.
// A commit on the base's first-parent chain is the base's own change. Otherwise
// the first first-parent commit that reaches it is the merge that brought it in,
// and that merge must keep commit's content at every path the branch changed;
// anything else is doubt, and doubt keeps the candidate.
func squashCommitIncorporated(repoRoot, common, sha, commit, candidate string) bool {
	paths := gitRawBytes(repoRoot, "diff", "--no-ext-diff", "--name-only", "-z", "--no-renames", common, sha)
	if len(paths) == 0 {
		return false
	}
	for _, step := range strings.Fields(git(repoRoot, "rev-list", "--first-parent", "--reverse", common+".."+candidate)) {
		if step == commit {
			return true
		}
		if !candidateHasMergedTipCleanup(repoRoot, commit, step) {
			continue
		}
		for _, path := range bytes.Split(paths, []byte{0}) {
			if len(path) == 0 {
				continue
			}
			want, wantOK := treeEntry(repoRoot, commit, string(path))
			got, gotOK := treeEntry(repoRoot, step, string(path))
			if want != got || wantOK != gotOK {
				return false
			}
		}
		return true
	}
	return false
}

type commitPatchID struct {
	patchID string
	commit  string
}

// commitPatchIDs returns the stable patch-id of every non-merge commit in
// from..to, with the commit it belongs to. Any git failure yields none, which
// proves nothing.
func commitPatchIDs(repoRoot, from, to string) []commitPatchID {
	log := gitRawBytes(repoRoot, "log", "-p", "--no-merges", "--no-ext-diff", "--no-color", "--binary", from+".."+to)
	if len(log) == 0 {
		return nil
	}
	cmd := exec.Command("git", "patch-id", "--stable")
	cmd.Stdin = bytes.NewReader(log)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var ids []commitPatchID
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			ids = append(ids, commitPatchID{patchID: fields[0], commit: fields[1]})
		}
	}
	return ids
}

func candidateHasCombinedTreeEquivalenceCleanup(repoRoot, sha, candidate string) bool {
	common := git(repoRoot, "merge-base", candidate, sha)
	if common == "" {
		return false
	}
	paths := gitRawBytes(repoRoot, "diff", "--no-ext-diff", "--name-only", "-z", "--no-renames", common, sha)
	if len(paths) == 0 {
		return false
	}
	count := 0
	for _, path := range bytes.Split(paths, []byte{0}) {
		if len(path) == 0 {
			continue
		}
		count++
		branchEntry, ok := treeEntry(repoRoot, sha, string(path))
		if !ok {
			return false
		}
		candidateEntry, ok := treeEntry(repoRoot, candidate, string(path))
		if !ok || branchEntry != candidateEntry {
			return false
		}
	}
	return count > 0
}

// isMergedWithCandidates runs the local proofs against every already-resolved
// base candidate. The candidate list is passed in so a single pass resolves the
// base spellings once and evaluates both the local proofs and the provider merge
// evidence against the same set.
func isMergedWithCandidates(repoRoot, sha string, candidates []string) bool {
	for _, candidate := range candidates {
		if candidateHasMergedTipCleanup(repoRoot, sha, candidate) {
			return true
		}
	}
	for _, candidate := range candidates {
		if candidateHasPatchEquivalenceCleanup(repoRoot, sha, candidate) ||
			candidateHasCombinedPatchEquivalenceCleanup(repoRoot, sha, candidate) ||
			candidateHasSquashCommitCleanup(repoRoot, sha, candidate) ||
			candidateHasCombinedTreeEquivalenceCleanup(repoRoot, sha, candidate) {
			return true
		}
	}
	return false
}

func treeEntry(repoRoot, revision, path string) (string, bool) {
	cmd := newGitCommand(repoRoot, "ls-tree", revision, "--", path)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	entry := bytes.TrimSpace(out)
	if len(entry) == 0 {
		return "", false
	}
	return string(entry), true
}

func branchHeldByWorktree(records []worktreeRecord, branch, except string) bool {
	for _, record := range records {
		if record.branch == branch && filepath.Clean(record.path) != filepath.Clean(except) {
			return true
		}
	}
	return false
}

// cleanupTargets reads the open integration targets recorded for this clone, by
// branch. An absent or unreadable store yields none: such a branch keeps the
// project default, and an unreadable store already fails the close that precedes
// every removal.
func cleanupTargets(repoRoot string) map[string]string {
	common := RealPath(gitCommon(repoRoot))
	if common == "" {
		return nil
	}
	file, _, err := ledger.LedgerAt(common).Load()
	if err != nil {
		return nil
	}
	targets := map[string]string{}
	for _, t := range file.Worktree.OpenTargets() {
		if t.CommonDir == common {
			targets[t.Branch] = t.Target
		}
	}
	return targets
}

// closeLedgerBeforeRemoval closes the single open ledger item matching the
// repository's common dir and the candidate branch, at archive-close.
//
// This is the automatic VCS-boundary close: it is independent of SDD, ODD, or a
// named agent workflow, and it makes no provider or network call. Cleanup knows
// only the common dir and the branch, so the ledger matches on those two fields
// and ignores any stored change slug. A missing or already-closed item is a
// no-op. An identity, store, or write failure returns an error so the caller
// preserves the candidate: fail closed for destructive cleanup. Dry-run never
// mutates the ledger, and a protected branch is never a cleanup candidate, so
// neither is closed here.
func closeLedgerBeforeRemoval(repoRoot, branch string, cfg cleanupConfig, out io.Writer) error {
	if cfg.dryRun || branch == "" || isProtectedBranch(cfg.protected, branch) {
		return nil
	}
	common := RealPath(gitCommon(repoRoot))
	if common == "" {
		return fmt.Errorf("worktree-cleanup: ledger identity unavailable for %q; refusing removal", branch)
	}
	outcome, reports, err := ledger.CloseBranchItem(ledger.LedgerAt(common), common, branch, ledger.CheckpointArchiveClose, time.Now())
	// The migration and backup warnings are part of the close's answer: a row that
	// was handed forward, or a backup that could not be written, is reported rather
	// than silently discarded (L12.7).
	reports.Note(out, "worktree-cleanup")
	if err != nil {
		return fmt.Errorf("worktree-cleanup: ledger close for %q failed: %w", branch, err)
	}
	if outcome.Applied {
		formatCleanupStatus(out, "closed ledger item for %s", branch)
	}
	return nil
}

func removeWorktreeCleanup(repoRoot string, record worktreeRecord, displayName string, cfg cleanupConfig, all []worktreeRecord, out io.Writer) error {
	if err := assertDeletable("worktree removal", record.branch, cfg.protected); err != nil {
		return err
	}
	if branchHeldByWorktree(all, record.branch, record.path) {
		return fmt.Errorf("worktree-cleanup: refusing worktree removal for branch %q: another worktree still holds it", record.branch)
	}
	if cfg.dryRun {
		formatCleanupStatus(out, "would remove %s", displayName)
		return nil
	}
	args := []string{"worktree", "remove", record.path}
	// Git refuses to remove a checkout that holds submodules even when they are
	// clean, so --force is needed there. The submodule proof is re-run right before
	// that forced removal rather than trusted from classification.
	subs, err := submodulePaths(record.path)
	if err != nil {
		return fmt.Errorf("worktree-cleanup: submodule listing for %q failed; refusing removal: %w", record.path, err)
	}
	if len(subs) > 0 {
		// --force also drops the worktree's own changes, which a plain removal refuses,
		// so the worktree's status is re-proven clean here as well as its submodules.
		status, statusErr := newGitCommand(record.path, "status", "--porcelain", "--untracked-files=all").Output()
		if statusErr != nil || len(bytes.TrimSpace(status)) > 0 || submodulesUnintegrated(subs) {
			return fmt.Errorf("worktree-cleanup: refusing worktree removal for %q: a submodule holds uncommitted or unpushed work", record.path)
		}
		args = []string{"worktree", "remove", "--force", record.path}
	}
	if err := runGit(repoRoot, args...); err != nil {
		return fmt.Errorf("worktree-cleanup: worktree remove %q failed: %w", record.path, err)
	}
	return nil
}

// submodulePaths lists the initialized submodules of a checkout, nested ones
// included, as absolute paths. An error means the set is unknown, not empty.
func submodulePaths(worktree string) ([]string, error) {
	// No .gitmodules means no registered submodule, so there is nothing to list and
	// the shell-script `git submodule` need not run.
	if _, err := os.Stat(filepath.Join(worktree, ".gitmodules")); os.IsNotExist(err) {
		return nil, nil
	}
	var paths []string
	var walk func(repo string) error
	walk = func(repo string) error {
		rels, err := initializedGitlinks(repo)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			sub := filepath.Join(repo, rel)
			paths = append(paths, sub)
			if err := walk(sub); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(worktree); err != nil {
		return nil, err
	}
	return paths, nil
}

// initializedGitlinks lists, relative to repo, the submodules its index registers
// whose checkout exists. The listing is NUL-delimited so a path with spaces stays
// whole; an uninitialized submodule has no checkout to lose and is skipped.
func initializedGitlinks(repo string) ([]string, error) {
	out, err := newGitCommand(repo, "ls-files", "-z", "--stage").Output()
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range bytes.Split(out, []byte{0}) {
		meta, path, ok := bytes.Cut(entry, []byte{'\t'})
		// A conflicted gitlink has one entry per stage; the index is sorted, so
		// repeats are adjacent.
		if !ok || !bytes.HasPrefix(meta, []byte("160000 ")) || (len(paths) > 0 && paths[len(paths)-1] == string(path)) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(repo, string(path), ".git")); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		paths = append(paths, string(path))
	}
	return paths, nil
}

// submodulesUnintegrated reports whether any submodule may hold work that deleting
// its git dir would lose: uncommitted or untracked changes, a stash, or a commit
// on HEAD or a local branch that no remote-tracking ref contains. Anything git
// cannot answer counts as unintegrated (fail closed).
func submodulesUnintegrated(subs []string) bool {
	for _, sub := range subs {
		// --untracked-files=all overrides status.showUntrackedFiles=no, which would
		// otherwise hide a new file from every clean check before a forced removal.
		status, err := newGitCommand(sub, "status", "--porcelain", "--untracked-files=all").Output()
		if err != nil || len(bytes.TrimSpace(status)) > 0 {
			return true
		}
		// A stash entry is never pushed, so any entry is work the removal would lose.
		stash, err := newGitCommand(sub, "for-each-ref", "--count=1", "refs/stash").Output()
		if err != nil || len(bytes.TrimSpace(stash)) > 0 {
			return true
		}
		// Its linked worktrees keep their git dirs inside this one.
		if len(worktreeRecords(sub)) > 1 {
			return true
		}
		unpushed, err := newGitCommand(sub, "rev-list", "-n", "1", "HEAD", "--branches", "--not", "--remotes").Output()
		if err != nil || len(bytes.TrimSpace(unpushed)) > 0 {
			return true
		}
	}
	return false
}

// worktreeSubmodulesUnsafe is the classification form: submodules that cannot be
// listed or proven integrated make the worktree dirty.
func worktreeSubmodulesUnsafe(worktree string) bool {
	subs, err := submodulePaths(worktree)
	return err != nil || submodulesUnintegrated(subs)
}

func removeLocalBranchCleanup(repoRoot string, record worktreeRecord, cfg cleanupConfig, out io.Writer) error {
	if err := assertDeletable("local branch deletion", record.branch, cfg.protected); err != nil {
		return err
	}
	if branchHeldByWorktree(worktreeRecords(repoRoot), record.branch, "") {
		return fmt.Errorf("worktree-cleanup: refusing local deletion for branch %q: a worktree still holds it", record.branch)
	}
	if cfg.dryRun {
		return nil
	}
	if tip := git(repoRoot, "rev-parse", "--verify", "--quiet", "refs/heads/"+record.branch); tip != record.sha {
		return fmt.Errorf("worktree-cleanup: refusing local deletion for branch %q: it is no longer at the commit that was checked", record.branch)
	}
	if err := assertDeletable("local branch deletion", record.branch, cfg.protected); err == nil {
		if err := runGit(repoRoot, "branch", "-d", record.branch); err == nil {
			return nil
		}
	} else {
		return err
	}
	if err := assertDeletable("forced local branch deletion", record.branch, cfg.protected); err != nil {
		return err
	}
	if err := runGit(repoRoot, "branch", "-D", record.branch); err != nil {
		return fmt.Errorf("worktree-cleanup: local branch deletion %q failed: %w", record.branch, err)
	}
	return nil
}

func remoteForBranch(repoRoot, branch string) string {
	if remote := git(repoRoot, "config", "--get", "branch."+branch+".remote"); remote != "" && remote != "." {
		return remote
	}
	if git(repoRoot, "config", "--get", "remote.origin.url") != "" {
		return "origin"
	}
	return ""
}

func requirePrimaryCleanupCheckout(root string) error {
	if root == "" {
		return fmt.Errorf("worktree-cleanup: current repository root is unavailable")
	}
	gitDir := git(root, "rev-parse", "--absolute-git-dir")
	common := gitCommon(root)
	if gitDir == "" || common == "" || RealPath(gitDir) != common {
		return fmt.Errorf("worktree-cleanup: run cleanup from the main repository worktree; linked worktrees are not allowed")
	}
	return nil
}

type localBranchRecord struct {
	branch string
	sha    string
}

// localBranchRecordsCleanup enumerates every local branch explicitly. The NUL
// delimiters keep branch names and object ids independent of line splitting.
func localBranchRecordsCleanup(repoRoot string) []localBranchRecord {
	raw := gitRawBytes(repoRoot, "for-each-ref", "--format=%(refname:lstrip=2)%00%(objectname)%00", "refs/heads/")
	fields := bytes.Split(raw, []byte{0})
	var records []localBranchRecord
	for i := 0; i+1 < len(fields); i += 2 {
		branch := strings.TrimSpace(string(fields[i]))
		sha := strings.TrimSpace(string(fields[i+1]))
		if branch == "" || sha == "" {
			continue
		}
		records = append(records, localBranchRecord{branch: branch, sha: sha})
	}
	return records
}

// ghPRRecord is the minimal shape read from
// `gh pr list --json headRefOid,mergeCommit`.
type ghPRRecord struct {
	HeadRefOID  string `json:"headRefOid"`
	MergeCommit *struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
}

// ghMergeCommitsCleanup reads host merge commits recorded for a branch via
// the shared ghMergeProbe implementation.
func ghMergeCommitsCleanup(repoRoot, branch, sha string) []string {
	return ghMergeProbe{}.mergeCommits(repoRoot, branch, sha)
}

// mergeCommitInCandidates proves one provider merge commit is reachable from any
// already-resolved base candidate. An unknown or unrelated revision proves
// nothing.
func mergeCommitInCandidates(repoRoot, oid string, candidates []string) bool {
	for _, candidate := range candidates {
		if candidateHasMergedTipCleanup(repoRoot, oid, candidate) {
			return true
		}
	}
	return false
}

// deliveryMergedCleanup proves a branch merged from its delivery record (S8): the
// record's merged_sha is in a base candidate and its approved_head_sha is exactly the tip
// being removed. A missing record, a moved tip, or a merged_sha outside base proves
// nothing, and an unreadable ledger proves nothing. It reads the ledger and local git
// only: no provider CLI and no network.
func deliveryProviderHintCleanup(repoRoot, branch string) string {
	common := RealPath(gitCommon(repoRoot))
	if common == "" || branch == "" {
		return ""
	}
	record, ok, err := ledger.ReadDelivery(ledger.LedgerAt(common), branch)
	if err != nil || !ok {
		return ""
	}
	return record.Provider
}

func deliveryMergedCleanup(repoRoot, branch, sha string, candidates []string) bool {
	common := RealPath(gitCommon(repoRoot))
	if common == "" || branch == "" || sha == "" {
		return false
	}
	record, ok, err := ledger.ReadDelivery(ledger.LedgerAt(common), branch)
	if err != nil || !ok || record.MergedSHA == "" || record.ApprovedHeadSHA != sha {
		return false
	}
	for _, candidate := range candidates {
		if candidateHasMergedTipCleanup(repoRoot, record.MergedSHA, candidate) {
			return true
		}
	}
	return false
}

// mergeEvidenceWorktreeObservation fills the merge fields of a normalized
// observation. It short-circuits before provider acquisition whenever the port
// can already decide, so a detached or dirty candidate — and a locally-proven
// merge — never reaches the network.
//
// There is deliberately no path-presence fallback. Proving that a same-named
// file exists on the base is not proof that this branch's work landed: two
// commits can touch the same path with entirely different content and never
// meet. A sound version of that check is exactly
// candidateHasCombinedTreeEquivalenceCleanup, already run above. A merge that
// cannot be proven is preserved: refuse rather than guess.
func mergeEvidenceWorktreeObservation(repoRoot, branch, sha string, candidates []string, obs ledger.WorktreeObservation) ledger.WorktreeObservation {
	if obs.Detached || obs.Dirty {
		return obs
	}
	obs.OwnCommits = branchHasOwnCommits(repoRoot, branch, sha)
	obs.LocalMerged = isMergedWithCandidates(repoRoot, sha, candidates)
	if obs.LocalMerged {
		return obs
	}
	// The delivery record is provider-neutral evidence and needs no network, so it is
	// read before any provider acquisition below (S8).
	obs.DeliveryMerged = deliveryMergedCleanup(repoRoot, branch, sha, candidates)
	if obs.DeliveryMerged {
		return obs
	}
	// Every returned commit is already bound to this candidate's tip, so the
	// first reported commit is recorded even when it is not in base; the port
	// then evaluates the observed evidence rather than a pre-digested boolean.
	for _, oid := range vcsMergeCommitsCleanup(repoRoot, deliveryProviderHintCleanup(repoRoot, branch), branch, sha) {
		if mergeCommitInCandidates(repoRoot, oid, candidates) {
			obs.PRMergeCommit, obs.MergeCommitInBase = oid, true
			return obs
		}
		if obs.PRMergeCommit == "" {
			obs.PRMergeCommit = oid
		}
	}
	return obs
}

// linkedWorktreeObservationCleanup gathers the facts the Worktree port needs for
// a linked worktree candidate: detached, then dirty, then merge evidence. The
// order is the evaluation order, so the expensive proofs and the provider call
// only run for a candidate that could actually be cleaned.
func linkedWorktreeObservationCleanup(repoRoot string, record worktreeRecord, candidates []string) ledger.WorktreeObservation {
	obs := ledger.WorktreeObservation{Detached: record.branch == ""}
	if obs.Detached {
		return obs
	}
	// A submodule can hold work the superproject status cannot see, such as a local
	// branch that no remote has while HEAD sits on a pushed commit. That is dirty.
	obs.Dirty = strings.TrimSpace(git(record.path, "status", "--porcelain", "--untracked-files=all")) != "" || worktreeSubmodulesUnsafe(record.path)
	obs = mergeEvidenceWorktreeObservation(repoRoot, record.branch, record.sha, candidates, obs)
	obs.OwnCommits = obs.OwnCommits && worktreeReachedTip(record.path, record.sha)
	return obs
}

// containedWorktree returns, relative to worktree, another linked worktree inside
// it, of this repository or of a submodule. Removing the outer one would delete it,
// and an ignored directory never shows in its status. A directory that cannot be
// read is reported too.
func containedWorktree(worktree string) string {
	found := ""
	_ = filepath.WalkDir(worktree, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			found = path
			return filepath.SkipAll
		}
		if entry.Name() != ".git" || filepath.Dir(path) == filepath.Clean(worktree) {
			return nil
		}
		if entry.IsDir() {
			return filepath.SkipDir
		}
		// A submodule's gitfile points at .../modules/<name> instead.
		gitDir := git(filepath.Dir(path), "rev-parse", "--absolute-git-dir")
		if gitDir == "" || gitDir != gitCommonFresh(filepath.Dir(path), git) {
			found = filepath.Dir(path)
			return filepath.SkipAll
		}
		return nil
	})
	if rel, err := filepath.Rel(worktree, found); found != "" && err == nil {
		return rel
	}
	return found
}

// staleBranchObservationCleanup gathers the facts for a local branch with no
// worktree. Such a branch is never detached and has no working tree to dirty,
// so it goes straight to the merge evidence.
func staleBranchObservationCleanup(repoRoot string, record localBranchRecord, candidates []string) ledger.WorktreeObservation {
	return mergeEvidenceWorktreeObservation(repoRoot, record.branch, record.sha, candidates, ledger.WorktreeObservation{})
}

// removeRemoteBranchCleanup deletes the remote branch only when the verdict
// computed here holds: the remote base has the live tip in its history, or, after a
// squash or a rebase, has the work of a tip that is the checked commit and that this
// clone created and published. kept means the branch stays for a later pass, so the
// caller must keep the local one too.
func removeRemoteBranchCleanup(repoRoot string, record worktreeRecord, remote, base string, cfg cleanupConfig, out io.Writer) (kept bool, err error) {
	if err := assertDeletable("remote branch deletion", record.branch, cfg.protected); err != nil {
		return false, err
	}
	if branchHeldByWorktree(worktreeRecords(repoRoot), record.branch, "") {
		return false, fmt.Errorf("worktree-cleanup: refusing remote deletion for branch %q: a worktree still holds it", record.branch)
	}
	if remote == "" {
		formatCleanupStatus(out, "skipped %s (no remote)", record.branch)
		return false, nil
	}
	if cfg.dryRun {
		formatCleanupStatus(out, "would delete remote %s/%s", remote, record.branch)
		return false, nil
	}
	keep := func(reason string) (bool, error) {
		formatCleanupStatus(out, "kept %s/%s and local %s (%s)", remote, record.branch, record.branch, reason)
		return true, nil
	}
	if pushesElsewhere(repoRoot, remote) {
		return keep(remote + " does not push to the one URL it reads")
	}
	tip, err := remoteBranchTip(repoRoot, remote, record.branch)
	if err != nil {
		return false, fmt.Errorf("worktree-cleanup: remote verification %s/%s failed: %w", remote, record.branch, err)
	}
	// A remote branch that is already gone is the goal state, not a failure.
	// Someone deleting it through the host's UI is ordinary, and treating that
	// as an error used to abort the entire cleanup pass.
	if tip == "" {
		formatCleanupStatus(out, "remote %s/%s already absent", remote, record.branch)
		return false, nil
	}
	reason := ""
	switch {
	case remoteBaseContains(repoRoot, remote, base, tip):
		// Merged for good: no commit is lost, whoever pushed them.
	case tip != record.sha:
		reason = "remote tip is not the commit that was checked"
	case !publishedFromHere(repoRoot, remote, record.branch, tip):
		reason = "no proof that every push to it came from this clone"
	default:
		if reason, err = remoteBaseKeepReason(repoRoot, record, remote, base); err != nil {
			return false, err
		}
	}
	if reason != "" {
		return keep(reason)
	}
	if err := assertDeletable("remote branch deletion", record.branch, cfg.protected); err != nil {
		return false, err
	}
	// The lease makes the remote refuse if anyone pushed since the verdict.
	ref := "refs/heads/" + record.branch
	if err := runGit(repoRoot, "push", "--force-with-lease="+ref+":"+tip, remote, ":"+ref); err != nil {
		return false, fmt.Errorf("worktree-cleanup: remote deletion %s/%s failed: %w", remote, record.branch, err)
	}
	if err := assertDeletable("remote deletion verification", record.branch, cfg.protected); err != nil {
		return false, err
	}
	survivor, err := remoteBranchTip(repoRoot, remote, record.branch)
	if err != nil {
		return false, fmt.Errorf("worktree-cleanup: remote verification %s/%s failed: %w", remote, record.branch, err)
	}
	if survivor != "" {
		return false, fmt.Errorf("worktree-cleanup: remote verification found surviving ref %s/%s", remote, record.branch)
	}
	formatCleanupStatus(out, "verified remote %s/%s absent", remote, record.branch)
	return false, nil
}

func cleanupOnePass(repoRoot, superRoot string, cfg cleanupConfig, out io.Writer) error {
	prefix := filepath.Clean(cleanupPath(superRoot, cfg.worktreesDir)) + string(filepath.Separator)
	records := worktreeRecords(repoRoot)
	base := cfg.baseBranch
	if base == "" {
		base = git(repoRoot, "symbolic-ref", "--quiet", "--short", "HEAD")
	}
	// The base spellings are resolved once per target for the whole pass: the
	// Worktree port evaluates local proofs and provider merge-commit evidence
	// against the same already-resolved candidate set. A branch with a recorded
	// integration target (T8b) is proven against that target, never the project
	// default; every recorded target is protected like the configured branches.
	targets := cleanupTargets(repoRoot)
	resolved := map[string][]string{}
	baseFor := func(branch string) string {
		if target, ok := targets[branch]; ok {
			return target
		}
		return base
	}
	candidatesFor := func(branch string) []string {
		b := baseFor(branch)
		if _, ok := resolved[b]; !ok {
			resolved[b] = resolveBaseCandidatesCleanup(repoRoot, b)
		}
		return resolved[b]
	}
	isTarget := map[string]bool{}
	if len(targets) > 0 {
		protected := map[string]struct{}{}
		for name := range cfg.protected {
			protected[name] = struct{}{}
		}
		for _, target := range targets {
			protected[target], isTarget[target] = struct{}{}, true
		}
		cfg.protected = protected
	}
	var failures []error
	// Branches the linked loop already acted on are not graded again this pass.
	handled := map[string]bool{}
	for _, record := range records {
		recordPath := filepath.Clean(record.path)
		if !strings.HasPrefix(recordPath+string(filepath.Separator), prefix) {
			continue
		}
		name := strings.TrimPrefix(recordPath, prefix)
		if isTarget[record.branch] {
			formatCleanupStatus(out, "skipped %s (integration target of an open branch)", name)
			continue
		}
		outcome := ledger.EvaluateWorktree(linkedWorktreeObservationCleanup(repoRoot, record, candidatesFor(record.branch)))
		if !outcome.Merged {
			if outcome.Reason == ledger.WorktreeReasonUnmerged {
				cfg.hints.add(repoRoot, record.branch)
			}
			formatCleanupStatus(out, "skipped %s (%s)", name, outcome.Reason)
			continue
		}
		handled[record.branch] = true
		if inner := containedWorktree(record.path); inner != "" {
			formatCleanupStatus(out, "skipped %s (contains the worktree %s)", name, inner)
			continue
		}
		// The marker is what lets a later pass finish the branch once the
		// worktree is gone, so it is recorded before anything is destroyed.
		if !cfg.dryRun {
			if err := markPendingCleanup(repoRoot, record.branch, record.sha, cfg.protected); err != nil {
				formatCleanupStatus(out, "failed %s (%v)", name, err)
				failures = append(failures, err)
				continue
			}
		}
		// The VCS-boundary close runs before the destructive removal: a ledger
		// store or write failure must preserve the candidate, not delete the work
		// the ledger just failed to record (fail closed for destructive cleanup).
		if err := closeLedgerBeforeRemoval(repoRoot, record.branch, cfg, out); err != nil {
			formatCleanupStatus(out, "failed %s (%v)", name, err)
			failures = append(failures, err)
			continue
		}
		remote := remoteForBranch(repoRoot, record.branch)
		// One candidate's failure must never abandon the rest of the pass.
		// spec.md: "it MUST not stop after the first candidate". Returning here
		// left every remaining eligible worktree unattempted and unreported —
		// no output line, no status, nothing to tell the caller they were
		// skipped. Record the failure, say so, and move on.
		if err := removeWorktreeCleanup(repoRoot, record, name, cfg, records, out); err != nil {
			formatCleanupStatus(out, "failed %s (%v)", name, err)
			failures = append(failures, err)
			continue
		}
		if cfg.dryRun {
			continue
		}
		// Remote deletion runs before local deletion, and the order is load
		// bearing. The remote step is the one that fails for reasons outside
		// this machine — an outage, a revoked token, a protected-branch rule.
		// Deleting the local branch first would destroy the only handle a
		// rerun has: worktree gone, branch gone, and the surviving remote
		// branch invisible to every later pass. Keeping the local branch
		// until the remote is provably gone makes the failure recoverable —
		// the stale-branch sweep below rediscovers it on the next run.
		kept, err := removeRemoteBranchCleanup(repoRoot, record, remote, baseFor(record.branch), cfg, out)
		if err != nil {
			formatCleanupStatus(out, "failed %s (%v)", name, err)
			failures = append(failures, err)
			continue
		}
		if kept {
			formatCleanupStatus(out, "removed worktree %s", name)
			continue
		}
		if err := removeLocalBranchCleanup(repoRoot, record, cfg, out); err != nil {
			formatCleanupStatus(out, "failed %s (%v)", name, err)
			failures = append(failures, err)
			continue
		}
		formatCleanupStatus(out, "removed %s", name)
	}
	// A branch can outlive its worktree when a pass removed the worktree but not
	// the branch. Only those, marked at their current tip, are retried here; any
	// other local branch is reported and never deleted.
	held := worktreeRecords(repoRoot)
	var keptMerged []string
	for _, local := range localBranchRecordsCleanup(repoRoot) {
		// The base itself is never a stale feature candidate, even when the
		// configured protected set is incomplete.
		if local.branch == base {
			continue
		}
		if handled[local.branch] || isProtectedBranch(cfg.protected, local.branch) || branchHeldByWorktree(held, local.branch, "") {
			continue
		}
		outcome := ledger.EvaluateWorktree(staleBranchObservationCleanup(repoRoot, local, candidatesFor(local.branch)))
		if !outcome.Merged {
			if outcome.Reason == ledger.WorktreeReasonUnmerged {
				cfg.hints.add(repoRoot, local.branch)
			}
			formatCleanupStatus(out, "skipped %s (%s)", local.branch, outcome.Reason)
			continue
		}
		ours := isPendingCleanup(repoRoot, local.branch, local.sha)
		if ours && cfg.dryRun {
			formatCleanupStatus(out, "would remove %s", local.branch)
			continue
		}
		if err := closeLedgerBeforeRemoval(repoRoot, local.branch, cfg, out); err != nil {
			formatCleanupStatus(out, "failed %s (%v)", local.branch, err)
			failures = append(failures, err)
			continue
		}
		if !ours {
			keptMerged = append(keptMerged, local.branch)
			continue
		}
		record := worktreeRecord{branch: local.branch, sha: local.sha}
		remote := remoteForBranch(repoRoot, local.branch)
		// Same ordering rule as the linked-worktree loop above: the local
		// branch is the retry handle, so it outlives the remote deletion.
		kept, err := removeRemoteBranchCleanup(repoRoot, record, remote, baseFor(local.branch), cfg, out)
		if err != nil {
			formatCleanupStatus(out, "failed %s (%v)", local.branch, err)
			failures = append(failures, err)
			continue
		}
		if kept {
			continue
		}
		if err := removeLocalBranchCleanup(repoRoot, record, cfg, out); err != nil {
			formatCleanupStatus(out, "failed %s (%v)", local.branch, err)
			failures = append(failures, err)
			continue
		}
		formatCleanupStatus(out, "removed %s", local.branch)
	}
	if len(keptMerged) > 0 {
		formatCleanupStatus(out, "kept merged branches without a worktree under %s: %s", cfg.worktreesDir, strings.Join(keptMerged, ", "))
	}
	// Reconcile open ledger rows whose local branch is already gone (for example,
	// deleted outside worktree-cleanup after merge). Close only when delivery or
	// VCS evidence bound to delivery.approved_head_sha proves merge into base;
	// otherwise report the row as stale with the explicit reconciliation commands.
	if common := RealPath(gitCommon(repoRoot)); common != "" {
		reconcileStaleLedgerRowsCleanup(repoRoot, common, base, cfg, candidatesFor, out, &failures)
	}
	if len(failures) > 0 {
		msgs := make([]string, 0, len(failures))
		for _, err := range failures {
			msgs = append(msgs, err.Error())
		}
		return fmt.Errorf("%s", strings.Join(msgs, "; "))
	}
	return nil
}

func cleanupShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func reconcileStaleLedgerRowsCleanup(repoRoot, common, base string, cfg cleanupConfig, candidatesFor func(string) []string, out io.Writer, failures *[]error) {
	loc := ledger.LedgerAt(common)
	file, _, err := loc.Load()
	if err != nil {
		return
	}
	liveLocal := map[string]bool{}
	for _, local := range localBranchRecordsCleanup(repoRoot) {
		liveLocal[local.branch] = true
	}
	for _, wt := range worktreeRecords(repoRoot) {
		if wt.branch != "" {
			liveLocal[wt.branch] = true
		}
	}
	deliveryByBranch := map[string]ledger.DeliveryRecord{}
	for _, rec := range file.Delivery.Items {
		deliveryByBranch[rec.Branch] = rec
	}
	seen := map[string]bool{}
	for _, item := range file.Worktree.Items {
		if item.Status != ledger.StatusOpen || item.Identity.CommonDir != common {
			continue
		}
		branch := item.Identity.Branch
		if branch == "" || branch == base || isProtectedBranch(cfg.protected, branch) || liveLocal[branch] || seen[branch] {
			continue
		}
		seen[branch] = true
		candidates := candidatesFor(branch)
		proofSHA, proofChoice := "", ""
		if rec, ok := deliveryByBranch[branch]; ok {
			if rec.MergedSHA != "" && mergeCommitInCandidates(repoRoot, rec.MergedSHA, candidates) {
				proofSHA, proofChoice = rec.MergedSHA, "delivery"
			} else if rec.ApprovedHeadSHA != "" {
				for _, oid := range vcsMergeCommitsCleanup(repoRoot, rec.Provider, branch, rec.ApprovedHeadSHA) {
					if mergeCommitInCandidates(repoRoot, oid, candidates) {
						proofSHA, proofChoice = oid, "vcs"
						break
					}
				}
			}
		}
		if proofSHA != "" {
			if cfg.dryRun {
				formatCleanupStatus(out, "would close stale ledger item for %s", branch)
				continue
			}
			outcome, reports, err := ledger.CloseBranchItemWithProof(loc, common, branch, ledger.CheckpointArchiveClose, proofChoice, "merged_sha="+proofSHA, time.Now())
			reports.Note(out, "worktree-cleanup")
			if err != nil {
				cerr := fmt.Errorf("worktree-cleanup: ledger close for stale %q failed: %w", branch, err)
				formatCleanupStatus(out, "failed %s (%v)", branch, cerr)
				*failures = append(*failures, cerr)
				continue
			}
			if outcome.Applied {
				formatCleanupStatus(out, "closed ledger item for %s", branch)
			}
			continue
		}
		formatCleanupStatus(out, "stale %s (unproven merge; reconcile with: ai-specs changes tracker --root %s --branch %s --close --merged-sha <sha> or --abandon --reason '<reason>')",
			branch, cleanupShellQuote(repoRoot), cleanupShellQuote(branch))
	}
}

// syncBaseCleanup is intentionally separate from candidate deletion. It is
// called only after every pass completes successfully, making base sync the
// final operation in the post-merge sequence.
func syncBaseCleanup(repoRoot string, submodulePass bool, cfg cleanupConfig, out io.Writer) error {
	if cfg.dryRun {
		return nil
	}
	base := cfg.baseBranch
	if base == "" {
		base = git(repoRoot, "symbolic-ref", "--quiet", "--short", "HEAD")
	}
	if base == "" {
		return fmt.Errorf("worktree-cleanup: base branch is unavailable; refusing final sync")
	}
	current := git(repoRoot, "symbolic-ref", "--quiet", "--short", "HEAD")
	// A submodule is detached by default after `submodule update`. There is no
	// branch to pull there, so the skip is a status line, not a failure.
	if current == "" && submodulePass {
		formatCleanupStatus(out, "skipped base sync %s (detached HEAD)", base)
		return nil
	}
	if current != base {
		return fmt.Errorf("worktree-cleanup: base branch %q is not checked out in the primary worktree; refusing final sync", base)
	}
	remote := remoteForBranch(repoRoot, base)
	if remote == "" {
		formatCleanupStatus(out, "skipped base sync %s (no remote)", base)
		return nil
	}
	// Git runs post-merge before it concludes a merge commit, and it refuses a pull until
	// then. The merge is fine, so there is nothing to report as a failure.
	if git(repoRoot, "rev-parse", "--verify", "--quiet", "MERGE_HEAD") != "" {
		formatCleanupStatus(out, "skipped base sync %s (git has not concluded the merge yet; the next pull or push syncs it)", base)
		return nil
	}
	tip, err := remoteBranchTip(repoRoot, remote, base)
	if err != nil {
		return fmt.Errorf("worktree-cleanup: base remote verification %s/%s failed: %w", remote, base, err)
	}
	if tip == "" {
		formatCleanupStatus(out, "skipped base sync %s (remote ref absent)", base)
		return nil
	}
	if err := runGit(repoRoot, "pull", "--ff-only", remote, base); err != nil {
		return fmt.Errorf("worktree-cleanup: final base sync %s/%s failed: %w", remote, base, err)
	}
	formatCleanupStatus(out, "synced base %s/%s", remote, base)
	return nil
}

// cleanupModulePaths mirrors the cleanup script's submodule enumeration. It
// intentionally does not reuse the gate's stricter moduleRecords proof: cleanup
// must scan initialized submodules with custom gitmodule names too (for example
// name=web at path=apps/web), while the gate's ownership proof correctly uses a
// different `.git/modules/<registration>` invariant.
func cleanupModulePaths(superRoot string, scopes []string) ([]string, error) {
	rels, err := initializedGitlinks(superRoot)
	if err != nil {
		return nil, fmt.Errorf("worktree-cleanup: submodule listing failed for %s: %w", superRoot, err)
	}
	var paths []string
	for _, rel := range rels {
		module := RealPath(filepath.Join(superRoot, rel))
		if len(scopes) > 0 && !containsString(scopes, rel) && !containsString(scopes, module) {
			continue
		}
		paths = append(paths, module)
	}
	return paths, nil
}

// enumerateCleanupPasses mirrors the Bash topology contract as a slice, so every
// module is visited by a Go range loop. Under the submodule topologies the
// superproject is its own candidate source and gets a pass alongside every module
// pass, unless a scope names modules: a scope selects only those modules and never
// falls back to the superproject. A listing failure is an error, never a silent
// superproject-only run.
func enumerateCleanupPasses(superRoot string, topology string, scopes []string) ([]repoPass, error) {
	if topology == "standalone" || topology == "monorepo-apps" {
		return []repoPass{{root: superRoot}}, nil
	}
	// No initialized submodule means the repository is standalone after all: a
	// module scope is then inert and the single root pass runs, as `auto` resolves.
	all, err := cleanupModulePaths(superRoot, nil)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return []repoPass{{root: superRoot}}, nil
	}
	modules, err := cleanupModulePaths(superRoot, scopes)
	if err != nil {
		return nil, err
	}
	var passes []repoPass
	if len(scopes) == 0 {
		passes = append(passes, repoPass{root: superRoot})
	}
	for _, module := range modules {
		rel, err := filepath.Rel(superRoot, module)
		if err != nil {
			continue
		}
		passes = append(passes, repoPass{root: module, modulePath: rel})
	}
	return passes, nil
}

// worktreeFlowRecipeID is the recipe that owns the cleanup launcher and the
// post-merge hook. Cleanup is destructive, so it runs only where the project
// manifest still enables that recipe.
const worktreeFlowRecipeID = "worktree-flow"

// mainCheckoutRoot resolves the repository's main checkout from the git common
// dir. The hooks are shared by every worktree, so the manifest that authorizes
// cleanup is always the main checkout's, wherever the hook fired.
func mainCheckoutRoot(root string) string {
	common := RealPath(gitCommon(root))
	if common == "" {
		return ""
	}
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	// A separate git dir or a bare layout: Git lists the main worktree first.
	if records := worktreeRecords(root); len(records) > 0 {
		return filepath.Clean(records[0].path)
	}
	return ""
}

// autoRemoveDisabledLine is the one line of a pass the user turned off.
const autoRemoveDisabledLine = "worktree-cleanup: auto_remove_merged = false; nothing was removed."

// manifestAutoRemoveMerged reads the recipe's auto_remove_merged, from the config
// table or a flat key. Absent means true; a non-boolean is an error.
func manifestAutoRemoveMerged(manifest string) (bool, error) {
	data, err := shared.ReadManifestRecipesJSON(manifest)
	if err != nil {
		return false, err
	}
	var recipes map[string]map[string]json.RawMessage
	if err := json.Unmarshal(data, &recipes); err != nil {
		return false, fmt.Errorf("deserialized recipes: %w", err)
	}
	recipe := recipes[worktreeFlowRecipeID]
	raw, ok := recipe["auto_remove_merged"]
	if nested, has := recipe["config"]; has {
		var config map[string]json.RawMessage
		if err := json.Unmarshal(nested, &config); err != nil {
			return false, fmt.Errorf("recipe config: %w", err)
		}
		if value, present := config["auto_remove_merged"]; present {
			raw, ok = value, true
		}
	}
	if !ok {
		return true, nil
	}
	// Sync accepts the quoted form too.
	switch strings.ToLower(strings.Trim(string(raw), "\" ")) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("auto_remove_merged must be true or false")
}

// worktreeFlowEnabled reads the recipe's [recipes.worktree-flow] table. A false
// value, an absent table, and an absent enabled key all grant no authority.
func worktreeFlowEnabled(manifest string) (bool, error) {
	recipes, err := readManifestRecipes(manifest)
	if err != nil {
		return false, err
	}
	recipe, ok := recipes[worktreeFlowRecipeID]
	if !ok || recipe.Enabled == nil {
		return false, nil
	}
	return *recipe.Enabled, nil
}

// isBareRepository reports whether root is a bare repository record. A bare
// repository has no main working tree, so it can never authorize cleanup.
func isBareRepository(root string) bool {
	return gitMemo(root, "rev-parse", "--is-bare-repository") == "true"
}

// cleanupRecipeGate reports whether the pass may run. When it may not, it prints
// the single reason line and returns the exit code: a disabled recipe is a clean
// no-op, while a missing or unreadable manifest fails closed because destructive
// cleanup never guesses whether the user disabled it.
func cleanupRecipeGate(superRoot string, errOut io.Writer) (int, bool) {
	mainRoot := mainCheckoutRoot(superRoot)
	if mainRoot == "" {
		fmt.Fprintln(errOut, "worktree-cleanup: the main repository worktree could not be resolved; no destructive action taken")
		return 2, false
	}
	// A bare repository never authorizes cleanup: it has no main working tree,
	// so its manifest cannot be the project's, and acting on it deletes before
	// the base sync can fail.
	if isBareRepository(mainRoot) {
		fmt.Fprintln(errOut, "worktree-cleanup: the repository is bare and has no main worktree to authorize cleanup; no destructive action taken")
		return 2, false
	}
	manifest := manifestPath(mainRoot)
	enabled, err := worktreeFlowEnabled(manifest)
	if err != nil {
		fmt.Fprintf(errOut, "worktree-cleanup: project manifest %s is missing or unreadable (%v); no destructive action taken\n", manifest, err)
		return 2, false
	}
	if !enabled {
		fmt.Fprintf(errOut, "worktree-cleanup: worktree-flow is not enabled in %s; nothing to clean\n", manifest)
		return 0, false
	}
	autoRemove, err := manifestAutoRemoveMerged(manifest)
	if err != nil {
		fmt.Fprintf(errOut, "worktree-cleanup: project manifest %s: %v; no destructive action taken\n", manifest, err)
		return 2, false
	}
	if !autoRemove {
		fmt.Fprintln(errOut, autoRemoveDisabledLine)
		return 0, false
	}
	return 0, true
}

// CleanupPolicy is the cleanup config the CLI's `worktree-cleanup` verb reads
// from the per-project sync snapshot (S2). The destructive pass takes every
// value from here, never from a flag or from ai-specs.toml.
type CleanupPolicy struct {
	WorktreesDir      string
	IntegrationBranch string
	Topology          string
	Protected         string
	// AutoRemoveMerged false (the zero value) turns the whole pass off.
	AutoRemoveMerged bool
}

// RunCleanupFromPolicy runs the cleanup pass for a project that has a sync
// snapshot, which already authorized cleanup at sync time. The manifest is read for
// one thing only: it can turn removal off before the next sync, never on.
func RunCleanupFromPolicy(superRoot string, policy CleanupPolicy, dryRun bool, scopes []string, out, errOut io.Writer) int {
	if !policy.AutoRemoveMerged {
		fmt.Fprintln(errOut, autoRemoveDisabledLine)
		return 0
	}
	if mainRoot := mainCheckoutRoot(superRoot); mainRoot != "" {
		manifest := manifestPath(mainRoot)
		autoRemove, err := manifestAutoRemoveMerged(manifest)
		if err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(errOut, "worktree-cleanup: project manifest %s: %v; no destructive action taken\n", manifest, err)
			return 2
		}
		if err == nil && !autoRemove {
			fmt.Fprintln(errOut, autoRemoveDisabledLine)
			return 0
		}
	}
	cfg := newCleanupConfig(superRoot, policy.WorktreesDir, policy.IntegrationBranch, policy.IntegrationBranch, policy.Topology, dryRun, scopes)
	for _, name := range strings.Fields(policy.Protected) {
		cfg.protected[name] = struct{}{}
	}
	return runCleanupPasses(superRoot, cfg, out, errOut)
}

func resolveCleanupRoot(superRoot string) string {
	if superRoot == "" {
		return ""
	}
	return RealPath(superRoot)
}

func runCleanup(superRoot string, cfg cleanupConfig, out, errOut io.Writer) int {
	superRoot = resolveCleanupRoot(superRoot)
	if superRoot == "" {
		fmt.Fprintln(errOut, "worktree-cleanup: repository root could not be resolved; no destructive action taken")
		return 2
	}
	// The recipe gate runs first: whatever worktree the shared hook fired from,
	// a disabled main manifest is a clean no-op, and only an enabled one is
	// subject to the primary-worktree requirement below.
	if code, ok := cleanupRecipeGate(superRoot, errOut); !ok {
		return code
	}
	return runCleanupPasses(superRoot, cfg, out, errOut)
}

func runCleanupPasses(superRoot string, cfg cleanupConfig, out, errOut io.Writer) int {
	superRoot = resolveCleanupRoot(superRoot)
	if superRoot == "" {
		fmt.Fprintln(errOut, "worktree-cleanup: repository root could not be resolved; no destructive action taken")
		return 2
	}
	if err := requirePrimaryCleanupCheckout(superRoot); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	passes, err := enumerateCleanupPasses(superRoot, cfg.topology, cfg.scopes)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if len(passes) == 0 {
		return 0
	}
	var failures []string
	cfg.hints = &hostHints{}
	for _, pass := range passes {
		if err := cleanupOnePass(pass.root, superRoot, cfg, out); err != nil {
			failures = append(failures, err.Error())
		}
	}
	for _, line := range cfg.hints.lines {
		formatCleanupStatus(out, "%s", line)
	}
	if len(failures) == 0 && !cfg.dryRun {
		for _, pass := range passes {
			if err := syncBaseCleanup(pass.root, pass.modulePath != "", cfg, out); err != nil {
				failures = append(failures, err.Error())
			}
		}
	}
	if len(failures) > 0 {
		for _, failure := range failures {
			fmt.Fprintln(errOut, failure)
		}
		return 2
	}
	return 0
}
