# Delta for project-recipe-cache

## ADDED Requirements

### Requirement: Runtime snapshot follows the enabled worktree-flow recipe

The per-project runtime snapshot (`runtime.toml` in the CLI-home project cache)
SHALL carry a `[worktree_gate]` table only while `worktree-flow` is enabled. A
successful sync with no recipe contributing the snapshot SHALL remove it. When
only `trello-mcp-workflow` remains enabled, the snapshot SHALL keep its
`[tracker_gate]` hint and SHALL NOT carry a `[worktree_gate]` table, so the
worktree verbs read no policy from it. A failed sync SHALL keep the snapshot the
previous successful sync published.

#### Scenario: Disabling worktree-flow with no other contributing recipe

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `runtime.toml` SHALL NOT exist

#### Scenario: Disabling worktree-flow while trello-mcp-workflow stays enabled

- GIVEN a project synced with `worktree-flow` and `trello-mcp-workflow` enabled
- WHEN `worktree-flow` is disabled and the sync succeeds
- THEN `runtime.toml` SHALL contain `[tracker_gate]` and SHALL NOT contain `[worktree_gate]`

#### Scenario: A failed disabling run keeps the snapshot

- GIVEN a project synced with `worktree-flow` enabled
- WHEN `worktree-flow` is disabled and a later step of the sync fails
- THEN `runtime.toml` SHALL keep the previously published `[worktree_gate]` table
