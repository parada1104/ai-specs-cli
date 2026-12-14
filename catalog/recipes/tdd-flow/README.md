# TDD Flow

Version 2.0.0 is a light recipe: one optional skill with red-green guidance. The
test command is no longer recipe config; it is a project declaration in
`[project]`.

## What it provides

- **Skill `tdd-flow`** (bundled, optional) — when a deterministic test exists,
  write it first, make it pass, then refactor. It points at the declared test
  command and adds no rigid workflow rules.
- **Doc** — this README, materialized to `ai-specs/recipes/tdd-flow/README.md`.

Removed in 2.0.0: the `/tdd` command, the brief workflow rules and useful-commands
fragment, the `[recipes.tdd-flow.config]` table, the `validate-config` hook and the
`test-runner` capability.

## Declare the test command

In `ai-specs/ai-specs.toml`:

```toml
[project]
test_command = "./tests/validate.sh"
```

A polyglot root takes an array; each entry runs in order:

```toml
[project]
test_command = ["go test ./...", "npm test"]
```

A monorepo declares subrepos and one command per subrepo (or an array):

```toml
[project]
subrepos = ["web", "api"]
test_command = "./tests/validate.sh"

[project.test_commands]
"web" = "npm test"
"api" = ["go test ./...", "golangci-lint run"]
```

`test_command` runs at the repository root; each `[project.test_commands]` key must
be listed in `subrepos`. `ai-specs sync` renders these commands into the runtime
brief's Useful Commands section, labelled with their subrepo scope.

## Migration from 1.0.0

Old manifests declared the command under the recipe:

```toml
[recipes.tdd-flow]
enabled = true

[recipes.tdd-flow.config]
test_command = "./tests/validate.sh"
```

`ai-specs sync` migrates this automatically:

- `[recipes.tdd-flow.config].test_command` moves to `[project].test_command`, and
  the emptied `[recipes.tdd-flow.config]` table is removed. Comments are kept.
  Sync prints `✓ migrated [recipes.tdd-flow.config].test_command to [project].test_command`.
- If `[project].test_command` already holds the same value, only the recipe key is
  dropped.
- If it holds a different value, sync stops with
  `ERROR: cannot migrate [recipes.tdd-flow.config].test_command: [project].test_command already set to a different value`,
  exits 1 and leaves `ai-specs.toml` untouched. Remove one of the two values by hand.

Keep `[recipes.tdd-flow] enabled = true`; the recipe itself still exists. Manifests
that declare `version = "1.0.0"` keep working. The `/tdd` command is gone; run the
declared test command directly or through `ai-specs verify`.
