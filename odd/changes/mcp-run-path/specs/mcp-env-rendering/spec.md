## ADDED Requirements

### Requirement: Local servers get the user's PATH

When `ai-specs mcp run` starts a command and its own `PATH` has only system directories, or lacks the command, it MUST take the `PATH` of the user's login shell before it resolves the entry's variables. A `$PATH` in the entry's `env`, arguments or `sh -c` text MUST therefore include the user's directories. A `PATH` with a directory of the user's that finds the command is left alone.

#### Scenario: Script that extends PATH

- **GIVEN** `command = 'sh'` and `args = ['-c', 'PATH="$PATH:/opt/x" exec node server.js']`, with `node` only on the login shell's `PATH`
- **WHEN** an agent opened from the Dock starts it
- **THEN** the script finds `node`

### Requirement: Names that mark a secret in a command line

A variable in a command line counts as secret by name when the name contains `TOKEN`, `SECRET`, `PASSWORD`, `API_KEY` or `APIKEY`, has a word such as `PAT`, `PASS`, `PWD`, `CREDENTIALS` or `JWT`, or ends in `_KEY`. The shell's `PWD`, and keys that identify something (`PROJECT_KEY`, `TEAM_KEY`, `BOARD_KEY`, `SPACE_KEY`, `ISSUE_KEY`, `PUBLIC_KEY`), MUST NOT count.

#### Scenario: Jira project key

- **GIVEN** `args = ['--project=${JIRA_PROJECT_KEY}', '${PWD}']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the entry is started by ai-specs and no notice is printed
