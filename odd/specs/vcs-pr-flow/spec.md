# vcs-pr-flow Specification

## Purpose

Provide provider-backed `vcs-pr-flow` recipes that mirror the same semantics across GitHub,
GitLab, and Bitbucket: explicit branch pushes, review-gated merging, and worktree cleanup.
The bound recipe id is the provider identity; `base_branch`, `expected_owner`, and
`auto_switch_account` are configurable per project.

## Requirements

### Requirement: VCS Sibling Recipe Manifests

The single VCS recipe `vcs-flow` (capability `vcs-pr-flow`, tag `vcs`) MUST declare
`vcs-pr-flow`, an `on-sync` `validate-config` hook, one bundled provider-neutral merge
workflow skill (`vcs-merge-workflow`) with one adapter file per host
(`adapters/github.md`, `adapters/gitlab.md`, `adapters/bitbucket.md`), a `pr-create`
command, README doc provision, and `provider`, `base_branch`, `expected_owner` and
`auto_switch_account` as config. `provider` is an enum `github | gitlab | bitbucket`
and defaults to `github`. The retired recipes `git-pr-flow`, `gitlab-mr-flow` and
`bitbucket-pr-flow` MUST NOT remain in the catalog.

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `provider` | string | no | `github` | VCS host: `github` (gh), `gitlab` (glab + jq) or `bitbucket` (Atlassian Remote MCP v2 over HTTP with OAuth 2.1) |
| `base_branch` | string | no | `main` | Integration/base branch PRs/MRs target |
| `expected_owner` | string | no | `""` | Expected VCS account username for this repo |
| `auto_switch_account` | boolean | no | `false` | Auto-switch CLI account if mismatch detected (gh only) |

#### Scenario: Manifest validates with the provider enum
- GIVEN the `vcs-flow` catalog recipe is loaded
- WHEN recipe schema validation runs
- THEN the recipe is valid and declares `vcs-pr-flow`
- AND `provider` accepts only `github`, `gitlab` and `bitbucket`, defaulting to `github`
- AND `base_branch` defaults to `main`, `expected_owner` to `""`, `auto_switch_account` to `false`

#### Scenario: Retired recipe ids are absent
- GIVEN the catalog is listed
- WHEN the VCS recipes are checked
- THEN no `git-pr-flow`, `gitlab-mr-flow` or `bitbucket-pr-flow` recipe exists

### Requirement: Materialized Assets

Sync MUST materialize the `vcs-flow` skill, command and README once, for every provider;
the provider only selects which adapter section the skill follows.

#### Scenario: One VCS recipe provisions assets
- GIVEN `vcs-flow` is enabled with any `provider`
- WHEN `ai-specs sync` runs
- THEN the `vcs-merge-workflow` skill, the `pr-create` command and the README exist in generated locations

### Requirement: Provider Binding Semantics

The VCS capability has one provider recipe, so the binding is unambiguous: `vcs-pr-flow`
is bound to `vcs-flow` without an explicit `[[bindings]]` entry. The provider identity is
the `provider` config value, not the recipe id. An explicit `[[bindings]]` entry that names
a retired id MUST be rewritten to `vcs-flow` by the S6 migration (see the migration scenario).

#### Scenario: Single provider recipe binds automatically
- GIVEN `vcs-flow` is the only enabled recipe declaring `vcs-pr-flow`
- WHEN sync resolves capabilities
- THEN `vcs-pr-flow` is bound to `vcs-flow` and no warning is emitted

#### Scenario: Retired ids migrate before resolution
- GIVEN the manifest declares `[recipes.gitlab-mr-flow]` with `base_branch = 'main'`
- WHEN sync runs
- THEN the section becomes `[recipes.vcs-flow]` with `provider = "gitlab"` and `base_branch = 'main'`
- AND a notice names the migration

#### Scenario: Two retired ids or a conflicting provider key fail closed
- GIVEN the manifest declares two retired VCS ids, or `vcs-flow` next to a retired id, or a retired section sets `provider`
- WHEN sync runs
- THEN sync exits 1 with an error that names the conflict
- AND the manifest is left byte-identical

### Requirement: Runtime Brief VCS Bullet

