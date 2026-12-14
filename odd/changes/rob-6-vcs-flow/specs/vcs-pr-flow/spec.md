## MODIFIED Requirements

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
| `provider` | string | no | `github` | VCS host: `github` (gh), `gitlab` (glab + jq) or `bitbucket` (`@pilatos/bitbucket-cli`, bb) |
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
and `glab`, `bitbucket` renders Bitbucket and `bb`. A missing `provider` takes the declared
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

### Requirement: Bitbucket (bb) Auth Preflight

When `vcs-flow` is enabled with `provider = "bitbucket"` and `expected_owner` is set, the
preflight MUST detect active account via `bb auth show` (NOT `bb auth status`), compare to
`expected_owner`, and block with guidance (bb has no `auth switch`). The `bb` binary MUST be
`@pilatos/bitbucket-cli` (`bb --version` prints a bare semver); PR creation uses
`bb pr create --source <branch> --destination <base_branch>`.

#### Scenario: bb auth show replaces bb auth status
- GIVEN the `vcs-flow` adapter for `bitbucket`
- WHEN the authentication verification step is reviewed
- THEN the command used is `bb auth show` (not `bb auth status`)

#### Scenario: bb account mismatch — block
- GIVEN `expected_owner = "myworkspace"` and the active bb account is `other`
- WHEN the preflight runs
- THEN the workflow is blocked with manual login guidance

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
- AND the bitbucket branch uses `bb auth show`

### Requirement: Skill Runtime Preflight Updates

The `vcs-merge-workflow` skill MUST include the account-match preflight in its
"Runtime Preflight" section, positioned after install/auth checks and before workflow steps,
and each provider adapter MUST carry its own check.

#### Scenario: vcs-merge-workflow includes account preflight per provider
- GIVEN the `vcs-merge-workflow` skill and its adapters
- WHEN the skill is read
- THEN its Runtime Preflight section selects the adapter by `provider`
- AND the github adapter supports gh auth switch
- AND the bitbucket adapter uses `bb auth show` (not `bb auth status`)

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

## ADDED Requirements

### Requirement: Delivery/PR record in the existing ledger

The delivery/PR evidence of a branch MUST live in a `delivery` section of the existing
ledger file `<git-common-dir>/ai-specs/ledger/state.json`, never in a separate file.
Each record is keyed by `branch` and carries `pr_url`, `provider`, `base_branch`,
`approved_head_sha`, `merged_sha` and `updated_at`. `ai-specs delivery record --root <r>
--branch <b>` upserts only the given fields (`--pr-url`, `--provider`, `--base`,
`--approved-sha`, `--merged-sha`); `ai-specs delivery show --root <r> --branch <b>
[--json]` prints the record. The `vcs-merge-workflow` skill records the PR/MR URL,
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

### Requirement: Retired VCS recipe ids migrate on sync

`sync` MUST rewrite `[recipes.git-pr-flow]`, `[recipes.gitlab-mr-flow]` or
`[recipes.bitbucket-pr-flow]` to `[recipes.vcs-flow]` with `provider = "github"`,
`"gitlab"` or `"bitbucket"`, keeping every other config key, and print one notice. A
manifest that names `vcs-flow` next to a retired id, two retired ids, or a `provider` key
inside a retired section MUST fail closed and leave `ai-specs.toml` byte-identical.

#### Scenario: GitHub manifest migrates
- GIVEN `[recipes.git-pr-flow]` with `base_branch = "development"` and `expected_owner = "acme"`
- WHEN `ai-specs sync` runs
- THEN the manifest has `[recipes.vcs-flow]` with `provider = "github"`, `base_branch = "development"` and `expected_owner = "acme"`
- AND no retired recipe id remains

#### Scenario: Ambiguous manifest is refused
- GIVEN a manifest enabling both `git-pr-flow` and `vcs-flow`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero and `ai-specs.toml` is byte-identical
