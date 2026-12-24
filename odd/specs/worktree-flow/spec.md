# worktree-flow Specification

> Spec for the worktree-flow recipe and its cleanup/detection heuristics.

## Purpose

Governs how worktree-related operations (creation, detection, cleanup) behave across
repo topologies (`standalone`, `monorepo-apps`, `monorepo-submodules`), with a focus on
accurate merge detection, conservative safety checks, and topology-aware create/clean paths.

## Requirements

### Requirement: Positive Base Candidate Resolution for Merge Detection

The system MUST treat a worktree branch as removable only when an ordered local
base candidate proves either ancestry or complete patch-id equivalence for the
branch's unique commits. Complete patch-id equivalence MUST account for every
commit on a multi-commit branch. A base that represents only a subset of the
branch changes MUST remain unmerged. A later revert of the branch changes MUST
not be treated as proof that the branch is merged.

The existing candidate order remains authoritative: exact `--base`, configured
upstream, configured remote-tracking ref, and the conditional `origin/<base>`
fallback only when the configured remote-tracking ref does not resolve. Base
candidate resolution MUST use only local refs and MUST NOT fetch. The
implementation MUST preserve the current ancestry-first and `git cherry`
patch-id decision points. A host squash merge MUST be provable from local git
state alone, so that GitLab and Bitbucket merges need no provider CLI: the
branch is merged when one non-merge commit the base candidate gained since the
merge-base carries exactly the branch's combined patch (`git patch-id --stable`
of merge-base..tip), whether the squash commit sits directly on the target or
behind a merge commit. A base commit carrying the inverse of that combined patch
means the squash was reverted and MUST preserve the branch. A squash edited
while merging matches no commit and proves nothing locally. When those local
decision points are inconclusive, cleanup MAY acquire read-only provider
merge-commit evidence as specified by the Worktree Ledger Port requirement: that
acquisition never resolves or extends a base candidate, never mutates the
provider, and fails closed.

#### Scenario: Multi-commit regular merge is eligible

- GIVEN a clean feature worktree whose branch contains at least two commits
- AND the complete branch tip is integrated into the selected base by a regular
  merge or fast-forward
- WHEN `worktree-cleanup.sh --base <base> --dry-run` runs
- THEN it MUST report `would remove <name>`
- AND the branch and worktree MUST be removable in normal mode

#### Scenario: Multi-commit squash merge is eligible

- GIVEN a clean feature worktree whose branch contains at least two commits
- AND the feature changes are integrated into the selected base as one or more
  new squash commits
- AND the original branch tip is not an ancestor of the base
- WHEN cleanup evaluates the branch
- THEN complete patch-id equivalence MUST prove the branch as merged
- AND dry-run MUST report `would remove <name>`

#### Scenario: GitLab or Bitbucket squash merge is eligible without a provider CLI

- GIVEN a clean feature worktree whose branch contains at least two commits
- AND the host squashed them into one commit on the base, directly or behind a
  merge commit
- AND the base later changed one of the branch's own paths
- AND no provider CLI is available
- WHEN cleanup evaluates the branch
- THEN the squash commit's patch-id MUST prove the branch as merged
- AND dry-run MUST report `would remove <name>`

#### Scenario: Lookalike squash is preserved

- GIVEN the base gained commits touching the branch's paths with different
  content, or the branch gained a commit after its squash
- WHEN cleanup evaluates the branch without provider evidence
- THEN it MUST report `skipped <name> (unmerged)`

#### Scenario: Partial squash is preserved

- GIVEN a feature branch contains at least two commits
- AND the selected base represents only a strict subset of those changes
- WHEN cleanup evaluates the branch
- THEN it MUST report `skipped <name> (unmerged)`
- AND it MUST preserve both the worktree and branch

#### Scenario: Reverted change is preserved

- GIVEN a feature branch's changes were integrated into the base and later
  reverted so the branch's complete patch is no longer present
- WHEN cleanup evaluates the branch
- THEN it MUST report `skipped <name> (unmerged)`
- AND it MUST preserve both the worktree and branch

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
vocabulary (`detached`, `dirty`, `no commits of its own`, `merged`, `unmerged`).

Evaluation precedence MUST be detached, then dirty, then merge proof. A detached
or dirty candidate MUST be preserved before any merge check is attempted.
Detached MUST outrank dirty. A merge MUST require a positive proof: a local proof
from the existing ancestry-first, patch-id, or tree-equivalence decision points,
or a provider merge commit that acquisition proved reachable from one of the
already-resolved base candidates. Missing, malformed, unmerged, or out-of-base
evidence MUST preserve the candidate as `unmerged`.

A merge proof alone MUST NOT make a candidate removable: a branch that was just created
from its base is contained in it without having done any work. Acquisition MUST also
prove that the branch's current tip was written by an operation that creates commits on
that branch (commit, merge commit, cherry-pick, revert, am, or a rebase that kept commits), read from
the branch's own reflog, and, for a linked worktree, that its HEAD reached that tip through
work done inside it (a checkout or a reset does not count), so reusing a merged branch name
is not work. Without that record, including when it is missing or expired,
the port MUST answer `no commits of its own` and the candidate MUST be preserved.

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
unchanged; `skipped <name> (no commits of its own)` joins them.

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

#### Scenario: A new worktree without commits is preserved

- GIVEN a clean linked worktree whose branch was created from the base and has no commit of its own
- WHEN the base advances and cleanup runs
- THEN it MUST report `skipped <name> (no commits of its own)`
- AND the worktree, its ignored files and its branch MUST survive

### Requirement: Conservative Skip for Dirty Worktrees

The system MUST preserve dirty, main, detached, unmerged, and topology-protected
worktrees before any removal. Dirty status MUST be checked before merge proof.
The main worktree MUST never be removed even when its branch is fully merged.
Detached worktrees under the configured directory MUST be reported as detached
and preserved. Under topology-aware cleanup, uninitialized modules, explicit
out-of-scope modules, and unproven relationships MUST not become removal
candidates.

#### Scenario: Detached worktree is preserved

- GIVEN a detached worktree exists under the configured worktree directory
- WHEN cleanup runs
- THEN it MUST report `skipped <name> (detached)`
- AND it MUST not remove the worktree or any branch

#### Scenario: Main worktree is never removed

- GIVEN the main repository worktree is on a protected or integration branch
- WHEN cleanup runs from the repository root
- THEN it MUST not report the main worktree as removable
- AND it MUST leave the main worktree unchanged

