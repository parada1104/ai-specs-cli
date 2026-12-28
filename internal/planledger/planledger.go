package planledger

// The plan ledger's root-module port (change-ledger-v2 S14): the CLI's one way to the
// plan section of the versioned ledger file. This package used to own an append-only
// line file at the repository root; that file is now a read-only predecessor the
// ledger absorbs on read (T6b), so nothing here writes it.

import (
	"errors"
	"path/filepath"

	"ai-specs.dev/worktree-gate/ledger"
)

// Path is the predecessor's repository-relative location: the line file one build
// wrote per checkout, before the plan section existed. It is read on load and never
// written again.
const Path = ".ai-specs/plan-ledger.jsonl"

// File is the predecessor's absolute path for a repository root.
func File(root string) string { return filepath.Join(root, filepath.FromSlash(Path)) }

// readWork is this checkout's ledger and the plan identity its rows are keyed by, in the
// read form: no creation token is minted, so a report leaves the git admin directory
// byte-identical. The key is the common dir plus the worktree root: a declaration
// belongs to the worktree, so a renamed branch neither loses it nor brings it back.
func readWork(root string) (ledger.StoreLocation, ledger.PlanIdentity, error) {
	ident := ledger.PlanIdentityReadAt(root, nil)
	if ident.CommonDir == "" || ident.Root == "" {
		return ledger.StoreLocation{}, ledger.PlanIdentity{},
			errors.New("plan ledger: cannot name this checkout (no Git common dir)")
	}
	return ledger.LedgerAt(ident.CommonDir).WithPlanSource(File(root), ident), ident, nil
}

// Store is the ledger file the plan section lives in, for the messages a verb prints.
// It needs no branch, so a repository without a commit still names its ledger. It is a
// read-form identity too: naming the ledger never mints a token.
func Store(root string) string {
	ident := ledger.PlanIdentityReadAt(root, nil)
	if ident.CommonDir == "" {
		return ""
	}
	return ledger.StorePath(ident.CommonDir)
}

// Ledger is the CLI's read handle on this checkout's ledger: the file every section
// answers from, the report of what reaching it took, and the plan identity its rows are
// keyed by. One load answers all three capabilities, so a composite report can never
// disagree with itself about what the ledger holds.
type Ledger struct {
	File   ledger.LedgerFile
	Report ledger.StoreReport
	Ident  ledger.PlanIdentity
	Path   string
}

// Load reads the whole ledger once, in the read form: it never mints the creation token,
// never writes and never takes the lock. When the file cannot be read, the result still
// names the checkout and the file: Git answered, the ledger did not.
func Load(root string) (Ledger, error) {
	loc, ident, err := readWork(root)
	if err != nil {
		return Ledger{}, err
	}
	file, report, err := loc.Load()
	if err != nil {
		return Ledger{Ident: ident, Path: loc.Path}, err
	}
	return Ledger{File: file, Report: report, Ident: ident, Path: loc.Path}, nil
}

// Workstream reports the standing declaration that this checkout is not a change, and
// why the ledger could not answer. No verb writes a declaration any more; the ones
// already recorded keep their meaning.
func Workstream(root string) (declared bool, reason string, err error) {
	loaded, err := Load(root)
	if err != nil {
		return false, "", err
	}
	declared, reason = loaded.File.Plan.Workstream(loaded.Ident.Key())
	return declared, reason, nil
}
