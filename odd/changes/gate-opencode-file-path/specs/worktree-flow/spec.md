# Delta for worktree-flow

## MODIFIED Requirements

### Requirement: Shell Command Write-Bypass Detection

The `worktree-flow` worktree gate (the CLI-served `ai-specs worktree-gate` command) MUST accept shell/bash
command strings in addition to structured file paths. When no
`tool_input.file_path` / `tool_input.notebook_path` / `tool_input.filePath` and no
patch target in `tool_input.patchText` is present, the gate MUST
extract a command string from stdin JSON using this precedence (first non-empty
string wins): `tool_input.command` → `tool_input.script` → `tool_input.cmd` →
top-level `command` → top-level `script`. Top-level `command`/`cwd` MUST be
accepted so Cursor's native `beforeShellExecution` payload works without wrapper
normalization.

The gate MUST run best-effort, high-precision write-redirection heuristics over
the command string and collect candidate write paths from at least:

- shell redirections `>` / `>>` targeting a path token
- `tee` / `tee -a` destination operands
- in-place editors `sed -i` / `perl -i` (last non-flag path operand)
- `cp` / `mv` destination (last non-flag path operand)
- interpreter write APIs in `-c` / heredoc bodies, including Python
  `Path(...).write_text(` / `write_bytes(` and `open(..., 'w'|'a'|'x')` (and
  close mode variants)

Each confident candidate path MUST be resolved against the event `cwd` (when
relative) and routed through the same topology-aware `gate_mode`, `gate_scope`,
`repo_topology`, linked-worktree, canonical-boundary, and exact protected-branch
decision used for structured path events. In effective
`monorepo-submodules`, `auto` enforces both proven owner classes, `superrepo`
enforces only superrepo, and `subrepo` enforces only subrepo. Explicit
`standalone`/`monorepo-apps` MUST not grant a topology-based central bypass.
Central shell writes are allowed only beneath proven canonical
`<superrepo>/openspec/changes/**`; protected candidates inside the selected
enforcement scope MUST block with exit `2`.

The gate MUST fail open (exit `0`) when confidence is insufficient, including:
missing/empty command field, unparseable or ambiguous command text that yields
no confident write target, candidate path outside the repository, candidate path
inside a linked worktree, non-write shell commands, and read-only interpreter
bodies with no write API call. Path-mode behavior for structured
`file_path`/`notebook_path`/`filePath` events MUST remain unchanged.

#### Scenario: Redirection write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch (e.g. `main`)
- AND stdin is a shell event whose command redirects with `>` (or `>>`) to a
  path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: tee write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command pipes to `tee` (or `tee -a`) writing
  a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: sed -i write blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command runs `sed -i` (or equivalent in-place
  form) against a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Python heredoc write_text blocks on protected main worktree

- GIVEN the main worktree is checked out on a protected branch
- AND stdin is a shell event whose command is a `python3` (or `python`) heredoc
  or `-c` body that calls `Path(...).write_text(...)` (or `open(..., 'w')`) on a
  path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Ambiguous or unparseable command fails open

- GIVEN a shell event whose command is unbalanced, obfuscated, or otherwise
  yields no confident write-target candidate
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Missing command field fails open

- GIVEN a shell-shaped event with no extractable command string (no
  `tool_input.command` / aliases and no top-level `command`/`script`) and no
  structured file path
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Write target outside the repository fails open

- GIVEN the main worktree is on a protected branch
- AND the shell command writes only to a path outside the repository (e.g.
  `/tmp/out.txt`)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Write target inside a linked worktree is allowed

- GIVEN a linked worktree exists under the configured worktrees directory
- AND the shell command writes to a path inside that linked worktree
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Non-write shell command is allowed

- GIVEN the main worktree is on a protected branch
- AND the shell command is a non-write invocation (e.g. `git status`, `ls`,
  `cat path`)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`

#### Scenario: Read-only heredoc without write call is allowed

- GIVEN the main worktree is on a protected branch
- AND the shell command is a Python (or similar) heredoc/`-c` body that reads
  or prints only and does not call a write API (`write_text`, write-mode
  `open`, etc.)
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`
