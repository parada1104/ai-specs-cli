# Delta for worktree-flow

## ADDED Requirements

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
