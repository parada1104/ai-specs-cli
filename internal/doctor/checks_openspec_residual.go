package doctor

// openspec-residual (odd-sin-tiers S8): in odd mode the OpenSpec tree is retired
// history, so an active artifact left in it is reported, never edited.

import (
	"fmt"
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// checkOpenspecResidual warns when an odd-mode repo still carries an active
// OpenSpec artifact: a config file or a change folder outside archive/.
func (d *Doctor) checkOpenspecResidual() {
	if planbuild.ResolveRepo(d.Root) != planbuild.ModeOdd {
		return
	}
	var active []string
	for _, name := range []string{"config.yaml", "config.yml"} {
		if isFile(filepath.Join(d.Root, "openspec", name)) {
			active = append(active, "openspec/"+name)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(d.Root, "openspec", "changes")); err == nil {
		for _, entry := range entries {
			if entry.Name() != "archive" && isDir(filepath.Join(d.Root, "openspec", "changes", entry.Name())) {
				active = append(active, "openspec/changes/"+entry.Name())
			}
		}
	}
	if len(active) == 0 {
		return
	}
	d.add(WARN, "openspec-residual", fmt.Sprintf(
		"mode = \"odd\" but openspec/ still holds active artifact(s): %v", active),
		"In odd mode plans live in odd/tasks/<change>.md and deltas in odd/changes/<change>/specs/; "+
			"retire the OpenSpec tree (archive each change under openspec/changes/archive/ and remove "+
			"openspec/config.yaml) instead of editing it.")
}