The renderer MUST derive the Runtime Flow VCS provider bullet from the bound `vcs-flow`
recipe's `provider` config value: `github` renders GitHub and `gh`, `gitlab` renders GitLab
and `glab`, `bitbucket` renders Bitbucket and `Atlassian Remote MCP v2`. A missing `provider` takes the declared
default `github`. If the bound recipe id is not `vcs-flow`, the renderer MUST emit a
`⚠ ai-specs:` warning to stderr and render `VCS PR (custom)`. It MUST append
`base branch: \`<base_branch>\`` when `base_branch` is configured or defaulted.

#### Scenario: GitHub provider renders gh hint
- GIVEN `bindings.vcs-pr-flow = "vcs-flow"`, `provider = "github"` and `base_branch = "development"`
- WHEN the brief is rendered
- THEN the Runtime Flow section includes `VCS/PR provider: GitHub` and `gh` CLI
- AND includes `base branch: \`development\``

#### Scenario: Unknown recipe id warns and falls back
- GIVEN `bindings.vcs-pr-flow = "custom-pr-flow"`
- WHEN the brief is rendered
- THEN stderr includes `⚠ ai-specs:`
- AND the Runtime Flow section uses `VCS PR (custom)`

### Requirement: Runtime Checks and Docs

Provider skills and commands MUST check CLI install/auth before PR/MR creation, run
config-gated account-match preflight when `expected_owner` is set, stop with actionable
blockers on failure, and README MUST document enablement, config (`base_branch`,
`expected_owner`, `auto_switch_account`), explicit bindings, runtime prerequisites,
explicit push behavior, and no auto-merge policy.

### Requirement: Bound VCS Workflow Rules Stay Isolated

The `vcs-flow` recipe's `workflow_rules` are provider-neutral. When `vcs-flow` is enabled,
its fragments MUST appear in `## Workflow Rules`; the provider-specific line comes only from
the Runtime Flow bullet and the adapter named by `provider`.

#### Scenario: Enabled vcs-flow contributes provider-neutral rules
- GIVEN `vcs-flow` is enabled with `provider = "gitlab"`
- WHEN the brief is rendered
- THEN its workflow rules appear
- AND they do not name a specific CLI

#### Scenario: No VCS recipe contributes no VCS rules
- GIVEN `vcs-flow` is not enabled
- WHEN the brief is rendered
- THEN no VCS workflow rule fragments are emitted

### Requirement: Git PR Flow Docs Omit Provider

The `vcs-flow` README and `docs/recipes-catalog.md` section for `vcs-flow` MUST document
`provider`, `base_branch`, `expected_owner` and `auto_switch_account` for config, with one
row per key. Both documents MUST list the `provider` enum `github | gitlab | bitbucket`.

#### Scenario: README contract
- GIVEN `catalog/recipes/vcs-flow/README.md`
- WHEN the docs contract is checked
- THEN the config table includes `provider`, `base_branch`, `expected_owner` and `auto_switch_account`

#### Scenario: Catalog contract
- GIVEN `docs/recipes-catalog.md`
- WHEN the `## vcs-flow` section is checked
- THEN the config table includes the same four keys

### Requirement: VCS transport owns PR/MR, review, and cleanup only

VCS provider workflows MUST own provider transport, review/merge gating, and
worktree/branch cleanup only: push the branch, create the PR/MR, run the
provider's auth and approval preflight, merge only after explicit user approval,
and remove the feature worktree and branch post-merge. They MUST NOT require,
produce, schedule, or validate SDD/OpenSpec planning or archive artifacts: a
VCS-only project MUST be able to merge with no `openspec/changes/<slug>/` folder,
no archive entry, and no artifact-guardian invocation, and a provider workflow
MUST NOT call the artifact
guardian itself.

When Plan Build is enabled, its own archive gate owns the artifact boundary on
the review branch before merge (see the `plan-build-flow` contract). A VCS
workflow MUST NOT create, move, or require archive artifacts, and it MUST NOT
treat the merged state on the base branch as an archive boundary.

Provider-neutral safety stays here: explicit push, no auto-merge, protected
heads left undeleted after merge, and post-merge cleanup. No provider introduces
a different artifact-timing rule, and no provider becomes a second artifact
gate.

#### Scenario: VCS-only merge needs no planning artifacts

- GIVEN a project binds a VCS recipe and has no Plan Build recipe
- AND no `openspec/changes/<slug>/` folder exists
- WHEN the merge workflow runs for the change
- THEN it pushes, reviews, and merges after user approval without requiring a change folder
- AND it never invokes the artifact guardian

