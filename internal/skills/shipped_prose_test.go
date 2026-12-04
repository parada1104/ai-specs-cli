// Ported from tests/test_orca_aware_delegation_skill.py (prose, references file
// and section order) and tests/test_testing_foundation_skill.py.
package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func shippedAsset(t *testing.T, parts ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func orcaSkill(t *testing.T) (text, commands string) {
	t.Helper()
	dir := []string{"ai-specs", "skills", "orca-aware-delegation"}
	return shippedAsset(t, append(dir, "SKILL.md")...),
		shippedAsset(t, append(dir, "references", "orca-lifecycle-commands.md")...)
}

func requireContains(t *testing.T, haystack string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			t.Errorf("missing %q", needle)
		}
	}
}

func requireAbsent(t *testing.T, haystack string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			t.Errorf("must not contain %q", needle)
		}
	}
}

// indexOf is Python's str.index: a missing needle fails instead of returning -1.
func indexOf(t *testing.T, haystack, needle string) int {
	t.Helper()
	i := strings.Index(haystack, needle)
	if i < 0 {
		t.Fatalf("missing %q", needle)
	}
	return i
}

func requireBefore(t *testing.T, label string, a, b int) {
	t.Helper()
	if a >= b {
		t.Errorf("%s: position %d is not before %d", label, a, b)
	}
}

func linesContaining(text, needle string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, needle) {
			out = append(out, line)
		}
	}
	return out
}

func TestOrcaActivationAndNormalRouteBoundaryAreExplicit(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"Activate only when the request explicitly names Orca CLI",
		"Do not activate because `orca` exists",
		"an environment variable exists",
		"worktree-flow is enabled",
		"request says only \"delegate\"",
		"Keep the normal non-Orca route unchanged",
		"Standalone/direct worktrees created by `ai-specs` are discoverable by Orca",
	)
}

func TestOrcaHydrationPrecedesOrcaDispatch(t *testing.T) {
	text, _ := orcaSkill(t)
	worktree := indexOf(t, text, "use `/worktree-new`")
	sync := indexOf(t, text, "Run `ai-specs sync <absolute-worktree>`")
	dispatch := indexOf(t, text, "Hand Orca the existing selector")
	requireBefore(t, "worktree before sync", worktree, sync)
	requireBefore(t, "sync before dispatch", sync, dispatch)
	requireContains(t, text,
		"do not substitute `sync-agent`",
		"git -C <absolute-worktree> rev-parse --show-toplevel",
		"path:<absolute-worktree>",
		"Never copy generated files or secrets",
	)
}

func TestOrcaOwnershipSubrepoBoundaryAndFailureBehaviorArePinned(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"canonical/main agent is human-facing",
		"Orca owns runtime, Run, Task, Dispatch, and terminal control",
		"A worker owns change content only",
		"must not create, remove, reassign, or independently manage",
		"For `monorepo-submodules`, fail closed",
		"Superrepo discovery does not imply subrepo worktree discovery",
		"preserve the worktree for inspection",
		"Never silently create a duplicate",
	)
}

func TestOrcaEveryLaunchIsAVisibleInteractiveOrcaTUISession(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"visible interactive TUI session created through Orca",
		"`worker-start` or an Orca terminal surface",
		"Never launch a worker with `claude -p`",
		"`opencode run`",
		"a provider API call",
		"a background/headless provider process",
		"any equivalent programmatic invocation",
	)
	launch := indexOf(t, text, "visible interactive TUI session created through Orca")
	dispatch := indexOf(t, text, "Hand Orca the existing selector")
	requireBefore(t, "launch rule before dispatch", launch, dispatch)
}

func TestOrcaWorkerDoneDoesNotImplyTerminalClosure(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"`worker_done` reports task completion only",
		"it never implies terminal closure",
	)
}

