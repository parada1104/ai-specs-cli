# Set up AI Specs in this repository

AI Specs keeps the instructions of every coding agent in one file,
`ai-specs/ai-specs.toml`. `ai-specs sync` turns it, plus what the enabled recipes add,
into `AGENTS.md` and the native files of each agent. You will explore the repository,
ask only what the code does not say, show one plan, and apply it after a yes.

If the project is already configured, this is a review: propose only differences.

## Rules

- **Talk to the user in their language**, and write the brief in it too. Keep
  commands and file names as they are.
- **Write nothing before the user approves the plan.** The one exception is
  `ai-specs init` in step 1, after they tell you the project's agents.
- **Ask with your own question tool first.** At most 3 questions per round, 2 or 3
  options each, one answer per question, the recommended option first. The user can
  always answer something else.

  | Agent | Tool | Without it |
  | --- | --- | --- |
  | Claude Code | `AskUserQuestion` | numbered questions |
  | Codex | none outside Plan mode: go straight to numbered questions, do not ask the user to change mode | numbered questions |
  | OpenCode | `question` | numbered questions |
  | Gemini CLI, Copilot CLI | `ask_user` | numbered questions |
  | Antigravity | `ask_question` | numbered questions |
  | Oh My Pi | `ask` | numbered questions |
  | Cursor, Grok | `AskQuestion`, `ask_user_question`; do not write anything while you wait | numbered questions |
  | Pi | only if an extension gives you one | numbered questions |

  Numbered questions: write them in the chat as 1, 2, 3 with options a), b), c), then
  end your turn.
- **An automatic, preselected or timed-out answer is never a yes.** With nobody to
  answer (CI, a non-interactive run), deliver the plan with its open questions and stop.
- **Run `export AI_SPECS_NO_SETUP=1` before any other command**, or put it in front of each
  one if your shell does not keep it. Otherwise `ai-specs` may open the list of agents that
  get the global skill. That answer is the user's: if the list appears anyway, press nothing.
  It closes by itself in a minute.
- **Never read** `.env` files, credentials or key files. Their names are enough.
- **Never commit or push**, and never install a tool or a recipe the user did not accept.
- Do not edit `AGENTS.md` to change what it says: change `[brief]` and sync.

## 1. Prepare

Look at "This repository now", above.

- **Uncommitted changes**: say so. Setting up on a clean tree lets the user review and
  undo everything with git. Let them choose: commit first, or go on.
- **Not initialized**: ask which agents the team uses in this repository. Suggest from
  what the repository has (`.cursor/`, `opencode.json`, `GEMINI.md`, `.claude/`...),
  plus the agent you are. What is installed on this machine is not a reason to add one.
  Then run, from the root:

  ```bash
  ai-specs init --name <project> --agents <a,b,c>
  ```

- **You are not in the project's agents**: say that you can configure it but will not
  receive its configuration, and offer to add yourself. Do not add yourself without a yes.

## 2. Explore, without writing

Find these, and keep the file each fact comes from:

