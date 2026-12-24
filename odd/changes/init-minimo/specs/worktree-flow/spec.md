## MODIFIED Requirements

### Requirement: Topology Surfacing

The resolved topology (not merely the configured `repo_topology` value) MUST be shown in the interactive hub status panel, in noninteractive status output, and in the agent-facing project brief Project section.

#### Scenario: Hub panel shows resolved topology
- GIVEN a project with `repo_topology = "auto"` that resolves to `monorepo-submodules`
- WHEN the interactive hub status panel renders
- THEN it MUST display the resolved topology `monorepo-submodules`
- AND it MUST indicate the resolution was via `auto`

#### Scenario: Noninteractive status shows resolved topology
- GIVEN a project with an explicit `repo_topology = "standalone"`
- WHEN noninteractive status output runs
- THEN it MUST print a topology line showing resolved `standalone`
- AND it MUST indicate resolution via config

#### Scenario: Brief Project section includes resolved topology
- GIVEN worktree-flow is enabled and topology resolves to `monorepo-submodules` via `auto`
- WHEN the agent-facing project brief is rendered
- THEN the Project section MUST include a Repo topology line with the resolved value
- AND it MUST indicate via `auto` (or equivalent config-vs-auto provenance)
