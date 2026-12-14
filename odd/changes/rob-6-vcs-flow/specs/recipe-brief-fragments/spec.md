## MODIFIED Requirements

### Requirement: workflow_rules of unbound VCS sibling recipes are excluded

The three per-provider VCS sibling recipes are retired (S6): the one VCS recipe `vcs-flow`
is provider-neutral and has no sibling to exclude. The renderer MUST contribute the
`workflow_rules` fragments of every enabled recipe, including `vcs-flow`, and MUST NOT
read or name the retired `git-pr-flow`, `gitlab-mr-flow` or `bitbucket-pr-flow` ids.

#### Scenario: vcs-flow contributes workflow_rules when enabled

- **GIVEN** `vcs-flow` is enabled and declares `workflow_rules` fragments
- **WHEN** the AGENTS.md renderer renders `## Workflow Rules`
- **THEN** the fragments of `vcs-flow` MUST appear

#### Scenario: Retired ids contribute nothing

- **GIVEN** a manifest still names `git-pr-flow`
- **WHEN** the manifest is synced
- **THEN** the id is migrated to `vcs-flow` before rendering, so no fragment of a retired id appears
