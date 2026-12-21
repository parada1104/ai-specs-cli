package planbuild

// Promoted-spec discovery (plan-build-flow-read-promoted-specs): the canonical spec
// tree of the mode is what an explore reads first, so a read-only report can name it
// without anyone walking the tree by hand. Discovery is a report, never a grade: an
// absent or unreadable tree answers an empty list and never an error.

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// promotedSpecsSkipped are directory names never listed as promoted specs: task logs,
// evidence, change folders and archives are history, not the canonical contract.
var promotedSpecsSkipped = map[string]bool{
	"tasks":    true,
	"evidence": true,
	"changes":  true,
	"archive":  true,
}

// PromotedSpecs lists the Markdown files of the mode's canonical spec tree
// (odd/specs/ in odd mode, openspec/specs/ otherwise) as sorted, slash-separated
// paths relative to root. Directories named tasks, evidence, changes or archive are
// skipped at any depth. An absent, empty or unreadable tree answers nil.
func PromotedSpecs(root, mode string) []string {
	base := SpecsBase(root, mode)
	var found []string
	_ = filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() && path != base {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if path != base && promotedSpecsSkipped[entry.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		found = append(found, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(found)
	return found
}
