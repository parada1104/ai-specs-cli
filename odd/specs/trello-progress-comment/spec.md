# trello-progress-comment Specification

## Purpose

Post structured progress comments on Trello cards after successful apply and verification of OpenSpec changes, summarizing files changed, test results, and verification verdict.

## Requirements

### Requirement: Trigger after apply and verify
The tracker-flow progress-comment step (provider `trello`) SHALL be invoked after significant implementation milestones or at project-defined review points, when the `tracker-flow` recipe with `provider = "trello"` is enabled and the work has a linked card.

#### Scenario: Capability invoked at a milestone
- **WHEN** a significant implementation milestone or a project-defined review point is reached for work with a linked Trello card
- **THEN** the tracker-flow progress-comment step (provider `trello`) SHALL be invoked for that card

#### Scenario: Progress data unavailable
- **WHEN** some progress data files are unavailable
- **THEN** the tracker-flow progress-comment step SHALL post the comment with the available data and mark the missing sections as `unavailable`

### Requirement: Summarize files changed
The tracker-flow progress-comment step SHALL collect the available progress data (changed files, test results, and review notes) from the project workspace and SHALL summarize the files changed in the comment.

#### Scenario: Files changed collected
- **WHEN** the tracker-flow progress-comment step runs
- **THEN** it SHALL collect the list of changed files from the project workspace

#### Scenario: File summary structured
- **WHEN** the tracker-flow progress-comment step posts a progress comment
- **THEN** the comment SHALL include a `**Files Changed**` line with the file count and the lists added, modified, and removed

### Requirement: Include test results
The tracker-flow progress-comment step SHALL collect the available test results and review notes with the other progress data and include what is available; a section whose data is unavailable SHALL be marked `unavailable`.

#### Scenario: Test results retrieved
- **WHEN** the tracker-flow progress-comment step runs and test results are available in the workspace
- **THEN** it SHALL include them in the comment

### Requirement: Include verification verdict
The comment SHALL carry a `**Status**` line describing the current state of the work. No separate PASS/FAIL verdict field and no OpenSpec verify report are required by the comment contract.

#### Scenario: Status included in comment
- **WHEN** the tracker-flow progress-comment step posts a progress comment
- **THEN** the comment SHALL include the `**Status**` line

### Requirement: Link to archived change
The comment contract SHALL have no archive link: the structured comment is a `## Progress: {phase}` heading followed by the `**Status**` and `**Files Changed**` lines, and the tracker-flow progress-comment step SHALL post it as a single comment on the linked card via `trelloWriteCard(action="add_comment")` after card board ARI validation (`trelloReadCard(action="get")`).

#### Scenario: Structured progress comment posted
- **WHEN** the progress data is collected
- **THEN** the tracker-flow progress-comment step SHALL post a single comment headed `## Progress: {phase}` containing `**Status**` and `**Files Changed**` on the linked Trello card

### Requirement: Per-phase brief rules for progress comments

The recipe `[provides.brief].workflow_rules` and skill guidance SHALL require invoking
The tracker-flow progress-comment step on milestones that update stakeholders — at minimum when
posting material progress that the phase map treats as a comment checkpoint — when the
`tracker-flow` recipe with `provider = "trello"` is enabled and the active change has a recorded card link.

Agents MUST resolve the target card from the ledger row (`ai-specs changes tracker
--root "$PWD" --json`), which `ai-specs changes tracker --link` records, and not from
a `## Tracker` text section.

#### Scenario: Brief requires a progress comment at a milestone

- **GIVEN** the catalog `tracker-flow` recipe with `provider = "trello"`
- **AND** the active change has a card link recorded in the ledger
- **WHEN** the change reaches a milestone
- **THEN** brief/skill rules MUST require a structured progress comment on the linked card
- **AND** the card identity MUST be read from the ledger row

#### Scenario: No progress-comment obligation after a recorded decline

- **GIVEN** the active change has a recorded decline (`ai-specs changes tracker --skip`) and no card link
- **WHEN** the change reaches a milestone
- **THEN** brief/skill rules MUST NOT require a Trello progress comment for that change

### Requirement: Degrade on availability failure only

The tracker-flow progress-comment step SHALL continue to degrade gracefully when Trello MCP /
network / API is unavailable: emit a warning, skip the comment, and do not block
local work. A missing recorded link on a non-exempt active change is a missing-link
condition for doctor/gate surfaces, not an availability failure for this capability.

#### Scenario: MCP unavailable warns and continues

- **GIVEN** a milestone is reached for a change with a recorded card link
- **AND** `trelloWriteCard(action="add_comment")` fails due to unavailability
- **WHEN** the tracker-flow progress-comment step runs
- **THEN** it MUST emit a warning and MUST NOT block local work

#### Scenario: Missing link is not reported as unavailable

- **GIVEN** an active non-exempt change has no recorded card link
- **WHEN** an agent considers whether to post a progress comment
- **THEN** the agent MUST treat the gap as a missing link
- **AND** MUST NOT claim Trello is unavailable as the reason the card was never linked
