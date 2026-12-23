# sync-output-verbosity Specification

## Purpose

Define the output-verbosity contract shared by `ai-specs sync` and
`ai-specs sync-agent`: compact per-step output by default, full detail under
`--verbose`, and the errexit and temporary-file safety rules of the `run_step`
helper in `internal/sync/step.go` (`runStep`) shared by the native `sync` and
`sync-agent` runners.

## Requirements

### Requirement: Compact step output is the default

`ai-specs sync` and `ai-specs sync-agent` SHALL, by default, print one
`  syncing <label>` line per step and SHALL suppress each captured output line whose
first non-whitespace character is a success/detail marker (`✓`, `·`, `⇢`, `▸`). Every
other non-blank captured line SHALL be printed unchanged, on its original stream.

#### Scenario: Success detail is suppressed

- **GIVEN** a step whose captured stdout contains `    ✓ bundled skill worktree-flow`
- **WHEN** the command runs without `--verbose`
- **THEN** stdout MUST contain `  syncing <label>`
- **AND** stdout MUST NOT contain the `✓ bundled skill` line

#### Scenario: Warnings and notices survive compaction

- **GIVEN** a step whose captured output contains a line starting with `!`, `✗`, or `ℹ`
- **WHEN** the command runs without `--verbose`
- **THEN** each such line MUST appear in the output, byte-identical to the original
- **AND** it MUST appear on the same stream (stdout or stderr) the step wrote it to

#### Scenario: Blank lines are dropped in compact mode

- **GIVEN** a step whose captured output contains blank or whitespace-only lines
- **WHEN** the command runs without `--verbose`
- **THEN** those lines MUST NOT be printed

### Requirement: Verbose flag restores full detail

Both commands SHALL accept `-v` and `--verbose`. In verbose mode the system SHALL print
each step's captured output unfiltered and byte-identical to what the step produced.

#### Scenario: Verbose is byte-identical to the step's own output

- **GIVEN** a step that emits a mix of `✓`, `·`, and `!` lines
- **WHEN** the command runs with `--verbose`
- **THEN** every line MUST appear, in the step's original order within each stream

#### Scenario: Unknown flags still fail

- **GIVEN** an unrecognized flag such as `--verbos`
- **WHEN** either command is invoked with it
- **THEN** the command MUST exit non-zero with an `unknown flag` message

### Requirement: Failure always prints full unfiltered output

When a step exits non-zero, the system SHALL print that step's complete captured stdout
and stderr without filtering, in both compact and verbose mode, before propagating the
step's exit status to the caller's existing error handling.

#### Scenario: Compact mode does not hide a failure diagnosis

- **GIVEN** a step that writes diagnostic `✓` and `·` lines and then exits 1
- **WHEN** the command runs without `--verbose`
- **THEN** the full captured stdout MUST be printed, including the marker lines
- **AND** the full captured stderr MUST be printed on stderr
- **AND** the command MUST exit with the step's non-zero status

### Requirement: Verbose propagates through public-root fan-out

When `sync-agent` resolves more than one target and fans out to one child run per
target, each child run SHALL inherit the parent's verbose mode. The children run
in the parent process, so the mode is inherited in process rather than passed as
an argument.

#### Scenario: Children inherit the parent's mode

- **GIVEN** a public root resolving to two targets
- **WHEN** `sync-agent --verbose` runs
- **THEN** each child run MUST print its step output unfiltered, as in verbose mode

#### Scenario: Children stay compact without the flag

- **GIVEN** a public root resolving to two targets
- **WHEN** `sync-agent` runs without `--verbose`
- **THEN** each child run MUST print its step output in compact mode

### Requirement: Nested runs do not repeat the banner

A `sync-agent` run executing as a fan-out child SHALL NOT print the
`ai-specs sync-agent` header block or the `✓ sync-agent complete` footer. The parent
SHALL own that framing. Fan-out children SHALL be marked nested in process. A `sync-agent` process
started with the `AI_SPECS_SYNC_NESTED` environment variable set to `1` SHALL
suppress the same framing.

#### Scenario: Child output carries no banner

- **GIVEN** a public root resolving to two targets
- **WHEN** the fan-out runs
- **THEN** `ai-specs sync-agent` header MUST appear exactly once in the combined output
- **AND** `✓ sync-agent complete` MUST NOT appear for either child

### Requirement: Fan-out terminates after dispatching children

After dispatching one child run per resolved target, the parent SHALL terminate
successfully and SHALL NOT execute an additional sync pass of its own.

#### Scenario: No duplicate parent pass

- **GIVEN** a public root resolving to two targets
- **WHEN** `sync-agent` runs with neither `--source-root` nor `--target`
- **THEN** exactly two child runs MUST occur
- **AND** the parent MUST NOT perform a further materialize/render pass after the loop
- **AND** the parent MUST exit 0

#### Scenario: First child failure stops the fan-out

- **GIVEN** a public root resolving to two targets where the first child fails
- **WHEN** the fan-out runs
- **THEN** the second child MUST NOT run
- **AND** the parent MUST exit non-zero
- **AND** stderr MUST report the failing target path

### Requirement: Notices that must survive compaction do not use suppressed markers

Any line the system intends the user to read in compact mode SHALL NOT begin with a
suppressed marker (`✓`, `·`, `⇢`, `▸`). Informational notices SHALL use `ℹ`.

#### Scenario: Skip notices are visible in compact mode

- **GIVEN** a manifest with no `[mcp.*]` entries
- **WHEN** `sync-agent` runs without `--verbose`
- **THEN** the "mcp skipped" notice MUST appear in the output

- **GIVEN** a manifest with `[brief].render = false`
- **WHEN** `sync-agent` runs without `--verbose`
- **THEN** the "skipped AGENTS.md" notice MUST appear in the output

### Requirement: `run_step` restores errexit only after its own cleanup

The step runner (`runStep` in `internal/sync/step.go`) SHALL finish printing a
step's captured output and removing its temporary files before it returns, and
SHALL return the wrapped step's exit status unchanged. A failure while printing
captured output or removing temporary files SHALL NOT replace the step's status.

#### Scenario: a successful step returns 0
- **WHEN** the runner returns from a step that exited 0
- **THEN** the caller observes 0

#### Scenario: a failing step yields its real status
- **WHEN** the runner returns from a step that exited 42
- **THEN** the caller observes 42
- **AND** the step's full captured stdout and stderr were printed first

#### Scenario: temporary files do not survive a step
- **WHEN** the runner returns, for either a successful or a failing step
- **THEN** neither of its temporary files remains on disk

### Requirement: every capture block restores errexit after its own cleanup

The rule above SHALL apply to every capture block in the sync pipeline, not only
to the step runner. The recipe-materialize capture in `internal/sync/sync.go`
SHALL replay its captured output, remove its temporary files and return the
step's own status.

Temporary files created by such a block SHALL be covered by a cleanup safety
net, so that a return on any path cannot strand them.

#### Scenario: a failing recipe-materialize step keeps its own status
- **WHEN** the recipe-materialize step fails
- **THEN** its full captured stdout and stderr are printed
- **AND** the pipeline returns the step's own non-zero status

#### Scenario: recipe-materialize temporary files are never stranded
- **WHEN** `sync` returns on any path after the recipe-materialize capture
  files are created
- **THEN** neither file remains on disk

### Requirement: a temporary-file failure names itself

The step runner SHALL detect a `mktemp` failure and report it as such rather than
letting it surface as whatever abort message the wrapped step's caller happens to
produce. The step SHALL still run, with unfiltered output. When `sync` cannot create
the temporary files it needs itself, it SHALL exit 1 and print the cause. Templates
passed to `mktemp` MUST end in `XXXXXX`, the only form BusyBox accepts.

#### Scenario: unusable TMPDIR
- **WHEN** `mktemp` cannot create a file
- **THEN** `  ! cannot create temporary files (check TMPDIR); running this step with unfiltered output`
  is printed to stderr
- **AND** the step still runs and its exit status is preserved

#### Scenario: sync's own temporary files
- **WHEN** `mktemp` fails for a file `sync` needs outside a step
- **THEN** `ERROR: cannot create temporary files (check TMPDIR)` is printed to stderr and sync exits 1

#### Scenario: Alpine
- **GIVEN** a system whose `mktemp` is BusyBox
- **WHEN** `ai-specs sync` runs
- **THEN** it completes and exits 0

### Requirement: Cross-stream ordering is not preserved (documented property, not a defect)

Because each step's stdout and stderr are captured separately and replayed per stream, the system SHALL
NOT guarantee the relative ordering of stdout lines against stderr lines within a
single step. Ordering within each individual stream SHALL be preserved.

#### Scenario: Within-stream order holds

- **GIVEN** a step writing three stdout lines in a known order
- **WHEN** the command runs in either mode
- **THEN** those three lines MUST appear in that same relative order