#### Scenario: Topology-protected worktree is preserved

- GIVEN a worktree belongs to an uninitialized, unproven, or explicitly
  out-of-scope submodule topology
- WHEN cleanup runs from the superproject or with a different module scope
- THEN it MUST not scan that worktree as an eligible candidate
- AND it MUST preserve the worktree and branch

### Requirement: Bounded Candidate Resolution
Candidate-base resolution MUST use only refs already present in the local repository. It MUST NOT trigger `git fetch`, and it MUST NOT perform any network operation as part of base resolution. The only optional network read in cleanup is the read-only provider merge-commit acquisition specified by the Worktree Ledger Port requirement, which runs after local proofs are inconclusive and never resolves or extends a base candidate.

#### Scenario: Missing remote does not fetch
- GIVEN `origin/main` is absent locally
- AND local `main` plus its upstream ref are already present
- WHEN cleanup resolves base candidates
- THEN it MUST complete without fetch or network access
- AND it MUST decide using only local refs

### Requirement: Pre-delegation worktree/branch check in the always-on brief

The `worktree-flow` recipe SHALL publish an always-on `workflow_rules` brief
fragment requiring the orchestrator to verify the current worktree and branch
before dispatching a write-capable subagent or task, independent of whether a
runtime `pre-tool-use` hook will fire for delegated tool calls. Under a
resolved `monorepo-submodules` topology, that rule SHALL also require verifying
*which git repository* is active (superproject vs submodule path) via
`git rev-parse --show-toplevel` before dispatching write-capable subagents or
tasks — not only branch and worktree-list checks.

#### Scenario: Brief rule present in recipe declaration
- GIVEN the catalog `worktree-flow` recipe
- WHEN its `[provides.brief].workflow_rules` are read
- THEN at least one rule SHALL require verifying worktree/branch before
  dispatching write-capable subagents/tasks
- AND SHALL state that runtime pre-tool-use hooks must not be the sole guard
  for delegated work on harnesses where subprocess calls may bypass the hook

#### Scenario: Brief requires which-repo check under monorepo-submodules
- GIVEN the catalog `worktree-flow` recipe with resolved topology `monorepo-submodules`
- WHEN its `[provides.brief].workflow_rules` are read
- THEN at least one rule SHALL require verifying which git repository is active
  (superproject vs submodule path) via `rev-parse --show-toplevel` before
  dispatching write-capable subagents/tasks
- AND SHALL NOT treat branch or worktree-list checks alone as sufficient under
  that topology

### Requirement: worktree-cleanup.sh submodule enumeration

Under a resolved `monorepo-submodules` topology, `worktree-cleanup.sh` MUST iterate every initialized submodule (via `git submodule foreach` and/or per-module `git -C`) and MUST NOT trust the superproject `git worktree list` alone as the candidate source. Under the submodule topologies the superproject is a candidate source of its own: when no scope is given, its pass runs alongside every module pass, and each pass touches only the worktrees and branches of its own repository. A scope names modules only and never adds the superproject pass; when the repository has initialized submodules, a scope that matches none of them runs no pass and MUST NOT fall back to the superproject. A repository with no initialized submodule resolves as standalone: the scope is inert and the single root pass runs. A failure to list the submodules is an error, not a superproject-only run. Under `standalone` and `monorepo-apps`, cleanup MUST keep byte-identical single-pass behavior over the repository root so the existing Positive Base Candidate Resolution merge-detection scenarios remain unchanged. An optional `--submodule` / `--subrepo` scope flag MAY limit the scan; when omitted, the default MUST be all initialized submodules plus the superproject. Uninitialized (`-` prefix) submodules MUST be skipped, not scanned.

#### Scenario: Standalone repo cleanup unchanged
- GIVEN a standalone repo with no `.gitmodules`
- AND a clean merged feature worktree under the shared worktrees dir
- WHEN `worktree-cleanup.sh --base main --dry-run` runs
- THEN behavior MUST match today's single-pass cleanup
- AND it MUST report `would remove` for the merged worktree using the same output lines as before

#### Scenario: Merged feature worktree under one submodule is cleaned
- GIVEN a superproject with initialized submodule `apps/api`
- AND a clean feature worktree at `<super>/<worktrees_dir>/apps/api-feat-done` owned by that submodule
- AND the feature branch is merged into the submodule base
- WHEN `worktree-cleanup.sh --base main --dry-run` runs from the superproject
- THEN it MUST scan via the submodule's worktree list (not the superproject list alone)
- AND it MUST report `would remove` for `apps/api-feat-done`

#### Scenario: Worktrees under multiple submodules are all scanned
- GIVEN initialized submodules `apps/api` and `apps/web`
- AND each owns a linked feature worktree under the shared `<worktrees_dir>`
- WHEN `worktree-cleanup.sh` runs with no submodule scope
- THEN it MUST scan both submodule repositories
- AND candidates from both modules MUST be considered for merge detection and cleanup

#### Scenario: Scoped --submodule flag limits the scan
- GIVEN initialized submodules `apps/api` and `apps/web`
- AND each owns a merged feature worktree under the shared worktrees dir
- WHEN `worktree-cleanup.sh --submodule apps/api --dry-run` runs
- THEN it MUST scan only `apps/api`
- AND it MUST NOT remove or report cleanup for the `apps/web` worktree in that run

#### Scenario: Uninitialized submodules are skipped
- GIVEN `.gitmodules` lists `apps/api` (initialized) and `apps/legacy` (status prefix `-`)
- WHEN `worktree-cleanup.sh` runs with default scope
- THEN it MUST scan `apps/api`
- AND it MUST NOT attempt to `git -C` / enumerate worktrees for `apps/legacy`

#### Scenario: Merged superproject worktree is cleaned alongside the modules
- GIVEN a superproject with initialized submodules `apps/api` and `apps/web`
- AND a clean merged feature worktree at `<super>/<worktrees_dir>/feat-super` owned by the superproject
- WHEN `worktree-cleanup.sh` runs from the superproject with no scope
- THEN it MUST report `removed feat-super`
- AND each module pass MUST touch only its own repository's worktrees and branches

#### Scenario: Scope matching no module never falls back to the superproject
- GIVEN a superproject with initialized submodule `apps/api`
- AND a clean merged feature worktree at `<super>/<worktrees_dir>/feat-super`
- WHEN `worktree-cleanup.sh` runs with a module scope that matches no module
- THEN it MUST run no pass
- AND it MUST NOT remove or report the superproject worktree

