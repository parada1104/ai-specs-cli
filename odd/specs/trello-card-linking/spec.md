# trello-card-linking Specification

## Purpose

Enable agents to link OpenSpec changes to Trello cards, either by posting comments on existing cards or creating new cards from bundled templates.

## Requirements

### Requirement: Trigger on change creation
The `trello-card-linking` capability SHALL be invoked on a new structured change or feature request when the `trello-mcp-workflow` recipe is enabled.

#### Scenario: Capability invoked on new change
- **WHEN** a new structured change or feature request starts and the `trello-mcp-workflow` recipe is enabled
- **THEN** the `trello-card-linking` capability SHALL be invoked

### Requirement: Link change to existing Trello card
The capability SHALL detect whether a Trello card is already linked by reading the recorded link, which is the ledger row (`ai-specs changes tracker --root "$PWD" --json`), not a document, and MAY search recent comments on candidate cards for references to the change folder path. When a card is linked it SHALL post a structured comment on that card, after the board guard and card idBoard validation.

#### Scenario: Comment posted on existing card
- **WHEN** a linked Trello card is detected from the ledger row
- **THEN** the capability SHALL post a comment on the card with the change name and change folder path

#### Scenario: Comment content structure
- **WHEN** the capability posts a linking comment
- **THEN** the comment SHALL contain the change name, the change folder path relative to the project root, and a list of expected artifacts

### Requirement: Create card from template when absent
When no Trello card is linked, the capability SHALL offer to create a card from a bundled template and SHALL record the resulting link in the ledger.

#### Scenario: Offer card creation when no card exists
- **WHEN** no linked Trello card is detected for the current change
- **THEN** the capability SHALL offer the agent a choice to create a card using one of the bundled templates

#### Scenario: Card creation from bundled template
- **WHEN** the agent accepts the card creation offer
- **THEN** the capability SHALL create a Trello card using the selected template (feature, bug, spike, epic, decision, or handoff)
- **AND** the card SHALL be placed in the configured `default_list`
- **AND** the capability SHALL post an initial linking comment on the new card
- **AND** the capability SHALL record the link with `ai-specs changes tracker --root "$PWD" --link <card-id> --url <url>`

#### Scenario: Skip card creation
- **WHEN** the agent declines the offer to create a card
- **THEN** the capability SHALL record the decline with `ai-specs changes tracker --root "$PWD" --skip` and SHALL NOT claim Trello is unavailable
- **AND** the change MAY then exist without a Trello card
