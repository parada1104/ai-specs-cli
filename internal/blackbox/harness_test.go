package blackbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Result is one CLI invocation.
type Result struct {
	Code   int
	Stdout string
	Stderr string
}

// Output joins both streams, for assertions that do not care which carried the text.
func (r Result) Output() string { return r.Stdout + r.Stderr }

// TempDir returns t.TempDir with symlinks resolved.
//
// This is the whole macOS /private fix: t.TempDir reports /var/folders/... while
// every path the CLI resolves back out of the filesystem is /private/var/folders/....
// Comparing the two produces a permanent false red, so the harness starts from
// resolved paths instead of normalizing the difference away afterwards.
func TempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolving temp dir %s: %v", dir, err)
	}
	return resolved
}

// installEntries are the install-root entries the CLI resolves at runtime.
// lib is gone since GO-20 U2e T5 (PR4b); absence is tolerated. cache is
// deliberately absent: it must be a real directory so per-project writes land
// in the temp root, never in the repository.
var installEntries = []string{
	"bin", "lib", "catalog", "VERSION",
	"bundled-skills", "bundled-commands", "templates", "scripts",
}

// IsolatedHome builds a fake CLI install root in its own temp dir.
//
// AI_SPECS_HOME is both the install root (catalog, templates and bundled assets
// resolve under it) and the cache root (cache/projects/<key>), so symlinking the
// install tree satisfies both: assets resolve, cache stays in temp.
//
// catalog=false produces an EMPTY catalog for tests that assert exact recipe sets.
func IsolatedHome(t *testing.T, catalog bool) string {
	t.Helper()
	return isolatedHomeIn(t, TempDir(t), catalog)
}

func isolatedHomeIn(t *testing.T, base string, catalog bool) string {
	t.Helper()
	home := filepath.Join(base, "cli-home")
	mustMkdir(t, home)
	for _, entry := range installEntries {
		if entry == "catalog" && !catalog {
			continue
		}
		src := filepath.Join(repoRoot, entry)
		if _, err := os.Lstat(src); err != nil {
			continue // entry absent in this checkout
		}
		if err := os.Symlink(src, filepath.Join(home, entry)); err != nil {
			t.Fatalf("linking install entry %s: %v", entry, err)
		}
	}
	if !catalog {
		mustMkdir(t, filepath.Join(home, "catalog", "recipes"))
	}
	mustMkdir(t, filepath.Join(home, "cache"))
	return home
}

// PopulateCatalog seeds a minimal catalog recipe into an isolated home.
//
// When home/catalog is a symlink to the repository catalog it is materialized
// into per-recipe symlinks first, so test recipes never leak into the repo.
func PopulateCatalog(t *testing.T, home, id, toml string) string {
	t.Helper()
	catalogDir := filepath.Join(home, "catalog")
	if target, err := os.Readlink(catalogDir); err == nil {
		if err := os.Remove(catalogDir); err != nil {
			t.Fatalf("unlinking catalog: %v", err)
		}
		mustMkdir(t, catalogDir)
		entries, err := os.ReadDir(target)
		if err != nil {
			t.Fatalf("reading catalog %s: %v", target, err)
		}
		for _, entry := range entries {
			src := filepath.Join(target, entry.Name())
			dst := filepath.Join(catalogDir, entry.Name())
			if entry.IsDir() && entry.Name() == "recipes" {
				mustMkdir(t, dst)
				recipes, err := os.ReadDir(src)
				if err != nil {
					t.Fatalf("reading recipes %s: %v", src, err)
				}
				for _, r := range recipes {
					if err := os.Symlink(filepath.Join(src, r.Name()), filepath.Join(dst, r.Name())); err != nil {
						t.Fatalf("linking recipe %s: %v", r.Name(), err)
					}
				}
				continue
			}
			if err := os.Symlink(src, dst); err != nil {
				t.Fatalf("linking catalog entry %s: %v", entry.Name(), err)
			}
		}
	}
	recipes := filepath.Join(catalogDir, "recipes")
	mustMkdir(t, recipes)
	rdir := filepath.Join(recipes, id)
	mustMkdir(t, rdir)
	if toml == "" {
		toml = "[recipe]\nid = " + strconv.Quote(id) + "\ndescription = \"test recipe " + id + "\"\n" +
			"[init]\nworkflow = \"echo init-" + id + "\"\n"
	}
	WriteFile(t, filepath.Join(rdir, "recipe.toml"), toml)
	return rdir
}