#### Scenario: Module scope is inert on a repository without submodules
- GIVEN a repository with no initialized submodule and a clean merged feature worktree
- WHEN `worktree-cleanup.sh --submodule apps/api --dry-run` runs
- THEN the single root pass MUST run
- AND it MUST report `would remove <name>`

### Requirement: Topology-aware `gate_scope` worktree protection

`recipes.worktree-flow.config.gate_scope` MUST be `auto`, `superrepo`, or
`subrepo`; absent or empty values resolve to `auto`, and invalid values MUST be
rejected during sync with the exact allowed enum. The setting is independent of
`gate_mode` and `repo_topology`. Sync MUST stamp the validated scope and
`repo_topology` into the materialized hook.
A non-empty valid `WORKTREE_GATE_SCOPE` override wins for one invocation;
invalid overrides warn and fall back to the stamp, while missing or invalid
stamps warn and fall back to `auto`. `gate_mode=off` MUST exit before scope or
topology evaluation.

The hook MUST classify repository ownership only from canonical nearest-existing
paths and proven Git facts when effective `repo_topology` is
`monorepo-submodules`: a real superproject `.git` and `.gitmodules`, a
component-contained registered path, initialized `git submodule status`, and a
matching module common Git directory. Explicit `standalone` or `monorepo-apps`
MUST disable scope classification even if vendored initialized modules exist.
Ambiguous, nested, symlink-escaping, uninitialized, or unresolved relationships
MUST NOT grant a scope exception. Linked worktrees remain allowed before scope
evaluation.

`gate_scope=auto` MUST enforce both proven superrepo and subrepo protected
primaries. `gate_scope=superrepo` MUST enforce only proven superrepo primaries;
proven subrepo writes are outside that selected enforcement scope.
`gate_scope=subrepo` MUST enforce only proven initialized subrepo primaries;
proven superrepo writes are outside that selected scope for the explicit Melón
workflow.

For a proven superproject primary checkout on an exact protected branch, the
canonical `<superrepo>/openspec/changes/**` descendant (including archive and
nonexistent descendants) is the explicit central planning exception for the
enforcing scope. Component-aware containment is mandatory. The worktree gate
MUST remain separate from `plan-build-flow` production authorization.

The hook MUST treat owner root and planning root as distinct request-context
facts: owner primaries are enforced per the selected scope, while only the
canonical superrepo `openspec/changes/**` descendant is excepted as the central
planning boundary. A subrepo request whose planning root is the superrepo keeps
its subrepo production primaries protected under the enforcing scope.

#### Scenario: Missing scope defaults safely
- GIVEN a manifest without `gate_scope`
- WHEN sync resolves worktree-flow
- THEN the effective value and stamped hook value MUST be `auto`

#### Scenario: Proven central planning path is allowed
- GIVEN a proven initialized submodule relationship and protected superrepo branch
- AND a target is a canonical descendant of `<superrepo>/openspec/changes/`
- WHEN the worktree gate evaluates the write under any valid scope
- THEN it MUST allow the write

#### Scenario: Scope selects the enforced owner
- GIVEN a proven superrepo and initialized subrepo primary are both on protected branches
- WHEN a superrepo production write is evaluated under `auto`, `superrepo`, and `subrepo`
- THEN `auto` and `superrepo` MUST block while `subrepo` MUST allow
- AND when a subrepo production write is evaluated under the same values
- THEN `auto` and `subrepo` MUST block while `superrepo` MUST allow

#### Scenario: Ambiguous topology receives no exception
- GIVEN submodule registration or Git directory proof is missing, ambiguous, or symlink-escaping
- WHEN a protected primary write is evaluated
- THEN the central exception MUST NOT apply

#### Scenario: Subrepo owner stays protected under a central planning root
- GIVEN a proven initialized submodule primary on a protected branch
- AND the request planning root is the superrepo
- WHEN a production write to the subrepo primary is evaluated under `gate_scope=auto`
- THEN it MUST block
- AND the central planning exception MUST NOT extend to subrepo production paths

### Requirement: Repo Topology Configuration

The canonical topology key SHALL be `[project].repo_topology`, one of `auto`, `standalone`, `monorepo-apps`, `monorepo-submodules`; default `auto` when absent or empty. `recipes.worktree-flow.config.repo_topology` is a deprecated alias: it is still read when `[project].repo_topology` is absent, `[project].repo_topology` wins when both exist, and sync warns that the recipe key is deprecated and names `[project].repo_topology`. `ai-specs sync` MUST reject invalid values with non-zero exit and a diagnostic `invalid repo_topology '<value>'; allowed: auto | standalone | monorepo-apps | monorepo-submodules`, matching `gate_mode` validation. An explicit non-`auto` value SHALL bypass auto-detection and resolve to that topology.

The CLI MUST NOT add the deprecated alias to a manifest: `ai-specs recipe add worktree-flow` writes no `repo_topology` recipe key, and `ai-specs recipe configure` (`--inspect` included) and the interactive wizards offer the alias only for a manifest that already has it.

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

#### Scenario: A new project never gets the deprecated key
- GIVEN a manifest without worktree-flow
- WHEN `ai-specs recipe add worktree-flow` runs
- THEN the recipe config has no `repo_topology` key
- AND `ai-specs recipe configure worktree-flow --inspect` lists no such field

### Requirement: Auto Topology Detection

When `repo_topology` is `auto` (including the default), the system MUST resolve to `monorepo-submodules` only when `.gitmodules` exists and at least one entry has a non-`-` `git submodule status` prefix (initialized: space, `+`, or `U`). Otherwise it MUST resolve to `standalone`. Auto-detection MUST NEVER resolve to `monorepo-apps`; that topology is explicit-only.

#### Scenario: Initialized submodules resolve to monorepo-submodules
- GIVEN `repo_topology = "auto"`
- AND `.gitmodules` lists submodule path `apps/api`
- AND `git submodule status` shows an initialized (non-`-`) entry for `apps/api`
- WHEN topology is resolved
- THEN the resolved topology is `monorepo-submodules`
- AND `via` is `auto`

