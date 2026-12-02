package specs

// The pre-push predicate and doctor share: a change that is promoted but still
// active owes the archive before its pull request.

import (
	"fmt"
	"os"
	"path/filepath"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// PendingArchive reports why a branch is not ready to push, "" when it is. It
// reads the change folder and the canonical tree only; the archive manifest is
// never consulted, because the archive happens after this check passes.
func PendingArchive(root, mode, change string) string {
	if change == "" {
		return ""
	}
	folder := planbuild.ChangeFolder(root, mode, change)
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return ""
	}
	if !planbuild.HasDeltaDir(folder) && !planbuild.PlanIsValidForMode(root, mode, change) {
		return ""
	}
	if len(CheckFolderParityForMode(root, folder, mode)) > 0 {
		return fmt.Sprintf("the change %s is active and its delta is not promoted: run "+
			"'ai-specs changes finish --root .' to promote, verify and archive it in one step", change)
	}
	return fmt.Sprintf("the change %s is promoted but still active: run 'ai-specs changes finish "+
		"--root .' so the archive lands in the same push as the promotion", change)
}

// ArchiveFolderPresent reports whether the change already has an archive entry,
// which is the only fact a reader may take from the archive tree.
func ArchiveFolderPresent(root, mode, change string) bool {
	entry := planbuild.ArchiveEntry(root, mode, change)
	if entry == "" {
		return false
	}
	info, err := os.Lstat(filepath.Join(entry))
	return err == nil && info.IsDir()
}
