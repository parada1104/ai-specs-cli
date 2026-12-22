## MODIFIED Requirements

### Requirement: VCS provider bullet uses binding recipe id

The Runtime Flow VCS supplemental bullet MUST be emitted from the bound `vcs-pr-flow`
recipe id. Only the `vcs-flow` recipe carries a provider: its label is derived from
`recipes.vcs-flow.config.provider` (`github` → GitHub and `gh`, `gitlab` → GitLab and
`glab`, `bitbucket` → Bitbucket and its MCP, never a CLI), with `github` as the declared default. Any
other bound id renders the generic label.

#### Scenario: Provider drives the label
- GIVEN `resolved-config` has `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.provider = "gitlab"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet names GitLab and the `glab` CLI

#### Scenario: Base branch still configurable
- GIVEN `bindings.vcs-pr-flow = "vcs-flow"`
- AND `recipes.vcs-flow.config.base_branch = "main"`
- WHEN the Runtime Flow section renders
- THEN the VCS bullet includes `base branch: \`main\``
