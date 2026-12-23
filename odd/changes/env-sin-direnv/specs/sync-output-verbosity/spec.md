## MODIFIED Requirements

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
