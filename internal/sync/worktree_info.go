package sync

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

// WorktreeInfo describes whether projectRoot is a linked git worktree, its
// primary checkout root, and whether it is nested inside that primary root.
type WorktreeInfo struct {
	ProjectRoot  string
	GitDir       string
	GitCommonDir string
	PrimaryRoot  string
	IsLinked     bool
	IsNested     bool
}

// evalSymlinksOrClean resolves symlinks (e.g., macOS /var -> /private/var) on
// an absolute path. When EvalSymlinks fails (e.g., a path component does not
// exist yet), it resolves the longest existing ancestor and rejoins the tail.
func evalSymlinksOrClean(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	dir := abs
	var tail []string
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		tail = append([]string{filepath.Base(dir)}, tail...)
		dir = parent
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Clean(filepath.Join(parts...))
		}
	}
	return filepath.Clean(abs)
}

func gitRevParseDir(root, flag string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", flag).Output()
	if err != nil {
		out, err = exec.Command("git", "-C", root, "rev-parse", flag).Output()
		if err != nil {
			return ""
		}
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return ""
	}
	if !filepath.IsAbs(v) {
		v = filepath.Join(root, v)
	}
	return evalSymlinksOrClean(v)
}

// DetectWorktree resolves whether projectRoot is inside a linked git worktree
// using git-dir and git-common-dir (with EvalSymlinks for symlinked roots such
// as macOS /var -> /private/var). ok is false when projectRoot is not a git
// repository.
func DetectWorktree(projectRoot string) (WorktreeInfo, bool) {
	if strings.TrimSpace(projectRoot) == "" {
		return WorktreeInfo{}, false
	}
	root := evalSymlinksOrClean(projectRoot)
	gitDir := gitRevParseDir(root, "--git-dir")
	gitCommonDir := gitRevParseDir(root, "--git-common-dir")
	if gitDir == "" || gitCommonDir == "" {
		return WorktreeInfo{}, false
	}
	info := WorktreeInfo{
		ProjectRoot:  root,
		GitDir:       gitDir,
		GitCommonDir: gitCommonDir,
	}
	if gitDir != gitCommonDir && filepath.Base(gitCommonDir) == ".git" {
		info.IsLinked = true
		info.PrimaryRoot = evalSymlinksOrClean(filepath.Dir(gitCommonDir))
		if rel, err := filepath.Rel(info.PrimaryRoot, root); err == nil &&
			rel != "." && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			info.IsNested = true
		}
	}
	return info, true
}

// IsGitIgnored reports whether relPath is ignored by Git (and not tracked in
// the index) at projectRoot via `git check-ignore -q -- <relPath>`.
func IsGitIgnored(projectRoot, relPath string) bool {
	if strings.TrimSpace(projectRoot) == "" || strings.TrimSpace(relPath) == "" {
		return false
	}
	cmd := exec.Command("git", "-C", projectRoot, "check-ignore", "-q", "--", filepath.ToSlash(relPath))
	return cmd.Run() == nil
}

// AllowedInheritEnvFiles lists the only filenames inherit_env may reference.
var AllowedInheritEnvFiles = map[string]bool{
	"ai-specs.env": true,
	".env":         true,
}

