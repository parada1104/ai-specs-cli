# Delta for worktree-flow

## MODIFIED Requirements

### Requirement: Worktree Ledger Port

Cleanup classification MUST be produced by a pure domain port of the autonomous
Go ledger core (`ledger.EvaluateWorktree`), not by an ad-hoc merge check inside
the cleanup actuator. The port MUST evaluate a normalized, provider-neutral
observation and MUST be deterministic: identical observations yield identical
outcomes, with no clock, filesystem, subprocess, network, or provider
dependency. Git-fact and provider-evidence acquisition MUST stay in the cleanup
actuator, which feeds the normalized observation to the port; the port MUST NOT
acquire anything itself. The port MUST NOT reuse the Tracker port's binding
witness, store, or checkpoints, and it MUST return only its own outcome
vocabulary (`detached`, `dirty`, `merged`, `unmerged`).

Evaluation precedence MUST be detached, then dirty, then merge proof. A detached
or dirty candidate MUST be preserved before any merge check is attempted.
Detached MUST outrank dirty. A merge MUST require a positive proof: a local proof
from the existing ancestry-first, patch-id, or tree-equivalence decision points,
or a provider merge commit that acquisition proved reachable from one of the
already-resolved base candidates. Missing, malformed, unmerged, or out-of-base
evidence MUST preserve the candidate as `unmerged`.

The optional provider evidence seam MUST be read-only acquisition: `gh pr list
--head <branch> --state all --json headRefOid,mergeCommit` MAY run only after the
local proofs are inconclusive, with the owning repository pinned as the command
directory. Every pull request reported for the branch MUST be scanned, and a merge
commit MUST be accepted only from a pull request whose reported `headRefOid` equals
the candidate's current tip; a missing or different head discards that record. Every
accepted merge commit MUST be checked against every resolved base candidate, and the
seam MUST NOT fetch, resolve an extra base candidate, or mutate the provider. It MUST
fail closed: a missing, failing, or malformed `gh` yields no evidence and the
candidate is preserved. Cleanup MUST remain the single Go actuator and MUST keep
owning every destructive safety check (protected branches, worktree-held branches,
remote-deletion ordering, and ledger-close-before-removal); the port performs no
mutation. All existing output strings (`would remove <name>`, `skipped <name>
(detached|dirty|unmerged)`, `removed <name>`, `failed <name> …`) MUST remain
unchanged.

#### Scenario: Normalized evaluator is deterministic and pure

- GIVEN a normalized Worktree observation
- WHEN the port evaluates it twice
- THEN both evaluations return the identical outcome
- AND the port performs no git, filesystem, network, or provider access

#### Scenario: Detached and dirty precede merge proof

- GIVEN a candidate that is detached and dirty while a merge proof is also present
- WHEN the port evaluates it
- THEN the outcome is `detached`
- AND a dirty but attached candidate carrying a merge proof yields `dirty`
- AND the candidate is preserved in both cases

#### Scenario: Local proof or read-only PR merge-commit evidence merges

- GIVEN a clean attached candidate whose branch work is proven locally
- WHEN the port evaluates it
- THEN the outcome is `merged`
- AND a candidate that fails every local proof but whose provider merge commit
  is proven reachable from a resolved base candidate also yields `merged`

#### Scenario: Every resolved base candidate is checked

- GIVEN several resolved base candidates and a provider merge commit reachable
  from one of them
- WHEN acquisition checks the evidence
- THEN the commit is accepted
- AND a commit reachable from none of them is not

#### Scenario: Merge commit is bound to the candidate tip

- GIVEN a pull request for the branch whose `headRefOid` differs from the candidate's current tip
- WHEN acquisition reads the provider evidence
- THEN its merge commit is discarded and the candidate is preserved as `unmerged`

#### Scenario: Missing or out-of-base evidence preserves

- GIVEN a clean attached candidate with no local proof and missing, malformed,
  or out-of-base provider evidence
- WHEN the port evaluates it
- THEN the outcome is `unmerged` and the worktree and branch are preserved

### Requirement: Repo Topology Configuration

The canonical topology key SHALL be `[project].repo_topology`, one of `auto`, `standalone`, `monorepo-apps`, `monorepo-submodules`; default `auto` when absent or empty. `recipes.worktree-flow.config.repo_topology` is a deprecated alias: it is still read when `[project].repo_topology` is absent, `[project].repo_topology` wins when both exist, and sync warns that the recipe key is deprecated and names `[project].repo_topology`. `ai-specs sync` MUST reject invalid values with non-zero exit and a diagnostic `invalid repo_topology '<value>'; allowed: auto | standalone | monorepo-apps | monorepo-submodules`, matching `gate_mode` validation. An explicit non-`auto` value SHALL bypass auto-detection and resolve to that topology.

