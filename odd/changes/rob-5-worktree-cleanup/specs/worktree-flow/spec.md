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
