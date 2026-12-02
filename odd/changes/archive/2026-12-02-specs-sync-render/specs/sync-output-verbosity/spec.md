## MODIFIED Requirements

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
produce. The step SHALL still run, with unfiltered output.

#### Scenario: unusable TMPDIR
- **WHEN** `mktemp` cannot create a file
- **THEN** `  ! cannot create temporary files (check TMPDIR); running this step with unfiltered output`
  is printed to stderr
- **AND** the step still runs and its exit status is preserved