// ParseInheritEnv validates and parses the worktree-flow `inherit_env` config
// string. Only space/comma-separated combinations of `ai-specs.env` and `.env`,
// or `none` / empty string to disable, are accepted.
func ParseInheritEnv(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return nil, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
	if len(tokens) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, tok := range tokens {
		if strings.EqualFold(tok, "none") {
			return nil, fmt.Errorf("invalid inherit_env value %q: 'none' cannot be combined with filenames (allowed: ai-specs.env, .env, none, or empty)", raw)
		}
		if !AllowedInheritEnvFiles[tok] {
			return nil, fmt.Errorf("invalid inherit_env entry %q (allowed: ai-specs.env, .env, none, or empty)", tok)
		}
		if !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	return out, nil
}

// CanonicalInheritEnv validates raw and returns its normalized representation
// for persistence in the runtime snapshot.
func CanonicalInheritEnv(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.EqualFold(trimmed, "none") {
		return "none", nil
	}
	files, err := ParseInheritEnv(raw)
	if err != nil {
		return "", err
	}
	return strings.Join(files, " "), nil
}

// isLocalRegularEnvFile reports whether path exists as a regular file (not a
// symlink, directory, or missing path).
func isLocalRegularEnvFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// isSymlinkToPath reports whether linkPath is a symlink whose resolved target
// matches targetPath (after EvalSymlinks).
func isSymlinkToPath(linkPath, targetPath string) bool {
	info, err := os.Lstat(linkPath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return false
	}
	resolvedLink, err1 := filepath.EvalSymlinks(linkPath)
	resolvedTarget, err2 := filepath.EvalSymlinks(targetPath)
	if err1 != nil || err2 != nil {
		return false
	}
	return filepath.Clean(resolvedLink) == filepath.Clean(resolvedTarget)
}

// HarnessEnvInfo captures provenance for ai-specs.env and .envrc resolution in
// a project or linked worktree.
type HarnessEnvInfo struct {
	ProjectRoot           string
	LocalEnvPath          string
	PrimaryEnvPath        string
	Worktree              WorktreeInfo
	HasLocalRegularEnv    bool
	HasLocalEnvSymlink    bool
	EnvSymlinkToPrimary   bool
	HasPrimaryEnv         bool
	HasLocalDotenv        bool
	HasLocalEnvrc         bool
	InheritedFromPrimary  bool
}

// InspectHarnessEnv reports local vs primary provenance for ai-specs.env and
// .envrc without modifying anything on disk.
func InspectHarnessEnv(projectRoot string) HarnessEnvInfo {
	root := evalSymlinksOrClean(projectRoot)
	localEnv := HarnessEnvPath(root)
	info := HarnessEnvInfo{
		ProjectRoot:    root,
		LocalEnvPath:   localEnv,
		HasLocalDotenv: pathExistsLstat(filepath.Join(root, ".env")),
		HasLocalEnvrc:  pathExistsLstat(filepath.Join(root, ".envrc")),
	}
	if wt, ok := DetectWorktree(root); ok {
		info.Worktree = wt
		if wt.IsLinked && wt.PrimaryRoot != "" {
			info.PrimaryEnvPath = HarnessEnvPath(wt.PrimaryRoot)
			info.HasPrimaryEnv = isRegularFilePath(info.PrimaryEnvPath)
		}
	}
	if fi, err := os.Lstat(localEnv); err == nil {
		switch {
		case fi.Mode().IsRegular():
			info.HasLocalRegularEnv = true
		case fi.Mode()&os.ModeSymlink != 0:
			info.HasLocalEnvSymlink = true
			if info.PrimaryEnvPath != "" && isSymlinkToPath(localEnv, info.PrimaryEnvPath) {
				info.EnvSymlinkToPrimary = true
				info.InheritedFromPrimary = true
			}
		}
	}
	if !info.HasLocalRegularEnv && !info.HasLocalEnvSymlink && info.HasPrimaryEnv {
		info.InheritedFromPrimary = true
	}
	return info
}

func pathExistsLstat(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// EnsureLinkedWorktreeEnv creates non-copying symlinks in an EXTERNAL linked
// worktree for each allowlisted file in inheritEnvRaw that is absent locally,
// present in primaryRoot, and confirmed gitignored via `git check-ignore -q`.
// Existing local files or symlinks are never overwritten. Nested linked
// worktrees rely on parent directory inheritance and return nil.
func EnsureLinkedWorktreeEnv(wt WorktreeInfo, inheritEnvRaw string) ([]string, error) {
	if !wt.IsLinked || wt.IsNested || wt.PrimaryRoot == "" {
		return nil, nil
	}
	files, err := ParseInheritEnv(inheritEnvRaw)
	if err != nil {
		return nil, err
	}
	var created []string
	for _, name := range files {
		dst := filepath.Join(wt.ProjectRoot, name)
		src := filepath.Join(wt.PrimaryRoot, name)
		// Never overwrite any existing local entry (regular file, symlink, dir).
		if _, err := os.Lstat(dst); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			continue
		}
		// Source must exist and resolve to a regular file (never symlink dangling target).
		if !isRegularFilePath(src) {
			continue
		}
		// Zero-dirty invariant: only create symlink when Git confirms ignored.
		if !IsGitIgnored(wt.ProjectRoot, name) {
			continue
		}
		if err := os.Symlink(src, dst); err != nil {
			return created, fmt.Errorf("cannot symlink %s -> %s: %w", dst, src, err)
		}
		created = append(created, name)
	}
	return created, nil
}