#### Scenario: Plan Build keeps its own artifact gate

- GIVEN Plan Build and a VCS recipe are both enabled
- WHEN the merge workflow runs for a change
- THEN the VCS workflow performs transport, review, merge, and cleanup only
- AND artifact planning, promotion, and archive remain Plan Build's own gate

#### Scenario: Post-merge archive is not the VCS boundary

- GIVEN a PR/MR has already merged into the base branch
- WHEN a provider workflow is asked to treat that merged state as the archive boundary
- THEN it refuses, because the archive boundary belongs to Plan Build and occurs on the review branch before merge

#### Scenario: Provider behavior stays aligned

- GIVEN GitHub, GitLab, or Bitbucket provider flows are enabled
- WHEN the transport/merge contract is rendered into workflow guidance
- THEN each provider documents the same transport, review, merge, and cleanup scope
- AND each provider documents that artifact planning and archive belong to Plan Build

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

### Requirement: Auth Preflight Gating

The auth preflight MUST only activate when `expected_owner` is set to a non-empty string.
When `expected_owner` is unset or empty, the recipe behaves identically to before this change —
no additional CLI calls, no account checks, no blocking.

#### Scenario: No expected_owner set — preflight skipped
- GIVEN a recipe has `expected_owner = ""` (default)
- WHEN the preflight step is reached
- THEN no auth status command is run
- AND no account comparison occurs
- AND the workflow proceeds as before

#### Scenario: expected_owner set — preflight runs
- GIVEN a recipe has `expected_owner = "myuser"`
- WHEN the preflight step is reached
- THEN the provider's auth status command is executed
- AND the active account is compared against `"myuser"`

### Requirement: GitHub (gh) Auth Preflight

When `vcs-flow` is enabled with `provider = "github"` and `expected_owner` is set, the
preflight MUST:

1. Check gh version (>= 2.50.0 required for `gh auth switch`)
2. Detect active account via `gh auth status`
3. Extract repo owner from `git remote get-url origin`
4. Compare active account to `expected_owner`
5. Auto-switch with `gh auth switch --user <expected_owner>` when `auto_switch_account = true`,
   otherwise block with guidance

#### Scenario: gh account matches — proceed
- GIVEN `expected_owner = "robert"` and the active gh account is `robert`
- WHEN the preflight runs
- THEN no switch is attempted
- AND the workflow proceeds to push/create

#### Scenario: gh account mismatch with auto_switch enabled
- GIVEN `expected_owner = "robert"`, active gh account is `other`, and `auto_switch_account = true`
- AND gh version >= 2.50.0
- WHEN the preflight runs
- THEN `gh auth switch --user robert` is executed
- AND `gh auth status` is re-checked
- AND if the account is now `robert`, the workflow proceeds

#### Scenario: gh account mismatch with auto_switch disabled
- GIVEN `expected_owner = "robert"`, active gh account is `other`, and `auto_switch_account = false`
- WHEN the preflight runs
- THEN the workflow is blocked with current/expected account and switch guidance

### Requirement: GitLab (glab) Auth Preflight

When `vcs-flow` is enabled with `provider = "gitlab"` and `expected_owner` is set, the
preflight MUST detect active account via `glab auth status`, compare to `expected_owner`,
and block with guidance (glab has no `auth switch`).

#### Scenario: glab account matches — proceed
- GIVEN `expected_owner = "robert"` and the active glab account is `robert`
- WHEN the preflight runs
- THEN the workflow proceeds to push/create

#### Scenario: glab account mismatch — block
- GIVEN `expected_owner = "robert"` and the active glab account is `other`
- WHEN the preflight runs
- THEN the workflow is blocked with manual login and env-var guidance

### Requirement: Bitbucket (Atlassian Remote MCP v2) Auth Preflight

When `vcs-flow` is enabled with `provider = "bitbucket"`, `sync` MUST provision the
`bitbucket` HTTP MCP preset (`https://mcp.atlassian.com/v2/mcp`, `timeout = 30000`,
no `oauth` block, no `$VAR` references) and require no `bb` CLI dependency.
Authenticated operations use OAuth 2.1 Dynamic Client Registration (browser login on
first use). The preflight MUST call `executeRead(name="listBitbucketWorkspaces", inputs={})`
to verify auth and confirm the remote's `<workspace>` segment appears in accessible
`values[].slug`. When `expected_owner` is set, `<workspace>` MUST match
`expected_owner`; a mismatch blocks with guidance (`auto_switch_account` has no effect).