func TestOrcaRetainIsAskedRecordedAndReleaseIsNeverAutomatic(t *testing.T) {
	text, commands := orcaSkill(t)
	requireContains(t, text,
		"Ask the human whether the TUI stays retained for inspection or continuation",
		"record the answer",
		"use `worker-retain` when it does",
		"Use `worker-release` only for an explicit close/cleanup decision",
		"after judging the worker finished",
		"Never release automatically as the default after `worker_done`",
	)
	requireBefore(t, "retain before release",
		indexOf(t, text, "`worker-retain`"), indexOf(t, text, "`worker-release`"))

	requireContains(t, commands, "worker-retain")
	release := linesContaining(commands, "orca orchestration worker-release")
	if len(release) == 0 {
		t.Fatal("no worker-release line in the commands reference")
	}
	for _, line := range release {
		if !strings.Contains(line, "only on an explicit human close decision") {
			t.Errorf("release line lacks the explicit-decision guard: %q", line)
		}
	}
}

func TestOrcaExamplesUseExistingWorktreeWithoutUnsupportedCreationFlags(t *testing.T) {
	text, commands := orcaSkill(t)
	requireContains(t, commands,
		"orca orchestration worker-start --task <task_id> "+
			"--worktree path:<absolute-worktree> --agent codex --json",
		"orca terminal send --terminal <handle> --text",
	)
	requireAbsent(t, text, "orca worktree create")
	requireAbsent(t, commands, "orca worktree create")
}

func TestOrcaExistingWorktreeReuseOmitsSetup(t *testing.T) {
	text, commands := orcaSkill(t)
	requireContains(t, text,
		"reuses that exact path and rejects `--setup`",
		"omit `--setup`",
		"setup is `not_applicable`",
	)
	start := linesContaining(commands, "orca orchestration worker-start")
	if len(start) == 0 {
		t.Fatal("no worker-start line in the commands reference")
	}
	for _, line := range start {
		requireContains(t, line, "--worktree path:<absolute-worktree>")
		requireAbsent(t, line, "--setup", "new-child", "new-top-level")
	}
}

func TestOrcaSupervisedLifecycleSequenceIsPinned(t *testing.T) {
	text, commands := orcaSkill(t)
	runCreate := indexOf(t, commands, "orca orchestration run-create")
	taskCreate := indexOf(t, commands, "orca orchestration task-create")
	workerStart := indexOf(t, commands, "orca orchestration worker-start")
	wait := indexOf(t, commands, "orca orchestration check --wait")
	retain := indexOf(t, commands, "orca orchestration worker-retain")
	release := indexOf(t, commands, "orca orchestration worker-release")
	requireBefore(t, "run-create before task-create", runCreate, taskCreate)
	requireBefore(t, "task-create before worker-start", taskCreate, workerStart)
	requireBefore(t, "worker-start before wait", workerStart, wait)
	requireBefore(t, "wait before retain", wait, retain)
	requireBefore(t, "retain before release", retain, release)
	requireContains(t, commands, "--types worker_done,escalation,question")
	requireContains(t, text, "canonical orchestrator keeps lifecycle ownership")
}

func TestOrcaReadinessIsNotProofAndRetryReusesTaskAndPath(t *testing.T) {
	text, commands := orcaSkill(t)
	requireContains(t, text,
		"is not proof the worker executed the task",
		"`ready`",
		"`input_accepted`",
		"meaningful readiness/activity",
		"final `worker_done`",
		"never create a duplicate worktree",
	)
	requireContains(t, commands,
		"orca orchestration worker-show --dispatch",
		"--retry-of",
	)
	var retry []string
	for _, line := range linesContaining(commands, "--retry-of") {
		if strings.HasPrefix(line, "orca orchestration") {
			retry = append(retry, line)
		}
	}
	if len(retry) == 0 {
		t.Fatal("no retry line in the commands reference")
	}
	for _, line := range retry {
		requireContains(t, line, "--task <task_id>", "--worktree path:<absolute-worktree>")
	}
}

func TestOrcaPreAndPostSyncBaselinesAreBothCaptured(t *testing.T) {
	text, _ := orcaSkill(t)
	pre := indexOf(t, text, "pre-sync baseline")
	post := indexOf(t, text, "post-sync baseline")
	dispatch := indexOf(t, text, "Hand Orca the existing selector")
	requireBefore(t, "pre before post", pre, post)
	requireBefore(t, "post before dispatch", post, dispatch)
	requireContains(t, text,
		"capture the pre-sync baseline with `git -C <absolute-worktree> status --short`",
		"capture the post-sync baseline with `git -C <absolute-worktree> status --short`",
	)
}

