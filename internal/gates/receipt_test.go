package gates

// The verify receipt grade (ROB-10 C5/S4/S8): a standard openspec change is graded
// by the receipt `ai-specs verify` recorded for HEAD, and an odd change only when
// its manifest declares a test command. The `## Verification` rows are no longer
// graded: they record nothing the gate reads.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/verifyreceipt"
)

// verificationPlan is a plan with one spec per requested number and a
// `## Verification` section. The section is not graded: rows are ignored.
func verificationPlan(specs int, rows string) string {
	specLines := ""
	for number := 1; number <= specs; number++ {
		specLines += fmt.Sprintf("- **S%d.** Fixture requirement %d\n", number, number)
	}
	return "## Specs\n\n" + specLines + "\n## Tasks\n\n" +
		"| ID | Spec | Tarea | Ruta | Commit |\n| --- | --- | --- | --- | --- |\n" +
		"| T1 | S1 | Fixture task | inline | pendiente |\n\n" +
		"## Verification\n\n" + rows + "\n## Log\n\n- **L1** — fixture request\n"
}

// gitIn runs one git command in root with a fixed identity.
func gitIn(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// certifyRoot makes root a repository whose manifest declares `true` as its test
// command, commits every fixture file, and records a passing receipt for HEAD.
func certifyRoot(t *testing.T, root string) string {
	t.Helper()
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"true\"\n")
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "fixture")
	head := gitIn(t, root, "rev-parse", "HEAD")
	if _, err := verifyreceipt.Write(root, head, []verifyreceipt.Receipt{
		{Kind: "test", Scope: ".", Cmd: "true", ExitCode: 0, HeadSHA: head},
	}); err != nil {
		t.Fatal(err)
	}
	return head
}

// TestStandardPassesWithAPassingReceiptForHead pins the success path: the receipt
// of the committed HEAD grades the standard change.
func TestStandardPassesWithAPassingReceiptForHead(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-ok", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)

	if result := CheckPremerge(root, "std-ok", tierOpt(TierStandard)); !result.OK {
		t.Fatalf("standard = %+v, want OK with a passing receipt for HEAD", result)
	}
}

// TestStandardBlocksWithoutAReceiptAndNamesTheFix pins the missing-receipt blocker
// and that it names the command that records it.
func TestStandardBlocksWithoutAReceiptAndNamesTheFix(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-none", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	head := certifyRoot(t, root)
	if err := os.Remove(verifyreceipt.Path(root, head)); err != nil {
		t.Fatal(err)
	}

	result := CheckPremerge(root, "std-none", tierOpt(TierStandard))
	want := "missing receipt for " + head + ": run `ai-specs verify --root " + root + "`"
	assertBlockerContains(t, result, want)
}

// TestStandardBlocksOnAFailingReceipt pins that a recorded non-zero exit blocks.
func TestStandardBlocksOnAFailingReceipt(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-fail", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	head := certifyRoot(t, root)
	if _, err := verifyreceipt.Write(root, head, []verifyreceipt.Receipt{
		{Kind: "test", Scope: ".", Cmd: "true", ExitCode: 2, HeadSHA: head},
	}); err != nil {
		t.Fatal(err)
	}

	assertBlockerContains(t, CheckPremerge(root, "std-fail", tierOpt(TierStandard)),
		"failing `true` exit 2")
}

// TestStandardBlocksWhenTheDeclaredCommandsChanged pins the stale blocker: a receipt
// whose (scope, cmd) list no longer matches the manifest does not certify HEAD.
func TestStandardBlocksWhenTheDeclaredCommandsChanged(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-stale", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"false\"\n")

	assertBlockerContains(t, CheckPremerge(root, "std-stale", tierOpt(TierStandard)),
		"stale: declared commands changed")
}

// TestStandardBlocksWithoutADeclaration pins that a standard change cannot be
// certified when nothing is declared, and the blocker names the declaration.
func TestStandardBlocksWithoutADeclaration(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-nodecl", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\nname = \"x\"\n")

	assertBlockerContains(t, CheckPremerge(root, "std-nodecl", tierOpt(TierStandard)),
		"no test command declared: set [project].test_command")
}

// TestStandardBlocksAnInvalidDeclaration pins the resolver error as a blocker.
func TestStandardBlocksAnInvalidDeclaration(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-bad", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"\"\n")

	assertBlockerContains(t, CheckPremerge(root, "std-bad", tierOpt(TierStandard)),
		"[project] test command is invalid")
}