PR lifecycle operations MUST use the verified Atlassian Remote MCP v2 operation names:
`listBitbucketRepoPullRequests`, `createBitbucketRepoPullRequest` (`closeSourceBranch: false`),
`getBitbucketRepoPullRequest` (with numeric integer `prId` and `responseFields` including
`source.commit.hash`, `merge_commit.hash`, and `links.html.href`),
`getBitbucketRepoPullRequestMergeability`, `getBitbucketRepoPullRequestDiff`,
comment and review operations, and `executeDestructive(name="mergeBitbucketRepoPullRequest")`
with `closeSourceBranch: false`.

#### Scenario: Bitbucket provisions Remote MCP v2 without CLI dependency
- GIVEN `vcs-flow` is enabled with `provider = "bitbucket"`
- WHEN `ai-specs sync` runs
- THEN the `bitbucket` HTTP MCP entry points at `https://mcp.atlassian.com/v2/mcp` with no `oauth` block and no `$VAR`
- AND `ai-specs doctor` requires no `bb` binary

#### Scenario: Bitbucket workspace preflight replaces bb CLI
- GIVEN the `vcs-flow` adapter for `bitbucket`
- WHEN the preflight runs
- THEN it calls `executeRead(name="listBitbucketWorkspaces", inputs={})` and checks the remote `<workspace>` slug against accessible workspaces (and `expected_owner` when set)

#### Scenario: Bitbucket account or workspace mismatch — block
- GIVEN `expected_owner = "myworkspace"` and the remote workspace is `other` (or inaccessible)
- WHEN the preflight runs
- THEN the workflow is blocked with re-authorization guidance

### Requirement: Remote URL Owner Parsing

The owner extraction from `git remote get-url origin` MUST handle SSH and HTTPS formats
for GitHub, GitLab, and Bitbucket. Malformed URLs MUST warn but NOT block.

#### Scenario: SSH remote URL parsed correctly
- GIVEN `git remote get-url origin` returns `git@github.com:acme/widget.git`
- WHEN the owner is extracted
- THEN the result is `acme`

#### Scenario: Malformed remote URL does not block
- GIVEN `git remote get-url origin` returns an unrecognized format
- WHEN the owner extraction runs
- THEN a warning is logged
- AND the preflight continues with `expected_owner` if set, or skips

### Requirement: Command File Preflight Steps

The `vcs-flow` `pr-create` command MUST include a "Runtime Preflight: Account Match" step
between the existing authentication check and the push step, and the step MUST follow the
bound `provider` adapter.

#### Scenario: pr-create.md includes the provider account match step
- GIVEN the `vcs-flow` command `pr-create.md`
- WHEN the command is read
- THEN it contains a "Runtime Preflight: Account Match" section that branches on `provider`
- AND the github branch uses gh auth status with version check and switch/block logic
- AND the gitlab branch uses glab auth status with block-on-mismatch logic
- AND the bitbucket branch uses Atlassian Remote MCP v2 (`listBitbucketWorkspaces`)

### Requirement: Skill Runtime Preflight Updates

The `vcs-merge-workflow` skill MUST include the account-match preflight in its
"Runtime Preflight" section, positioned after install/auth checks and before workflow steps,
and each provider adapter MUST carry its own check.

#### Scenario: vcs-merge-workflow includes account preflight per provider
- GIVEN the `vcs-merge-workflow` skill and its adapters
- WHEN the skill is read
- THEN its Runtime Preflight section selects the adapter by `provider`
- AND the github adapter supports gh auth switch
- AND the bitbucket adapter uses `listBitbucketWorkspaces` (Atlassian Remote MCP v2, no `bb` CLI)

### Requirement: No Regression When Config Unset

Recipes that do not set `expected_owner` (empty string or absent) MUST behave identically
to their pre-change behavior. No additional CLI calls, no account checks, no delays.

#### Scenario: Unset expected_owner — no extra calls
- GIVEN a recipe with no `expected_owner` override in the manifest
- WHEN the create command runs
- THEN no account-check call is made for the preflight
- AND the command proceeds directly to push/create

