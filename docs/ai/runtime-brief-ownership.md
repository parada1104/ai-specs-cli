# The runtime brief: `AGENTS.md`

`AGENTS.md` is the file every agent reads. ai-specs generates it so that it can grow from
two places, without anyone editing it:

- `[brief]` in `ai-specs/ai-specs.toml`: what this project adds;
- the enabled recipes: the rules each one contributes (`[provides.brief]`).

Whatever is added in either one reaches `AGENTS.md` on the next `ai-specs sync`. The keys
are in [ai-specs-toml.md](../ai-specs-toml.md#brief).

**No sync deletes hand-written instructions.** A file that ai-specs did not write, or that
somebody edited afterwards, is left as it is.

## Who maintains the file

`ai-specs brief check` says it, and lists every line that only `AGENTS.md` has. It writes
nothing. `ai-specs doctor` reports the same state as `brief-provenance`.

| State | When | What sync does |
| --- | --- | --- |
| `missing` | there is no `AGENTS.md` | creates it |
| `managed_current` | generated, up to date | nothing |
| `managed_stale` | generated, and the manifest or a recipe changed | regenerates it |
| `untracked` | it was there before ai-specs | leaves it and says how to decide |
| `user_modified` | generated, and edited by hand afterwards | leaves it and says how to decide |
| `marker` | it has `<!-- ai-specs:runtime-brief -->` | leaves it: it is yours |

The state comes from the hash that `ai-specs/.ai-specs.lock` records for each file it
writes. It is never guessed from the headings or the look of the file. If the state cannot
be worked out, for example because the lock is damaged, sync does not write.

## A hand-written `AGENTS.md`

While sync leaves the file alone, what you add in `ai-specs.toml` or in a recipe does not
reach it. So every sync says so, and the choice is the user's. An agent asks and gives the
command to the user; it never runs the adoption itself.

**To let ai-specs maintain it**

1. Run `ai-specs brief check` to see the lines that only this file has.
2. Move each one to its place: `[brief]`, `[project].test_command` or a
   local skill (`ai-specs/skills/<name>/`). Delete from `AGENTS.md` the ones you do not want.
3. Run `ai-specs sync --adopt-brief`. If a line is still only in `AGENTS.md`, it stops
   before writing anything and shows it.
4. Run `ai-specs sync`. From here on the file grows from the manifest and the recipes.

The comparison ignores spacing, list markers, heading levels and a title that only names the
project or the file. Any other heading counts, because it can be a rule. A line you reworded counts as
missing until you delete the old one: better to ask twice than to lose it.

**To keep it yours**, add this at the top; sync never writes the file again:

```html
<!-- ai-specs:runtime-brief -->
```

`[brief].render = false` does the same from the manifest, for the root and every subrepo.

## An `AGENTS.md` adopted with 1.0.1 or older

Those versions accepted any file, and the next sync replaced it. If the file was adopted
and not replaced yet, sync now recognizes that ai-specs did not write it and keeps it. The
exception is a generated file that was edited by hand and then adopted: it looks generated,
so check it with `git diff` after the first init or sync.

## `CLAUDE.md`

It is a relative link to `AGENTS.md`. Sync does not replace a regular `CLAUDE.md`: it stops
and names it. Do not remove it until each of its lines is in `AGENTS.md`: if that file is
hand-written, add them there, because `[brief]` does not reach it yet; if ai-specs
maintains it, add them to `[brief]` and sync, which regenerates `AGENTS.md` before it
stops at `CLAUDE.md`. Then remove the file and sync again. If `AGENTS.md` is the link and
`CLAUDE.md` the file, turn it around first: `rm AGENTS.md && mv CLAUDE.md AGENTS.md`.

## In the code

`internal/sync/agentsrender.go` classifies the file and decides; `briefadopt.go` compares
the lines. `init`, `sync`, `sync-agent`, `doctor` and `brief check` share that decision.
