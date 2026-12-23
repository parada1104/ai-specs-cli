package shared

import (
	"strings"
	"unicode"
)

// PatchTargets returns every path a patch text writes: the added, updated and
// deleted files and the destinations of moves, in order. It reads the format of
// OpenCode's apply_patch and patch tools (tool_input.patchText), whose only
// argument is the text. The paths stay as written; the tool resolves relative
// ones against its project directory, the event's cwd.
//
// A text the tool itself would reject may still yield paths: grading a write
// that is not going to happen is harmless, missing one is not.
func PatchTargets(text string) []string {
	var targets []string
	inUpdate := false
	for _, line := range strings.Split(text, "\n") {
		// The lines of an update start with a space when they are context, so an
		// indented header there is file content. Elsewhere OpenCode may trim it.
		if !inUpdate {
			line = strings.TrimLeftFunc(line, patchSpace)
		}
		if !strings.HasPrefix(line, "***") {
			continue
		}
		for _, header := range []string{"*** Add File:", "*** Delete File:", "*** Update File:", "*** Move to:"} {
			rest, ok := strings.CutPrefix(line, header)
			if !ok {
				continue
			}
			if header != "*** Move to:" {
				inUpdate = header == "*** Update File:"
			}
			if path := strings.TrimFunc(rest, patchSpace); path != "" {
				targets = append(targets, path)
			}
			break
		}
	}
	return targets
}

// patchSpace is what JavaScript's trim removes.
func patchSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }
