# mcp-env-rendering Specification

## Purpose

Define how the MCP renderer in `internal/sync/mcprender.go` recognises and normalises environment-variable references in the `[mcp.<name>]` entries of `ai-specs/ai-specs.toml` when fanning out to per-agent config files.

## Requirements

### Requirement: MCP env values MUST accept both `$VAR` and `${VAR}` reference forms

In an `[mcp.<name>]` entry, `$NAME` and `${NAME}` MUST both be recognised as references. In `env`, a bare `$NAME` is a reference only when it is the whole value (`[A-Z_][A-Z0-9_]*`, balanced braces, no trailing whitespace or newline); any other value passes through unchanged. An entry with references is started by ai-specs (see "Entries that need variables are launched by ai-specs"). In an entry left to the agent, both forms MUST render identically: `{env:NAME}` under `environment` for `opencode`, `${NAME}` under `env` for agents without a translator.

#### Scenario: Plain `$VAR` and braced `${VAR}` produce identical canonical output

- **GIVEN** two `ai-specs.toml` files that differ only in the reference form
- **WHEN** the user runs `ai-specs sync` against both
- **THEN** the rendered config files for each enabled agent MUST be byte-identical

#### Scenario: Literal values and malformed identifiers pass through unchanged

- **GIVEN** `[mcp.demo]` whose `env` is `{ MODE = 'fixture', NOTE = '$lowercase', ADJ = '$VAR-suffix', A = '${DEMO_KEY' }`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the entry needs no variable and every rendered config MUST keep the values unchanged

### Requirement: OpenCode command args MUST use `{env:VAR}` (not shell `$VAR`)

For an entry left to the agent `opencode`, references anywhere in a command or argument string MUST be rewritten to `{env:NAME}`, the `${NAME}` form before the bare one, with `NAME` matching `[A-Za-z_][A-Za-z0-9_]*`. Non-string elements pass through unchanged.

#### Scenario: A secret in the arguments renders as `{env:VAR}`

- **GIVEN** `[mcp.demo]` whose `args` include `'${DEMO_TOKEN}'` and `enabled = ['opencode']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the rendered command array MUST contain `"{env:DEMO_TOKEN}"` and sync warns that the entry is left to the agent

### Requirement: OpenCode remote headers MUST use `{env:VAR}`

For a remote entry left to the agent `opencode`, `${env:NAME}`, `${NAME}` and `$NAME` in string values of `headers` MUST be rewritten to `{env:NAME}`. Non-string values and the `url` are copied unchanged.

#### Scenario: Header references of an SSE entry render as OpenCode native syntax

- **GIVEN** `[mcp.demo]` with `type = 'sse'` whose `headers` are `{ Authorization = 'Bearer ${DEMO_TOKEN}' }` and `enabled = ['opencode']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the rendered entry MUST contain `"Authorization": "Bearer {env:DEMO_TOKEN}"`

### Requirement: Entries that need variables are launched by ai-specs

Nothing ai-specs configures may depend on direnv or on the environment of the agent. An MCP entry that references variables, or configures an OAuth client, MUST be rendered for every agent as a stdio server that runs `<absolute path of ai-specs> mcp run <name> --root <absolute project root>`. Keys the agent itself reads, such as `timeout`, are kept. An entry without variables or OAuth client MUST render as before. The generated file MUST NOT contain a value of a variable.

At start, each variable MUST resolve as process environment > project `ai-specs.env` (worktree, then primary checkout) > `ai-specs credentials`. For agents that do not pass their environment to stdio servers (`codex`, `cursor`, `gemini`), the entry MUST name the variables, and an unexpanded reference received as a value counts as no value. `${VAR:-default}` resolves to the default when the variable has no value.

The path of ai-specs is the one on the `PATH` of the sync, else `<AI_SPECS_HOME>/bin/ai-specs`. When neither exists, sync MUST say that agents may not find it.

The text a shell runs (`sh -c <text>`) MUST be passed as written, with the entry's variables in the environment.

Two kinds of entry MUST stay with the agent, with one notice that says why: one with a variable whose name marks a secret in its command line, because ai-specs never puts a recognised secret in process arguments, and one with the retired `sse` transport. A server whose command line would receive a value that carries a credential (a URL with a password, a `password=` setting, a well-known token prefix) MUST NOT start; the error names the variable, never the value.

#### Scenario: Agent opened without the project's variables

- **GIVEN** `[mcp.demo]` with `command` and `env = { DEMO_TOKEN = '$DEMO_TOKEN' }`, and the value only in `ai-specs.env`
- **WHEN** an agent without that variable in its environment starts the server
- **THEN** the server receives `DEMO_TOKEN` with the value
- **AND** no generated file, process argument or log contains it

#### Scenario: Sync without ai-specs on the PATH

- **GIVEN** a worktree created by a graphical Git client whose `PATH` lacks ai-specs
- **WHEN** the post-checkout hook syncs it
- **THEN** the entries name `<AI_SPECS_HOME>/bin/ai-specs`

#### Scenario: Credential in a database URL