### Requirement: Test and Validation Commands Pass

The implementation MUST pass `./tests/run.sh` and `./tests/validate.sh` with the change applied.

#### Scenario: Focused run passes
- GIVEN the change is applied
- WHEN `./tests/run.sh` runs
- THEN it exits successfully

#### Scenario: Full validation passes
- GIVEN the change is applied
- WHEN `./tests/validate.sh` runs
- THEN it exits successfully

### Requirement: Post-merge brief rules

The `vcs-flow` recipe MUST surface, in its always-on brief (`[provides.brief].workflow_rules`),
both:

1. a **post-merge base-sync** rule instructing that, after a merged PR/MR, the
   integration branch `{config.base_branch}` is synced in the main worktree
   (`git checkout {config.base_branch}` then `git pull --ff-only`); and
2. a **post-merge cleanup** rule instructing that the feature worktree and local
   branch are removed after merge (`git branch -d`, or `-D` after a squash or a
   rebase), and the remote branch deleted if it still exists.

These rules mirror the merge skill's post-merge sequence so the guidance is present even
when the lazy-loaded merge skill has not been read. The verified cleanup verb
`ai-specs worktree-cleanup` also performs the final base sync (`git pull --ff-only` on the
base branch in the primary worktree, after every pass succeeded).

#### Scenario: Base-sync rule present in the vcs-flow brief
- GIVEN `vcs-flow` is enabled with any `provider`
- WHEN its `workflow_rules` are rendered into the brief
- THEN the rules MUST include a post-merge base-sync rule referencing `git pull --ff-only` and `{config.base_branch}`

#### Scenario: Cleanup rule present in the vcs-flow brief
- GIVEN `vcs-flow` is enabled with any `provider`
- WHEN its `workflow_rules` are rendered into the brief
- THEN the rules MUST include a post-merge worktree/branch cleanup rule allowing `-d`, or `-D` after a squash or a rebase

#### Scenario: Sync uses the resolved remote
- GIVEN the merge skill resolves a remote variable for pushing
- WHEN the skill performs the post-merge base-sync pull
- THEN it MUST pull from the same resolved remote (not a hardcoded remote that contradicts its push remote)

### Requirement: Delivery/PR record in the existing ledger

The delivery/PR evidence of a branch MUST live in a `delivery` section of the existing
ledger file `<git-common-dir>/ai-specs/ledger/state.json`, never in a separate file.
Each record is keyed by `branch` and carries `pr_url`, `provider`, `base_branch`,
`approved_head_sha`, `merged_sha` and `updated_at`. `ai-specs delivery record --root <r>
--branch <b>` upserts only the given fields (`--pr-url`, `--provider`, `--base`,
`--approved-sha`, `--merged-sha`); `ai-specs delivery show --root <r> --branch <b>
[--json]` prints the record. A write that changes `pr_url` or `approved_head_sha` without
giving `merged_sha` MUST clear the stored `merged_sha`, because the old merge proves
nothing about the new PR or tip. The `vcs-merge-workflow` skill records the PR/MR URL,
provider and base after creation, the approved head SHA at approval, and the merge
commit SHA after merge.

#### Scenario: Record and show a branch's delivery evidence
- GIVEN a repository with no delivery record for `feat/x`
- WHEN `ai-specs delivery record --root . --branch feat/x --pr-url <url> --provider gitlab --base development` runs
- THEN it exits 0 and `ai-specs delivery show --root . --branch feat/x --json` prints those fields
- AND the other ledger sections in `state.json` are unchanged

#### Scenario: Rejected input leaves the ledger unchanged
- GIVEN an existing `state.json`
- WHEN `ai-specs delivery record` runs with a provider outside `github | gitlab | bitbucket` or a SHA that is not 40 or 64 hex characters
- THEN it exits non-zero with an error on stderr
- AND `state.json` is byte-identical

#### Scenario: Reusing a branch after a squash merge invalidates the old merge
- GIVEN branch `feat/x` whose record holds `approved_head_sha` A and `merged_sha` M of its first squash merge
- WHEN a new tip B is recorded with `--approved-sha B` (or a new `--pr-url`) and no `--merged-sha`
- THEN the record's `merged_sha` is empty
- AND `ai-specs worktree-cleanup` keeps the branch at tip B until B's own merge is recorded