An explicit topology MUST remain stable: `monorepo-apps` MUST NOT be silently reclassified to `standalone` or `monorepo-submodules` without an explicit manifest change and evidence.

#### Scenario: Default when unset is auto
- GIVEN a manifest with no `repo_topology` in `[project]` or under `recipes.worktree-flow.config`
- WHEN `ai-specs sync` resolves the topology
- THEN the configured value is `auto`
- AND no error is raised for the missing key

#### Scenario: Project key wins over the deprecated alias
- GIVEN `[project].repo_topology = "standalone"` and `recipes.worktree-flow.config.repo_topology = "monorepo-apps"`
- WHEN topology is resolved
- THEN the resolved topology is `standalone`

#### Scenario: Deprecated recipe key still works and warns
- GIVEN no `[project].repo_topology` and `recipes.worktree-flow.config.repo_topology = "standalone"`
- WHEN `ai-specs sync` runs
- THEN the resolved topology is `standalone`
- AND stderr warns that the recipe key is deprecated and names `[project].repo_topology`

#### Scenario: Invalid enum rejected at sync
- GIVEN `repo_topology = "nested"`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero
- AND stderr names `nested` as invalid
- AND stderr lists `auto | standalone | monorepo-apps | monorepo-submodules`

#### Scenario: Explicit standalone bypasses detection
- GIVEN `repo_topology = "standalone"`
- AND the project root has initialized `.gitmodules` entries
- WHEN topology is resolved
- THEN the resolved topology is `standalone`
- AND submodule auto-detection MUST NOT override the explicit value

#### Scenario: Explicit monorepo-apps bypasses detection
- GIVEN `repo_topology = "monorepo-apps"`
- AND the project root has initialized `.gitmodules` entries
- WHEN topology is resolved
- THEN the resolved topology is `monorepo-apps`
- AND submodule auto-detection MUST NOT override the explicit value

#### Scenario: Explicit monorepo-submodules bypasses detection
- GIVEN `repo_topology = "monorepo-submodules"`
- AND the project root has no `.gitmodules`
- WHEN topology is resolved
- THEN the resolved topology is `monorepo-submodules`
- AND absence of `.gitmodules` MUST NOT force `standalone`

#### Scenario: monorepo-apps is never silently reclassified
- GIVEN `repo_topology = "monorepo-apps"` and initialized `.gitmodules` entries appear later
- WHEN topology is resolved
- THEN the resolved topology remains `monorepo-apps`
- AND no reclassification to `standalone` or `monorepo-submodules` occurs without an explicit manifest change

### Requirement: Topology Surfacing

The resolved topology (not merely the configured `repo_topology` value) MUST be shown in the init wizard as a confirmable default next to project identity, in the interactive hub status panel, in noninteractive status output, and in the agent-facing project brief Project section.

#### Scenario: Wizard proposes auto-detected default and accepts override
- GIVEN an init wizard run on a repo whose auto-detect resolves to `monorepo-submodules`
- WHEN the topology prompt is shown after the project name
- AND the user selects an explicit override such as `standalone`
- THEN the default MUST have presented `auto` resolving to the detected topology
- AND the staged manifest MUST write `repo_topology = "standalone"` under `[project]`

#### Scenario: Hub panel shows resolved topology
- GIVEN a project with `repo_topology = "auto"` that resolves to `monorepo-submodules`
- WHEN the interactive hub status panel renders
- THEN it MUST display the resolved topology `monorepo-submodules`
- AND it MUST indicate the resolution was via `auto`

#### Scenario: Noninteractive status shows resolved topology
- GIVEN a project with an explicit `repo_topology = "standalone"`
- WHEN noninteractive status output runs
- THEN it MUST print a topology line showing resolved `standalone`
- AND it MUST indicate resolution via config

#### Scenario: Brief Project section includes resolved topology
- GIVEN worktree-flow is enabled and topology resolves to `monorepo-submodules` via `auto`
- WHEN the agent-facing project brief is rendered
- THEN the Project section MUST include a Repo topology line with the resolved value
- AND it MUST indicate via `auto` (or equivalent config-vs-auto provenance)

