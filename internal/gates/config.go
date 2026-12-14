package gates

import "path/filepath"

// removedTierBlocker is the migration message for a change that declares the
// full tier this contract removed. It points at standard so nobody is downgraded
// silently.
func removedTierBlocker(location string) string {
	return location + ": the full tier was removed: migrate the change to `Depth: standard` " +
		"(the plan plus at least one `specs/` delta)"
}

// repoRelative is the repository-relative path the blockers name.
func repoRelative(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return relative
}
