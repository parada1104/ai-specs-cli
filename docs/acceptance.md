# Acceptance scenarios

What to try before merging, as someone who just installed ai-specs. It is a guide, not
a checklist: whoever reviews picks from it by the size and the risk of the change. For
a small change, reading the code can be enough.

It exists because ten serious failures reached `development` through a QA that used a
recent git, a gateway configured by hand and a single project.

## Plan the QA of a change

1. Find what the change touches in [Where to look](#where-to-look).
2. Write a short plan in the PR: what you will try, what you will not, and why.
3. Report each scenario you chose as `tested`, `failed` or `not tested`, with its id,
   the system and what you saw.

**Only high-severity failures block a merge**: the user cannot use it, or loses data.
Medium (they get stuck or are told something false) and low ones are reported.

What makes a scenario worth running:

- **Start from nothing**: a clean system, the real installer, the default answers.
  Do not configure by hand what a new user would not.
- **Whatever deletes or overwrites**: try to make it take something it should not.
- **Shared state** (`~/.ai-specs`, credentials, the gateway, a repository's hooks):
  use two projects at once.
- **A test that passes should have failed before the fix.** Run it on the old code with
  `SOURCE_REF=<commit>`.

## Where to look

| The change touches | Zone | Scenarios |
| --- | --- | --- |
| `install.sh`, `bin/ai-specs`, `internal/upgrade`, `internal/home`, `internal/machine` | [Installer](#installer-and-upgrade) | IN, UP |
| `internal/sync`, `internal/projectcache`, `internal/cli/init.go`, `templates`, `bundled-skills` | [Sync](#init-and-sync) | SY |
| `catalog/recipes/worktree-flow`, `internal/hook`, `internal/sync/worktreecleanup.go`, `internal/sync/hooksrender.go` | [worktree-flow](#worktree-flow) | WT, SY-2, SY-4 |
| `catalog/recipes/mcp-gateway`, `internal/gateway`, `internal/sync/metamcpmanaged.go`, `internal/sync/gatewayidentity.go` | [mcp-gateway](#mcp-gateway) | GW |
| `internal/credentials`, `internal/mcpbridge` | [Installer](#installer-and-upgrade), [mcp-gateway](#mcp-gateway), [tracker-flow](#other-recipes) | IN-4, IN-5, GW-1, TR-2 |
| `internal/deps`, `internal/doctor` | [Other recipes](#other-recipes) | VC-1, PW-2, SY-1 |
| `catalog/recipes/vcs-flow` | [Other recipes](#other-recipes) | VC |
| `catalog/recipes/plan-build-flow`, `internal/planbuild`, `internal/gates`, `internal/specs` | [Other recipes](#other-recipes) | PB |
| `catalog/recipes/tracker-flow`, `internal/tracker` | [Other recipes](#other-recipes) | TR |
| `catalog/recipes/vault-canonical-store`, `internal/obsidian` | [Other recipes](#other-recipes) | VA |
| `catalog/recipes/playwright-ui-flow` | [Other recipes](#other-recipes) | PW |
| `catalog/recipes/engram-memory`, `internal/engram`, `internal/cli/setupmemory.go` | [Other recipes](#other-recipes) | EN |

## How to run them

| Runs as | Command | Needs |
| --- | --- | --- |
| `new-user` | `bash tests/acceptance/run.sh ubuntu:22.04` (no argument: every system) | Docker, Go |
| `gateway` | `bash tests/acceptance/gateway.sh` | Docker, Go, 4 GB of image, no gateway on the machine |
| `scenario` | `bash tests/scenarios/<name>.sh` | Go, git; see [Scenario tests](scenario-tests.md) |
| manual | the steps in the table | |

`ONLY=WT-1,WT-2` runs some of the `new-user` ones. Supported systems: Ubuntu 20.04,
22.04, 24.04 and 26.04, Debian 12 and 13, on amd64 and arm64. Ubuntu 20.04 and 22.04 are
the ones with an old git.

## Installer and upgrade

| Id | Scenario | Expected | Runs as |
| --- | --- | --- | --- |
| IN-1 | Install with the README's command, without Go (INS-1) | The verified binary is installed and a new terminal finds it | `new-user` |
| IN-2 | Run the installer again, also over a checkout an old git broke | It works and repairs it | `new-user` |
| IN-3 | `~/.ai-specs` is somebody else's directory, or has a local change | It stops and takes neither | `new-user` |
| IN-4 | `ai-specs upgrade` with a stored credential | New version, same credential | `new-user` |
| IN-5 | Run the installer again with a stored credential | It works and keeps it. **Known failure** | `new-user` |
| IN-6 | After a release: the published command on a clean Ubuntu 22.04 and Debian, amd64 and arm64 | As IN-1, from the real download | manual |
| IN-7 | Install without a terminal, then `setup --agents` and run the installer again | The installer only names `ai-specs setup`; the chosen agents have the skill and keep it | `new-user` |
| IN-8 | Edit a copy of the skill, then `ai-specs upgrade` | The edit stays and its path is named | `new-user` |
| IN-9 | An `ai-specs` skill folder of yours, then `setup` | It is left as it is and setup says so | `new-user` |
| UP-1 | Upgrade from the last published version, with a project made with it | New version; no branch is deleted before or after `sync`; without a terminal, `sync` names `ai-specs setup` and waits for nobody | `new-user` |
| UP-3 | The same upgrade, then `ai-specs sync` in a terminal with an agent installed | The list opens once with nothing checked, says what to type in each chosen agent, and the sync goes on | manual |
| UP-2 | Upgrade from 0.24 | The first command after it works | `scenario` `upgrade_from_0_24` |

## Init and sync

| Id | Scenario | Expected | Runs as |
| --- | --- | --- | --- |
| SY-1 | `init` and `sync` in a new project, twice | `doctor` has 0 errors and the second sync changes nothing | `new-user` |
| SY-2 | The project already has its own `AGENTS.md`, MCP servers, agent settings and git hooks | All of them are still there | `new-user` |
| SY-3 | Two projects with the same folder name | Syncing one leaves every file of the other as it was | `new-user` |
| SY-4 | Turn a recipe off | Its hooks and skills go; the user's stay | `new-user` |
| SY-5 | The project already has its own `CLAUDE.md`, skills and commands | They stay. Today sync stops and names the path in the way | `new-user` |
| SY-6 | Open the synced project in each agent the change affects | It lists the skills and the MCP servers | manual |

## worktree-flow

Everything here deletes or refuses. The ownership cases that need an odd repository are in
`catalog/recipes/worktree-flow/gate/runner/cleanup_ownership_test.go`.

| Id | Scenario | Expected | Runs as |
| --- | --- | --- | --- |
| WT-0 | Merge a branch made in a worktree and publish it | Worktree, branch and its copy on `origin` go: cleanup is not idle | `new-user` |
| WT-1 | A colleague pushes to a branch; change to `main` | Their commits are still on `origin` | `new-user` |
| WT-2 | Branches that never had a worktree, `release/1.0` included | They stay, here and on `origin` | `new-user` |
| WT-3 | Merge without publishing `main` | The branch stays on `origin` | `new-user` |
| WT-4 | A new worktree with an ignored file, then `git pull` | Both stay | `new-user` |
| WT-5 | `auto_remove_merged = false` | Nothing is removed | `new-user` |
| WT-6 | The user has a `post-merge` hook, also with `core.hooksPath` | It stays, still runs, and sync says how to opt in | `new-user` |
| WT-7 | OpenCode edits on `main`: `edit`, `write`, `apply_patch`, `patch` | Refused; allowed inside a worktree | `new-user` |
| WT-8 | A merged worktree with uncommitted work | The work stays | `new-user` |
| WT-9 | Two projects with the same branch name, merged in one | Only that one is cleaned | `new-user` |
| WT-10 | All the merge strategies, cleaned by the git hooks alone | Each one is recognized | `scenario` `ledger_cleanup_flow` |
| WT-11 | Ask a real OpenCode, Claude Code and Cursor to edit a file on `main` | Refused, and the agent says why. In Cursor only shell commands are | manual |

## mcp-gateway

GW-1 and GW-2 are also Go tests with a stand-in server, in every PR:
`internal/sync/gatewayauthenv_test.go` and `internal/sync/metamcpmanaged_test.go`. These
use the real MetaMCP.

| Id | Scenario | Expected | Runs as |
| --- | --- | --- | --- |
| GW-1 | `recipe add` without answers and `gateway up` | An agent gets its tools; without the key the answer is 401 | `gateway` |
| GW-2 | A second project with the same name | It is refused and the first keeps its servers | `gateway` |
| GW-3 | Rename it and sync, with the gateway already running | Each project sees only its own tools | `gateway` |
| GW-4 | `gateway up --recreate`, and remove a server, from one project | The other one does not notice | `gateway` |
| GW-5 | `runtime = "local"` and `"remote"` | As GW-1, with the steps of the recipe's README | manual |

## Other recipes

| Id | Scenario | Expected | Runs as |
| --- | --- | --- | --- |
| VC-1 | `vcs-flow` with its defaults and no `gh` | Syncs, and names `gh` and the command that installs it | `new-user` |
| VC-2 | In a test repository: `deps install`, log in, and have an agent open a PR (GitHub) or MR (GitLab) | It is opened with the template, from the right account | manual |
| PB-1 | `plan-build-flow` with its defaults | Syncs, 0 errors | `new-user` |
| PB-2 | `changes status` and `next` along a change | They report what is owed | `scenario` `change_status_flow` |
| PB-3 | Take a change to its archive with `verify`, `changes finish` and `gates premerge`, in both modes | Each step's advice works | manual |
| TR-1 | `tracker-flow` with its defaults and a board | Syncs, 0 errors | `new-user` |
| TR-2 | On a test board of the provider: `mcp login` or the agent's login, link an item and move it | The item changes there. Switch provider and repeat | manual |
| VA-1 | `vault-canonical-store` with its defaults and a folder | Syncs, 0 errors | `new-user` |
| VA-2 | With Obsidian open: search, read and create a note, then create it again | The first note is never replaced | manual |
| PW-1 | `playwright-ui-flow` with its defaults | Syncs, 0 errors | `new-user` |
| PW-2 | With `mcp = true`: `deps install chromium` and open a local page from an agent | The browser opens, or the missing system libraries are named | manual |
| EN-1 | `engram-memory` with its defaults and no Engram | Syncs, 0 errors, and names `ai-specs setup` | `new-user` |
| EN-2 | In a container with the four real agents: `ai-specs setup --memory claude,pi,codex,opencode`, twice | Engram is installed, `doctor` shows the four set up, and the second run changes nothing | manual |
| EN-4 | In a container, with your own `model_instructions_file`, `[mcp_servers.engram]`, `tui.jsonc` and `engram` server in OpenCode: `ai-specs setup --memory codex,opencode` | They stay as they were, and the copies are in `~/.ai-specs/memory-backup/` | manual |
| EN-3 | With your account, in each agent: take a decision, close, and ask about it in a new session | It was saved without asking, and it is remembered | manual |

## What CI runs

| Workflow | When | Jobs | Minutes |
| --- | --- | --- | --- |
| `pull-request.yml` | every PR | `validate.sh`, and `new-user` on Ubuntu 22.04 | about 6 |
| `acceptance-systems.yml` | the PR touches the installer or worktree-flow, or by hand | `new-user` on every system, amd64 and arm64, and the `scenario` ones | about 9 more |
| `acceptance-gateway.yml` | the PR touches the gateway, or by hand | `gateway`, amd64 and arm64 | about 9 more |

The repository is public, so these Linux runners are free. No workflow has secrets or can
write. By hand is *Run workflow* in the Actions tab, once the file is on `main`.

A scenario with a known medium or low failure is marked in its script: it does not fail
the run, and it does as soon as it passes, so that the mark is removed.

| Known failure | Severity | What happens |
| --- | --- | --- |
| IN-5 | medium | `~/.ai-specs/credentials` counts as an uncommitted change, so the installer stops. `ai-specs upgrade` works |