### Requirement: Ask-mode and message parity for shell blocks

When the shell-write path blocks (exit `2`), stderr MUST name the bash-bypass
risk and point the agent to create a dedicated worktree (e.g. `/worktree-new`).
Under `gate_mode=ask`, the shell block path MUST still refuse the write (exit `2`)
and MUST emit the same ask guidance as the path-write block: the agent is told to
ask the user where to put the work and the message offers three destinations —
(1) a dedicated worktree (recommended), or, when the command cwd differs from the
session cwd, continuing in the command cwd, (2) a feature branch in the current checkout, or (3)
writing on the protected branch with the user's explicit override. The ask message
MUST NOT advertise `WORKTREE_GATE_MODE=off`. `gate_mode=off` MUST disable shell
gating the same way it disables path gating. No additional bypass surface beyond
existing `gate_mode` / `WORKTREE_GATE_MODE` controls is permitted.

#### Scenario: Shell block message names bash-bypass and worktree creation

- GIVEN the main worktree is on a protected branch and `gate_mode` is `always`
- AND a high-confidence shell write targets a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command blocks it
- THEN it MUST exit `2`
- AND stderr MUST mention bash/shell bypass risk
- AND stderr MUST guide the agent to create a worktree (e.g. `/worktree-new`)

#### Scenario: Ask-mode block offers three destinations

- GIVEN `gate_mode=ask` (stamped or via env) and the main worktree is on a
  protected branch
- AND a high-confidence shell write would otherwise block
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`
- AND stderr MUST tell the agent to ask the user where to put the work and offer
  the three destinations
- AND stderr MUST NOT include `WORKTREE_GATE_MODE=off`

## ADDED Requirements

### Requirement: Integration target of an open branch is preserved

Cleanup SHALL read the open integration targets recorded for the clone in the ledger's
`worktree` section. A branch with a recorded target MUST be proven merged against that
target, never the project default base, and every recorded target MUST be protected
like a configured protected branch. A linked worktree whose branch is the recorded
target of another open branch MUST be reported as `skipped <name> (integration target
of an open branch)` and preserved.

#### Scenario: Target of an open branch is skipped

- GIVEN branch `feat/a` has a recorded integration target `feat/base`
- AND a linked worktree holds `feat/base`
- WHEN cleanup runs
- THEN it MUST report `skipped <name> (integration target of an open branch)`
- AND it MUST preserve the worktree and branch

#### Scenario: A branch is proven against its recorded target

- GIVEN branch `feat/a` has a recorded integration target `feat/base`
- WHEN cleanup evaluates `feat/a`
- THEN merge proof MUST be evaluated against the base candidates of `feat/base`, not the project default

### Requirement: Stale-branch sweep and final base sync

After the linked worktree candidates of a pass are handled, cleanup SHALL reconcile the
local branches that have no worktree in the same pass: a branch other than the base,
not protected, and not held by a worktree MUST be evaluated by the Worktree port
exactly like a linked candidate and, when merged, closed in the ledger, deleted
remotely and then locally, and reported `removed <branch>`; otherwise it MUST be
reported `skipped <branch> (<reason>)`. Local deletion SHALL try `git branch -d` and
fall back to `git branch -D` for a merged branch.

Only when every pass has completed without a failure, and the run is not a dry run,
cleanup SHALL perform the final base sync as its last operation: with the base branch
checked out in the primary worktree and its remote ref present, it MUST run `git pull
--ff-only <remote> <base>` and report `synced base <remote>/<base>`. It MUST report
`skipped base sync <base> (no remote)` or `skipped base sync <base> (remote ref
absent)` when there is nothing to pull, and it MUST fail when the base branch is not
checked out in the primary worktree.

#### Scenario: Merged branch without a worktree is swept

- GIVEN a local feature branch with no worktree whose work is proven merged
- WHEN cleanup runs
- THEN it MUST report `removed <branch>` after closing its ledger item and deleting it remotely and locally

#### Scenario: Base is synced last

- GIVEN every pass completed without a failure and the base branch is checked out in the primary worktree
- WHEN cleanup is not a dry run
- THEN it MUST run `git pull --ff-only` for the base and report `synced base <remote>/<base>`

#### Scenario: A failed pass skips the base sync

- GIVEN a candidate failed to be cleaned in a pass
- WHEN cleanup finishes
- THEN it MUST NOT run the final base sync and MUST exit `2`