#### Scenario: Only uninitialized submodules resolve to standalone
- GIVEN `repo_topology = "auto"`
- AND `.gitmodules` lists submodule path `vendor/lib`
- AND `git submodule status` shows only a `-` prefix entry for `vendor/lib`
- WHEN topology is resolved
- THEN the resolved topology is `standalone`
- AND it MUST NOT resolve to `monorepo-submodules`

#### Scenario: No gitmodules resolves to standalone
- GIVEN `repo_topology = "auto"`
- AND the project root has no `.gitmodules` file
- WHEN topology is resolved
- THEN the resolved topology is `standalone`

#### Scenario: monorepo-apps is never auto-selected
- GIVEN `repo_topology = "auto"`
- AND any combination of missing, uninitialized, or initialized `.gitmodules` entries
- WHEN topology is resolved
- THEN the resolved topology MUST be either `standalone` or `monorepo-submodules`
- AND it MUST NEVER be `monorepo-apps`

### Requirement: Submodule Worktree Creation Contract

Under a resolved `monorepo-submodules` topology, `/worktree-new` MUST require or infer a `<subrepo>`, validate it against `.gitmodules` (path first, then unique name), and reject uninitialized, unknown, or ambiguous names before any create. Creation MUST use `git -C <subrepo_path> worktree add <absolute-destination> -b <branch> <integration_branch>` with a mandatory absolute destination under the shared superproject `<worktrees_dir>/<subrepo>-<slug>`. Cwd inference MUST use `git rev-parse --show-toplevel`: a toplevel that is an initialized submodule path yields that path; a linked feature worktree under `worktrees_dir` yields the longest initialized-path prefix match on the basename (`<path>-<slug>`). Explicit and inferred values that disagree MUST hard-error.

A request whose context is the superrepo MUST NOT infer a subrepo: creation requires an explicit, validated `<subrepo>`; without it, `/worktree-new` MUST hard-error before any `git worktree add`.

#### Scenario: Cwd inference from submodule primary checkout
- GIVEN resolved topology `monorepo-submodules` with initialized submodule path `apps/api`
- AND the current working directory is inside the primary checkout at `<super>/apps/api`
- AND no explicit `<subrepo>` argument is passed
- WHEN `/worktree-new` runs
- THEN it MUST infer `apps/api`
- AND create via `git -C <super>/apps/api worktree add <super>/<worktrees_dir>/apps/api-<slug> -b <branch> <integration_branch>`

#### Scenario: Cwd inference from linked feature worktree uses longest-path-prefix
- GIVEN initialized submodule paths `alquimia-front` and `alquimia-front-web`
- AND cwd is inside `<super>/<worktrees_dir>/alquimia-front-web-feat-x`
- AND no explicit `<subrepo>` is passed
- WHEN `/worktree-new` runs
- THEN it MUST infer `alquimia-front-web` (longest prefix match)
- AND MUST NOT infer `alquimia-front`

#### Scenario: Explicit arg validated against gitmodules path
- GIVEN resolved topology `monorepo-submodules`
- AND `.gitmodules` registers path `apps/api`
- AND the caller passes explicit `<subrepo>` `apps/api`
- WHEN `/worktree-new` runs
- THEN it MUST accept `apps/api` as the resolved submodule path
- AND create the worktree with an absolute destination under `<worktrees_dir>/apps/api-<slug>`

#### Scenario: Explicit arg validated against unique gitmodules name
- GIVEN `.gitmodules` maps name `api` to path `apps/api` uniquely
- AND the caller passes explicit `<subrepo>` `api`
- WHEN `/worktree-new` runs
- THEN it MUST resolve `api` to path `apps/api`
- AND proceed with create for that path

#### Scenario: Explicit and inferred mismatch errors
- GIVEN cwd toplevel resolves to initialized submodule `apps/api`
- AND the caller passes explicit `<subrepo>` `apps/web`
- WHEN `/worktree-new` runs
- THEN it MUST hard-error before any `git worktree add`
- AND the diagnostic MUST name both the inferred and explicit values

#### Scenario: Uninitialized submodule rejected
- GIVEN `.gitmodules` lists path `apps/api`
- AND `git submodule status` shows a `-` prefix for `apps/api`
- AND the caller passes `<subrepo>` `apps/api`
- WHEN `/worktree-new` runs
- THEN it MUST hard-error
- AND the diagnostic MUST instruct running `git submodule update --init` for that path
- AND it MUST NOT run `git worktree add`

#### Scenario: Unknown submodule rejected
- GIVEN resolved topology `monorepo-submodules`
- AND the caller passes `<subrepo>` `does-not-exist`
- WHEN `/worktree-new` runs
- THEN it MUST hard-error naming the unknown submodule
- AND it MUST NOT run `git worktree add`

#### Scenario: Ambiguous name requires path
- GIVEN `.gitmodules` has two entries that share the same name key resolution to different paths when the caller passes that ambiguous name
- WHEN `/worktree-new` is invoked with that ambiguous name
- THEN it MUST hard-error asking the caller to pass the submodule path instead
- AND it MUST NOT run `git worktree add`

### Requirement: Stale Cleanup Override Detection

When a `[[provides.templates]]` entry with `condition = "not_exists"` already
has a materialized target, sync and doctor MUST classify it using
override-ownership rules (lock-backed last-managed hash versus current
would-write catalog bytes), not catalog-only comparison.

- Managed current: no warning and no rewrite.
- Managed stale with effective policy `auto`: overwrite with current catalog
  content and update the managed lock record, without a user-modified warning.
- User-modified or untracked diverged: warn with refresh instructions and never
  overwrite.
- Missing target: normal fresh-copy path and not a warning case.

#### Scenario: Managed stale override refreshes under auto policy
- GIVEN a cleanup override whose bytes still match its managed lock hash
- AND the current catalog would-write bytes differ
- AND effective policy is `auto`
- WHEN `ai-specs sync` runs
- THEN it MUST overwrite the override and update its managed lock hash
- AND sync MUST exit successfully

#### Scenario: User-modified override warns and sync succeeds
- GIVEN a cleanup override whose content differs from its managed lock hash
- WHEN `ai-specs sync` runs
- THEN it MUST warn with the path and indicate user modification
- AND the warning MUST include `rm <target> && ai-specs sync` guidance
- AND sync MUST exit successfully without overwriting the override

#### Scenario: Missing metadata migrates conservatively
- GIVEN an existing cleanup override has no managed lock entry
- WHEN its bytes match the current would-write catalog bytes
- THEN sync MUST seed the managed entry without rewriting or warning
- BUT when bytes differ, sync MUST preserve and warn without seeding ownership

