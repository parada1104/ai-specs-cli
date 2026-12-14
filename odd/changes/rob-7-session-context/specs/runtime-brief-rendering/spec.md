# Delta for runtime-brief-rendering

## REMOVED Requirements

### Requirement: Default template pre-enables session-context recipe

**Reason**: `session-context` is retired into the core bundled skills (S1). Nothing is enabled
by default: `session-bootstrap` and `context-precedence` reach every project on `ai-specs sync`
without a recipe.

**Migration**: none for new projects. A project whose manifest still lists
`[recipes.session-context]` loses that segment on its next `ai-specs sync` (S4), which prints the
retirement notice.

## ADDED Requirements

### Requirement: Default template pre-enables no recipe

The `ai-specs.toml` template (`templates/ai-specs.toml.tmpl`) MUST NOT enable any recipe by
default. The core bundled skills reach a fresh project on `ai-specs sync` without one.

#### Scenario: Fresh template has no recipes table

- GIVEN a freshly written `ai-specs.toml` produced from the default template
- WHEN it is parsed
- THEN it MUST NOT contain a `[recipes]` table or any `[recipes.<id>]` entry

#### Scenario: Template default does not include project-specific values

- GIVEN the default template is applied with only a placeholder `PROJECT_NAME`
- WHEN recipe materialization resolves the config
- THEN the resolved output MUST NOT contain board IDs, vault scopes, tracker URLs,
  or any other project-specific token beyond `PROJECT_NAME`

## MODIFIED Requirements

### Requirement: init renders a non-empty AGENTS.md immediately

After writing `ai-specs.toml`, `ai-specs init` MUST run recipe materialization (resolved
config only) followed by the brief renderer with `--preserve-if-runtime-brief` to produce a
semantically complete `AGENTS.md` **when `[brief].render` is not `false`**.

When `[brief].render = false`, `ai-specs init` MUST NOT invoke the brief renderer.
If `AGENTS.md` does not exist, init MUST write the one-line placeholder
`# AGENTS.md - Runtime context\n` (the heading line and a single newline) and print a stderr
message indicating render was disabled. If `AGENTS.md` already exists, init MUST leave it unchanged.

The bare one-line placeholder MUST NOT be the final init output when render is
enabled and the render succeeds.

The rendered brief (when render is enabled) MUST include the behavioral sections that the enabled
recipes and the manifest `[brief]` contribute. No recipe is enabled by default, so a fresh project
renders its project-identity sections and no `## Conflict Policy` section unless a recipe or the
manifest `[brief]` supplies one. The precedence order is never written into `AGENTS.md`
(see `context-precedence`).

#### Scenario: Fresh init produces a non-empty brief

- GIVEN a new project directory with no existing `ai-specs.toml` or `AGENTS.md`
- AND the manifest does NOT set `[brief].render = false`
- WHEN `ai-specs init` completes successfully
- THEN `AGENTS.md` MUST NOT be the one-line placeholder
- AND MUST contain the project-identity sections declared by the manifest `[brief]`
- AND MUST NOT contain a precedence order

#### Scenario: Init with render disabled creates placeholder only

- **GIVEN** a new project directory with no existing `AGENTS.md`
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs init` completes
- **THEN** the brief renderer MUST NOT be invoked
- **AND** `AGENTS.md` MUST exist with content exactly `# AGENTS.md - Runtime context\n`
- **AND** stderr MUST contain a message indicating brief rendering was disabled
- **AND** `ai-specs init` MUST exit with code 0

#### Scenario: Init with render disabled preserves existing AGENTS.md

- **GIVEN** an existing `AGENTS.md` with custom manual content
- **AND** the manifest declares `[brief] render = false`
- **WHEN** `ai-specs init` runs (including with `--force` for other artifacts)
- **THEN** `AGENTS.md` MUST be byte-identical to its pre-init content
- **AND** the brief renderer MUST NOT be invoked

#### Scenario: Init render failure falls back to placeholder

- GIVEN a new project directory
- AND `[brief].render` is not `false`
- AND the baseline render fails (e.g. recipe materialization exits non-zero)
- WHEN `ai-specs init` runs
- THEN `AGENTS.md` MUST still be created (with at minimum a one-line placeholder)
- AND `ai-specs init` MUST exit with code 0 (render failure is non-fatal)
- AND an error message MUST be printed to stderr indicating the render was skipped

#### Scenario: Baseline brief contains no project-specific tokens

- GIVEN a freshly initialized project with only the default template
- AND `[brief].render` is not `false`
- WHEN `ai-specs init` completes and `AGENTS.md` is inspected
- THEN `AGENTS.md` MUST NOT contain board IDs, vault paths, tracker identifiers,
  or any value that requires a project-specific binding to resolve
- AND all `{config.KEY}` placeholders for unbound keys MUST be absent or verbatim

### Requirement: Fragment deduplication on additional recipe enable

The renderer MUST NOT produce duplicate bullets when additional recipes contribute
fragments to the same sections. Key-based and exact-string deduplication (from the existing
`Fragment deduplication` requirement) applies across all enabled recipes.

#### Scenario: No duplication when second recipe provides same key

- GIVEN a recipe is enabled that contributes `conflict-policy-source-authority` to `## Conflict Policy`
- AND the user enables a second recipe contributing a fragment with the same
  `key = "conflict-policy-source-authority"`
- WHEN the brief renderer renders the manifest
- THEN the `## Conflict Policy` section MUST contain that bullet exactly ONCE
- AND the second recipe's version MUST be silently discarded (first-wins)
