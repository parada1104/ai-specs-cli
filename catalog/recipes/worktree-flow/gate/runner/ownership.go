package runner

// Acquisition and proofs behind the destructive steps of cleanup: what a branch
// did itself, what this clone published, and what the remote holds right now.
// Every answer that cannot be established is "not proven".

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/worktree-gate/ledger"
)

// pendingCleanupKey marks, in the branch's own config section, the tip of a
// branch whose worktree cleanup removed. Git drops the section with the branch
// but carries it along on a rename or a copy, so the value names the branch too.
const pendingCleanupKey = "ai-specs-cleanup"

func markPendingCleanup(repoRoot, branch, sha string, protected map[string]struct{}) error {
	if isProtectedBranch(protected, branch) {
		return nil
	}
	if err := runGit(repoRoot, "config", "--local", "--replace-all", "branch."+branch+"."+pendingCleanupKey, pendingCleanupValue(branch, sha)); err != nil {
		return fmt.Errorf("worktree-cleanup: could not record the pending cleanup of %q; refusing removal: %w", branch, err)
	}
	return nil
}

func pendingCleanupValue(branch, sha string) string {
	return sha + " refs/heads/" + branch
}

func isPendingCleanup(repoRoot, branch, sha string) bool {
	return git(repoRoot, "config", "--local", "--get", "branch."+branch+"."+pendingCleanupKey) == pendingCleanupValue(branch, sha)
}

// branchHasOwnCommits reports whether the branch reflog shows sha being created
// by an operation that commits on this branch. A missing or expired reflog
// proves nothing.
func branchHasOwnCommits(repoRoot, branch, sha string) bool {
	if branch == "" || sha == "" {
		return false
	}
	log := git(repoRoot, "reflog", "show", "--format=%H%x00%gs", "refs/heads/"+branch, "--")
	for _, line := range strings.Split(log, "\n") {
		oid, subject, ok := strings.Cut(line, "\x00")
		if ok && oid == sha && subjectCreatesCommit(subject, sha) {
			return true
		}
	}
	return false
}

// reflogEntry is one line of a reflog file. The files are read from disk because
// `git reflog` does not print old ids.
type reflogEntry struct{ old, new, message string }

// readReflog returns nil when the log cannot be read whole, which proves nothing.
func readReflog(repoRoot, ref string) []reflogEntry {
	path := git(repoRoot, "rev-parse", "--git-path", "logs/"+ref)
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoRoot, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var entries []reflogEntry
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		head, message, _ := strings.Cut(line, "\t")
		ids := strings.Fields(head)
		if len(ids) < 2 {
			return nil
		}
		entries = append(entries, reflogEntry{old: ids[0], new: ids[1], message: message})
	}
	return entries
}

func isZeroOID(oid string) bool { return strings.Trim(oid, "0") == "" }

// worktreeReachedTip reports whether work done inside this worktree moved its HEAD
// to sha. A worktree just created on a commit starts there, whatever the branch
// did before.
func worktreeReachedTip(worktree, sha string) bool {
	for _, entry := range readReflog(worktree, "HEAD") {
		if entry.new == sha && entry.old != sha && !isZeroOID(entry.old) && !revisitsCommit(entry.message) {
			return true
		}
	}
	return false
}

// revisitsCommit classifies a HEAD reflog message that moves to a commit made before.
func revisitsCommit(message string) bool {
	return strings.HasPrefix(message, "checkout:") || strings.HasPrefix(message, "reset:") ||
		strings.Contains(message, " (start): ") || strings.HasSuffix(strings.ToLower(message), ": fast-forward")
}

// subjectCreatesCommit classifies a reflog subject. Creating, resetting and
// fast-forwarding a branch move it onto commits made elsewhere.
func subjectCreatesCommit(subject, sha string) bool {
	if subject == "cherry-pick: fast-forward" {
		return false
	}
	for _, prefix := range []string{"commit:", "commit (", "cherry-pick:", "revert:", "am:"} {
		if strings.HasPrefix(subject, prefix) {
			return true
		}
	}
	operation, detail, ok := strings.Cut(subject, ": ")
	if !ok {
		return false
	}
	verb, _, _ := strings.Cut(operation, " ")
	switch {
	case verb == "merge" || verb == "pull" && !strings.HasSuffix(operation, " (finish)"):
		return strings.HasPrefix(detail, "Merge made by ")
	case operation == "rebase finished" || strings.HasSuffix(operation, " (finish)") && (verb == "rebase" || verb == "pull"):
		// Landing exactly on the new base means nothing was replayed.
		_, onto, ok := strings.Cut(detail, " onto ")
		return ok && onto != sha
	}
	return false
}