// TestStandardRowsDoNotCountAsEvidence pins that a self-reported PASS row with no
// receipt does not satisfy the gate.
func TestStandardRowsDoNotCountAsEvidence(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-rows", "Depth: standard\n\n"+verificationPlan(1,
		"- **S1: PASS** — `go test ./...`, exit 0\n"), archiveOpts{spec: true})
	head := certifyRoot(t, root)
	if err := os.Remove(verifyreceipt.Path(root, head)); err != nil {
		t.Fatal(err)
	}

	if result := CheckPremerge(root, "std-rows", tierOpt(TierStandard)); result.OK {
		t.Fatal("a PASS row without a receipt must not pass a standard change")
	}
}

// TestLightDoesNotGradeTheReceipt pins that light stays advisory: no receipt, no blocker.
func TestLightDoesNotGradeTheReceipt(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "light-rcpt", "Depth: light\n\n"+verificationPlan(1, ""), archiveOpts{})
	certifyRoot(t, root)
	if err := os.RemoveAll(filepath.Dir(verifyreceipt.Path(root, "x"))); err != nil {
		t.Fatal(err)
	}

	if result := CheckPremerge(root, "light-rcpt", tierOpt(TierLight)); !result.OK {
		t.Fatalf("light = %+v, want OK without a receipt", result)
	}
}

// TestPremergeWithSkipVerifyReceiptLeavesTheReceiptUngraded pins the in-process
// option `changes finish` uses before its archive commit.
func TestPremergeWithSkipVerifyReceiptLeavesTheReceiptUngraded(t *testing.T) {
	root := newRepo(t)
	archiveWith(t, root, "std-skip", "Depth: standard\n\n"+verificationPlan(1, ""), archiveOpts{spec: true})
	certifyRoot(t, root)
	if err := os.RemoveAll(filepath.Join(root, ".git", "ai-specs")); err != nil {
		t.Fatal(err)
	}

	base := (*string)(nil)
	if result := CheckPremergeWith(root, "std-skip", tierOpt(TierStandard), base, PremergeOptions{SkipVerifyReceipt: true}); !result.OK {
		t.Fatalf("skipped = %+v, want OK", result)
	}
	if result := CheckPremergeWith(root, "std-skip", tierOpt(TierStandard), base, PremergeOptions{}); result.OK {
		t.Fatal("the standalone premerge must grade the missing receipt")
	}
}

// TestPrearchiveGradesTheReceiptOfStandard pins the pre-archive check: it grades
// the receipt as well, so a standard change is verified before it is archived.
func TestPrearchiveGradesTheReceiptOfStandard(t *testing.T) {
	root := newRepo(t)
	active := filepath.Join(root, "openspec", "changes", "pre-std")
	writeFile(t, filepath.Join(active, "tasks.md"), "Depth: standard\n\n"+verificationPlan(1, ""))
	writeFile(t, filepath.Join(active, "specs", "cap", "spec.md"), "# cap\n")
	head := certifyRoot(t, root)
	if err := os.Remove(verifyreceipt.Path(root, head)); err != nil {
		t.Fatal(err)
	}

	assertBlockerContains(t, CheckPrearchive(root, "pre-std", tierOpt(TierStandard)), "missing receipt for "+head)
}

// TestOddGradesTheReceiptOnlyWhenTheManifestDeclaresTests pins S8: an odd premerge
// is unchanged without a declaration, and graded with one.
func TestOddGradesTheReceiptOnlyWhenTheManifestDeclaresTests(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\nname = \"x\"\n")
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "odd")
	if result := CheckPremergeOdd(root, "thing"); !result.OK {
		t.Fatalf("undeclared odd = %+v, want unchanged OK", result)
	}

	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"true\"\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "declare")
	head := gitIn(t, root, "rev-parse", "HEAD")
	assertBlockerContains(t, CheckPremergeOdd(root, "thing"), "missing receipt for "+head)

	if _, err := verifyreceipt.Write(root, head, []verifyreceipt.Receipt{
		{Kind: "test", Scope: ".", Cmd: "true", ExitCode: 0, HeadSHA: head},
	}); err != nil {
		t.Fatal(err)
	}
	if result := CheckPremergeOdd(root, "thing"); !result.OK {
		t.Fatalf("declared odd with receipt = %+v, want OK", result)
	}
	if result := CheckPremergeOddWith(root, "thing", nil, PremergeOptions{SkipVerifyReceipt: true}); !result.OK {
		t.Fatalf("skipped odd = %+v, want OK", result)
	}
}

// An unparsable manifest must not silently disable the odd receipt grade.
func TestOddBlocksWhenTheManifestDoesNotParse(t *testing.T) {
	root := newRepo(t)
	writeFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"), "[project]\ntest_command = \"true\"\n[broken\n")
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "broken")
	assertBlockerContains(t, CheckPremergeOdd(root, "thing"), "run `ai-specs verify --root "+root+"`")
}
