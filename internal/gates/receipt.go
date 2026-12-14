package gates

// The verify receipt grade (ROB-10 C5): a standard openspec change and an odd
// change whose manifest declares a test command are graded by the receipt that
// `ai-specs verify` recorded for HEAD, not by self-reported evidence rows.

import (
	"errors"
	"fmt"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/planbuild"
	"ai-specs.dev/ai-specs/internal/testcmd"
	"ai-specs.dev/ai-specs/internal/toml"
	"ai-specs.dev/ai-specs/internal/verifyreceipt"
)

// verifyReceiptBlockers grades the receipt of HEAD at root against the declared
// test commands. A blocker names the fix: run `ai-specs verify --root <root>`.
func verifyReceiptBlockers(root string) []string {
	cmds, err := testcmd.ResolveAt(root)
	var missing *config.ManifestNotFoundError
	switch {
	case errors.As(err, &missing):
		return []string{"no test command declared: set [project].test_command, then run `ai-specs verify --root " +
			root + "`"}
	case err != nil:
		return []string{"[project] test command is invalid (" + err.Error() + "): fix it, then run `ai-specs verify --root " +
			root + "`"}
	}
	verdict := verifyreceipt.Check(root, cmds)
	if verdict.OK {
		return nil
	}
	return []string{fmt.Sprintf("%s: run `ai-specs verify --root %s`", verdict.Reason, root)}
}

// oddDeclaresTests reports whether the manifest at root declares a test command,
// valid or not. A missing manifest declares nothing, so odd is unchanged; a
// manifest that does not parse fails closed so the grade reports it.
func oddDeclaresTests(root string) bool {
	manifest, err := config.LoadManifest(planbuild.ManifestPathFor(root))
	if err != nil {
		var missing *config.ManifestNotFoundError
		return !errors.As(err, &missing)
	}
	return declaresTests(manifest)
}

// declaresTests is testcmd.Declared, named here so the odd grade reads one predicate.
func declaresTests(manifest *toml.Table) bool {
	return testcmd.Declared(manifest)
}
