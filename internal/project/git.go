package project

import (
	"os/exec"
	"strings"
)

// ChangedPaths lists the paths the branch changes against base: the diff from
// `git merge-base base HEAD` to the working tree, so an uncommitted edit to a tracked
// file counts. `-z --no-renames` keeps every path raw and reports both sides of a
// rename. The second result is false on any git failure, so no caller can mistake a
// partial answer for a complete one.
func ChangedPaths(root, base string) ([]string, bool) {
	if !validGitRef(base) {
		return nil, false
	}
	mergeBase, err := gitText(root, "merge-base", base, "HEAD")
	if err != nil {
		return nil, false
	}
	mergeBase = strings.TrimSpace(mergeBase)
	if mergeBase == "" {
		return nil, false
	}
	return gitPaths(root, "diff", "--name-only", "-z", "--no-renames", mergeBase)
}

// UntrackedPaths lists the files of the working tree git does not track and no
// ignore rule covers: the divergence ChangedPaths cannot see. The second result is
// false on any git failure.
func UntrackedPaths(root string) ([]string, bool) {
	return gitPaths(root, "ls-files", "--others", "--exclude-standard", "-z")
}

// RefExists reports whether ref resolves to a commit in root. Any git error is
// false, so an unresolvable candidate simply falls through to the next one.
func RefExists(root, ref string) bool {
	if !validGitRef(ref) {
		return false
	}
	return exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", ref+"^{commit}").Run() == nil
}

// validGitRef keeps a ref-shaped value from reaching git as an option.
func validGitRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return false
	}
	return !strings.ContainsAny(ref, " \t\r\n")
}

// gitPaths runs one git command that prints NUL-separated paths.
func gitPaths(root string, args ...string) ([]string, bool) {
	out, err := gitText(root, args...)
	if err != nil {
		return nil, false
	}
	var paths []string
	for _, path := range strings.Split(out, "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, true
}

// gitText runs one read-only git command in root and returns its output.
func gitText(root string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	return string(out), err
}