### Requirement: Retired VCS recipe ids migrate on sync

`sync` MUST rewrite `[recipes.git-pr-flow]`, `[recipes.gitlab-mr-flow]` or
`[recipes.bitbucket-pr-flow]` to `[recipes.vcs-flow]` with `provider = "github"`,
`"gitlab"` or `"bitbucket"`, keeping every other config key, and print one notice. Every `[[recipes.<retired>.…]]` array-of-tables sub-header (for example `reconcile.expectations`) is renamed together with its table.
`[[bindings]]` headers are recognized with any whitespace TOML allows (`[[ bindings ]]`),
and the parsed bindings are checked before writing: every binding that named the retired
id names `vcs-flow` and every other binding is unchanged. A manifest that names
`vcs-flow` next to a retired id, two retired ids, a retired id whose value is not a table
(for example `git-pr-flow = false` or an array), a `provider` key inside a retired
section, or a rewrite whose bindings do not check MUST fail closed and leave
`ai-specs.toml` byte-identical.

#### Scenario: GitHub manifest migrates
- GIVEN `[recipes.git-pr-flow]` with `base_branch = "development"` and `expected_owner = "acme"`
- WHEN `ai-specs sync` runs
- THEN the manifest has `[recipes.vcs-flow]` with `provider = "github"`, `base_branch = "development"` and `expected_owner = "acme"`
- AND no retired recipe id remains

#### Scenario: Array-of-tables sub-header migrates
- GIVEN `[recipes.git-pr-flow]` with a `[[recipes.git-pr-flow.<sub>]]` array-of-tables entry
- WHEN the migration runs
- THEN the sub-header names `vcs-flow` and the parsed manifest equals the rewrite of the retired section

#### Scenario: Ambiguous manifest is refused
- GIVEN a manifest enabling both `git-pr-flow` and `vcs-flow`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero and `ai-specs.toml` is byte-identical

#### Scenario: Retired id that is not a table is refused
- GIVEN `[recipes]` with `git-pr-flow = false` (or an array)
- WHEN the migration runs
- THEN it returns an error naming `[recipes.git-pr-flow]` and `ai-specs.toml` is byte-identical

#### Scenario: Spaced bindings header migrates
- GIVEN a `[[ bindings ]]` entry with `recipe = 'gitlab-mr-flow'`
- WHEN the migration runs
- THEN the binding names `vcs-flow`

### Requirement: Read-only VCS merge probes and delivery sync (`item:248` S4)

Cleanup merge detection queries a provider-dispatched read-only `vcsMergeProbe` supporting
`github` (`gh`) and `gitlab` (`glab`) with exact head-SHA matching and
fail-open behavior when a CLI is absent or fails. `ai-specs delivery sync` probes the
configured VCS CLI read-only and upserts `pr_url`, `provider`, `base_branch`,
`approved_head_sha`, `merged_sha`, and `tracker_item_id` (explicit `--tracker-item` or
auto-resolved from the branch's unique open tracker row) into `state.json -> .delivery`.
Bitbucket has no CLI and is never probed: its evidence is the delivery record written from
its MCP. When the host cannot be asked (CLI missing, no login, Bitbucket), `delivery sync`
MUST exit 1 and cleanup MUST keep the branch, both naming the cause and the next command:
`ai-specs deps install`, `gh|glab auth login`, or `ai-specs delivery record` with the values to fill.
`adapters/gitlab.md` MUST NOT pass `--remove-source-branch` on `glab mr merge`,
`adapters/bitbucket.md` MUST use Atlassian Remote MCP v2 (`listBitbucketWorkspaces`, no `bb` CLI required), and `adapters/github.md` MUST document
that `tracker-card-gate` is always advisory (exit `0`).

#### Scenario: Bitbucket delivery sync names the way out
- GIVEN the provider is `bitbucket`
- WHEN `ai-specs delivery sync` runs
- THEN it exits 1, runs no CLI and prints the `ai-specs delivery record` command to run with values from the bitbucket MCP

#### Scenario: Cleanup explains a kept Bitbucket branch once
- GIVEN two unmerged-looking branches of a Bitbucket repository
- WHEN `ai-specs worktree-cleanup` runs
- THEN both are kept and the hint about `ai-specs delivery record` is printed once
