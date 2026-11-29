# Delta for worktree-flow

## MODIFIED Requirements

### Requirement: Shell Command Write-Bypass Detection

The `worktree-flow` worktree gate (the CLI-served `ai-specs worktree-gate` command) MUST accept shell/bash
command strings in addition to structured file paths. When no
`tool_input.file_path` / `tool_input.notebook_path` is present, the gate MUST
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
`file_path`/`notebook_path` events MUST remain unchanged.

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

### Requirement: Dual Hook Registration for Shell Matchers

The `worktree-flow` recipe MUST declare two distinct `[[provides.hooks]]`
entries that share the same gate script:

1. Existing file-write hook (`id = "worktree-gate"`, matcher
   `Edit|Write|MultiEdit|NotebookEdit`) — unchanged.
2. Sibling shell hook (`id = "worktree-gate-shell"`, matcher
   `Bash|Shell|Execute|Terminal`, case-insensitive at runtime) with
   `event = "pre-tool-use"`, `script = "hooks/worktree-gate.sh"`, and
   `blocking = true`.

After `ai-specs sync` / hooks render, harnesses that match tools by name
(claude, omp, pi, opencode) MUST receive both matchers (two managed entries or
two generated extension/plugin shims). Cursor MUST receive a **genuinely
separate** shell-only registration mapped to `beforeShellExecution` for the
shell hook, and MUST NOT reuse or merge the file-write matcher into that
registration (a combined matcher containing any file-write token would still be
skipped entirely by the Cursor renderer).

#### Scenario: omp/pi extensions carry both file-write and shell matchers

- GIVEN the catalog `worktree-flow` recipe with both hook entries
- WHEN hooks are rendered for omp or pi
- THEN the generated extension set MUST include a file-write shim whose matcher
  is `Edit|Write|MultiEdit|NotebookEdit`
- AND a distinct shell shim whose matcher is `Bash|Shell|Execute|Terminal`
- AND both shims MUST invoke the same CLI-served `ai-specs worktree-gate` command

#### Scenario: Cursor registers a separate shell-only beforeShellExecution hook

- GIVEN the catalog `worktree-flow` recipe with both hook entries
- WHEN hooks are rendered for cursor
- THEN the file-write hook MUST remain skipped (no pre-file-write API)
- AND a shell-only wrapper (e.g. `worktree-flow-worktree-gate-shell.sh`) MUST be
  emitted
- AND `.cursor/hooks.json` MUST register that wrapper under
  `beforeShellExecution` as a managed entry distinct from any file-write hook
- AND the shell hook matcher MUST NOT include `Edit`, `Write`, `MultiEdit`, or
  `NotebookEdit`

### Requirement: Ask-mode and message parity for shell blocks

When the shell-write path blocks (exit `2`), stderr MUST name the bash-bypass
risk and point the agent to create a dedicated worktree (e.g. `/worktree-new`).
Under `gate_mode=ask`, the shell block path MUST emit the same
`WORKTREE_GATE_MODE=off` one-shot bypass hint used by the existing path-write
block. `gate_mode=off` MUST disable shell gating the same way it disables path
gating. No additional bypass surface beyond existing `gate_mode` /
`WORKTREE_GATE_MODE` controls is permitted.

#### Scenario: Shell block message names bash-bypass and worktree creation

- GIVEN the main worktree is on a protected branch and `gate_mode` is `always`
  or `ask`
- AND a high-confidence shell write targets a path inside that worktree
- WHEN the CLI-served `ai-specs worktree-gate` command blocks it
- THEN it MUST exit `2`
- AND stderr MUST mention bash/shell bypass risk
- AND stderr MUST guide the agent to create a worktree (e.g. `/worktree-new`)

#### Scenario: Ask-mode shell block includes the same bypass hint as path blocks

- GIVEN `gate_mode=ask` (stamped or via env) and the main worktree is on a
  protected branch
- AND a high-confidence shell write would otherwise block
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`
- AND stderr MUST include the `WORKTREE_GATE_MODE=off` bypass hint identical in
  meaning and form to the path-write ask-mode hint

### Requirement: Internal URI allowlist and event-cwd precedence

The worktree gate MUST allow only the project's known non-filesystem internal
protocol URIs before Git path classification. Unknown URI schemes MUST remain
subject to normal gating and MUST NOT receive a general URI bypass.

For filesystem candidates, absolute paths MUST remain unchanged. Relative
candidates MUST resolve against the tool event's `cwd` when it is present and
usable; the hook process `$PWD` MAY be used only as fallback when event `cwd` is
absent or unusable. Path parsing and classification failures MUST remain
fail-open. The event cwd contract applies to the command invocation; the gate
does not implement a shell interpreter for arbitrary dynamic `cd` control flow.
The URI allowlist MUST apply in PATH mode only: a URI-looking token in a SHELL
command is a literal write target and MUST NOT bypass classification. A known
scheme that masks a filesystem path MUST be classified normally — candidates
carrying `../` traversal or an absolute path after the scheme never receive the
internal-URI bypass, even in PATH mode.

#### Scenario: Shell-mode URI-looking literal is not allowlisted

- GIVEN the main worktree is on a protected branch
- AND a shell command writes to a bare URI-looking token such as `xd://out.txt`
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2` because the candidate is a literal write target

#### Scenario: Known scheme masking a filesystem path stays gated

- GIVEN the main worktree is on a protected branch
- AND a path-mode candidate is `xd://<abs-repo-path>` or carries `../` traversal
  into the repository
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST be classified like the filesystem path it masks and exit `2`

