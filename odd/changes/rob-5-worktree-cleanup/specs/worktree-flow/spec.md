# Delta for worktree-flow

## MODIFIED Requirements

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

## ADDED Requirements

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