- **GIVEN** `args = ['${DATABASE_URL}']` and a value with a password
- **WHEN** the agent starts the server
- **THEN** it exits non-zero, stderr names `DATABASE_URL` and the value is printed nowhere

#### Scenario: Process environment wins

- **GIVEN** `DEMO_TOKEN` set in the agent's environment and another value in `ai-specs.env`
- **WHEN** the server starts
- **THEN** it receives the value of the agent's environment

#### Scenario: Missing variable

- **GIVEN** an HTTP entry whose variable has no value anywhere
- **WHEN** the agent starts it
- **THEN** it exits non-zero and stderr names the variable, `ai-specs.env` and `ai-specs credentials set`

### Requirement: HTTP entries are bridged from stdio

For an HTTP entry, `ai-specs mcp run` MUST bridge stdio to the server's Streamable HTTP endpoint and add the headers or the OAuth token itself. It MUST NOT follow redirects, and an error MUST NOT contain a header, token, code or resolved URL. Each client message is forwarded once. When the server rejects the token or the session, the bridge renews it once and repeats the message, except a `tools/call`, which is answered with an error that says it did not run and can be called again.

#### Scenario: Session expires during use

- **GIVEN** the server answers 404 to a known session
- **WHEN** the client sends `tools/list` and later `tools/call` on another expired session
- **THEN** `tools/list` succeeds after one new handshake
- **AND** `tools/call` reaches the server once and the client is told to call it again

### Requirement: OAuth login is explicit and stored encrypted

`ai-specs mcp login <name>` SHALL log in with authorization code and PKCE, using the entry's OAuth client or dynamic registration, on a loopback redirect. `ai-specs mcp logout <name>` removes the login. Tokens MUST be stored encrypted under the CLI home with owner-only permissions. Concurrent bridges MUST make one renewal, so a rotating refresh token survives. Endpoints of an HTTPS server MUST be HTTPS.

#### Scenario: First use without a login

- **GIVEN** an OAuth entry with no stored login
- **WHEN** an agent starts it
- **THEN** the error names `ai-specs mcp login <name>`

### Requirement: Local servers get the user's PATH

When `ai-specs mcp run` starts a command and its own `PATH` has only system directories, or lacks the command, it MUST take the `PATH` of the user's login shell before it resolves the entry's variables. A `$PATH` or `${PATH}` in the entry's `env` or `sh -c` text, and a `${PATH}` in its other arguments, MUST therefore include the user's directories. A `$PATH` inside a longer argument stays as written, because it may belong to a shell the command starts, for example in a container. A `PATH` with a directory of the user's that finds the command is left alone.

`${PWD}` MUST resolve to the working directory of `ai-specs mcp run` when the agent does not export `PWD`.

#### Scenario: Script that extends PATH

- **GIVEN** `command = 'sh'` and `args = ['-c', 'PATH="$PATH:/opt/x" exec node server.js']`, with `node` only on the login shell's `PATH`
- **WHEN** an agent opened from the Dock starts it
- **THEN** the script finds `node`

#### Scenario: env that extends PATH

- **GIVEN** `env = { PATH = '/opt/x:$PATH' }` and a command that is only on the login shell's `PATH`
- **WHEN** an agent opened from the Dock starts it
- **THEN** the server gets `/opt/x` followed by the login shell's `PATH`

### Requirement: Names that mark a secret in a command line

A variable in a command line counts as secret by name when the name contains `TOKEN`, `SECRET`, `PASSWORD`, `API_KEY` or `APIKEY`, has a word such as `PAT`, `PASS`, `PWD`, `CREDENTIALS` or `JWT`, or ends in `_KEY`. The shell's `PWD`, and keys that identify something (`PROJECT_KEY`, `TEAM_KEY`, `BOARD_KEY`, `SPACE_KEY`, `ISSUE_KEY`, `PUBLIC_KEY`), MUST NOT count.

#### Scenario: Jira project key

- **GIVEN** `args = ['--project=${JIRA_PROJECT_KEY}', '${PWD}']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the entry is started by ai-specs and no notice is printed

### Requirement: Optional variables do not stop a server

`ai-specs mcp run` and `ai-specs mcp login` SHALL decide which variables are required with the same rule as `ai-specs sync` and `ai-specs doctor`: a variable the preset lists in `env_optional` is used when it has a value and MUST NOT be reported as missing when it has none.

#### Scenario: Optional variable without a value

- **GIVEN** a preset with `env_optional = ["DEMO_REGION"]` and no value for `DEMO_REGION` or for `DEMO_TOKEN`, which is not listed
- **WHEN** the server starts
- **THEN** only `DEMO_TOKEN` is reported as missing

### Requirement: A rejected OAuth client says what to check

When the authorization server answers `invalid_client` to a login that uses the client configured in the entry, the error SHALL name the client ID and the variable of the client secret, and say whether a secret was sent: without one, that a confidential application needs it; with one, that an application that is not confidential needs none. It MUST NOT print a value.

#### Scenario: Confidential application without its secret

- **GIVEN** a confidential OAuth application and no value for its client secret
- **WHEN** the user runs `ai-specs mcp login <name>` and grants access
- **THEN** it exits non-zero and the error names the variable to set
