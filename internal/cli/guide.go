package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	assets "ai-specs.dev/ai-specs"
	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/toml"
)

// guideTopics are the instructions a coding agent follows, served by the binary so they
// always match its version. The text of each one is templates/guides/<name>.md.
var guideTopics = []struct{ name, summary string }{
	{"init", "Set up AI Specs in a repository, or review a setup"},
	{"brief", "Change what AGENTS.md says"},
	{"recipes", "Add, configure or remove a recipe"},
	{"skills", "Add a project skill or an external one"},
	{"mcp", "Configure an MCP server"},
	{"changes", "Follow a change from plan to merge"},
	{"migrate", "Move planning artifacts between OpenSpec and ODD"},
	{"doctor", "Find out why something does not work"},
	{"upgrade", "Update the CLI and the global skill"},
}

func guideUsage() string {
	var b strings.Builder
	b.WriteString("Usage: ai-specs guide [topic] [path]\n\nInstructions for a coding agent. Writes nothing.\n\nTopics:\n")
	for _, t := range guideTopics {
		fmt.Fprintf(&b, "  %-8s  %s\n", t.name, t.summary)
	}
	return b.String()
}

func runGuide(args []string, home string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, guideUsage())
		return 0
	}
	known := false
	for _, t := range guideTopics {
		known = known || t.name == args[0]
	}
	if !known {
		fmt.Fprintf(stderr, "ai-specs guide: unknown topic '%s'\n\n%s", args[0], guideUsage())
		return 2
	}
	if len(args) > 2 || (len(args) == 2 && strings.HasPrefix(args[1], "-")) {
		fmt.Fprintf(stderr, "ai-specs guide: unexpected argument: %s\n", args[len(args)-1])
		return 2
	}
	root := "."
	if len(args) == 2 {
		root = args[1]
	}
	root, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		fmt.Fprintf(stderr, "ERROR: not a directory: %s\n", root)
		return 1
	}

	templates, err := assets.FS("templates")
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	text, err := fs.ReadFile(templates, "guides/"+args[0]+".md")
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	if args[0] == "init" || args[0] == "brief" {
		writeGuideFacts(root, home, stdout)
	}
	_, _ = stdout.Write(text)
	return 0
}

// writeGuideFacts prints what the CLI already knows about the project, so the agent does
// not have to work it out.
func writeGuideFacts(root, home string, stdout io.Writer) {
	fmt.Fprintf(stdout, "# This repository now\n\n- Folder: `%s`\n", root)
	switch out, ok := coverageGit(root, "status", "--porcelain"); {
	case !ok:
		fmt.Fprintln(stdout, "- Git: not a git repository")
	case out == "":
		fmt.Fprintln(stdout, "- Git: clean")
	default:
		fmt.Fprintf(stdout, "- Git: %d path(s) with uncommitted changes\n", strings.Count(out, "\n"))
	}

	manifest, err := config.LoadManifest(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	switch {
	case errors.As(err, new(*config.ManifestNotFoundError)):
		if project := guideProjectAbove(root); project != "" {
			fmt.Fprintf(stdout, "- AI Specs: this folder belongs to a project already set up in `%s`. Work from there; do not run `init` here\n", project)
			break
		}
		fmt.Fprintln(stdout, "- AI Specs: not initialized")
		if regularInitFile(filepath.Join(root, "AGENTS.md")) {
			fmt.Fprintln(stdout, "- AGENTS.md: hand-written; `init` and `sync` leave it alone")
		}
	case err != nil:
		fmt.Fprintf(stdout, "- AI Specs: ai-specs/ai-specs.toml cannot be read: %v\n", err)
	default:
		fmt.Fprintf(stdout, "- AI Specs: initialized\n- Agents of the project: %s\n- Recipes: %s\n",
			joinOrNone(guideAgents(manifest)), joinOrNone(guideRecipes(manifest)))
		var check bytes.Buffer
		sync.CheckBrief(root, home, &check, &check)
		for _, line := range strings.Split(strings.TrimRight(check.String(), "\n"), "\n") {
			if strings.HasPrefix(line, " ") {
				fmt.Fprintln(stdout, line)
				continue
			}
			fmt.Fprintf(stdout, "- %s\n", line)
		}
	}
	if to, err := os.Readlink(filepath.Join(root, "AGENTS.md")); err == nil {
		fmt.Fprintf(stdout, "- AGENTS.md: a link to `%s`; turn it around before you remove that file (step 6 of `ai-specs guide init`)\n", to)
	}
	for _, name := range []string{"CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md"} {
		if fi, err := os.Lstat(filepath.Join(root, name)); err == nil && fi.Mode().IsRegular() {
			fmt.Fprintf(stdout, "- %s: a regular file; sync stops there if it needs that path\n", name)
		}
	}
	fmt.Fprintln(stdout)
}

// guideProjectAbove returns the closest folder above root, inside the same git repository,
// that has a manifest.
func guideProjectAbove(root string) string {
	prefix, ok := coverageGit(root, "rev-parse", "--show-prefix")
	if !ok {
		return ""
	}
	for range strings.Count(strings.TrimSpace(prefix), "/") {
		root = filepath.Dir(root)
		if _, err := os.Stat(filepath.Join(root, "ai-specs", "ai-specs.toml")); err == nil {
			return root
		}
	}
	return ""
}

func guideAgents(manifest *toml.Table) []string {
	agents, _ := manifest.Table("agents")
	if agents == nil {
		return nil
	}
	list, _ := agents.Get("enabled")
	items, _ := list.([]any)
	var out []string
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func guideRecipes(manifest *toml.Table) []string {
	recipes, _ := manifest.Table("recipes")
	if recipes == nil {
		return nil
	}
	var out []string
	for _, id := range recipes.Keys() {
		if recipe, _ := recipes.Table(id); recipe != nil {
			if on, _ := recipe.Get("enabled"); on == true {
				out = append(out, id)
			}
		}
	}
	return out
}

func joinOrNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}
