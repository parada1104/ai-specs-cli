# archived: env-sin-direnv

- date: 2026-12-23

## domains

### harness-env-scaffold

- promotion: uncommitted
- modified: ai-specs neither needs nor writes .envrc, sync regenerates example + warns on missing values, Legacy harness env migration
- removed: Merge-safe project-root .envrc managed block, direnv allow on project root

### jinna-mcp-recipe

- promotion: uncommitted
- modified: Declare the native OpenProject MCP server, Render pre-registered OAuth per runtime

### mcp-env-rendering

- promotion: uncommitted
- modified: Entries that need variables are launched by ai-specs, HTTP entries are bridged from stdio, OAuth login is explicit and stored encrypted, MCP env values MUST accept both `$VAR` and `${VAR}` reference forms, OpenCode command args MUST use `{env:VAR}` (not shell `$VAR`), OpenCode remote headers MUST use `{env:VAR}`

### mcp-gateway

- promotion: uncommitted
- modified: Registration closes with the first administrator

### project-doctor

- promotion: uncommitted
- modified: Leftover .envrc block is informational, Doctor reports the login of OAuth MCP servers, Harness env key diagnostics
- removed: direnv substrate diagnostics, Managed root .envrc diagnostics

### recipe-cli-deps

- promotion: uncommitted
- removed: direnv install offer on env scaffold path

### sync-output-verbosity

- promotion: uncommitted
- modified: a temporary-file failure names itself

### vault-canonical-store

- promotion: uncommitted
- modified: Docs describe iCloud / spaced path setup
