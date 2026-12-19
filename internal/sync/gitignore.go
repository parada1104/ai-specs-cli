package sync

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	assets "ai-specs.dev/ai-specs"
	"ai-specs.dev/ai-specs/internal/toml"
)

// gitignoreHeader and gitignoreFooter are the byte-exact HEADER/FOOTER
// constants of lib/_internal/gitignore-render.py. Both strings carry their own
// trailing newline, exactly like the triple-quoted Python literals.
const (
	gitignoreHeader = "# --- ai-specs: managed by `ai-specs init`/`sync` — do not edit ---\n"
	gitignoreFooter = "# --- end ai-specs ---\n"
)

// renderAiSpecsGitignoreBody is the fixed render() output of
// lib/_internal/gitignore-render.py: HEADER, the ignored/committed entries,
// and FOOTER joined with "\n". The join keeps FOOTER's trailing newline, so
// the emitted file ends with one newline.
func renderAiSpecsGitignoreBody() string {
	return strings.Join([]string{
		gitignoreHeader,
		".internal/",
		".deps/",
		"",
		"# Recipe materialization is CLI-owned; only declared overrides are committed.",
		"recipes/**",
		"!recipes/*/",
		"!recipes/*/overrides/",
		"!recipes/*/overrides/**",
		"",
		gitignoreFooter,
	}, "\n")
}

// gitignoreFileMode is what Python's Path.write_text() leaves behind: a new
// file gets 0666 &^ umask, an existing file keeps its mode (open() truncates,
// it never chmods). D1 of U2a: match the umask, not a fixed 0644.
const gitignoreFileMode = 0o666

// RenderAiSpecsGitignore is the Go port of lib/_internal/gitignore-render.py:
// parse tomlPath for the [[deps]] array (its count feeds only the status
// line), create the output's parent directories, write the fixed body, print
// the Python status line to stdout, and return the process exit code.
func RenderAiSpecsGitignore(tomlPath, outputPath string, stdout io.Writer) int {
	deps, err := WriteAiSpecsGitignore(tomlPath, outputPath)
	if err != nil {
		return 1
	}
	fmt.Fprintf(stdout, "  ✓ wrote %s (%d dep(s))\n", outputPath, deps)
	return 0
}

// WriteAiSpecsGitignore is the same render without the status line; it is the
// body RenderAiSpecsGitignore prints around, not a variant for silent callers.
// `init` uses the PRINTING wrapper on purpose: lib/init.sh calls
// gitignore-render.py directly, so that status line is part of init's stdout
// (odd/tasks/go-20-u4-init.md S11). It reads and parses the manifest first: the
// Python authority fails before writing anything when the manifest cannot be
// read, and neither entry point may become the place that swallows it.
func WriteAiSpecsGitignore(tomlPath, outputPath string) (int, error) {
	data, err := os.ReadFile(tomlPath)
	if err != nil {
		return 0, err
	}
	root, err := toml.Parse(data)
	if err != nil {
		return 0, err
	}
	deps, _ := root.Tables("deps")
	// Containment (T6d): a symlinked ai-specs/ or .gitignore must not redirect
	// this write outside the project.
	if err := projectWriteGuard(filepath.Dir(filepath.Dir(tomlPath)), outputPath, true); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(outputPath, []byte(renderAiSpecsGitignoreBody()), gitignoreFileMode); err != nil {
		return 0, err
	}
	return len(deps), nil
}

// gitignoreRootMarkerBegin / gitignoreRootMarkerEnd are MARKER_BEGIN /
// MARKER_END from lib/_internal/gitignore-root-refresh.py.
const (
	gitignoreRootMarkerBegin = "# --- ai-specs: agent-generated files (managed by ai-specs sync-agent) ---"
	gitignoreRootMarkerEnd   = "# --- end ai-specs ---"
)