- what the project is, its languages and package manager
- commands to install, run, test, lint and build (manifests, Makefile, CI)
- Docker, Compose or a devcontainer: which services, and what runs outside
- the git remote, its provider, the main branch and protected ones; submodules
- existing instructions: `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, Cursor rules
  (`ai-specs rules-audit` lists them), `CONTRIBUTING.md`
- folders that look dangerous to touch: production data, migrations, generated code

Tell the user what you found, in a few lines, with the source of each fact.

## 3. Ask what is missing

- **Always: how to work with worktrees**, when git is in use.
  Ask each time (recommended, `gate_mode = ask`) / always a worktree (`always`) /
  no worktrees (do not add the recipe).
- **Tracker**: none / Trello / Linear / Jira / Jinna (OpenProject).
- **What an agent must not touch**, offering what you found.
- Only if in doubt: the main branch, or the provider of a self-hosted remote.
- Only if they want planned changes: `plan-build-flow` and its mode.

Do not ask what the repository already answers.

## 4. Decide where each thing goes

| What | Where |
| --- | --- |
| One-line purpose | `[brief].purpose` |
| A fact or short rule that always applies | `[brief]`: `intro`, `context_sources`, `workflow_rules` |
| Test command | `[project].test_command` |
| Other commands, Docker included | `[brief].useful_commands` |
| A procedure with steps, or a convention with examples | a local skill (`ai-specs guide skills`) |
| Something a recipe already does | the recipe; do not repeat it in the brief |
| A prohibition that must never fail | a gate, a permission or branch protection, plus one line in the brief |

Suggest a recipe only when it solves something you saw. None is a good result. Every
recipe adds permanent lines to `AGENTS.md`.

| Recipe | When |
| --- | --- |
| `vcs-flow` | pull or merge requests on GitHub, GitLab or Bitbucket |
| `worktree-flow` | the user wants worktrees (ask or always) |
| `tracker-flow` | they use Trello, Linear, Jira or Jinna |
| `plan-build-flow` | they want specs and planned changes |
| `vault-canonical-store` | they keep decisions in Obsidian |
| `playwright-ui-flow` | there is a web interface to test |
| `engram-memory` | they want agents to remember between sessions; each person then runs `ai-specs setup` themselves |

If the provider or the tracker is not supported, say it, skip the recipe and offer to
write the convention in the brief.

**Existing instructions are the user's.** Give every line a destination from the table
and show it. List apart the lines you would leave out, and why; the user decides.

## 5. Show one plan

In a short list: recipes with their values, each `[brief]` entry as it will read, local
skills, where each existing instruction goes, what you will not install, and the exact
commands. Then ask once: apply it / change something / leave it here.

## 6. Apply it

Only after an explicit yes, which also covers `sync`. For example:

```bash
ai-specs recipe add vcs-flow
ai-specs recipe configure vcs-flow --set provider=github --set base_branch=main
ai-specs recipe add worktree-flow
ai-specs recipe configure worktree-flow --set gate_mode=ask --set integration_branch=main --set WORKTREE_GATE_PROTECTED=main
```

Then edit `[project]` and `[brief]` in `ai-specs/ai-specs.toml` (`ai-specs guide brief`
has the keys), and:

```bash
ai-specs sync && ai-specs doctor
```

- `sync` does not undo what it wrote if it fails halfway: fix the cause it names and
  run it again.
- If `AGENTS.md` was written by hand, `sync` leaves it as it is. Follow "An AGENTS.md that
  already exists" in `ai-specs guide brief`. The yes to the plan does not cover
  `--adopt-brief`: **you never run it**. Give the user the command and wait.
- A regular `CLAUDE.md` (or `GEMINI.md`, `.github/copilot-instructions.md`) stops `sync`:
  that path must be a link to `AGENTS.md`. **Do not remove it until each of its lines can
  be read in `AGENTS.md`**, or in the skill you moved it to. Then ask, remove it and sync.
  - `AGENTS.md` is a link to that file: there is only one copy, so turn it around first.
    With the user's yes: `rm AGENTS.md && mv CLAUDE.md AGENTS.md`. sync makes the new link.
  - `AGENTS.md` written by hand: `[brief]` does not reach it. With the user's yes, add the
    lines to `AGENTS.md` itself. From then on they follow the same path as the rest of that
    file, and `ai-specs brief check` lists them.
  - `AGENTS.md` maintained by AI Specs: move the lines to `[brief]` and sync. It stops at
    `CLAUDE.md`, but it has already regenerated `AGENTS.md`: check the lines there.

## 7. Close

Show the diff in summary. Say what only the user can do: log in to an MCP server
(`ai-specs mcp login <name>`), fill `ai-specs.env`, restart the agent so it loads the
new skills. Say that you did not commit, and what to commit: what `git status` shows and
was not there before, usually `ai-specs/`, `AGENTS.md`, `.gitignore`, `ai-specs.env.example`
and a `CLAUDE.md` that is now a link.
