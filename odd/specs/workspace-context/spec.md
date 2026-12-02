# workspace-context Specification

## Purpose

Boundary between runtime event context and launcher asset context for the worktree-flow hook. Event cwd, installation root, process cwd MUST stay distinct; gate policy and fail-open unchanged.

## Requirements

### Requirement: Launcher root from BASH_SOURCE

No Bash launcher SHALL exist. The `worktree-flow` hooks are CLI-served: the rendered
command runs `ai-specs worktree-gate --hook <id>`, so no installation root is derived
from a shell script path or the process cwd. The project root is exported to the verb
as `AI_SPECS_PROJECT_ROOT` by each generated adapter (see Module-derived adapter
assets), and without a usable CLI the hook MUST fail open.

#### Scenario: No launcher is materialized

- GIVEN the `worktree-flow` hooks rendered by sync
- WHEN the generated hook files are inspected
- THEN each runs the CLI verb and none references a launcher script

### Requirement: Module-derived adapter assets

OpenCode, Pi, and OMP generated extensions MUST derive `AI_SPECS_PROJECT_ROOT` from a
runtime-supported absolute module location (`fileURLToPath(new URL("../../",
import.meta.url))`, the project root above `.opencode/plugin`, `.pi/extensions`, or
`.omp/extensions`), and MUST spawn the hook command through `sh -c <command>` with that
variable in the child environment. They MUST NOT emit a relative script path, a
sync-time machine-specific path, or a hardcoded project path. Claude exports
`AI_SPECS_PROJECT_ROOT` from `$CLAUDE_PROJECT_DIR`.

#### Scenario: Relocated extension

- GIVEN a relocated generated extension
- WHEN it handles an event from an unrelated cwd
- THEN `AI_SPECS_PROJECT_ROOT` is module-derived and the child is `sh -c <command>`

#### Scenario: Pi and OMP semantics

- GIVEN a Pi or OMP extension handles a tool call
- THEN `AI_SPECS_PROJECT_ROOT` is module-derived
- AND event cwd stays `process.cwd()`

### Requirement: OpenCode explicit directory

The OpenCode adapter MUST outer-trim `directory`, require a string absolute existing directory, and use the same normalized value for event cwd and child `spawnSync` cwd. Invalid input falls back to process cwd for both; child errors and throws fail open, with status `2` the only block.

#### Scenario: Valid directory

- GIVEN a string directory absolute and existing after outer trim
- WHEN a `tool.execute.before` event is handled
- THEN event cwd and `spawnSync` cwd equal the trimmed value

#### Scenario: Invalid directory

- GIVEN `directory` is absent, non-string, relative, or nonexistent
- WHEN a matching event is handled
- THEN event cwd and `spawnSync` cwd become process cwd

#### Scenario: Node boundary proof

- GIVEN a generated plugin runs from an unrelated cwd
- WHEN a `spawnSync` test double records the invocation
- THEN executable path, event cwd, options cwd, status are observed

### Requirement: Go and Bash cwd parity

The Go event parser (`ParseEvent`) MUST trim outer whitespace only and accept the event
`cwd` only when the trimmed value is an absolute, existing directory; any other value
(absent, non-string, relative, nonexistent, or not a directory) MUST fall back to the
process cwd. It MUST NOT clean paths or add an installation-root fallback.

#### Scenario: Trimmed cwd accepted

- GIVEN an event with an absolute existing directory wrapped in whitespace
- WHEN the Go parser normalizes it
- THEN it uses the trimmed directory

#### Scenario: Unusable cwd falls back

- GIVEN an event whose `cwd` is relative or does not exist
- WHEN the Go parser normalizes it
- THEN it uses the process cwd and does not treat the event cwd as trusted

### Requirement: Harness limitations

Claude and Cursor MUST keep their project-directory variables. Cursor MUST remain without a pre-file-write hook. OpenCode MUST NOT claim subagent or MCP coverage. Pi and OMP MUST keep process-cwd-only events and MUST NOT claim a workspace root.

#### Scenario: Cursor limitation

- GIVEN a Cursor pre-file-write hook target
- WHEN hooks are rendered
- THEN the renderer keeps warning-and-skip behavior

### Requirement: Documentation contract

The runtime hook documentation MUST describe the three-context model, module-derived
adapter paths, the absence of a launcher (CLI-served hooks), OpenCode validation and
fallback, and unchanged limitations.

#### Scenario: Docs match behavior

- GIVEN the implementation and adapters satisfy this spec
- WHEN a reviewer reads the workspace context section of `docs/runtime-hooks.md` and recipe docs
- THEN they state the final asset-root, fallback, and limitation behavior

### Requirement: Compatibility stability

The change MUST preserve explicit CLI/worktree target propagation covered by `tests/test_worktree_root_propagation.py`, gate exit codes, stamped values, stdin, and OpenCode status mapping.

#### Scenario: Propagation stays green

- GIVEN the existing propagation scenarios run
- WHEN adapters and the CLI verb are exercised
- THEN all existing assertions pass
