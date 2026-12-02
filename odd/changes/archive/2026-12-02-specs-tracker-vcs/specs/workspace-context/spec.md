# Delta for workspace-context

## MODIFIED Requirements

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