func TestOrcaPostSyncBaselineSeparatesProvisioningFilesFromWorkerContent(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"`AGENTS.md`",
		"`ai-specs/.ai-specs.lock`",
		"managed recipe overrides",
		"generated runtime/recipe files",
		"worker-owned change content",
		"preserve unrelated pre-existing changes",
		"Attribute provisioning-owned generated files to sync, not to the worker",
	)
}

func TestOrcaCommitBoundaryExcludesSyncOutput(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"Before any commit or staging",
		"revert or exclude only the sync-generated provisioning paths back to their pre-sync state",
		"stage only the worker-owned change paths",
		"Never commit sync output merely because it is tracked or changed",
		"Only an explicit separate authorization can make a provisioning change part of the deliverable",
	)
	requireBefore(t, "baseline before commit boundary",
		indexOf(t, text, "pre-sync baseline"), indexOf(t, text, "Before any commit or staging"))
}

func TestOrcaWorkerNeverCommitsAndOrchestratorOwnsTheDecision(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"must not stage, commit, push, or merge",
		"the canonical orchestrator owns the final staging and commit decision",
	)
}

func TestOrcaWorkerMustVerifyRepoContextBeforeWriting(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text,
		"git rev-parse --show-toplevel",
		"git branch --show-current",
		"git worktree list",
		"before its first write",
		"defense in depth",
		"OpenCode subagent/MCP, Pi/OMP, and Cursor",
	)
}

func TestOrcaBodyStaysWithinLLMFirstBudget(t *testing.T) {
	text, _ := orcaSkill(t)
	parts := strings.SplitN(text, "---", 3)
	if len(parts) != 3 {
		t.Fatal("skill has no frontmatter delimiters")
	}
	if words := len(strings.Fields(parts[2])); words > 950 {
		t.Errorf("body is %d words, want <= 950", words)
	}
}

func TestOrcaCommandsReferenceIsLinkedFromTheSkill(t *testing.T) {
	text, _ := orcaSkill(t)
	requireContains(t, text, "references/orca-lifecycle-commands.md")
}

func TestOrcaRequiredSectionsAreInStyleGuideOrder(t *testing.T) {
	text, _ := orcaSkill(t)
	sections := []string{
		"## Activation Contract",
		"## Hard Rules",
		"## Decision Gates",
		"## Execution Steps",
		"## Output Contract",
		"## References",
	}
	positions := make([]int, len(sections))
	for i, section := range sections {
		positions[i] = indexOf(t, text, section)
	}
	if !sort.IntsAreSorted(positions) {
		t.Errorf("sections out of order, positions %v", positions)
	}
}

// Batch 16 moved the suite to Go and shell; a prose claim that it is Python is
// the defect this pin exists for. It reads the real README, not an asset.
func TestReadmeDoesNotCallTheSuitePython(t *testing.T) {
	requireAbsent(t, shippedAsset(t, "README.md"), "Python test suite")
}

// The sentence on the `./tests/run.sh` line is Go and shell since batch 16.
func TestTestingFoundationSkillDefinesMVPPolicyCommandsLayersAndDeferredTooling(t *testing.T) {
	text := shippedAsset(t, "catalog", "skills", "testing-foundation", "SKILL.md")
	requireContains(t, text,
		"# Testing Foundation",
		"Testing is part of the ai-specs MVP as a cross-cutting quality foundation.",
		"`./tests/run.sh` runs the Go test suite (root and nested gate modules) and the vault fs shell test.",
		"`./tests/validate.sh` runs syntax checks and then `./tests/run.sh`.",
		"Unit tests for pure parsing, normalization, rendering, and validation logic.",
		"Integration-style CLI or sync tests for generated files and command flows.",
		"Documentation/generated artifact tests when README, AGENTS.md, templates, or",
		"Smoke validation through `./tests/validate.sh` before a change is considered",
		"record RED/GREEN and final validation in",
		"Coverage, linting, type checking, and formatting are desirable but not blocking",
	)
}

func TestReadmeReferencesTestingAndValidate(t *testing.T) {
	readme := shippedAsset(t, "README.md")
	requireContains(t, readme, "Testing foundation exists", "skill-sync")
	requireAbsent(t, readme, "## Testing foundation")
}
