# Delta for mcp-env-rendering

## MODIFIED Requirements

### Requirement: MCP env values MUST accept both `$VAR` and `${VAR}` reference forms

The MCP renderer (the Go `internal/sync/mcprender.go`) SHALL recognise both `$VARIABLE_NAME` and `${VARIABLE_NAME}` as references to environment variables when rendering the `env` / `environment` field of an MCP server entry. The canonical form documented in `ai-specs.toml` SHALL remain `$VARIABLE_NAME`; the braced form is accepted as a defensive fallback for projects that already use it.

An env value is a reference only when the whole value is a well-formed reference: `VARIABLE_NAME` matches `[A-Z_][A-Z0-9_]*` (uppercase letters, digits, and underscores, not starting with a digit), and the reference carries no trailing whitespace or newline. Braces MUST balance: `${NAME` and `$NAME}` are malformed and MUST NOT be treated as references. A value that is not a well-formed whole-value reference (a literal string, a mixed-case identifier, a reference with surrounding text, an unbalanced brace form, or a trailing newline) MUST pass through unchanged.

Both forms MUST produce identical canonical output per target agent:

- For agent `opencode`, the rendered value MUST be `{env:VARIABLE_NAME}` placed under the `environment` field of the server entry.
- For generic agents (Claude, Cursor, and any other agent without a registered translator), the rendered value MUST be `${VARIABLE_NAME}` placed under the `env` field of the server entry.

#### Scenario: Braced env reference renders as OpenCode native syntax

- **GIVEN** an `ai-specs.toml` with `[mcp.demo]` whose `environment` is `{ API_KEY = '${DEMO_API_KEY}' }` and `enabled = ['opencode']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the rendered `opencode.json` MUST contain `"environment": { "API_KEY": "{env:DEMO_API_KEY}" }` for the `demo` server entry

#### Scenario: Braced env reference renders as Cursor canonical syntax

- **GIVEN** an `ai-specs.toml` with `[mcp.demo]` whose `env` is `{ API_KEY = '${DEMO_API_KEY}' }` and `enabled = ['cursor']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the rendered `.cursor/mcp.json` MUST contain `"env": { "API_KEY": "${DEMO_API_KEY}" }` for the `demo` server entry

#### Scenario: Braced env reference renders as Claude canonical syntax

- **GIVEN** an `ai-specs.toml` with `[mcp.demo]` whose `env` is `{ API_KEY = '${DEMO_API_KEY}' }` and `enabled = ['claude']`
- **WHEN** the user runs `ai-specs sync`
- **THEN** the rendered `.mcp.json` MUST contain `"env": { "API_KEY": "${DEMO_API_KEY}" }` for the `demo` server entry

#### Scenario: Plain `$VAR` and braced `${VAR}` produce identical canonical output

- **GIVEN** two equivalent `ai-specs.toml` files that differ only in env reference form (one uses `'$DEMO_API_KEY'`, the other uses `'${DEMO_API_KEY}'`)
- **WHEN** the user runs `ai-specs sync` against both
- **THEN** the rendered config files for each enabled agent MUST be byte-identical

#### Scenario: Unbalanced braces and trailing newlines stay literal

- **GIVEN** an `ai-specs.toml` with `[mcp.demo]` whose `env` contains `{ A = '${DEMO_KEY', B = '$DEMO_KEY}', C = "$DEMO_KEY\n" }`
- **WHEN** the user runs `ai-specs sync`
- **THEN** every rendered config MUST keep those values byte-identical, with no `{env:...}` or `${...}` substitution applied

#### Scenario: Literal values and malformed identifiers pass through unchanged

- **GIVEN** an `ai-specs.toml` with `[mcp.demo]` whose `env` contains `{ MODE = 'fixture', NOTE = '$lowercase', ADJ = '$VAR-suffix' }`
- **WHEN** the user runs `ai-specs sync`
- **THEN** every rendered config MUST keep the values exactly as `"fixture"`, `"$lowercase"`, and `"$VAR-suffix"` (no substitution applied)
