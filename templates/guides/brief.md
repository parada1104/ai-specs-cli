# What AGENTS.md says (the brief)

`AGENTS.md` is generated so that it can grow from two places without editing it:

- **`[brief]` in `ai-specs/ai-specs.toml`**: what this project adds.
- **The enabled recipes**: the rules each one contributes.

Whatever you add in either one reaches `AGENTS.md` on the next `ai-specs sync`. Every
agent reads it: `CLAUDE.md` and the like are links to it.

## Keys

```toml
[project]
test_command = "pnpm test"          # shown in Useful Commands

[brief]
intro = """
Context any agent needs before its first change.
"""
purpose = "Store API."
context_sources = ["Architecture decisions: docs/adr/."]
workflow_rules = [
  "Prices are stored in cents, never with decimals.",
  "Do not touch db/prod.",
]
useful_commands = ["Development: `docker compose up -d db && pnpm dev`"]

[brief.mcp_descriptions]
github = "Pull requests of this repository."
```

`runtime_flow` and `conflict_policy` are the other two list sections. Your entries go
after those of the recipes. `<section>_mode = "replace"` drops what the recipes add to
that section: use it only when the user asks, because later recipe rules will not appear.
Any other key is ignored with a warning.

## Write it well

- It is in every session, so each line must be worth it. One idea per line.
- Write facts and rules the code does not show. Skip what a linter already enforces.
- Steps go in a skill. A prohibition that must never fail needs a gate or a permission.
- Do not repeat a rule that a recipe already contributes: read `AGENTS.md` first.

## Change it

Edit `[brief]`, run `ai-specs sync`, and show the diff of `AGENTS.md`.

## An AGENTS.md that already exists

`ai-specs doctor` reports its state as `brief-provenance`:

| State | Meaning | What to do |
| --- | --- | --- |
| `managed_current`, `managed_stale` | AI Specs maintains it | edit `[brief]` and sync |
| `untracked` | written before AI Specs; sync leaves it alone, so nothing new reaches it | move its content, below |
| `user_modified` | somebody edited the generated file; sync leaves it alone since then | move the added lines, below |
| `marker` | the user claimed it with `<!-- ai-specs:runtime-brief -->` | respect it; only suggest |
| `disabled` | `[brief].render = false` | respect it; only suggest |

No sync deletes hand-written text, so while the file is `untracked` or `user_modified`
nothing new reaches it. **Whenever you find it like that, in the first setup or in any
later sync, ask the user**: let AI Specs maintain it, or keep it theirs.

To let AI Specs maintain it without losing anything:

1. `ai-specs brief check` lists the lines that only that file has. Give each one a
   destination: `[brief]`, `test_command`, a local skill, or a recipe that already says it.
   Show the list, with the lines you would leave out and why. A heading counts: if it only
   groups other lines, propose to drop it. The line that names the `harness-*` skills is from
   an older version: drop it too.
2. After the yes, write them there. Delete from `AGENTS.md` only the lines the user agreed
   to drop, reword or move to a skill. Repeat the check until it lists nothing.
3. **You never run `--adopt-brief`. The user runs it**, even if they already said yes to the
   plan or ask you to go on. Write this command in the chat, end your turn and wait:

   ```bash
   ai-specs sync --adopt-brief && ai-specs sync
   ```

   The first part hands the file over, and stops if a line would be lost. The second one
   regenerates it.
4. When they have run it, compare the new `AGENTS.md` with the old one (`git diff`).

To keep it theirs: the user adds `<!-- ai-specs:runtime-brief -->` at the top. Say that new
rules from `ai-specs.toml` and from recipes will not reach the file.
