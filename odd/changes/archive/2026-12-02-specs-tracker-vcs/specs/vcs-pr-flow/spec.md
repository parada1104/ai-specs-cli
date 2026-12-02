# Delta for vcs-pr-flow

## MODIFIED Requirements

### Requirement: Runtime Brief VCS Bullet

The renderer MUST derive the Runtime Flow VCS provider bullet from the bound `vcs-pr-flow` recipe id, not from a `provider` config value.
If the bound recipe id is unknown to the VCS label table, it MUST emit a `⚠ ai-specs:` warning to stderr and render `VCS PR (custom)`.
It MUST append `base branch: \`<base_branch>\`` when `base_branch` is configured or defaulted.

#### Scenario: GitHub binding renders gh hint
- GIVEN `bindings.vcs-pr-flow = "git-pr-flow"` and `base_branch = "development"`
- WHEN the brief is rendered
- THEN the Runtime Flow section includes `VCS/PR provider: GitHub` and `gh` CLI
- AND includes `base branch: \`development\``

#### Scenario: Unknown recipe id warns and falls back
- GIVEN `bindings.vcs-pr-flow = "custom-pr-flow"`
- WHEN the brief is rendered
- THEN stderr includes `⚠ ai-specs:`
- AND the Runtime Flow section uses `VCS PR (custom)`

#### Scenario: Multiple unknown ids each warn
- GIVEN two render passes bind different unknown `vcs-pr-flow` ids
- WHEN each brief is rendered
- THEN each pass emits one `⚠ ai-specs:` warning
- AND each pass uses `VCS PR (custom)`

#### Scenario: Stale provider config ignored
- GIVEN a manifest still sets `[recipes.gitlab-mr-flow.config] provider = "github"`
- WHEN sync validates and renders
- THEN sync warns that `provider` is an unknown config key
- AND the rendered brief still identifies GitLab from the binding recipe id

### Requirement: Post-merge branch and worktree cleanup

After a VCS PR/MR is merged, provider merge-workflow skills MUST instruct the
agent to remove the feature worktree and delete the local feature branch when
the user requests merge cleanup. The local branch MAY be deleted with
`git branch -d`; after a squash or a rebase merge, whose feature tips are not
ancestors of the base branch, it MUST be deleted with `git branch -D`.

#### Scenario: Squash merge allows local branch cleanup

- GIVEN a feature branch was merged with squash or rebase
- WHEN post-merge cleanup runs
- THEN the skill uses `git branch -D` for the local branch
- AND removes the worktree from outside the worktree directory

#### Scenario: Merge commit allows the safe delete

- GIVEN a feature branch was merged with a merge commit or a fast-forward
- WHEN post-merge cleanup runs
- THEN `git branch -d` is allowed for the local branch

#### Scenario: Provider skills stay aligned on cleanup

- GIVEN GitHub, GitLab, or Bitbucket provider flows are enabled
- WHEN post-merge cleanup guidance is rendered
- THEN each provider skill documents worktree removal and local branch deletion
- AND no provider omits cleanup as an optional afterthought

### Requirement: Post-merge brief rules

Each VCS sibling recipe (`git-pr-flow`, `gitlab-mr-flow`, `bitbucket-pr-flow`)
MUST surface, in its always-on brief (`[provides.brief].workflow_rules`), both:

1. a **post-merge base-sync** rule instructing that, after a merged PR/MR, the
   integration branch `{config.base_branch}` is synced in the main worktree
   (`git checkout {config.base_branch}` then `git pull --ff-only`); and
2. a **post-merge cleanup** rule instructing that the feature worktree and local
   branch are removed after merge (`git branch -d`, or `-D` after a squash or a
   rebase), and the remote branch deleted if it still exists.

These rules mirror the merge skill's post-merge sequence so the guidance is
present even when the lazy-loaded merge skill has not been read. The verified
cleanup verb `ai-specs worktree-cleanup` also performs the final base sync
(`git pull --ff-only` on the base branch in the primary worktree, after every pass
succeeded), so the brief rule covers the case where cleanup is not run.

#### Scenario: Base-sync rule present in every sibling brief
- GIVEN any of the three VCS sibling recipes
- WHEN its `workflow_rules` are rendered into the brief
- THEN the rules MUST include a post-merge base-sync rule referencing `git pull --ff-only` and `{config.base_branch}`

#### Scenario: Cleanup rule present in every sibling brief
- GIVEN any of the three VCS sibling recipes
- WHEN its `workflow_rules` are rendered into the brief
- THEN the rules MUST include a post-merge worktree/branch cleanup rule allowing `-d`, or `-D` after a squash or a rebase

#### Scenario: Sync uses the resolved remote
- GIVEN a sibling whose merge skill resolves a remote variable for pushing
- WHEN the skill performs the post-merge base-sync pull
- THEN it MUST pull from the same resolved remote (not a hardcoded remote that contradicts its push remote)