#### Scenario: Known internal URI is allowed on protected branch

- GIVEN the main worktree is on a protected branch
- AND a path-mode event targets a known internal URI such as `xd://resolve`,
  `artifact://id`, `local://name.md`, or `vault://path`
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0`
- AND it MUST NOT invoke Git filesystem classification for that candidate

#### Scenario: Unknown URI is not allowlisted

- GIVEN the main worktree is on a protected branch
- AND a candidate uses `https://`, `file://`, or `custom://`
- WHEN the candidate resolves inside the protected repository
- THEN it MUST remain subject to the ordinary protected-path decision

#### Scenario: Event cwd takes precedence over process cwd

- GIVEN the hook process cwd is inside a protected repository
- AND the event cwd is an external directory
- AND a relative shell write targets a file under that external directory
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `0` because the resolved destination is outside the repository

#### Scenario: Relative event-cwd path inside protected repository remains blocked

- GIVEN the hook process cwd is unrelated to the repository
- AND the event cwd is the protected repository primary checkout
- AND a relative shell or path candidate resolves under that checkout
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN it MUST exit `2`

#### Scenario: Missing event cwd falls back to process cwd

- GIVEN no usable event cwd is supplied
- AND the process cwd is the protected repository primary checkout
- AND a relative candidate targets a repository file
- WHEN the CLI-served `ai-specs worktree-gate` command runs
- THEN the existing protected-branch decision MUST be preserved

## REMOVED Requirements

### Requirement: Forced Latest-Canonical Refresh for Governed Worktree-Flow Assets

**Reason**: Every asset this requirement governs is retired and no longer materializes: the
`worktree-gate.sh` launcher was deleted in `6b8cce44` (`catalog/recipes/worktree-flow/hooks/`
is absent, and `internal/sync/orphans.go:366-393` keeps only the prune marker and the
edited-copy notice), the Bash gate was retired in `faa0903d`
(`internal/doctor/checks_gate.go:56-61` now reports a surviving `worktree-gate-legacy.sh` as
inert and explicitly not a governed asset), the version-keyed gate assets and their trust root
were removed in `d2c05c7c` (`catalog/recipes/worktree-flow/bin/` is absent), and the cleanup
override is pruned by sync instead of refreshed (`internal/sync/worktreecleanup.go:49-51,
105-113,174-213`). Nothing is left to classify, back up, atomically replace, roll back or
report a digest for, so keeping the requirement would assert provenance guarantees over files
the catalog does not ship.

**Migration**: The CLI serves both targets — `ai-specs worktree-gate --hook <id>` is the
rendered hook command (`internal/sync/runtimesnapshot.go:44-51`) and
`ai-specs worktree-cleanup` replaces the override — so ordinary sync prunes the retired
launcher (`internal/sync/orphans.go:366-393`) and the retired override
(`internal/sync/worktreecleanup.go:174-213`) instead of refreshing them. The gate is now the
installed binary, whose freshness `ai-specs doctor` checks through `worktree-gate --selftest`
(`internal/doctor/checks_gate.go:93-101`).

### Requirement: Current Gate Asset and Release Freshness

**Reason**: The version-keyed Go gate cache, its committed `SHA256SUMS` trust root
(`catalog/recipes/worktree-flow/bin/SHA256SUMS`) and the release assets that fed them were
retired in `d2c05c7c`; no code path in the tree produces, verifies or reads a gate cache
executable or a `<binary>.verified` receipt any more, and the legacy Bash fallback is not a
governed asset (`internal/doctor/checks_gate.go:56-61`). `--refresh-gates` therefore has no
worktree-flow gate target: every worktree-flow template target is routed to the CLI
(`internal/sync/worktreecleanup.go:105-113`). Keeping the requirement would assert a
cache-acceptance and trust-root contract over artifacts the repository no longer ships.

**Migration**: The installed CLI is the only gate asset. `ai-specs worktree-gate` serves the
decision and `ai-specs doctor` verifies the install by running `worktree-gate --selftest`
(`internal/doctor/checks_gate.go:93-101`), reporting the CLI path and a fail-open ERROR when it
is missing. Integrity of the CLI's own distribution stays with the installer's trust root
(`internal/upgrade/upgrade.go:611`, `internal/upgrade/binarykind.go:74`), not with a
recipe-local gate cache.