#### Scenario: Missing override gets a fresh copy
- GIVEN no materialized cleanup override exists at the `not_exists` target
- WHEN `ai-specs sync` runs
- THEN it MUST copy/render the catalog template and record a managed lock entry
- AND it MUST NOT emit a stale-override warning

### Requirement: Topology Surfacing

The resolved topology (not merely the configured `repo_topology` value) MUST be shown in the interactive hub status panel, in noninteractive status output, and in the agent-facing project brief Project section.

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

### Requirement: Shell Command Write-Bypass Detection

The `worktree-flow` worktree gate (the CLI-served `ai-specs worktree-gate` command) MUST accept shell/bash
command strings in addition to structured file paths. When no
`tool_input.file_path` / `tool_input.notebook_path` / `tool_input.filePath` and no
patch target in `tool_input.patchText` is present, the gate MUST
extract a command string from stdin JSON using this precedence (first non-empty
string wins): `tool_input.command` → `tool_input.script` → `tool_input.cmd` →
top-level `command` → top-level `script`. Top-level `command`/`cwd` MUST be
accepted so Cursor's native `beforeShellExecution` payload works without wrapper
normalization.

The gate MUST run best-effort, high-precision write-redirection heuristics over
the command string and collect candidate write paths from at least:

- shell redirections `>` / `>>` targeting a path token
- `tee` / `tee -a` destination operands
- in-place editors `sed -i` / `perl -i` (last non-flag path operand)
- `cp` / `mv` destination (last non-flag path operand)
- interpreter write APIs in `-c` / heredoc bodies, including Python
  `Path(...).write_text(` / `write_bytes(` and `open(..., 'w'|'a'|'x')` (and
  close mode variants)

Each confident candidate path MUST be resolved against the event `cwd` (when
relative) and routed through the same topology-aware `gate_mode`, `gate_scope`,
`repo_topology`, linked-worktree, canonical-boundary, and exact protected-branch
decision used for structured path events. In effective
`monorepo-submodules`, `auto` enforces both proven owner classes, `superrepo`
enforces only superrepo, and `subrepo` enforces only subrepo. Explicit
`standalone`/`monorepo-apps` MUST not grant a topology-based central bypass.
Central shell writes are allowed only beneath proven canonical
`<superrepo>/openspec/changes/**`; protected candidates inside the selected
enforcement scope MUST block with exit `2`.

The gate MUST fail open (exit `0`) when confidence is insufficient, including:
missing/empty command field, unparseable or ambiguous command text that yields
no confident write target, candidate path outside the repository, candidate path
inside a linked worktree, non-write shell commands, and read-only interpreter
bodies with no write API call. Path-mode behavior for structured
`file_path`/`notebook_path`/`filePath` events MUST remain unchanged.

#### Scenario: Redirection write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch (e.g. `main`)
- AND stdin is a shell event whose command redirects with `>` (or `>>`) to a
  path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: tee write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command pipes to `tee` (or `tee -a`) writing
  a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: sed -i write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command runs `sed -i` (or equivalent in-place
  form) against a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Python heredoc write_text blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command is a `python3` (or `python`) heredoc
  or `-c` body that calls `Path(...).write_text(...)` (or `open(..., 'w')`) on a
  path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Ambiguous or unparseable command fails open

- GIVEN a shell event whose command is unbalanced, obfuscated, or otherwise
  yields no confident write-target candidate
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Missing command field fails open

- GIVEN a shell-shaped event with no extractable command string (no
  `tool_input.command` / aliases and no top-level `command`/`script`) and no
  structured file path
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Write target outside the repository fails open

- GIVEN the main worktree is on a protected branch
- AND the shell command writes only to a path outside the repository (e.g.
  `/tmp/out.txt`)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Write target inside a linked worktree is allowed

- GIVEN a linked worktree exists under the configured worktrees directory
- AND the shell command writes to a path inside that linked worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Non-write shell command is allowed

- GIVEN the main worktree is on a protected branch
- AND the shell command is a non-write invocation (e.g. `git status`, `ls`,
  `cat path`)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Read-only heredoc without write call is allowed

- GIVEN the main worktree is on a protected branch
- AND the shell command is a Python (or similar) heredoc/`-c` body that reads
  or prints only and does not call a write API (`write_text`, write-mode
  `open`, etc.)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

### Requirement: Dual Hook Registration for Shell Matchers

The `worktree-flow` recipe MUST declare two distinct `[[provides.hooks]]`
entries that share the same gate script:

1. Existing file-write hook (`id = "worktree-gate"`, matcher
   `Edit|Write|MultiEdit|NotebookEdit`) — unchanged.
2. Sibling shell hook (`id = "worktree-gate-shell"`, matcher
   `Bash|Shell|Execute|Terminal`, case-insensitive at runtime) with
   `event = "pre-tool-use"`, `script = "hooks/worktree-gate.sh"`, and
   `blocking = true`.

After `ai-specs sync` / hooks render, harnesses that match tools by name
(claude, omp, pi, opencode) MUST receive both matchers (two managed entries or
two generated extension/plugin shims). Cursor MUST receive a **genuinely
separate** shell-only registration mapped to `beforeShellExecution` for the
shell hook, and MUST NOT reuse or merge the file-write matcher into that
registration (a combined matcher containing any file-write token would still be
skipped entirely by the Cursor renderer).

#### Scenario: omp/pi extensions carry both file-write and shell matchers

- GIVEN the catalog `worktree-flow` recipe with both hook entries
- WHEN hooks are rendered for omp or pi
- THEN the generated extension set MUST include a file-write shim whose matcher
  is `Edit|Write|MultiEdit|NotebookEdit`
- AND a distinct shell shim whose matcher is `Bash|Shell|Execute|Terminal`
- AND both shims MUST invoke the same CLI-served `ai-specs worktree-gate` command

#### Scenario: Cursor registers a separate shell-only beforeShellExecution hook

- GIVEN the catalog `worktree-flow` recipe with both hook entries
- WHEN hooks are rendered for cursor
- THEN the file-write hook MUST remain skipped (no pre-file-write API)
- AND a shell-only wrapper (e.g. `worktree-flow-worktree-gate-shell.sh`) MUST be
  emitted
- AND `.cursor/hooks.json` MUST register that wrapper under
  `beforeShellExecution` as a managed entry distinct from any file-write hook
