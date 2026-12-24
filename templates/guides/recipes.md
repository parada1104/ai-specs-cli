# Recipes

A recipe adds a way of working: skills, commands, hooks, MCP servers and rules in
`AGENTS.md`. It is declared in `ai-specs/ai-specs.toml`; `ai-specs sync` installs it.

```bash
ai-specs recipe list                                  # available and installed
ai-specs recipe init <id>                             # setup steps; only some recipes have them
ai-specs recipe add <id>
ai-specs recipe configure <id> --inspect --json       # fields, values and signals
ai-specs recipe configure <id> --set key=value        # repeatable; --dry-run to try
ai-specs sync && ai-specs doctor
ai-specs recipe remove <id>
```

`recipe configure --set` writes only `[recipes.<id>.config]`: comments, other keys and the
user's files stay. When you finish, report what changed and what is still missing.

## Steps

1. Take the id from `recipe list`; never invent one.
2. Inspect. Propose the values, what stays as it is and what you assume. Wait for a yes.
3. Add, configure, sync, doctor. Sync removes what a disabled recipe had installed and
   keeps the user's files.

- An invalid value is rejected with the valid ones and nothing is written (exit 3; 4 is
  a CLI version the project does not accept; 1 is a failure while applying).
- Never write a secret in the manifest or in a command. Name the variable; the user puts
  the value in `ai-specs.env` or runs `ai-specs credentials set <NAME>`.
- `ai-specs deps` lists the host tools the recipes need; `ai-specs deps install` installs
  them after the user agrees.
- `ai-specs configure-recipes` is the interactive version, for a person in a terminal.
- If two recipes offer the same capability, sync asks for a `[[bindings]]` entry.
