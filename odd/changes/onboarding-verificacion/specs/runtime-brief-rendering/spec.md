# Delta: runtime-brief-rendering

## MODIFIED Requirements

### Requirement: Adoption is proven or user-initiated, never inferred

A target with no recorded baseline SHALL be adopted automatically **only** when
its bytes exactly equal the bytes that would be written. In every other case it
SHALL be preserved.

Adoption SHALL otherwise require an explicit user action, and SHALL be refused while
the file has a line that the generated brief lacks. A heading counts as a line, by its
text; only a title that opens the file and just names the project or the file does not. Rules, fences and table borders do not
count, except inside a code block, where every line counts.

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

#### Scenario: a rule written as a heading is a line
- **GIVEN** a brief with `## Never deploy on Fridays` that the generated brief lacks
- **WHEN** the user runs sync with the adopt option
- **THEN** sync refuses and lists that heading
- **AND** a plain sync keeps the file, also when 1.0.1 had already adopted it

#### Scenario: a comment inside a code block is a line
- **GIVEN** a brief with `# never against production` inside a fenced code block
- **WHEN** the user runs sync with the adopt option
- **THEN** sync refuses and lists that comment
