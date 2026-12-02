## MODIFIED Requirements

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
