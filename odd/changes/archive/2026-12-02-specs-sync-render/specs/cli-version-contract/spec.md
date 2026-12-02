## MODIFIED Requirements

### Requirement: Installed CLI version resolution

The system SHALL resolve the installed CLI version by reading the `VERSION` file
from `AI_SPECS_HOME`.
If the file is missing or empty, the installed version MUST be reported as `unknown`.

#### Scenario: Version read from AI_SPECS_HOME

- **GIVEN** `AI_SPECS_HOME/VERSION` contains `0.12.2\n`
- **WHEN** the CLI resolves its installed version
- **THEN** the installed version MUST be `0.12.2`

#### Scenario: Missing VERSION file

- **GIVEN** `AI_SPECS_HOME/VERSION` does not exist
- **WHEN** the CLI resolves its installed version
- **THEN** the installed version MUST be `unknown`

### Requirement: Lock file meta section

`ai-specs sync` SHALL write a `[meta]` table in `ai-specs/.ai-specs.lock` at the end of a
successful run, with:

| Key | Type | Description |
|-----|------|-------------|
| `cli_version` | string | Installed CLI version at write time |
| `synced_at` | string | ISO-8601 UTC timestamp (`YYYY-MM-DDTHH:MM:SSZ`) |

When the existing `[meta].cli_version` equals the installed version and `[meta].synced_at` is
non-empty, `synced_at` MUST be preserved; otherwise it MUST be set to the current time.
Existing hash tables in the lock file MUST remain unchanged in behavior. The `[meta]`
table MUST NOT affect refresh-bundled hash decisions.

#### Scenario: Meta written after sync

- **GIVEN** a project with a valid manifest
- **AND** installed CLI version `0.12.2`
- **WHEN** `ai-specs sync` completes successfully
- **THEN** `ai-specs/.ai-specs.lock` MUST contain `[meta].cli_version = "0.12.2"`
- **AND** `[meta].synced_at` MUST be a valid ISO-8601 UTC timestamp

#### Scenario: synced_at preserved when the version is unchanged

- **GIVEN** a lock whose `[meta].cli_version` is `0.12.2` with a `synced_at` value
- **AND** installed CLI version `0.12.2`
- **WHEN** `ai-specs sync` completes successfully
- **THEN** `[meta].synced_at` MUST keep its previous value

#### Scenario: Legacy lock without meta remains valid

- **GIVEN** a lock file with skill/command hashes but no `[meta]` table
- **WHEN** refresh-bundled loads the lock
- **THEN** the command MUST succeed
- **AND** MUST treat last-synced CLI version as absent
