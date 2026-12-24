# Machine setup: the global `ai-specs` skill

`ai-specs setup` installs one skill, `ai-specs`, in the coding agents you choose, so you
can ask any of them to start or change AI Specs in a project. It is about your machine:
it does not read or change the `[agents].enabled` of any project.

```bash
ai-specs setup                      # choose in a list; run it again to change or remove
ai-specs setup --agents claude,pi   # set the exact choice without a terminal
ai-specs setup --agents none        # remove all
ai-specs setup --list               # every agent, its path and the state of its copy
```

| Agent | Skills folder | Type this in the agent |
| --- | --- | --- |
| claude | `~/.claude/skills` (or `$CLAUDE_CONFIG_DIR/skills`) | `/ai-specs init` |
| codex | `~/.agents/skills` | `$ai-specs init` |
| pi | `~/.pi/agent/skills` | `/skill:ai-specs init` |
| omp | `~/.omp/agent/skills` | `/skill:ai-specs init` |
| opencode | `~/.config/opencode/skills` (or `$XDG_CONFIG_HOME/opencode/skills`) | `@ai-specs init` (choose it from the list; in OpenCode 1.x type `/ai-specs init`) |
| cursor | `~/.cursor/skills` | `/ai-specs init` |
| gemini | `~/.gemini/skills` | `/ai-specs init` |
| copilot | `~/.copilot/skills` | `/ai-specs init` |
| antigravity | `~/.gemini/config/skills` | `/ai-specs init` |

Some agents also read other folders: every agent but claude reads `~/.agents/skills`,
opencode and cursor read `~/.claude/skills`, and the Antigravity CLI reads
`~/.gemini/skills`. So when you choose codex, its folder serves the other chosen
agents, and agents you did not choose may see the skill too. Setup says which.

claude and antigravity always get their own copy: claude does not read
`~/.agents/skills`, and the Antigravity IDE does not document that it does. Which copy
wins when an agent finds two varies by agent, so all copies are kept identical.

## Your files stay yours

Copies are plain files, recorded in `~/.ai-specs/setup.json`.

- A copy you edited is never overwritten or deleted.
- An `ai-specs` skill folder or link that setup did not create is left as it is, and
  setup exits 1. Move it away and run setup again.

`ai-specs upgrade` and a second run of `install.sh` renew the copies you did not edit.
The installer opens the list when it runs in a terminal; `AI_SPECS_NO_SETUP=1` skips it.

## Coming from 1.0.1 or older

The `upgrade` of those versions installs the new binary without running it, so it cannot
ask. The first of `sync`, `init`, `doctor`, `upgrade`, `recipe add|remove|list`,
`configure-recipes` or the `ai-specs` menu that you run in a terminal opens the list,
with nothing checked, and then does what you asked. It asks once: choosing none or
pressing Esc also counts as an answer. Ctrl-C stops the command too, and the question stays open.

It never waits for somebody who is not there. Without a terminal, or inside a coding agent,
`sync`, `init` and `doctor` only print one line with `ai-specs setup`. In a terminal, the
list closes after a minute without a key and the question stays open. Hooks, gates, MCP
servers, `version`, help, `--dry-run` and JSON output never ask. `AI_SPECS_NO_SETUP=1`
turns it off.