- AND the shell hook matcher MUST NOT include `Edit`, `Write`, `MultiEdit`, or
  `NotebookEdit`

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

### Requirement: Anti-Fallback Skill and Brief Guidance

The `worktree-flow` skill (`SKILL.md`) and the recipe's always-on
`[provides.brief].workflow_rules` MUST state explicitly that a blocked **or**
errored structured Edit/Write/MultiEdit/NotebookEdit on a protected branch in
the main worktree is never grounds to retry the write via bash/shell/python/
node/ruby, heredocs, or redirections. The correct response MUST be to create a
dedicated worktree first (e.g. `/worktree-new`) and continue there. This rule
complements the existing pre-delegation brief rule and applies on every harness
regardless of hook fidelity.

#### Scenario: SKILL.md and brief contain the anti-fallback rule

- GIVEN the catalog `worktree-flow` recipe after this change
- WHEN `skills/worktree-flow/SKILL.md` and `[provides.brief].workflow_rules` are
  read
- THEN both MUST contain an explicit anti-fallback rule forbidding bash/shell
  retry after a blocked or errored structured write on a protected main
  worktree
- AND both MUST direct the agent to create a dedicated worktree instead

### Requirement: Honest per-harness shell-gate coverage documentation

Product-facing documentation for `worktree-flow` and runtime hooks MUST describe
shell-write gating as **best-effort and uneven by harness**, not as a uniform
sandbox. Docs MUST state residual gaps: incomplete heuristics (obfuscated /
multi-stage writers fail open), OpenCode subagent/MCP pre-hook non-firing,
pi/omp child-process boundary, and Cursor's continued lack of a pre-file-write
hook. Docs MUST NOT claim absolute prevention of all shell writes on protected
branches.

#### Scenario: Docs state residual gaps without overclaiming

- GIVEN `docs/runtime-hooks.md` and the `worktree-flow` recipe README (and
  catalog blurb if it describes gate scope)
- WHEN a reader consults shell / worktree-gate coverage
- THEN the docs MUST distinguish structured file-write coverage from shell
  pre-exec coverage per harness
- AND MUST list residual heuristic and process-boundary gaps
- AND MUST NOT claim that bash writes are fully or uniformly gated on every
  harness

### Requirement: Internal URI allowlist and event-cwd precedence

The worktree gate MUST allow only the project's known non-filesystem internal
protocol URIs before Git path classification. Unknown URI schemes MUST remain
subject to normal gating and MUST NOT receive a general URI bypass.

For filesystem candidates, absolute paths MUST remain unchanged. Relative
candidates MUST resolve against the tool event's `cwd` when it is present and
usable; the hook process `$PWD` MAY be used only as fallback when event `cwd` is
absent or unusable. Path parsing and classification failures MUST remain
fail-open. The event cwd contract applies to the command invocation; the gate
does not implement a shell interpreter for arbitrary dynamic `cd` control flow.
The URI allowlist MUST apply in PATH mode only: a URI-looking token in a SHELL
command is a literal write target and MUST NOT bypass classification. A known
scheme that masks a filesystem path MUST be classified normally — candidates
carrying `../` traversal or an absolute path after the scheme never receive the
internal-URI bypass, even in PATH mode.

#### Scenario: Shell-mode URI-looking literal is not allowlisted

- GIVEN the main worktree is on a protected branch
- AND a shell command writes to a bare URI-looking token such as `xd://out.txt`
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2` because the candidate is a literal write target

#### Scenario: Known scheme masking a filesystem path stays gated

- GIVEN the main worktree is on a protected branch
- AND a path-mode candidate is `xd://<abs-repo-path>` or carries `../` traversal
  into the repository
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST be classified like the filesystem path it masks and exit `2`

#### Scenario: Known internal URI is allowed on protected branch

- GIVEN the main worktree is on a protected branch
- AND a path-mode event targets a known internal URI such as `xd://resolve`,
  `artifact://id`, `local://name.md`, or `vault://path`
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`
- AND it MUST NOT invoke Git filesystem classification for that candidate

#### Scenario: Unknown URI is not allowlisted

- GIVEN the main worktree is on a protected branch
- AND a candidate uses `https://`, `file://`, or `custom://`
- WHEN the candidate resolves inside the protected repository
- THEN it MUST remain subject to the ordinary protected-path decision

#### Scenario: Event cwd takes precedence over process cwd

