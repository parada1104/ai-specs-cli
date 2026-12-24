# Delta: runtime-brief-rendering

## MODIFIED Requirements

### Requirement: Adoption is proven or user-initiated, never inferred

A target with no recorded baseline SHALL be adopted automatically **only** when
its bytes exactly equal the bytes that would be written. In every other case it
SHALL be preserved.

Adoption SHALL otherwise require an explicit user action, and SHALL be refused while
the file has a line that the generated brief lacks. Headings, rules, fences and table
borders do not count as lines.

#### Scenario: an up-to-date brief adopts silently
- **GIVEN** no baseline, and a brief identical to what would be written
- **WHEN** sync runs
- **THEN** the baseline is recorded and the sync proceeds with no extra output

#### Scenario: a stale brief is preserved, not adopted
- **GIVEN** no baseline, and a brief that differs from what would be written
- **WHEN** sync runs
- **THEN** the file is left unchanged
- **AND** the reported remedy names both adopting it and claiming it permanently

#### Scenario: explicit adoption is honored
- **GIVEN** a brief with no baseline whose every line is in the generated brief
- **WHEN** the user runs sync with the adopt option
- **THEN** the current bytes become the baseline
- **AND** subsequent syncs treat it as a managed brief

#### Scenario: an adoption that would lose a line is refused
- **GIVEN** a brief with a line that neither `ai-specs.toml` nor an enabled recipe contributes
- **WHEN** the user runs sync with the adopt option
- **THEN** sync exits non-zero before its first write and lists that line
- **AND** the file, the lock and every later sync keep the line

### Requirement: A skipped write is always reported

A decision not to write SHALL print the detected state and the available
remedies. It SHALL NOT be silent. A file claimed with the runtime-brief marker SHALL be
reported in one line, with no remedy to choose.

#### Scenario: the message names both exits
- **WHEN** a write is skipped because the brief is not ours
- **THEN** the output names how to hand management to ai-specs
- **AND** names how to keep the file permanently user-owned
- **AND** says that the user decides, and that the user runs the adoption

## ADDED Requirements

### Requirement: A hand-written brief adopted by an older version is not replaced

Versions up to 1.0.1 could record a hand-written file as the managed baseline. A matching
baseline SHALL NOT be enough to replace a file that lacks the generated title and has a
line the generated brief lacks: it SHALL be classified as `untracked` and preserved.

#### Scenario: sync after an old adoption
- **GIVEN** a hand-written `AGENTS.md` whose bytes are the recorded baseline
- **WHEN** sync runs
- **THEN** the file is left unchanged and reported as `untracked`

### Requirement: The brief can be checked before it is adopted

`ai-specs brief check` SHALL report, for the root and each declared subrepo, who
maintains `AGENTS.md` and every line that only that file has. It SHALL write nothing, and
SHALL exit 1 when such lines exist.

#### Scenario: lines that only AGENTS.md has
- **GIVEN** a hand-written `AGENTS.md` with a rule that the manifest does not have
- **WHEN** `ai-specs brief check` runs
- **THEN** it prints that rule and exits 1
- **AND** no file changes