// Options tunes one invocation. The zero value mirrors the common case: a fresh
// isolated home, a fresh temp dir, the project root appended last, closed stdin.
type Options struct {
	// Home is an isolated install root. Empty builds a fresh one per call.
	// Pass an explicit Home for any SEQUENCE of commands: state one command
	// writes to the cache is invisible to the next under a fresh home, which
	// makes a sync-then-doctor sequence report phantom errors.
	Home string
	// TmpDir is the TMPDIR handed to the CLI. Empty builds a fresh one.
	TmpDir string
	// NoProjectPath omits the trailing project path, for verbs that take none
	// (version, help, upgrade).
	NoProjectPath bool
	// Stdin is fed to the process. The zero value is a closed pipe, so the CLI
	// can never block on a prompt.
	Stdin string
	// Env adds or overrides environment entries.
	Env map[string]string
}

// Run invokes the CLI against project with default options.
func Run(t *testing.T, project string, args ...string) Result {
	t.Helper()
	return RunWith(t, project, Options{}, args...)
}

// RunWith invokes the CLI with explicit options.
func RunWith(t *testing.T, project string, o Options, args ...string) Result {
	t.Helper()

	tmp := o.TmpDir
	if tmp == "" {
		tmp = TempDir(t)
	}
	home := o.Home
	if home == "" {
		home = isolatedHomeIn(t, TempDir(t), true)
	}
	homeDir := filepath.Join(tmp, "home")
	mustMkdir(t, homeDir)

	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + homeDir,
		"TMPDIR=" + tmp,
		"AI_SPECS_HOME=" + home,
		"AI_SPECS_NO_NETWORK=1",
		"LC_ALL=C",
		"LANG=C",
	}
	for key, value := range o.Env {
		env = append(env, key+"="+value)
	}

	argv := append([]string{binary}, args...)
	if !o.NoProjectPath {
		argv = append(argv, project)
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = repoRoot
	cmd.Env = env
	cmd.Stdin = strings.NewReader(o.Stdin)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// A non-zero exit is a result, not a harness failure.
	_ = cmd.Run()

	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

// CacheProjectKey is the frozen per-project cache key: sha256(realpath)[:12]-basename.
func CacheProjectKey(t *testing.T, project string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatalf("resolving project %s: %v", project, err)
	}
	sum := sha256.Sum256([]byte(real))
	return hex.EncodeToString(sum[:])[:12] + "-" + sanitizeBasename(filepath.Base(real))
}

// CacheProjectDir is the per-project cache directory inside an isolated home.
func CacheProjectDir(t *testing.T, project, home string) string {
	t.Helper()
	return filepath.Join(home, "cache", "projects", CacheProjectKey(t, project))
}

var nonKeyChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func sanitizeBasename(name string) string {
	if s := strings.Trim(nonKeyChars.ReplaceAllString(name, "-"), "-._"); s != "" {
		return s
	}
	return "project"
}

// TempProject creates a minimal project with an ai-specs manifest and returns
// its resolved root.
func TempProject(t *testing.T, name string, agents ...string) string {
	t.Helper()
	root := filepath.Join(TempDir(t), "project")
	mustMkdir(t, filepath.Join(root, "ai-specs", "skills"))
	mustMkdir(t, filepath.Join(root, "ai-specs", "commands"))
	quoted := make([]string, len(agents))
	for i, agent := range agents {
		quoted[i] = strconv.Quote(agent)
	}
	WriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = "+strconv.Quote(name)+"\n\n[agents]\nenabled = ["+strings.Join(quoted, ", ")+"]\n")
	return root
}

// WriteFile writes content to path, creating parents.
func WriteFile(t *testing.T, path, content string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// ReadFile reads path or fails the test.
func ReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("creating %s: %v", path, err)
	}
}