// remoteBranchTip returns the oid the remote advertises for exactly
// refs/heads/<branch>, or "" when it has none. ls-remote patterns match ref name
// tails, so the name is compared here.
func remoteBranchTip(repoRoot, remote, branch string) (string, error) {
	ref := "refs/heads/" + branch
	out, err := newGitCommand(repoRoot, "ls-remote", remote, ref).Output()
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if oid, name, ok := strings.Cut(line, "\t"); ok && name == ref {
			return oid, nil
		}
	}
	return "", nil
}

// publishedFromHere reports whether every value this clone has seen the remote
// branch take, from its first one to tip, was pushed from here.
func publishedFromHere(repoRoot, remote, branch, tip string) bool {
	entries := readReflog(repoRoot, "refs/remotes/"+remote+"/"+branch)
	if len(entries) == 0 || !isZeroOID(entries[0].old) || entries[len(entries)-1].new != tip {
		return false
	}
	for _, entry := range entries {
		if entry.message != "update by push" {
			return false
		}
	}
	return true
}

// pushesElsewhere reports whether the remote pushes anywhere but the one URL it
// reads: what was checked on one would then be deleted on another. get-url applies
// insteadOf and pushInsteadOf.
func pushesElsewhere(repoRoot, remote string) bool {
	return !sameRepositoryURL(git(repoRoot, "remote", "get-url", "--all", remote), git(repoRoot, "remote", "get-url", "--push", "--all", remote))
}

// sameRepositoryURL compares one URL with another, ignoring the protocol, the
// credentials and the .git suffix: reading by https and pushing by ssh is common.
// Local paths must be identical, because r and r.git can both exist.
func sameRepositoryURL(read, push string) bool {
	if read == "" || strings.Contains(read+push, "\n") {
		return false
	}
	return repositoryPath(read) == repositoryPath(push)
}

func repositoryPath(url string) string {
	host, repo := "", ""
	if _, rest, ok := strings.Cut(url, "://"); ok {
		host, repo, _ = strings.Cut(rest, "/")
	} else if before, after, ok := strings.Cut(url, ":"); ok && !strings.Contains(before, "/") {
		host, repo = before, after
	}
	if host == "" {
		return url
	}
	return host[strings.LastIndex(host, "@")+1:] + "/" + strings.TrimSuffix(strings.TrimRight(repo, "/"), ".git")
}

// remoteBaseContains reports whether the live base of that remote has tip itself in
// its history. Only this makes the author irrelevant: the proofs that compare content
// miss a commit that takes work back. A tip that was not fetched is not proven.
func remoteBaseContains(repoRoot, remote, base, tip string) bool {
	baseTip, err := remoteBranchTip(repoRoot, remote, base)
	return err == nil && baseTip != "" && candidateHasMergedTipCleanup(repoRoot, tip, baseTip)
}

// remoteBaseKeepReason proves the checked commit against the live tip of the base
// on the branch's own remote, without fetching: a merge that only another remote
// has does not make this one safe. It returns "" when proven, else why not.
func remoteBaseKeepReason(repoRoot string, record worktreeRecord, remote, base string) (string, error) {
	notIntegrated := fmt.Sprintf("not integrated in %s/%s yet", remote, base)
	tip, err := remoteBranchTip(repoRoot, remote, base)
	if err != nil {
		return "", fmt.Errorf("worktree-cleanup: base remote verification %s/%s failed: %w", remote, base, err)
	}
	if tip == "" {
		return notIntegrated, nil
	}
	if runGit(repoRoot, "cat-file", "-e", tip+"^{commit}") != nil {
		return fmt.Sprintf("%s/%s has commits not fetched here", remote, base), nil
	}
	obs := mergeEvidenceWorktreeObservation(repoRoot, record.branch, record.sha, []string{tip}, ledger.WorktreeObservation{})
	if !ledger.EvaluateWorktree(obs).Merged {
		return notIntegrated, nil
	}
	return "", nil
}
