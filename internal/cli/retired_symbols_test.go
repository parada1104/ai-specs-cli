package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRetiredSymbolsStayGone is change-ledger-t10's guard: the pieces the redesign
// retired must not come back under any Go source, and no shipped help or recipe text
// may advertise the retired declaration verb.
func TestRetiredSymbolsStayGone(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goSymbols := []string{
		"PersistConflict", "AppendDecisionToPrimary", // T6b
		"DeclareCeremonyNone", "CeremonyNone", // changes start --none
		"trackerGateApplyStartBind", "ResolveProviderItem", // the md bind
		"trackerGateDefaultProdDirs", "trackerGateProdDirsEnv", // the folder matcher
	}
	self := filepath.Join(root, "internal", "cli", "retired_symbols_test.go")
	var found []string
	scan := func(path string, needles []string) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, needle := range needles {
			if strings.Contains(string(raw), needle) {
				rel, _ := filepath.Rel(root, path)
				found = append(found, rel+": "+needle)
			}
		}
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".worktrees", "node_modules", "odd":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && path != self {
			scan(path, goSymbols)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	verb := []string{"changes start --none"}
	scan(filepath.Join(root, "internal", "cli", "help.txt"), verb)
	err = filepath.WalkDir(filepath.Join(root, "catalog", "recipes"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ext := filepath.Ext(path); ext == ".toml" || ext == ".md" {
			scan(path, verb)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("retired symbols are back:\n%s", strings.Join(found, "\n"))
	}
}
