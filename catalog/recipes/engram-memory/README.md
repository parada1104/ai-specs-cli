# Engram Memory recipe

Gives your coding agents a memory that lasts between sessions, with
[Engram](https://github.com/Gentleman-Programming/engram). Provides the **`memory`**
capability.

ai-specs only installs and checks Engram's own integration. It adds no instructions, no
skill, no hooks and no MCP server of its own: what the agent is told, and when, is
Engram's.

## Set up

```bash
ai-specs recipe add engram-memory   # in the project
ai-specs setup                      # once per person and machine
```

`ai-specs setup` asks which agents get Engram memory. Choosing one means that:

- the integration is installed for your user, so it works in **every repository**, with or
  without this recipe;
- your prompts and what the agent learns are saved in `~/.engram`, on this machine.
  ai-specs does not share it through git;
- Claude Code saves memories **without asking each time**. It still asks before it deletes
  memories or merges projects, and searching follows your usual permissions;
- Engram is installed if it is missing, and jq if the agent's hooks need it: with Homebrew,
  or on Linux from the pinned official release, SHA-256 checked, into `~/.local/bin`.

Without a terminal: `ai-specs setup --memory claude,pi`. `ai-specs sync` never installs
anything here; it prints one line when an agent of the project still lacks it.

## Which agents

| Agent | What setup runs |
| --- | --- |
| claude | `engram setup claude-code --allow-memory-writes` |
| pi | `engram setup pi` |
| codex | `engram setup codex`, and then **you approve its hooks**: open Codex and type `/hooks` |
| opencode | `engram setup opencode`; Engram also adds `opencode-subagent-statusline`, a status line for sub-agents, if you have no `tui.json` |

The other agents are left out. Engram ships no hooks for them, and the ones it wrote for
Claude Code and Codex do not work there without changes:

| Agent | Why (Engram 3.9.0) |
| --- | --- |
| copilot | It ignores the `args` and the `SessionStart` matchers of the hooks: they fail at every start and the protocol never reaches the model (tried with 1.0.129) |
| gemini | Other event names, and only JSON output reaches the model |
| cursor | `sessionStart` needs JSON with `additional_context`; the hooks print text |
| omp | Its hooks are JavaScript modules; it does not run a plugin's `hooks.json` |
| antigravity | `SessionStart` needs JSON with `injectSteps`, and there is no prompt event |

Engram does offer a lighter setup for some of them, an MCP server plus instructions and no
hooks: `engram setup cursor`, `gemini-cli` or `antigravity-cli`. ai-specs does not run it.

## Your configuration

Engram's installer edits the configuration files of the agent, and drops or rewrites parts
that may be yours. Setup copies those files first, and says where the copies are when
something changed (`~/.ai-specs/memory-backup/`, readable only by you). Afterwards it puts
back:

| Agent | What stays as you had it |
| --- | --- |
| codex | `model_instructions_file` and `experimental_compact_prompt_file`, unless they point to files of an old Engram, and an `[mcp_servers.engram]` you already had |
| opencode | an `engram` server you already had, and a `tui.json` or `tui.jsonc` that exists: Engram adds its sub-agent status line only when there is none |

If it cannot put a Codex setting back, it returns `config.toml` whole to what it was and
tells you what to do. In claude and pi, Engram only adds: the values stay, although the keys
of `settings.json` can change order. If claude has an `engram` server that is not the one
Engram expects, its installer stops there: `claude mcp remove engram --scope user` lets it
add its own. In pi, with mise installed, it also sets `npmCommand` if you had none.

## If you already had Engram

It stays. Setup skips an agent that already has the whole integration and offers to finish
an incomplete one. If your Engram is older than 3.9.0, setup stops and says which copy to
update or remove; it does not install a second one.

`ai-specs doctor` shows the state of each agent and warns about a second copy, with the
command that removes it:

| Second copy | To keep one |
| --- | --- |
| Pi has the `gentle-engram` package and an `engram` server in `mcp.json` | `pi mcp remove engram` |
| Gentle AI wrote its own Engram protocol in the agent's instructions | `gentle-ai uninstall --agent <agent> --component engram`, then `ai-specs setup` (it also removes the MCP server, and setup puts it back) |
| `[mcp.engram]` in `ai-specs/ai-specs.toml` | remove it and run `ai-specs sync` |

## Remove

`ai-specs recipe remove engram-memory` takes the recipe out of the project. Engram, its
integration and your memories stay, because other repositories use them. To take the
integration out of an agent:

| Agent | Command |
| --- | --- |
| claude | `claude plugin uninstall engram@engram` and `claude mcp remove engram --scope user`; the `mcp__engram__` and `mcp__plugin_engram_engram__` permissions stay in `~/.claude/settings.json` |
| pi | `pi remove npm:gentle-engram` |
| codex | `codex plugin remove engram@engram` and `codex mcp remove engram` |
| opencode | delete `~/.config/opencode/plugins/engram.ts` and the `engram` entry under `mcp` in `opencode.json` or `opencode.jsonc`, and `opencode-subagent-statusline` in `tui.json` |
