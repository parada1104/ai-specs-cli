# Skills by Agent

Which agents receive project skills from `ai-specs sync`. It writes only for the
agents in `[agents].enabled`. Each link below points at the resolved skills
(local, bundled, recipe and dependency skills merged); a subrepo target links its
own `ai-specs/skills` mirror instead.

| Agent | Project skills | Instructions |
|-------|----------------|--------------|
| claude | `.claude/skills` | `CLAUDE.md` link to `AGENTS.md` |
| cursor | `.cursor/skills` | reads `AGENTS.md` |
| opencode | `.opencode/skills` | reads `AGENTS.md` |
| codex | none | reads `AGENTS.md` |
| copilot | none | `.github/copilot-instructions.md` link to `AGENTS.md` |
| gemini | `.gemini/skills` | `GEMINI.md` link to `AGENTS.md` |
| pi | `.pi/skills` | reads `AGENTS.md` |
| omp | `.omp/skills` | `.omp/AGENTS.md` link to `AGENTS.md` |
| antigravity | `.agents/plugins/ai-specs/skills` | reads `AGENTS.md` |

The generated `AGENTS.md` carries no skill index: agents with a skills folder
find skills by their frontmatter `description`.

The CLI ships no skills about itself. `ai-specs setup` installs one global `ai-specs`
skill in the agents you choose ([machine-setup.md](machine-setup.md)), and
`ai-specs guide <topic>` serves the instructions. `AGENTS.md` names both under
`## Useful Commands`.