- GIVEN the hook process cwd is inside a protected repository
- AND the event cwd is an external directory
- AND a relative shell write targets a file under that external directory
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0` because the resolved destination is outside the repository

#### Scenario: Relative event-cwd path inside protected repository remains blocked

- GIVEN the hook process cwd is unrelated to the repository
- AND the event cwd is the protected repository primary checkout
- AND a relative shell or path candidate resolves under that checkout
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Missing event cwd falls back to process cwd

- GIVEN no usable event cwd is supplied
- AND the process cwd is the protected repository primary checkout
- AND a relative candidate targets a repository file
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN the existing protected-branch decision MUST be preserved

### Requirement: Request context owner and planning root separation

The system MUST resolve one explicit ai-specs request context carrying an `owner_root` (the repository that owns code and VCS work for the request) and a `planning_root` (the canonical planning-artifact tree). A subrepo request MUST resolve its owner from `git rev-parse --show-toplevel` plus validated `.gitmodules` (path-first, then unique name, initialized) and MUST use a subrepo-owned worktree at the absolute `<super>/.worktrees/<subrepo>-<slug>`; its planning root MUST be the proven superrepo. A superrepo request MUST own the superrepo, create its worktree at `<super>/.worktrees/<slug>`, and use the superrepo as its planning root. A superrepo-context request MUST NOT infer a subrepo; an explicit subrepo is required. Missing, ambiguous, detached, or uninitialized topology MUST fail safe: no owner inference, no worktree creation, and no planning-root exception.

#### Scenario: Subrepo request owns subrepo worktree with central planning root

- GIVEN a proven initialized submodule and a request from its primary checkout
- WHEN `/worktree-new` runs for that request
- THEN the worktree is created through the subrepo at the absolute `<super>/.worktrees/<subrepo>-<slug>`
- AND the request planning root resolves to the proven superrepo

#### Scenario: Superrepo request owns its own worktree and planning root

- GIVEN a request whose context is the superrepo
- WHEN `/worktree-new` runs
- THEN the worktree is created at `<super>/.worktrees/<slug>` owned by the superrepo
- AND the superrepo is the planning root

#### Scenario: Superrepo context cannot infer a subrepo

- GIVEN resolved topology `monorepo-submodules` and a request from the superrepo primary
- AND no explicit `<subrepo>` argument is passed
- WHEN `/worktree-new` runs
- THEN it MUST hard-error requiring an explicit submodule
- AND it MUST NOT run `git worktree add`

#### Scenario: Ambiguous, detached, or uninitialized topology fails safe

- GIVEN a request context whose owner cannot be proven (detached HEAD, uninitialized submodule, or ambiguous `.gitmodules` match)
- WHEN the request context is resolved
- THEN no owner is inferred and no worktree is created
- AND no planning-root exception is granted

### Requirement: Explicit fan-out target semantics

`project.subrepos` in the root manifest MUST remain the sole authoritative fan-out target set. The system MUST NOT auto-expand fan-out from `.gitmodules` entries or any other discovery, regardless of how many initialized submodules exist. An empty `project.subrepos` list MUST mean no fan-out and MUST NOT be treated as "fan out to every initialized submodule". Fan-out MUST preserve each declared target owner and one shared planning root, MUST NOT duplicate planning artifacts per target, and MUST stop at the first incompatible target.

#### Scenario: Declared targets fan out with one planning root

- GIVEN a root manifest declares explicit `project.subrepos` targets
- WHEN sync fans out derived artifacts
- THEN exactly the declared targets are updated with the owning-target context
- AND all targets share one central planning root with no per-target plan duplication

#### Scenario: Empty subrepos list produces no fan-out

- GIVEN a root manifest with `project.subrepos = []` and many initialized `.gitmodules` entries
- WHEN sync fans out derived artifacts
- THEN no subrepo target is updated
- AND the empty list is honored as an intentional no-fan-out decision

#### Scenario: .gitmodules never expands the target set

- GIVEN initialized `.gitmodules` entries not listed in `project.subrepos`
- WHEN sync fans out derived artifacts
- THEN those entries are NOT added to the fan-out set
- AND the manifest list remains authoritative

#### Scenario: First incompatible target stops fan-out

- GIVEN multiple declared fan-out targets and one target that is incompatible
- WHEN sync processes the targets
- THEN it stops at the first incompatible target
- AND it does not partially continue past it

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

Cleanup SHALL delete only branches whose linked worktree is, or was until a cleanup
removed it, under `worktrees_dir`. A worktree with another linked worktree inside, of the
same repository or of a submodule, MUST be preserved and reported `skipped <name> (contains the
worktree <path>)`, and one whose submodule owns linked worktrees MUST count as `dirty`. Before it removes a worktree it MUST record the branch
and its tip as a pending cleanup in the clone's own git configuration, and it MUST
preserve everything when that record cannot be written. The record names the branch, so a
renamed or copied branch does not inherit it.

After the linked worktree candidates of a pass are handled, cleanup SHALL reconcile the
local branches that have no worktree in the same pass, other than the base and the
protected ones. A merged branch with a pending-cleanup record equal to its current tip MUST
be finished like a linked candidate and reported `removed <branch>`. Any other merged
branch MUST be preserved locally and on the remote, and named in one line, `kept merged
branches without a worktree under <worktrees_dir>: <branches>`; its ledger item is still closed. An unmerged
branch MUST be reported `skipped <branch> (<reason>)`. Local deletion SHALL refuse a branch
whose tip is no longer the one that was proven, and SHALL try `git branch -d` and fall back
to `git branch -D` for a merged branch.

Only when every pass has completed without a failure, and the run is not a dry run,
cleanup SHALL perform the final base sync as its last operation: with the base branch
checked out in the primary worktree and its remote ref present, it MUST run `git pull
--ff-only <remote> <base>` and report `synced base <remote>/<base>`. It MUST report
`skipped base sync <base> (no remote)` or `skipped base sync <base> (remote ref
absent)` when there is nothing to pull, and it MUST fail when the base branch is not
checked out in the primary worktree.

#### Scenario: An interrupted cleanup is finished

- GIVEN a pass that removed a merged worktree but could not delete its remote branch
- WHEN cleanup runs again and the remote branch passes the deletion proof
- THEN it MUST report `removed <branch>` after deleting it remotely and locally

#### Scenario: A nested worktree is not taken along

- GIVEN a merged worktree with another worktree inside, in an ignored directory
- WHEN cleanup runs
- THEN both worktrees and the uncommitted files of the inner one MUST survive

#### Scenario: A branch that never had a worktree is preserved

- GIVEN a published `release/1.0` and an unpublished local branch, both contained in the base and without a worktree under `worktrees_dir`
- WHEN cleanup runs
- THEN both local branches and `release/1.0` on the remote MUST survive

#### Scenario: Base is synced last

- GIVEN every pass completed without a failure and the base branch is checked out in the primary worktree
- WHEN cleanup is not a dry run
- THEN it MUST run `git pull --ff-only` for the base and report `synced base <remote>/<base>`

#### Scenario: A failed pass skips the base sync

- GIVEN a candidate failed to be cleaned in a pass
- WHEN cleanup finishes
- THEN it MUST NOT run the final base sync and MUST exit `2`

### Requirement: Detached-HEAD submodule cleanup

A linked worktree whose checkout has initialized submodules (detached HEAD, the git default) MUST be cleaned like any other merged worktree once every initialized submodule, recursively, is proven integrated: no uncommitted or untracked change, no stash entry, and no commit on HEAD or on a local branch that no remote-tracking ref contains. Git refuses a plain removal of a checkout that holds submodules, so the proven-clean worktree is removed with `--force`, and `.git/worktrees/<name>` (including its `modules/`) MUST NOT survive. The proof MUST run again immediately before the forced removal. Any submodule that fails the proof, or that git cannot answer for, makes the worktree `dirty` and preserves the worktree and branch. A final base sync of a submodule pass whose checkout is detached MUST be reported as `skipped base sync <base> (detached HEAD)` and MUST NOT fail the run; a submodule checked out on a different branch still refuses the sync.

#### Scenario: Merged worktree with clean detached submodule is removed
- GIVEN a merged clean feature worktree whose submodule is initialized and detached
- AND every submodule commit is reachable from a remote-tracking ref
- WHEN cleanup runs without dry-run
- THEN it MUST report `removed <name>`
- AND the worktree, its branch, and `.git/worktrees/<name>` MUST NOT survive

#### Scenario: Unintegrated submodule work preserves the candidate
- GIVEN a merged feature worktree whose submodule has an uncommitted or untracked change, a stash entry, a commit on HEAD that no remote has, or a local branch with a commit no remote has while HEAD sits on a pushed commit
- WHEN cleanup evaluates the worktree
- THEN it MUST report `skipped <name> (dirty)`
- AND the worktree, the branch, and every submodule file and commit MUST survive

#### Scenario: Detached submodule base sync is skipped, another branch still refuses
- GIVEN a submodule pass whose checkout is detached
- WHEN the final base sync runs
- THEN it MUST report `skipped base sync <base> (detached HEAD)` without failing the run
- AND a submodule checked out on another branch MUST still refuse the sync

### Requirement: Delivery record merge proof

Post-merge cleanup MUST accept a branch as merged when its ledger delivery record has a
`merged_sha` that is in a resolved base candidate and an `approved_head_sha` equal to the
branch tip being removed. This proof reads only the ledger and local git: it calls no
provider CLI and no network. A missing record, a missing `merged_sha`, a `merged_sha`
outside base, or a tip that moved after approval proves nothing, and the existing proofs
still decide. The hosted pull-request lookup stays as it is.

#### Scenario: Squash merge proven by the delivery record
- GIVEN a squash-merged branch with no local patch proof and no hosted lookup
- AND a delivery record whose `approved_head_sha` is the branch tip and whose `merged_sha` is in base
- WHEN `ai-specs worktree-cleanup` runs
- THEN the branch and its worktree are removed

#### Scenario: Tip moved after approval
- GIVEN the same branch with a commit added after the recorded `approved_head_sha`
- WHEN `ai-specs worktree-cleanup` runs
- THEN the branch and its worktree are preserved

### Requirement: Remote branch deletion proof

Cleanup SHALL delete a remote branch only when the remote pushes only to the one repository it
reads, whatever the protocol, and one of these holds, checked against the live remote
immediately before the deletion, with exact ref names:

1. the live remote tip of the branch is an ancestor of the live tip of the base on that same
   remote. Who created the branch or pushed to it MUST NOT matter then;
2. the live remote tip is the commit that was proven merged, every value this clone has seen
   that remote branch take, from its first one, was pushed from here, as recorded in the reflog
   of its remote-tracking ref, and that commit is integrated in the live tip of the base on that
   same remote, proven by the same merge proofs.

The proofs that compare content, needed after a squash or a rebase, MUST NOT justify deleting
someone else's push: they cannot see a commit that only takes work back. A tip that is not
present locally proves nothing, and cleanup MUST NOT fetch it.

The deletion MUST be conditional on the remote still being at that tip, so a concurrent push
is never lost. When a proof is missing, cleanup MUST keep the remote branch and the local
branch, MUST say why in one line, and MUST NOT count it as a failure; a later pass retries.

#### Scenario: The remote has someone else's commits

- GIVEN a branch merged locally whose remote tip has commits this clone does not have
- WHEN cleanup runs
- THEN the remote branch, with those commits, MUST survive

#### Scenario: The merge is not published yet

- GIVEN a branch merged into the local base while the remote base does not contain it
- WHEN cleanup runs
- THEN the remote branch MUST survive
- AND a cleanup after the base is pushed MUST delete it

#### Scenario: The merge is on another remote

- GIVEN a branch published to `upstream` whose merge only `origin` has
- WHEN cleanup runs
- THEN `upstream`'s branch MUST survive

#### Scenario: A colleague pushed to the branch and it was merged

- GIVEN a branch worked on under `worktrees_dir` that a colleague created or also pushed to
- WHEN the remote base has the branch's remote tip in its history and cleanup runs
- THEN the worktree, the local branch and the remote branch MUST be deleted

#### Scenario: A colleague undoes part of the work after a squash

- GIVEN a branch integrated by squash, to which a colleague then pushes a commit that removes an added file, restores an edited one, or makes a change and undoes it
- WHEN cleanup runs
- THEN the remote branch, with that commit, MUST survive

### Requirement: auto_remove_merged switch

Sync SHALL record `auto_remove_merged` in the runtime snapshot. When it is `false`, cleanup MUST
change nothing (worktrees, local and remote branches, ledger, base sync), whether it was started by
a git hook or by hand, and MUST say so in one line with exit code 0. A snapshot that does not
carry the key cannot tell whether the user turned removal off, so cleanup MUST change
nothing and ask for `ai-specs sync`; the manifest-driven `worktree-gate --cleanup` route reads
the value from the manifest instead. A `false` in the main checkout's manifest MUST turn removal
off at once, without waiting for that sync; the manifest never turns it on.

#### Scenario: Removal turned off

- GIVEN `auto_remove_merged = false` and a merged, published branch in a linked worktree
- WHEN the integration branch is checked out, a pull lands, or `ai-specs worktree-cleanup` runs
- THEN the worktree, the local branch and the remote branch MUST survive

#### Scenario: Snapshot from an older version

- GIVEN a snapshot written before the key was recorded
- WHEN cleanup runs
- THEN nothing is removed and the output asks for `ai-specs sync`

### Requirement: Git paths resolve on git older than 2.31

Git older than 2.31 does not know `rev-parse --path-format`: it prints the option
back as a line of text and exits `0`. Every ai-specs reader of a path git emits
SHALL discard that line and use the path that follows, resolved against the
directory of the call when it is relative. The git hooks, the tracker ledger and
its witness SHALL therefore land in the same place whatever the git version, and
`ai-specs sync` SHALL NOT create a path that contains the option's text.

#### Scenario: Sync writes the hooks with an old git

- GIVEN a repository on a machine whose git is older than 2.31
- WHEN `worktree-flow` is enabled and `ai-specs sync` runs
- THEN `post-merge`, `post-checkout` and `pre-push` SHALL be in the hooks directory git runs
- AND the project root SHALL hold no `--path-format=relative` entry

#### Scenario: The gate protects the branch with an old git

- GIVEN the main worktree on a protected branch and a git older than 2.31
- WHEN the worktree gate grades a write there, directly or through a symlinked directory
- THEN it SHALL block it

#### Scenario: A linked worktree is recognised with an old git

- GIVEN a linked worktree and a git older than 2.31
- WHEN ai-specs resolves the common directory
- THEN it SHALL be the `.git` directory of the main repository