// RefreshRootGitignore is the Go port of lib/_internal/gitignore-root-refresh.py:
// replace the managed agent block in <root>/.gitignore when both markers are
// present, otherwise append it, printing the Python status line and returning
// the process exit code.
//
// Deviation: the "begin marker without end marker" branch is TOLERANT, not
// parity-gated. The Python authority raises an unhandled ValueError (traceback
// on stderr); this port prints a one-line error and returns 1.
// RefreshRootGitignoreEmbedded refreshes <root>/.gitignore's managed agent block
// from the running binary's embedded templates/gitignore-root.tmpl (honoring
// AI_SPECS_ASSETS_DIR), matching `ai-specs init` so a stale $AI_SPECS_HOME
// checkout cannot serve an outdated block.
func RefreshRootGitignoreEmbedded(root string, stdout, stderr io.Writer) int {
	if err := projectWriteGuard(root, filepath.Join(root, ".gitignore"), true); err != nil {
		fmt.Fprintf(stderr, "    ✗ %s\n", err)
		return 1
	}
	raw, err := assets.Read("templates", "gitignore-root.tmpl")
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: cannot read embedded templates/gitignore-root.tmpl: %v\n", err)
		return 1
	}
	template := strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\r", "\n")
	return refreshRootGitignoreText(root, template, stdout, stderr)
}

func RefreshRootGitignore(root, templatePath string, stdout, stderr io.Writer) int {
	// Containment (T6d): a symlinked root .gitignore must not redirect the
	// refresh outside the project.
	if err := projectWriteGuard(root, filepath.Join(root, ".gitignore"), true); err != nil {
		fmt.Fprintf(stderr, "    ✗ %s\n", err)
		return 1
	}
	if fi, err := os.Stat(templatePath); err != nil || !fi.Mode().IsRegular() {
		fmt.Fprintf(stderr, "ERROR: template not found: %s\n", templatePath)
		return 1
	}
	template, err := readTextUniversal(templatePath)
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: cannot read %s: %v\n", templatePath, err)
		return 1
	}
	return refreshRootGitignoreText(root, template, stdout, stderr)
}

func refreshRootGitignoreText(root, template string, stdout, stderr io.Writer) int {
	if !strings.HasSuffix(template, "\n") {
		template += "\n"
	}

	gitignore := filepath.Join(root, ".gitignore")
	text := ""
	if fi, err := os.Stat(gitignore); err == nil && fi.Mode().IsRegular() {
		text, err = readTextUniversal(gitignore)
		if err != nil {
			fmt.Fprintf(stderr, "ERROR: cannot read %s: %v\n", gitignore, err)
			return 1
		}
	}

	begin := strings.Index(text, gitignoreRootMarkerBegin)
	if begin != -1 {
		end := strings.Index(text[begin:], gitignoreRootMarkerEnd)
		if end == -1 {
			fmt.Fprintf(stderr, "ERROR: %s: found begin marker without matching end marker\n", gitignore)
			return 1
		}
		end = begin + end + len(gitignoreRootMarkerEnd)
		after := text[end:]
		if strings.HasPrefix(after, "\n") {
			after = after[1:]
		}
		before := text[:begin]
		if before != "" && !strings.HasSuffix(before, "\n") {
			before += "\n"
		}
		if err := os.WriteFile(gitignore, []byte(before+template+after), gitignoreFileMode); err != nil {
			return 1
		}
		fmt.Fprintln(stdout, "  ✓ refreshed root .gitignore (agent block)")
		return 0
	}

	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n\n") {
		text += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(gitignore), 0o755); err != nil {
		return 1
	}
	if err := os.WriteFile(gitignore, []byte(text+template), gitignoreFileMode); err != nil {
		return 1
	}
	fmt.Fprintln(stdout, "  ✓ appended root .gitignore (agent block)")
	return 0
}

// readTextUniversal reads path the way Python's Path.read_text() does: bytes
// decoded as text with universal-newline translation (\r\n and lone \r become
// \n). A read error is returned, never swallowed: Python raises on a failed
// read, and treating an unreadable existing file as empty would let the
// caller overwrite content it failed to load.
func readTextUniversal(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\r", "\n"), nil
}
