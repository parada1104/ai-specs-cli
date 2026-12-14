## MODIFIED Requirements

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
