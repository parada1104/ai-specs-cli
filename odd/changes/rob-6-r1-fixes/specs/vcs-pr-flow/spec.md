## MODIFIED Requirements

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
`"gitlab"` or `"bitbucket"`, keeping every other config key, and print one notice.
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
