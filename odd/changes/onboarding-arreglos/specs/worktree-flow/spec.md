## MODIFIED Requirements

### Requirement: Repo Topology Configuration

The canonical topology key SHALL be `[project].repo_topology`, one of `auto`, `standalone`, `monorepo-apps`, `monorepo-submodules`; default `auto` when absent or empty. `recipes.worktree-flow.config.repo_topology` is a deprecated alias: it is still read when `[project].repo_topology` is absent, `[project].repo_topology` wins when both exist, and sync warns that the recipe key is deprecated and names `[project].repo_topology`. `ai-specs sync` MUST reject invalid values with non-zero exit and a diagnostic `invalid repo_topology '<value>'; allowed: auto | standalone | monorepo-apps | monorepo-submodules`, matching `gate_mode` validation. An explicit non-`auto` value SHALL bypass auto-detection and resolve to that topology.

The CLI MUST NOT add the deprecated alias to a manifest: `ai-specs recipe add worktree-flow` writes no `repo_topology` recipe key, and `ai-specs recipe configure` (`--inspect` included) and the interactive wizards offer the alias only for a manifest that already has it.

An explicit topology MUST remain stable: `monorepo-apps` MUST NOT be silently reclassified to `standalone` or `monorepo-submodules` without an explicit manifest change and evidence.

#### Scenario: Default when unset is auto
- GIVEN a manifest with no `repo_topology` in `[project]` or under `recipes.worktree-flow.config`
- WHEN `ai-specs sync` resolves the topology
- THEN the configured value is `auto`
- AND no error is raised for the missing key

#### Scenario: Project key wins over the deprecated alias
- GIVEN `[project].repo_topology = "standalone"` and `recipes.worktree-flow.config.repo_topology = "monorepo-apps"`
- WHEN topology is resolved
- THEN the resolved topology is `standalone`

#### Scenario: Deprecated recipe key still works and warns
- GIVEN no `[project].repo_topology` and `recipes.worktree-flow.config.repo_topology = "standalone"`
- WHEN `ai-specs sync` runs
- THEN the resolved topology is `standalone`
- AND stderr warns that the recipe key is deprecated and names `[project].repo_topology`

#### Scenario: Invalid enum rejected at sync
- GIVEN `repo_topology = "nested"`
- WHEN `ai-specs sync` runs
- THEN it exits non-zero
- AND stderr names `nested` as invalid
- AND stderr lists `auto | standalone | monorepo-apps | monorepo-submodules`

#### Scenario: Explicit standalone bypasses detection
- GIVEN `repo_topology = "standalone"`
- AND the project root has initialized `.gitmodules` entries
- WHEN topology is resolved
- THEN the resolved topology is `standalone`
- AND submodule auto-detection MUST NOT override the explicit value

#### Scenario: Explicit monorepo-apps bypasses detection
- GIVEN `repo_topology = "monorepo-apps"`
- AND the project root has initialized `.gitmodules` entries
- WHEN topology is resolved
- THEN the resolved topology is `monorepo-apps`
- AND submodule auto-detection MUST NOT override the explicit value

#### Scenario: Explicit monorepo-submodules bypasses detection
- GIVEN `repo_topology = "monorepo-submodules"`
- AND the project root has no `.gitmodules`
- WHEN topology is resolved
- THEN the resolved topology is `monorepo-submodules`
- AND absence of `.gitmodules` MUST NOT force `standalone`

#### Scenario: monorepo-apps is never silently reclassified
- GIVEN `repo_topology = "monorepo-apps"` and initialized `.gitmodules` entries appear later
- WHEN topology is resolved
- THEN the resolved topology remains `monorepo-apps`
- AND no reclassification to `standalone` or `monorepo-submodules` occurs without an explicit manifest change

#### Scenario: A new project never gets the deprecated key
- GIVEN a manifest without worktree-flow
- WHEN `ai-specs recipe add worktree-flow` runs
- THEN the recipe config has no `repo_topology` key
- AND `ai-specs recipe configure worktree-flow --inspect` lists no such field
