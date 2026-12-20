package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	homepkg "ai-specs.dev/ai-specs/internal/home"
	"ai-specs.dev/ai-specs/internal/recipe"
	"ai-specs.dev/ai-specs/internal/sync"
)

const recipeFilesUsage = `Usage: ai-specs recipe files [<recipe-id>] [--root <dir>] [--help]
       ai-specs recipe files --reset <recipe-id> [--file <rel>] [--root <dir>]
Inspect or reset declarative user_files declared by enabled recipes.
Flags:
  --root <dir>     Target project root (default: current directory)
  --reset <id>     Restore catalog default file(s) for active user_files of <id>
                   (backs up modified or divergent files to the project cache first)
  --file <rel>     With --reset, restore only the matching file (target, source, or basename)
  --help           Show this help
`

func runRecipeFiles(args []string, home, exePath string, stdout, stderr io.Writer) int {
	var (
		recipeID   string
		resetID    string
		fileFilter string
		root       string
		doReset    bool
	)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, recipeFilesUsage)
			return 0
		case arg == "--root":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "ERROR: --root requires a directory argument")
				fmt.Fprint(stderr, recipeFilesUsage)
				return 2
			}
			i++
			root = args[i]
		case strings.HasPrefix(arg, "--root="):
			root = strings.TrimPrefix(arg, "--root=")
		case arg == "--reset":
			doReset = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				resetID = args[i]
			}
		case strings.HasPrefix(arg, "--reset="):
			doReset = true
			resetID = strings.TrimPrefix(arg, "--reset=")
		case arg == "--file":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "ERROR: --file requires a path argument")
				fmt.Fprint(stderr, recipeFilesUsage)
				return 2
			}
			i++
			fileFilter = args[i]
		case strings.HasPrefix(arg, "--file="):
			fileFilter = strings.TrimPrefix(arg, "--file=")
		case arg == "--":
			for i++; i < len(args); i++ {
				if recipeID == "" {
					recipeID = args[i]
					continue
				}
				fmt.Fprintf(stderr, "ERROR: unexpected positional argument: %s\n", args[i])
				return 2
			}
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "ERROR: unknown flag: %s\n", arg)
			fmt.Fprintln(stderr, "Run 'ai-specs recipe files --help' for usage.")
			return 2
		default:
			if recipeID == "" {
				recipeID = arg
			} else {
				fmt.Fprintf(stderr, "ERROR: unexpected positional argument: %s\n", arg)
				return 2
			}
		}
	}

	if fileFilter != "" && !doReset {
		fmt.Fprintln(stderr, "ERROR: --file requires --reset <recipe-id>")
		fmt.Fprint(stderr, recipeFilesUsage)
		return 2
	}
	if doReset && resetID == "" {
		if recipeID != "" {
			resetID = recipeID
			recipeID = ""
		} else {
			fmt.Fprintln(stderr, "ERROR: --reset requires a recipe id")
			fmt.Fprint(stderr, recipeFilesUsage)
			return 2
		}
	}
	if doReset && recipeID != "" {
		fmt.Fprintf(stderr, "ERROR: unexpected positional argument: %s\n", recipeID)
		return 2
	}

	if root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	resolved, err := cdSkillsTarget(root)
	if err != nil {
		fmt.Fprintf(stderr, "cd: %s: %s\n", root, cdReason(err))
		return 1
	}
	if !regularInitFile(filepath.Join(resolved, "ai-specs", "ai-specs.toml")) {
		fmt.Fprintln(stderr, "Project not initialized. Run: ai-specs init")
		return 1
	}

	installRoot := home
	if exePath != "" {
		installRoot = homepkg.ResolveHome(exePath, "")
	}
	catalogHome := recipe.CatalogHome(home, installRoot)

	if doReset {
		if err := sync.ResetUserFiles(resolved, catalogHome, resetID, fileFilter, stdout); err != nil {
			fmt.Fprintf(stderr, "ERROR: %v\n", err)
			return 1
		}
		return 0
	}

	files, err := sync.ListUserFiles(resolved, catalogHome, recipeID)
	if err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return 1
	}
	if len(files) == 0 {
		fmt.Fprintln(stdout, "No user_files declared.")
		return 0
	}
	for _, f := range files {
		activeLabel := "inactive"
		if f.Active {
			activeLabel = "active"
		}
		if f.Description != "" {
			fmt.Fprintf(stdout, "[%-8s]  [%-9s]  %-14s  %s  — %s\n", activeLabel, f.State, f.RecipeID, f.Target, f.Description)
		} else {
			fmt.Fprintf(stdout, "[%-8s]  [%-9s]  %-14s  %s\n", activeLabel, f.State, f.RecipeID, f.Target)
		}
	}
	return 0
}
