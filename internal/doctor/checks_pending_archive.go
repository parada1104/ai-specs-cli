package doctor

// The local, pre-push check: a change promoted but not yet archived owes
// `ai-specs changes finish` before its pull request. Nothing here reads the
// archive manifest; the check looks at the active change folder and the
// canonical tree, which is what the author can still act on.

import (
	"fmt"

	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/specs"
)

func (d *Doctor) checkPendingArchive() {
	mode := planbuild.ResolveRepo(d.Root)
	change, ok := planbuild.ChangeFromBranch(planbuild.Branch(d.Root))
	if !ok {
		return
	}
	reason := specs.PendingArchive(d.Root, mode, change)
	if reason == "" {
		return
	}
	d.add(WARN, "pending-archive", reason,
		fmt.Sprintf("ai-specs changes finish --root %s", d.Root))
}
