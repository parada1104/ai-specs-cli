# Delta for runtime-hook-distribution

## ADDED Requirements

### Requirement: Disabling worktree-flow removes its git hooks and agent wiring

When `worktree-flow` is disabled, a successful `ai-specs sync` SHALL remove the
git hooks it generated, and only those. `.git/hooks/post-merge` SHALL be removed
only when its bytes are exactly the generated hook. `.git/hooks/post-checkout`
SHALL be removed only when it carries the worktree-flow marker. The
`.git/hooks/pre-push` template SHALL be removed only when the sync lock records
`worktree-flow` as its author with the sha256 of the file's current bytes. Every
other hook is user-authored and SHALL survive byte for byte. The git hooks
resolve through the gitfile rule, so a linked worktree removes the hooks of its
main repository. The same run SHALL prune the worktree-gate wiring and shims of
every runtime.

#### Scenario: Generated hooks are removed on disable

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `.git/hooks/post-merge`, `.git/hooks/post-checkout` and `.git/hooks/pre-push` SHALL NOT exist

#### Scenario: A user-authored hook survives disable

- GIVEN a `.git/hooks/post-checkout` without the worktree-flow marker
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN that file SHALL survive with the same bytes

#### Scenario: An edited pre-push survives disable

- GIVEN a `.git/hooks/pre-push` whose bytes differ from the lock record's sha256
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN that file SHALL survive

#### Scenario: Agent wiring is pruned on disable

- GIVEN an enabled `claude` agent wired to the worktree-gate hook
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `.claude/settings.json` SHALL NOT wire a `worktree-gate` command
