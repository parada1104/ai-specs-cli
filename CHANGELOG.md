# Changelog

All notable changes to the ai-specs CLI are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
The version number reflects the size of the changes. A release can also remove recipes or commands, so
read its upgrade notes.

## [Unreleased]

### Fixed
- **A ledger file that cannot be read is reported as that**: `ai-specs doctor` names the file, says that `ai-specs sync` does not repair it, and explains how to restore it or move it aside. `ai-specs sync` warns and leaves the file as it is. `ai-specs changes status` says the card is unknown, instead of blaming git or answering `card: none`.
- **A local `git merge --no-ff` no longer reports `failed: exit status 128`**: the post-merge cleanup skips the base sync while git has not concluded the merge, and says so. Any other git failure shows git's own message.
- **An abandoned branch stays abandoned**: `changes tracker` and `--coverage` no longer ask it for an item (`needs-item`, `missing`) until it gets a new commit. Coverage has a new `abandoned` state.
- **`changes status` and `changes tracker --coverage` agree after `--skip` and `--link`**: the last answer recorded for the branch counts, so a link after a skip no longer shows `archive-close opt-out`, and a skip after a link shows `card: none (skipped; was T-1)`.
- **`ai-specs plan-build-gate` does not wait for the keyboard** when it runs in a terminal.

### Changed
- **A second `changes tracker --link` says what it replaced** (`T-1 replaced by T-2`), keeps the earlier id in the recorded decision, and warns when the delivery record still names the earlier item.
- **`changes tracker` shows the real tracker in `provider:`** (`trello`, `linear`, `jinna` or `jira`), taken from the linked item. A linked item recorded without one still shows its recipe id, and `recipe:` appears only when the recipe is not `tracker-flow`. `state.json` and `--json` are unchanged: there `provider` is still the recipe id.
- **A repeated `changes tracker --skip` records nothing** and answers `recorded: nothing`.
- **`delivery record` and `delivery sync` say when they clear `merged_sha`**, with the value it had and how to record it again. The rule itself is unchanged.

## [1.2.0] - 2026-12-25

### Upgrade notes
1. Commit your work in each project, so that `git diff` shows what changes.
2. If you edited a generated `AGENTS.md` and ran `ai-specs sync --adopt-brief` with 1.0.1 or
   older, copy your lines to `[brief]` in `ai-specs/ai-specs.toml` now. The next `ai-specs init`
   or `ai-specs sync` replaces that file without a notice.
3. Run `ai-specs setup` and choose which coding agents get the global `ai-specs` skill. If you
   skip this, your next `ai-specs` command in a terminal asks once.
4. Run `ai-specs sync` in each project and review `git diff`. It removes the `harness-*` skills
   and keeps a hand-written `AGENTS.md`. If the project used `plan-build-flow`, it also removes
   that recipe and its hook; your `odd/` and `openspec/` files stay. Until you run it, the old
   hook does nothing.
5. If a script or CI job runs `ai-specs specs`, `gates`, `migrate`, or `changes archive`,
   `finish` or `workstream`, remove that step: they exit 2 now.

To reconfigure a project, start the skill in your agent: in Claude Code, `/ai-specs init`.
`ai-specs setup` says what to type in each agent.

### Added
- **`ai-specs guide [topic]`**: the instructions a coding agent follows to set up a repository, change `AGENTS.md`, add recipes, skills and MCP servers, or diagnose a problem. They come from the binary, so they match its version. `guide init` starts with the state of the repository. It writes nothing.
- **`ai-specs brief check`**: shows who maintains `AGENTS.md`, in the root and in each subrepo, and every line that only that file has. It writes nothing.
- **`ai-specs setup`**: installs one global `ai-specs` skill in the coding agents you choose (claude, codex, pi, omp, opencode, cursor, gemini, copilot, antigravity). `install.sh` offers it in a terminal, `ai-specs upgrade` renews the copies, and files you edited or did not get from it are never touched. Coming from 1.0.1 or older, the first command in a terminal asks once. See `docs/machine-setup.md`.
- **`engram-memory` recipe**: offers to install [Engram](https://github.com/Gentleman-Programming/engram), a separate project that gives coding agents a memory. ai-specs does not manage that memory. `ai-specs setup` asks once which of Claude Code, Pi, Codex and OpenCode get it, downloads Engram 3.9.0 if it is missing and runs Engram's own installer in them. If yours is older than 3.9.0, setup changes nothing and says how to update it. ai-specs adds no instructions or hooks of its own, and an integration that is already there is kept. Engram's installer edits the agent's configuration: setup copies those files first and puts back the settings of yours that it drops. `ai-specs doctor` shows the state of each agent and warns about a second Engram, with the command that removes it. In Codex you then approve the hooks with `/hooks`. Also without a terminal: `ai-specs setup --memory claude,pi`.
- **`vault-canonical-store` 2.0.0 works through the Obsidian CLI**: agents search, read and create notes with `ai-specs vault search|list|read|create`, which runs the official `obsidian` command. Setup asks only for the project folder and the vault, with no environment variables or direnv; the vault name stays on each machine, outside git. `ai-specs vault status` and `ai-specs doctor` tell apart a missing app, a version without the CLI, the CLI turned off, the app closed and an unknown vault.
- **Pinned recipe skills**: `[[provides]].skills` accepts `ref`, a full commit SHA. The source is downloaded once per machine and later syncs work offline. The five `kepano/obsidian-skills` skills are pinned.
- **`prompt = false` in recipe `[config]` fields** keeps a field out of the interactive wizards.
- **`ai-specs deps`**: lists the host tools and Playwright browsers the enabled recipes need for the active provider and mode, with their state and who provides them. `ai-specs deps install [gh glab jq chromium]` installs them only after a yes (`--yes` without a terminal). On Linux without Homebrew, `gh`, `glab` and `jq` come from their official release, pinned and SHA-256 checked, into `~/.local/bin` without sudo.
- **`ai-specs sync` names missing host tools in one `host needs:` line**, and `ai-specs doctor` checks the `gh`/`glab` login (offline) and the Docker daemon.
- **`mcp-gateway` with `runtime = "local"`**: `ai-specs gateway up` can build and run MetaMCP on this host from the pinned commit of our fork, after confirmation. Node, pnpm, git and Postgres (`METAMCP_DATABASE_URL`) are yours. It listens on 127.0.0.1 only. `ai-specs gateway down` stops it.
- **`ai-specs mcp run <name>`**: starts one MCP entry with its variables, and bridges HTTP servers to the agent. Agent configs call it for you.
- **`ai-specs mcp login <name>` / `logout`**: one OAuth login per server for every agent, stored encrypted beside the global credentials. `jinna` now works in all agents, including Claude Code, Codex and Pi.

### Changed
- **`tracker-flow` reports a branch that starts without a tracker item**: one notice, at the branch's first production write, with the commands to link an item or skip it. It never blocks, in any `ledger_mode`, and replaces the "needs-item" line that was repeated at every edit; a conflict is still reported at each one. Claude Code, pi and omp show the notice to the agent; OpenCode and Cursor do not yet. `plan-build-flow` gave this notice before.
- **A branch that only touches planning files no longer owes a tracker item.**
- **`ai-specs init` is minimal**: on a terminal it asks only the project name and the agents (pre-checked from files in the repository). Topology, recipes, env values, the gateway and the vault are no longer asked there; the setup continues in your coding agent with `ai-specs guide init`. `recipe add`, `configure-recipes`, `gateway up` and the vault commands are unchanged.
- **`ai-specs init --agents a,b`** chooses the agents without a terminal. It warns about a regular `CLAUDE.md` (or other linked instruction file) that would stop `sync`, and says `keep` instead of `render` when it preserved `AGENTS.md`.
- **The OpenProject client secret is optional** (`tracker-flow`, `provider = "jinna"`): with a public OAuth application, `OPENPROJECT_OAUTH_CLIENT_ID` is enough. `ai-specs sync` and `ai-specs doctor` no longer report a missing `OPENPROJECT_OAUTH_CLIENT_SECRET`, and `ai-specs mcp login` and `mcp run` start without it. It is still sent when it has a value. When the server answers `invalid_client`, the login error says what to check. The same holds for any variable a recipe lists in `env_optional`.
- **The `vault-canonical` MCP is off by default**: turn it on with `mcp = true` under `[recipes.vault-canonical-store.config]`; `npx` and `CANONICAL_VAULT_PATH` are required only then. A project that already used it keeps it: the first `ai-specs sync` writes `mcp = true`.
- **direnv is no longer needed**: an MCP entry that references variables, or has an OAuth client, is written into every agent's config as `ai-specs mcp run <name>`, so it also works in agents opened from the Dock or an IDE. Precedence is unchanged: process environment, then `ai-specs.env`, then `ai-specs credentials`. Configs hold no values. Not launched, with a notice: a variable named as a secret in a command line, and `type = "sse"`. A server is not started when a value that carries a credential would reach its command line.
- **`.envrc` is left alone**: new projects do not get one, and an existing one is never edited or removed. Its old ai-specs block also loads the application's `.env`, so `ai-specs doctor` only notes it.
- **`ai-specs doctor` looks for values in all three sources**, also for your own `[mcp.*]` entries, and reports OAuth servers without a login.
- **MetaMCP is the only `mcp-gateway` provider**: `executor`, `executor-cloud`, `composio` and `custom` were retired. `ai-specs sync` moves an existing connection to a plain `[mcp.<server_name>]` entry and says so; agents keep the same URL and header.
- **`ai-specs gateway up` checks the host first**: it tells apart Docker missing, Compose missing and a stopped daemon, and on an architecture without a published image it stops before touching anything. The image is release 2.6.0 of our fork, for amd64 and arm64, pinned by tag and digest. A gateway that is already running keeps its image until `ai-specs gateway up --recreate`.
- **`ai-specs gateway up` closes MetaMCP registration** (the form and SSO) once it has created the administrator: any signed-in user can add servers that run commands. A container keeps it closed after a restart; run `ai-specs gateway up --recreate` once for a gateway that was already running.
- **Playwright MCP uses Chromium**, not the system Google Chrome, with a pinned `@playwright/mcp` version. The browser check looks for the exact build the project's Playwright and the MCP launch, and reports missing Linux libraries.
- **Real minimum versions**: git 2.31, gh 2.40, glab 1.37, Node.js 20 for Playwright.
- **`delivery sync` and `worktree-cleanup` say why the host could not be asked** (CLI missing, no login, or Bitbucket, which has no CLI) and the next command.

### Removed
- **The `plan-build-flow` recipe**: ai-specs no longer grades plans, specs or archives. `ai-specs sync` removes its entry, hook and skill with a notice, moves `product_exclude` to `[project]`, and leaves `odd/` and `openspec/` as they are. The verbs `specs`, `gates`, `migrate` and `changes archive|finish|workstream` went with it: they say so and exit 2. `ai-specs plan-build-gate` stays as a no-op with exit 0, for projects that have not synced yet; a later version removes it.
- **`ai-specs changes status` and `next` no longer report plans**: `--json` loses `plan`, `checkpoint`, `posture`, `blockers`, `advice` and `siblings`. The phases are worked out from the branch, its tracker item and its pull request.
- **`tracking:` in `openspec/config.yaml` is no longer read**: declare the tracker in `[tracking]` in `ai-specs/ai-specs.toml`. `ai-specs tracker evidence` no longer reads the `## Tracker` section of an `odd/tasks/` plan; the link recorded with `ai-specs changes tracker --link` is what counts.
- **The `harness-lifecycle`, `harness-recipes`, `harness-skills-deps` and `harness-migrate` skills**: use the global `ai-specs` skill (`ai-specs setup`) or `ai-specs guide <topic>`. The next `ai-specs sync` removes them from each project; your own skill with one of those names stays. An `AGENTS.md` that you maintain keeps the line that names them until you change it.
- **`bb` (Bitbucket CLI)**: no longer required, probed or suggested. Bitbucket works through its remote MCP; record its merges with `ai-specs delivery record`.
- **`tdd-flow` recipe**: removed from the catalog, the wizard and `rules-audit` suggestions. Declare the test command in `[project].test_command` and run it with `ai-specs verify`, whose behavior does not change. On a project that still enables the recipe, `ai-specs sync` removes its entry (and any `[[bindings]]` naming it) with a notice, keeps comments and `[project].test_command`, and cleans up what older versions materialized: a README you edited stays, and an edited `/tdd` command is backed up first. The migration of `[recipes.tdd-flow.config].test_command` from versions before `0.50.0` still runs, including the refusal when `[project].test_command` holds a different value.

### Fixed
- **`ai-specs sync` no longer deletes your files next to an old copy of a bundled skill**: an `ai-specs/skills/<name>/` from an old version is removed only when ai-specs wrote every file in it. Otherwise it stays, and sync names the file.
- **`sync` and `doctor` no longer suggest deleting a regular `CLAUDE.md`** without moving its lines to `AGENTS.md` first, and give the command to turn the link around when `AGENTS.md` is the link. The same for a real `.claude/skills` folder. The notices about old agent files said to delete what ai-specs did **not** write; now they say the opposite.
- **`ai-specs recipe add worktree-flow` no longer writes the deprecated `repo_topology` key**, so a new project gets no deprecation warning from `sync` or `doctor`.
- **A sync never deletes a hand-written `AGENTS.md`**: `ai-specs sync --adopt-brief` accepted any file, and the next sync replaced it with the generated brief. Now it stops, before writing anything, while the file has a line that `ai-specs.toml` and the recipes do not generate, and shows those lines. A heading counts as a line, because it can be a rule. A hand-written file that 1.0.1 or older adopted and has not replaced yet is kept too; a generated one that was edited and then adopted cannot be told apart, so check it with `git diff` after the first `init` or `sync`.
- **`ai-specs sync` no longer overwrites your own `post-merge` hook**: with `worktree-flow` enabled it replaced `.git/hooks/post-merge`, or a versioned `.husky/post-merge` under `core.hooksPath`, without a word. It now preserves it, as it already did for `post-checkout`, and prints the line to add to opt in and where; with husky 9 that is `.husky/post-merge`, not the wrapper in `.husky/_`. Hooks generated by earlier versions are still refreshed and removed on disable. A symlinked hook is left alone instead of written through.
- **`install.sh` no longer breaks the install on git older than 2.35** (Ubuntu 22.04 and 20.04): narrowing the checkout removed every root file, so the release download failed and the installer asked for Go. Re-run the installer to repair an affected install. A checkout without a readable `VERSION` now fails with that reason.
- **git older than 2.31** (Ubuntu 20.04): `ai-specs sync` wrote the git hooks to a directory named `--path-format=relative…` in the project root, so git never ran them, and the worktree gate let writes on a protected branch through. Paths are now read correctly. Run `ai-specs sync` again and delete the leftover `--path-format=…` directories. git 2.31 is still the recommended minimum.
- **`install.sh` and the launcher accept the release binary on Linux amd64**: they read the expected digest from a comment line of `bin/SHA256SUMS` and discarded a correct download.
- **`mcp-gateway`: two projects with the same name no longer delete each other's servers** in a shared gateway. Each registered server records its project as hashes, and `ai-specs sync` stops before writing when another project already uses the name. Servers registered by an earlier version that a project no longer declares are warned about, not deleted.
- **`mcp-gateway` sends the endpoint API key by default**: `auth_env` defaults to `METAMCP_ENDPOINT_KEY`, also for projects that never set it, so agents no longer get a 401. `ai-specs sync` copies the key of an already running gateway into `ai-specs.env` when the variable has no value, and `ai-specs doctor` checks all three sources.
- **`ai-specs sync` works on Alpine and other BusyBox systems**: it exited 1 without a message because BusyBox `mktemp` refuses a template that does not end in `XXXXXX`. When temporary files cannot be created, `sync` now says so.
- **The gates now see OpenCode's file writes**: OpenCode's `edit` and `write` name their target `filePath`, which `worktree-gate` and `tracker-card-gate` did not read, so a write on a protected branch passed. Upgrading the CLI is enough for these two. `apply_patch` and `patch`, which some models get instead, never reached the gates: now every file in the patch is graded. For these, run `ai-specs sync` in each project that uses OpenCode.

## [1.0.1] - 2026-12-23

### Upgrade notes
Run `ai-specs sync` in each project that uses `worktree-flow`. Until you do, the git
hooks and `ai-specs worktree-cleanup` remove nothing in that project.

`ai-specs sync` also turns back on git hooks you had disabled with `chmod -x`. If you do
not want automatic removal in a project, set `auto_remove_merged = false` under
`[recipes.worktree-flow.config]` before you run it.

Upgrade every machine that has a clone of the project: one that is still on 1.0.0 can
delete branches on `origin`.

### Fixed
- **`worktree-flow` no longer deletes branches it cannot prove are yours and integrated**: `git checkout <integration branch>`, `git pull` or `ai-specs worktree-cleanup` could delete a branch on `origin` that had another person's commits, that never had a worktree, or whose merge was only local. A remote branch is now deleted only when the integration branch of the same remote has its current tip in its history, whoever pushed it. After a squash or a rebase, the tip must be the commit that was checked and every push this clone has seen to it must have come from here. Local branches are deleted only if their worktree was under `worktrees_dir`.
- **A new worktree without commits is no longer removed** by the next `git pull`, with its ignored files, and neither is a merged worktree that contains another one.
- **`auto_remove_merged = false` works**: it turns off every removal, local and remote. Version 1.0.0 did not record this setting, so cleanup waits for the next `ai-specs sync`.

## [1.0.0] - 2026-12-20

### Added
- **Native Antigravity agent support (`#809`)**: Generates `.agents/plugins/ai-specs/` plugin bundle (`plugin.json`, `skills` symlink, `mcp_config.json`, `hooks.json` with `ai-specs-*` managed entries), enforces `SKILL.md` compatibility (< 24 KB), and validates cleanly with `agy plugin validate --strict --json`.
- **Command symlinks and legacy cleanup (`#810`, B1)**: Migrated `.claude/commands`, `.cursor/commands`, and `.omp/commands` to cache-backed directory symlinks while keeping `.opencode/commands` in copy mode with preservation of unrecognized user commands; added immutable backups for divergent unrecorded legacy commands (preserving original `.md` extension) and automatic retirement of legacy `vault-fs-mcp.sh` / gate launchers.
- **Declarative `[[provides.user_files]]` and `ai-specs recipe files` (`#811`, B2)**: Retired legacy `overrides/` in favor of declarative, committable `[[provides.user_files]]` materialized under `ai-specs/recipes/<recipe>/` with `ai-specs/.gitignore` denylist/allowlist support, SHA-256 lock classification (`current`/`modified`/`missing`/`untracked`), and `ai-specs recipe files [<id>] [--reset <id> [--file <rel>]]`.
- **`vcs-flow` provider-native PR/MR templates (`#812`, B3)**: Added `pr-template.md` (GitHub/Bitbucket) and `mr-template.md` (GitLab) via `[[provides.user_files]]`, explicit `[recipes.vcs-flow.config].pr_template` precedence, and `ai-specs doctor` validation (project-root containment and existence).
- **`tracker-flow` provider-native templates, folded `jinna`, and `provider = "jira"` (`#813`, B4)**: Added `card-template.md` (Trello), `issue-template.md` (Linear/Jira), and `work-package-template.md` (Jinna) with `item_template` precedence; folded standalone `jinna-mcp-recipe` into `tracker-flow` with automatic `ai-specs sync` migration and `ai-specs doctor` warning; added `provider = "jira"` via Atlassian Remote MCP v2 (`https://mcp.atlassian.com/v2/mcp`, OAuth 2.1 DCR, zero static API tokens, coexisting with `bitbucket` under distinct server IDs).
- **`changes tracker --close --base <branch>` (`#814`, B5)**: Added explicit `--base <branch>` ancestry verification for non-default targets and reused `delivery.BaseBranch` / `delivery.ApprovedHeadSHA` guards when closing tracker rows.
- **`0.x → 1.0.0` migration guide and consolidated v1.0.0 docs**: Added `docs/migration-0x-to-1.0.md` linked from `README.md` and `docs/README.md`, aligned `docs/runtime-hooks.md`, `docs/recipe-schema.md`, and `docs/recipes-catalog.md` with all agents (including `antigravity`), 8 canonical recipes, and `[[provides.user_files]]`.
- **`v1.0.0` eval goldens**: Updated `tests/evals/` for folded `jinna`, added `jira` support, retired standalone `jinna-mcp-recipe` eval files, and added focused `v1.0.0` golden scenarios covering `vcs-flow` templates, `tracker-flow` templates + `jira`, split `plan-build-flow` `references/*.md`, and `[[provides.user_files]]` / `commands` symlinks / `antigravity`.

### Changed
- **Split `plan-build-flow` `SKILL.md` (`#814`, B5)**: Reduced `SKILL.md` below 20 KB (under Antigravity's 24 KB limit) by moving detailed grammar, verification/promotion contracts, and refutation rules into `references/tier-and-plan-spec.md`, `references/gates-and-archive.md`, and `references/refutations-and-boundaries.md`.
- **Polished recipes and `ai-specs mcp vault-fs` docs (`#814`, B5 + B6)**: Replaced remaining residual wrapper wording in `catalog/recipes/vault-canonical-store/README.md` with `ai-specs mcp vault-fs` and updated `bundled-skills/harness-recipes/SKILL.md` from `overrides/` to `[[provides.user_files]]`.

### Fixed
- **Command backup extension preservation (`#814` follow-up)**: Backed up divergent `.opencode/commands/*.md` and legacy symlink-mode command files via `BackupUserFile` (preserving `.md` instead of saving as `.sh`).
- **Avoided redundant delivery reads in `changes tracker --close`**: Reused the already-loaded `delivRec` from line 610 instead of calling `ledger.ReadDelivery` twice.

## [0.50.0] — 2026-12-19

### Added
- **Encrypted global credentials store** (`#790`, ROB-3). Added `ai-specs credentials` (env precedence, hidden stdin input, serialized store writes, and hard-link fallback), stored MetaMCP admin credentials in the encrypted store, and reported store status in `ai-specs doctor` without exposing secret values.
- **Unified `vcs-flow` recipe and delivery ledger** (`#793`, `#803`). Replaced `git-pr-flow`, `gitlab-mr-flow`, and `bitbucket-pr-flow` with provider-bound `vcs-flow` (`provider = github | gitlab | bitbucket`), shared `vcs-merge-workflow` skill with per-provider adapters, single `/pr-create` command, `[[deps.cli]].when_config`, and `ai-specs delivery record`. Migrated the Bitbucket provider to Atlassian Remote MCP v2 (OAuth 2.1 DCR).
- **Unified `tracker-flow` recipe and native HTTP OAuth 2.1 MCPs** (`#798`, `#801`, `#804`). Replaced `trello-mcp-workflow` with provider-neutral `tracker-flow` (`provider = trello | linear | jinna`) and per-provider adapters. Migrated Trello to `https://mcp.trello.com/v1` and Linear to `https://mcp.linear.app/mcp` (native HTTP OAuth 2.1 DCR; no `mcp-remote` or API key/token required). Updated `jinna-mcp-recipe` to OpenProject's native HTTP MCP with OAuth (`${OPENPROJECT_BASE_URL}/mcp`, `OPENPROJECT_OAUTH_CLIENT_ID`, `OPENPROJECT_OAUTH_CLIENT_SECRET`), rendering neutral `oauth` preset blocks per runtime (direct rendering outside the managed gateway; omitted with a warning for runtimes without env-var expansion in OAuth blocks).
- **Interactive tree wizard for `recipe add`** (`#799`, `#800`, ROB-15). Added provider-first tree prompting driven by `when_config` / `required_when`, offering provider CLI installation and prompting only the selected provider's fields.
- **Typed `[brief]` contract** (`#796`, ROB-11). Declared `sync.BriefContract` as a closed typed key contract; unknown keys, custom subsections, and mistyped sections now warn on `ai-specs sync` and report `WARN brief-keys` in `ai-specs doctor` without breaking exit codes.
- **Lightweight `tdd-flow` and `ai-specs verify`** (`#797`, ROB-10). Reduced `tdd-flow` to `[project].test_command` per subrepo with a lightweight skill and added fail-closed `ai-specs verify` (revalidating HEAD and clean tree between commands and before writing receipts).
- **Unified ledger v2 (S1–S5)** (`#802`, `#806`, `item:248`). Unified `changes tracker --close` and `worktree-cleanup` on `runner.ProveBranchMerged`/`ProveCommitInBase`; added `--close --merged-sha`, `--abandon --reason`, read-only `vcsMergeProbe` for `gh`/`glab`/`bb` (including `glab` `%2F` numeric `project_id` fallback via `glab api`), `ai-specs delivery sync` with automatic `tracker_item_id` linking, and atomic/idempotent `ai-specs changes tracker --compact [--dry-run] [--json]`. Added `OverCeiling()`, stale-row, empty-`state`, missing-`tracker_provider`, and empty-`delivery` diagnostics to `--coverage`, `ai-specs doctor`, and `ai-specs changes status`, plus `ledger_doc_contract_test.go` and the hermetic 3×3×4 `ledger_matrix_e2e_test.go`.
- **Live golden eval suite across all 9 recipes** (`#805`, ROB-12). Added 54 live golden scenarios (60 runs) covering all 9 recipes, alongside offline eval harness repairs (`#787`).
- **Consolidated documentation** (`#806`). Added navigable `docs/README.md` and aligned `README.md`, `docs/ai-specs-toml.md`, `docs/capabilities.md`, `docs/mcp-distribution.md`, `docs/recipe-schema.md`, `docs/recipes-catalog.md`, `docs/runtime-hooks.md`, and `catalog/recipes/plan-build-flow/README.md`.

### Changed
- **Merged `playwright-mcp` into `playwright-ui-flow`** (`#795`, ROB-8). Added optional `mcp = true|false` (default `false`), container gateway guard (`runtime = "container"` drops the preset with a warning), non-fatal `node`/browser/`playwright_config` sync checks, and effective Playwright command rendering in `AGENTS.md` (with shell quoting for `playwright_config`).
- **Retired `session-context` into core** (`#794`, ROB-7). Absorbed `context-precedence` and bilingual `session-bootstrap` as core bundled skills synced to every project without enabling a recipe; removed `catalog/skills/context-precedence` mirror and stopped pre-enabling `session-context` on `ai-specs init`.
- **MetaMCP gateway default image pin** (`#783`). Pinned the default managed MetaMCP image to the maintained fork.

### Fixed
- **Multi-project `mcp-gateway` `docker-compose.yml` isolation** (`#789`, ROB-2). Added a serialized multi-project mount registry (`mounts.json` under `flock`), strict YAML/long-form bind volume parsing, `$` escaping, collision/drift checks in `ai-specs doctor`, and preservation of active project mounts without clobbering.
- **Worktree cleanup, submodule topologies, and gate hardening** (`#788`, `#791`, `#792`, ROB-5, ROB-9). Reduced `worktree-gate` shell parser false positives (redirections, heredocs, compound prefixes), anchored central planning exemptions to canonical repo roots, preserved spaces in `.gitmodules`/submodule paths, fixed detached-HEAD/superrepo/squash-merge cleanup proofs, prevented `odd` R2 deadlocks, resolved nested submodule linked worktrees accurately, and stopped listing a subrepo as its own sibling.
- **Ledger lifecycle, auto-open removal, and provider decoupling** (`#784`, `#802`, `item:248` S2/S3). Removed `EnsureAutomaticOpen` from `pr_create`, `--observe-pr`, and `pre-push`; excluded workstreams and the integration branch from row creation; added `--state` and `--provider-json` to `changes tracker --link`; stored concrete `provider`/`tracker_provider` separately from `recipe_id` with unified `native_type` (`card | issue | work-package`); scoped `[config.board_isolation]` to `trello` and stamped per-provider `[config.reconcile_providers.{trello,linear,jinna}]`.
- **Provider-scoped config validation** (`#800`, ROB-15). Skipped fields gated by another provider's `required_when` during `validate-config` so `recipe add tracker-flow` followed by switching to `linear` or `jinna` syncs cleanly.
- **Eval runner and runtime safety hardening** (`#805`, `#806`, ROB-12). Added `pi --approve`, preserved existing skills in `wire_runtime_hooks`, detected `stopReason == "error"` and aborted runs, redacted `sk-` secrets in `write_evidence()`, and hardened the Claude/Anthropic model guard.
- **OAuth gateway bypass & MetaMCP HTTP interpolation** (`#786`, `#801`). Rendered OAuth-configured HTTP MCP servers directly in runtimes instead of through the managed MetaMCP gateway, fixed slash boundary interpolation on MetaMCP HTTP URLs, and omitted unset `env_optional` values.
- **Documented post-ROB-12 findings** (`#806`). Noted in `docs/mcp-distribution.md` that Pi interprets `.pi/mcp.json` `timeout` in seconds (while canonical recipe presets keep `30000` ms) and in `catalog/recipes/plan-build-flow/README.md` that `mode = "odd"` still renders the pinned `Default artifact store` line in `AGENTS.md`.
- **Mode-conditioned spec references** (`#785`). Conditioned `openspec/specs` references by execution mode in `plan-build-flow` docs.

### Breaking / Migration Notes
- **Trello `board_id` format (`#804`):** The official Trello Remote MCP (`https://mcp.trello.com/v1`) requires an 8-character shortLink, a Trello board URL (`https://trello.com/b/<shortLink>/...`), or a board ARI (`ari:cloud:trello::board/workspace/<workspaceId>/<boardId>`). Bare 24-hex legacy objectIds are rejected by validation; update `[recipes.tracker-flow.config] board_id` accordingly.
- **Automatic `ai-specs sync` recipe migrations:**
  - `[recipes.trello-mcp-workflow]` → `[recipes.tracker-flow]` with `provider = "trello"` (preserves other keys, renames `[[bindings]] recipe`, moves `ai-specs/recipes/trello-mcp-workflow/` overrides when target does not exist; fails closed on conflicts; no cross-provider board/card migration).
  - `[recipes.git-pr-flow]`, `[recipes.gitlab-mr-flow]`, and `[recipes.bitbucket-pr-flow]` → `[recipes.vcs-flow]` with the corresponding `provider` (preserves `base_branch` and `expected_owner`; refuses non-table entries).
  - `[recipes.playwright-mcp]` → `[recipes.playwright-ui-flow]` with `mcp = true` (refuses conflicting `mcp` config or disabled target).
  - `[recipes.session-context]` is automatically removed from `ai-specs/ai-specs.toml` with a notice because `session-bootstrap` and `context-precedence` are now core bundled skills.
- **`jinna-mcp-recipe` credentials (`#801`):** Replaced the stdio `jinna` CLI and `OPENPROJECT_API_TOKEN`/`OPENPROJECT_AUTH` with OpenProject's native HTTP OAuth MCP using `OPENPROJECT_BASE_URL`, `OPENPROJECT_OAUTH_CLIENT_ID`, and `OPENPROJECT_OAUTH_CLIENT_SECRET`. Stale `mode` keys are ignored on sync.
- **Bitbucket provider (`#803`):** Migrated to Atlassian Remote MCP v2 (OAuth 2.1 DCR); legacy PHP `bb-cli` is no longer accepted.

## [0.33.1] — 2026-12-10

### Fixed
- The CLI-managed MetaMCP compose sets `restart: unless-stopped` on the app and postgres services, so a
  gateway written by `ai-specs gateway up` (or `--recreate`) comes back after Docker restarts.

## [0.33.0] — 2026-12-10

### Upgrade notes
Projects whose managed mcp-gateway runs `vault-canonical` under `runtime = "container"`: run
`ai-specs gateway up --recreate` once (the gateway is recomposed in place, the database and its
credentials are kept) so the compose gains the verified linux CLI and the vault directory mounts;
until then `ai-specs sync` holds the server and names the missing mount.

### Added
- Managed mcp-gateway under `runtime = "container"` now runs CLI-served stdio
  servers whose command is the bare `ai-specs` (e.g. `vault-canonical`'s
  `ai-specs mcp vault-fs`): `ai-specs gateway up` installs the verified linux
  CLI artifact of the running version (`ai-specs-linux-<arch>`, sha256 checked
  against the installed `bin/SHA256SUMS` trust root) mounted read-only at
  `/usr/local/bin/ai-specs`, and mounts the server's `CANONICAL_VAULT_PATH`
  directory read-write at the same path. It refuses — without rewriting the
  compose or calling docker — when the artifact cannot be
  installed/verified, an existing cached artifact is unverified, or the vault
  directory does not exist; sync holds such a server (naming the missing
  mount) instead of registering it, keeping any existing registration.
  Projects without a managed CLI server get a byte-identical compose.

### Fixed
- The managed-gateway compose now publishes the scheme's default port when the
  configured URL has none (`http` 80, `https` 443, instead of always 12010): a
  portless `http://localhost` (or explicit `:80`) publishes `127.0.0.1:80:12008`
  with `APP_URL`/`NEXT_PUBLIC_APP_URL` rendered as `http://localhost`. An explicit
  non-80 port renders byte-identically to before — the default
  `http://127.0.0.1:12010` keeps `APP_URL: http://localhost:12010`. `*.localhost`
  hosts are not treated as local by this change.
- `ai-specs gateway up --recreate` regenerates the compose of a live gateway and
  restarts it with `docker compose … up -d` (only changed services recreate; the
  named pgdata volume and persisted compose secrets are kept), after running the
  same validations as a fresh install — a refusal leaves the compose untouched
  and runs no docker. Without `--recreate`, an answering gateway is still left
  untouched.

## [0.32.0] — 2026-12-09

### Upgrade notes
Projects with the managed mcp-gateway now default to `runtime = "container"`: run `ai-specs sync` and
read its warnings. A stdio server the dockerized MetaMCP cannot run (a host binary without a verified
linux artifact, `docker run`, or a command missing from the image) is reported and held instead of
registered. If MetaMCP runs directly on this host, set `[recipes.mcp-gateway.config] runtime = "local"`.

### Added
- The managed mcp-gateway declares where MetaMCP runs: `[recipes.mcp-gateway.config] runtime =
  "local" | "container" | "remote"` (default `container`). Sync checks every stdio server against it
  and holds an incompatible one with a message naming the server, its kind and the runtime, instead of
  registering a command that fails inside the gateway (a host Mach-O path, `docker run`, or a command
  the MetaMCP image does not ship). A held server is never created, updated or deleted. Under
  `container`, `ai-specs gateway up` installs the managed provider's verified `linux-<arch>` artifact
  for the host binary's release tag and the generated compose mounts it read-only over the host path,
  with `platform: linux/<arch>`. An invalid runtime is reported by `sync`, `gateway up` and `doctor`.
- `[recipes.mcp-gateway.config] image` runs the managed gateway on another MetaMCP image (for example
  one built locally with the OAuth UI fix). It is used when present locally and pulled otherwise; empty
  keeps the pinned image and the previous behavior.

### Fixed
- `gates premerge` (R-a) no longer blocks a pure canonical spec move between a superproject and a
  submodule under `artifact_scope = "subrepo"`: a spec the superproject deletes is paired with an
  addition of the same bytes in the committed diff of a checked-out submodule whose pointer the PR
  moves (and the other way round). A changed byte, a submodule that is not checked out, or a deletion
  with no counterpart still blocks.

## [0.31.1] — 2026-12-09

### Changed
- Documentation now points to `ai-specs migrate` where a user looks for it: the README command table,
  the `harness-lifecycle` skill, and the plan-build-flow recipe's execution-mode section (setting `mode`
  alone moves no artifact). The `docs/recipes-catalog.md` signature gains `--dry-run` and `--answers`,
  and the OpenSpec config fragment no longer names the nonexistent `ai-specs sdd enable`.

## [0.31.0] — 2026-12-08

### Upgrade notes
Run `ai-specs sync` in each project to materialize the bundled `harness-migrate` skill and the refreshed
skill texts; until then `ai-specs doctor` reports the `harness-migrate` bundled skill as missing.

### Added
- `ai-specs migrate --to odd|sdd` migrates a project's planning artifacts between OpenSpec (SDD) and
  ODD + plan-build-flow, in both directions. It only shows the plan by default; `--apply` writes it and
  `--json` gives the agent-facing output. Canonical specs and the archive are copied byte for byte,
  `tasks.md` and the ODD plan round-trip with their checkboxes, and content with no direct target is
  kept under `## Migrated from OpenSpec` and restored on the way back. Reconciliation questions are
  asked by the CLI (`questions[]`, answered with `--answer <id>=<option>` or `--answers <file>`) and a
  recommendation is shown, never assumed. Exit codes: `3` unanswered questions (nothing written), `1`
  refused, `2` usage, `0` plan, applied or `nothing to do`. It never deletes: the previous tree moves to
  `<git-common-dir>/ai-specs/migrate-backup/`, and a failed write rolls back.
- The bundled `harness-migrate` skill drives that migration: doctor, plan, the CLI's questions,
  approval, `--apply`, verification and report.
- `ai-specs doctor` warns `tracker-ledger` when the manifest enables a tracker recipe but the tracker
  witness records `unbound`, so the ledger records nothing; `changes status` adds a `warning:` line and a
  `witness` fact in its JSON.

### Changed
- The declared integration branch owes no tracker item: the tracker gate allows it at every checkpoint
  (`integration-branch`), `changes tracker` reports `owed: nothing (integration branch)`, and `--link`,
  `--skip` and `--decide` are refused there with exit 2 instead of being dropped.
- Agent-facing texts that apply to both execution modes no longer name the OpenSpec tree.

### Fixed
- An ai-specs project with its own manifest but no repository of its own, inside another project's work
  tree, no longer writes the enclosing repository's tracker witness, hooks or ledger. `sync` warns and
  writes no witness, and the ledger write verbs refuse before any IO (exit 2; `changes workstream`
  exits 1).
- A pure move of a canonical spec between `odd/specs/` and `openspec/specs/` (same content) is no longer
  refuted as a promotion bypass (R-a). A changed byte, a copy, a symlink or a submodule still blocks.

## [0.30.7] — 2026-12-04

### Added
- Recipes can declare an optional environment variable (`env_optional` on `[[provides.mcp]]`).
  `ai-specs doctor` no longer warns `missing/empty in ai-specs.env` for it and `configure-recipes`
  no longer asks for a value.
- `ai-specs doctor` counts the MCP servers that enabled recipes contribute, and runs the per-agent
  MCP configuration check for them.
- `ai-specs doctor` warns `harness-env-perms` when `ai-specs.env` is accessible beyond its owner, and
  names the `chmod 600` fix without changing the file itself.

### Changed
- The test suite is Go and shell only. `tests/run.sh` and `tests/validate.sh` no longer invoke Python:
  the parity corpus runs as a Go runner over the same 70 frozen goldens, the remaining CLI modules
  (tracker, plan-build, provider recipes, install, upgrade, launcher, hub, behavior) are ported, and
  the per-package Python oracle drivers are gone.
- `ai-specs.env` is written atomically: an owner-only temporary file in the same directory is renamed
  into place, so new values are never reachable through an older, looser mode. A symlinked file stays
  a symlink and its resolved target receives the contents.
- `tests/validate.sh` checks `gofmt` across the whole root module, not only the nested gate module.
- The qodana SARIF filter ships as a small Go program inside the skill instead of a Python script.

### Fixed
- The worktree gate could be bypassed by four write shapes: `perl -pi`, `perl -i.bak`,
  `sed -ni`/`--in-place`, and `cp`/`mv`/`install`/`ln` with `-t`.
- The premerge guardian demanded `bin/SHA256SUMS` for files inside a nested Go module, which
  `go:embed` cannot embed. It exempts them now, and adding or deleting a `go.mod` under an asset root
  is itself an asset change.
- `README.md` no longer claims the test suite is Python.

### Removed
- The legacy `openspec/` tree and the last Python oracle layers (`tests/parity/`, `tests/behavior/`
  and the per-package `*_ref.py` drivers).

## [0.30.6] — 2026-12-03

### Added
- `ai-specs changes archive` archives a change locally *before* the pull request instead of at merge
  time, and `ai-specs changes prepush` proves the archive is in place before a push. In ODD mode the
  archive keeps only its manifest, and the change's plan carries the merge proof.
- `ai-specs doctor` warns when an odd-mode repository still carries an `openspec/` tree.
- ODD mode carries no tier: `gates premerge` grades the spec artifacts and the objective refutations
  only.

### Changed
- The test suite no longer depends on Python for the layers ported so far. The black-box CLI tests,
  the catalog and contract reads, the recipe lifecycle, `recipe add`/`configure`, `recipe
  materialize`, and the whole interactive layer (`init` TUI, hub TUI, the `recipe add` dependency
  gates) now run on a Go harness: one binary per package, temp roots resolved through
  `EvalSymlinks`, and a real pseudo-terminal with no third-party dependency, proven on darwin and
  linux/amd64.
- `tests/run.sh` runs every phase even when an earlier one fails and reports once at the end, instead
  of aborting at the first failure.
- The canonical specs and the catalog docs were reconciled with the code across the tracker, vault,
  VCS, worktree, sync, render, lock, release, env, agent-target, external-dirs, recipe-core, skills,
  literacy, context and plan-build domains.
- The flow docs scope `depth` and tier vocabulary to openspec, because ODD grades no tier.

### Fixed
- The worktree gate installed its git hooks non-executable (`0o644`), so git never ran them; the
  actuator installs them executable instead of the asset being patched around.
- The parity corpus now reads zero in both gate modes, and the two defects it found are fixed: a
  doctor false `stale-override` WARN and the hook mode above.
- The recipe schema oracle (`internal/schema/testdata/schema_golden.json`) is regenerated from the Go
  parser after the Python driver was retired with `lib/`; `TestGoldenEncodingIsCanonical` pins the
  committed bytes.
- `sync` backs up a retired launcher before removing it instead of deleting it under the user.
- Manifest values that used to fail much later are rejected at the boundary.

### Removed
- The `pr-gate` GitHub workflow. Its `pull_request_target` event began returning `startup_failure`
  with zero jobs, and moving it to `pull_request` would have handed the workflow file to the
  candidate and weakened the boundary it existed for. The grade now runs locally with the evaluator
  built from the branch the change merges **into**.
- The repository's own `openspec/` tree in ODD mode, replaced by `odd/changes` and `odd/specs`.

### Testing
- Encargo 12 (`suite-go`): nine batches retired 29 Python files (106 → 77) and 8,628 Python lines
  (42,432 → 33,804). `internal/blackbox` holds 314 tests plus the PTY harness, and the remaining
  Python suite runs green under the new `run.sh`.

## [0.30.5] — 2026-12-02

### Added
- The opt-in `mcp-gateway` catalog recipe: one standard `[mcp.<server_name>]` http entry for an MCP
  gateway, computed from the recipe config and rendered by the normal per-agent renderer. Providers
  live in one table — Executor (local, cloud, self-hosted through `custom`), Composio and MetaMCP —
  and each row carries its own auth header, because Executor wants `Authorization: Bearer` while
  Composio wants `x-consumer-api-key`. Nothing is enabled by default and no credential value ever
  reaches the manifest or a generated file.
- `mode = "managed"` for that recipe: at sync the CLI registers the project's `[mcp.*]` servers in a
  MetaMCP gateway as `<project>-<name>`, resolves `${VAR}` env references to their values so the MCPs
  run inside the gateway with the harness environment, reconciles the project namespace and endpoint,
  deletes the servers the manifest no longer declares, and leaves every agent with only the project
  endpoint. Servers an operator registered by hand are never created, modified or deleted.
- `ai-specs gateway up`: when managed mode's local URL answers nothing, install and start a MetaMCP
  the CLI owns (pinned image, own compose file under `<AI_SPECS_HOME>/metamcp/`, generated
  credentials), create the administrator and the endpoint API key through the API, write the values
  into `ai-specs.env` without overwriting what is already set, and offer the first sync. A gateway
  that answers is left alone, a remote URL is never installed over, and the recipe wizard offers the
  same command while `doctor` names it when the gateway is unreachable.
- `ai-specs specs migrate-to-odd [--root <dir>] [--domain <name>]... [--dry-run]` renames canonical
  spec domains from `openspec/specs/` to `odd/specs/` as a pure rename. It requires plan-build-flow
  `mode = "odd"`, is idempotent, refuses on a domain present in both trees without moving anything,
  and reports the remaining live references to `openspec/specs`.

### Changed
- The canonical specs of this repository live in `odd/specs/`: 52 domains moved out of
  `openspec/specs/` as a pure rename, so promotion, parity and the refutations read one tree.
- The pre-merge gate gained `R-c`: a branch that changes a project-declared embedded asset tree
  without regenerating the declared checksum file is blocked at pull-request time, with the fix in
  the message. That is the failure which left three tags earlier in December without assets.

### Fixed
- `specs promote`'s composer split requirement offsets out of the normalized canonical text and then
  sliced the raw text with them: text whose normalization lengthens (invalid UTF-8) panicked, and text
  it shortens was edited in the wrong place. It now normalizes once.
- The `MODIFIED … has no canonical spec to modify` blocker names the canonical tree of the active
  mode instead of always claiming `openspec/specs`.

## [0.30.4] — 2026-12-01

### Fixed
- `bin/SHA256SUMS` is regenerated. `#653` changed `catalog/recipes/worktree-flow/gate/ledger/store.go`,
  and the CLI embeds the `catalog/` tree, so the published binaries changed bytes while the trust
  root still listed the `v0.30.1` digests. The `v0.30.3` release therefore passed every build job and
  failed the checksum gate, leaving that tag without assets. The file's own header already required
  regenerating it in the same commit as any embedded-asset change; that rule now holds.
- The ledger lock fix from `#653` ships here: the store lock waits on a 2 s wall-clock budget instead
  of five 20 ms attempts, still bounded and still failing closed with `ErrLockTimeout`. DW3's
  "writes are rare" premise no longer held: the store now also carries decisions, tracker state,
  targets and cleanup, and several worktrees share one git common directory.

## [0.30.3] — 2026-12-01

### Fixed
- The worktree gate's ledger store lock waits on a 2 s wall-clock budget instead of five 20 ms
  attempts. A contended writer could exhaust the old ~100 ms budget while another holder was inside
  the critical section (two loads, a backup pass, an `fsync` and a `rename`), which failed the
  `v0.30.2` release CI with `ledger: store lock timeout` and left that tag without assets. The wait
  is still bounded and still fails closed with the same error; only the budget changed. DW3's
  "writes are rare" premise no longer held: the store now also carries decisions, tracker state,
  targets and cleanup, and several worktrees share one git common directory.

## [0.30.2] — 2026-12-01

### Changed
- The repository's own `ai-specs/` project is synced with `0.30.1`: the lock records the
  released CLI instead of `0.29.0`, and the regenerated managed `.gitignore` block now
  carries `.ai-specs/`.
- `plan-build-flow`'s canonical spec lives in `odd/specs/`, like `tracker-ledger` and
  `worktree-flow`. Its pending deltas are promoted there (37 requirements) instead of
  forking the domain, and `openspec/specs/plan-build-flow/` is gone.

## [0.30.1] — 2026-12-01

### Fixed
- The `changes status` test fixture pinned its repository's initial branch, so the
  suite no longer depends on the machine's `init.defaultBranch`. It passed where that
  value is `main` and failed where it is `master`, which is why the `0.30.0` release
  build produced no assets: this release carries the same changes plus that fix.

## [0.30.0] — 2026-12-01

### Added
- `[project].artifact_scope = "root" | "subrepo"` (default `"root"`, unchanged
  behavior): under `monorepo-submodules`, `"subrepo"` makes the ODD artifacts
  (`odd/tasks`, `odd/changes`, `odd/specs`) live in the repository the session runs
  in while `ai-specs.toml` stays central and is discovered from the superproject.
  The superproject then owes no plan or change for its own docs and config work,
  `ai-specs sync` scaffolds an empty `odd/` in each subrepo target without copying
  any spec, and `ai-specs changes status` notes (and reports in `--json`) the same
  change name in a sibling subrepo without ever blocking. `ai-specs doctor` reports
  an unknown value (`artifact-scope`, ERROR, resolved to `root`), subrepos without
  `odd/` (`artifact-scope-scaffold`) and change artifacts a superproject still holds
  (`artifact-scope-migration`); there is no mover command, so
  [`docs/artifact-scope.md`](docs/artifact-scope.md) is the step-by-step runbook.
- `ai-specs changes status --root <repo> [--json] [--explain] [--ledger
  worktree|plan|tracker]`: a read-only view of what the worktree is, what it owes and
  what it can do next, composed from the worktree, plan and tracker ledgers without
  writing any of them. Phases are `integration`, `cleaned`, `merged`, `planned`, `open`
  and `workstream`; exit 0 resolves a phase, 2 means the write verdict refuses the
  step, 3 means a fact the phase needs is unknown. Every fact names its source, and a
  fact git or a ledger cannot answer is reported as unknown, never as false. The
  review receipt is read from `gentle-ai review assess` (`$GENTLE_AI_BIN` or `gentle-ai`
  on PATH) and never decides the exit.
- `ai-specs changes next --root <repo> [--json]`: the one next step, the checkpoint the
  phase is heading to and its posture, then every blocker and every advice line, with
  the same exits as `changes status`.
- `ai-specs changes target --root <repo> [--set <branch> [--reason <text>]] [--json]`:
  records the branch this worktree's changes integrate into, inferred from where git
  recorded the branch was cut from and overridden only by `--set`. `changes status`,
  `changes next`, the local merge proof and `worktree-cleanup` read that one recorded
  fact, so an epic's branches integrate into the epic instead of into the line the
  epic itself integrates into.
- `ai-specs changes tracker --root <repo> [--checkpoint <name>] [--link <item-id>
  [--url <url>]] [--skip] [--decide <choice>] [--json]`: records the tracker answer
  once — the provider item the agent created, the decline, or one reconciliation
  decision — and reports the provider, mode, item and verdict, with the fact-based
  recommendation on a disagreement. The provider's card/item stays the agent's job;
  the CLI only records the link. A worktree that is not a change reports
  `owed: nothing (workstream)` and writes nothing.
- Postures and the merge-time refutations. `R3` (the product diff is over the size or
  module threshold), `R4` (a path declared in `high_risk_paths` is deleted) and `R5`
  (the plan declares an `S#` without verification evidence) are advice by default and
  never change the exit. A project opts into refusal per checkpoint with
  `[recipes.plan-build-flow.config] require = ["merge"]`, and adjusts the CLI defaults
  (`lines = 1000`, `modules = 5`) with `risk_thresholds = { lines = N, modules = M }`.
  A workstream has no checkpoint, so no posture applies to it.
- The root `.gitignore` block `sync` manages now ignores `.ai-specs/`, where the plan
  ledger's predecessor file (`.ai-specs/plan-ledger.jsonl`) and its one-shot copies live,
  so a consumer project never sees them as untracked.
- `ai-specs changes workstream` names a `product_exclude` it could not read on stderr,
  once, as `changes workstream: note: …`, the way `changes status` already did.
- `tests/scenarios/change_status_flow.sh`: a real-flow scenario for the composed flow —
  status/next, postures, the workstream, tracker modes and an epic's integration target.

### Changed
- The tracker `ledger_mode` is one provider-generic vocabulary, `always|ask|off`
  (`warn` is the deprecated report-only value), with `ask` as the default once a
  tracker is enabled. `off` now resolves from `TRACKER_LEDGER_MODE` and from
  `[recipes.<tracker>.config] ledger_mode` (before it existed only through the
  legacy `gate_mode`), and a stamped legacy `warn` no longer pins the posture: a
  project with no explicit mode now asks instead of reporting. Without a terminal
  an ask informs and continues, naming `ai-specs changes tracker --link`/`--skip`;
  a disagreement prints the six decisions and the recommended one, and the chosen
  decision is recorded once instead of re-asked. A worktree that is not a change
  is never asked for a tracker item.
- The ledger note for rows an older ai-specs wrote differently now names the file
  that answers.

- **Breaking:** the production scope is no longer a folder list. Product is every
  path the write gate grades outside the planning trees `odd/` and `openspec/`, minus
  the project's own exclusions in `ai-specs/ai-specs.toml`:
  `[recipes.plan-build-flow.config] product_exclude = ["<glob>", …]` (path globs,
  `**` allowed; a malformed value is reported and excludes nothing). One predicate
  decides for the write gate, the workstream discriminator and `changes status`.
- `tracker-card-gate` relays ledger store notes on stderr and reports the real error
  of a refused bind instead of the note printed before it.
- Reading the plan ledger no longer writes the checkout's creation token; only a
  recorded decision does.
- **Breaking:** `tracker-card-gate` takes its apply-start trigger from the same
  product predicate: `TRACKER_CARD_GATE_PATHS` and its `lib catalog bin src` default
  are retired.
- **Breaking:** the change↔item link is the ledger row `ai-specs changes tracker
  --link` records. A `## Tracker` section in `proposal.md`, `tasks.md` or the ODD plan
  no longer binds the item, no longer triggers an advisory, and no longer feeds the
  code or git side of the tracker evidence.

### Removed
- **Breaking:** `ai-specs changes start --none` (deprecated and inert since 0.28.0) is gone; it is
  now an unknown `changes` subcommand. A change that owes no plan declares nothing,
  the tier is inferred; a worktree that is not a change is `ai-specs changes
  workstream [--reason <text>]`.
- The host checkpoint alias `tracker-card-gate --checkpoint archive-close` (and
  `--stage pre-archive`): the host grades `pre-merge`, and the item closure is
  recorded by `ai-specs worktree-cleanup` after the merge. The ledger checkpoint
  `archive-close` and its history rows are unchanged.
- **Breaking:** the retired `plan-build-flow/hooks/plan-build-gate.sh` shell host, which still refused
  a production write with no plan and advised the removed `changes start --none`; the
  hook is served by `ai-specs plan-build-gate`.
- The retired `worktree-flow/hooks/worktree-gate.sh` launcher source; both hooks were
  already served by the CLI. `WORKTREE_GATE_BIN` and `WORKTREE_GATE_VERIFY`, which only
  that launcher read, are dead.

### Upgrade notes
- `PLAN_BUILD_GATE_PATHS` is retired and the default `src lib catalog` list is gone:
  a change that touches only `internal/`, `cmd/`, `docs/` or `tests/` is now a change,
  and the write gate treats those writes as production. A project that relied on the
  narrower list moves the paths it wants out of scope to `product_exclude`.

## [0.29.0] — 2026-11-27

### Changed
- The flow ledger is now one versioned file with a section per capability
  (`worktree`, `tracker`, `plan`) instead of one record mixing lifecycle and
  tracker state. A close lands in the worktree section and nowhere else; a
  binding, an opt-out and an adjudication land in the tracker section; the plan
  section waits for its own store. Every read and write still goes through the
  CLI entrypoint, and the reported item keeps its exact stdout shape.
- Reading a ledger written by an older binary migrates it in memory and rewrites
  the file as version 2 on the first write, keeping a one-shot backup of every
  predecessor. Rows, opt-outs and terminal closes from both the pre-split store
  and the `ledgers/tracker.json` an intermediate build wrote are absorbed, and
  the newest form wins.

### Upgrade notes
- **A binary older than this release stops reading the ledger once this release
  writes it** (it reports `unsupported store version 2`). Writes from the old
  binary are refused without damaging the file, grading falls back to its
  inherited fail-open posture, and its `worktree-cleanup` can no longer close a
  merged worktree row. That is the deliberate cost of one versioned file with a
  per-capability layout, so this change ships with its release immediately: run
  `ai-specs upgrade` everywhere the merge hook runs before the next merge.

## [0.28.0] — 2026-11-27

### Added
- `ai-specs changes workstream --root <root> [--reason <text> | --end] [--json]`
  reports whether a worktree is a change or a workstream, and records the
  explicit decision for the case the facts cannot separate (an audit, an
  exploration, a spike, a review). A workstream owes no plan, no tier, no tracker
  item and no archive. The declaration lives in `.ai-specs/plan-ledger.jsonl`, is
  append-only, is refused when the worktree carries a plan or a delta, and
  `--end` returns the worktree to the facts.

### Changed
- The write gate infers the change tier from the artifacts the change carries
  (no plan and no delta = `none`, either one = `light`, both = `standard`) and
  refuses only a proven refutation: a canonical-spec edit without a delta (R1),
  or a declared high-risk path without its evidence (R2). A worktree that is not
  a change is classified from facts — product-path divergence, committed or not
  yet committed — instead of from a declaration.
- `ai-specs changes start --none` is deprecated and records nothing the gate
  reads. It still runs for one version and points at `changes workstream`.

### Fixed
- The gate now sees a product file the branch never added, so an untracked
  product change can no longer be mistaken for a workstream.

## [0.27.1] — 2026-11-26

### Upgrade notes
If `ai-specs version` reports `unknown`, or `ai-specs upgrade` refuses with
"does not match the expected global path", that install predates this fix and
cannot upgrade itself: re-run the installer once, then sync each project.

```bash
curl -fsSL https://raw.githubusercontent.com/parada1104/ai-specs-cli/main/install.sh | bash
ai-specs sync
```

### Fixed
- A fresh install resolves its own data home. `install.sh` installs a real
  binary at `~/.local/bin/ai-specs` while the data home stays `~/.ai-specs`, and
  the resolver trusted the binary's parent directory blindly, so without
  `AI_SPECS_HOME` the CLI resolved `~/.local`: `ai-specs version` printed
  `unknown`, `init`/`sync` could not find their templates, generated hooks baked
  a `dist/` path that did not exist (and failed open), and `ai-specs upgrade`
  refused to run. The resolver now verifies that guess and falls back to
  `~/.ai-specs`; a `VERSION` file counts only when it holds a single version
  field, so a `dist/VERSION` cache stamp is never mistaken for a home.

## [0.27.0] — 2026-11-26

### Upgrade notes
Run `ai-specs sync` in each project. The CLI now serves every recipe runtime
piece, so the next sync **removes** the files it used to materialize:

- `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` (a lock-recorded copy
  is pruned; a copy with no record is left in place and `ai-specs doctor` reports
  it as a stale launcher with `rm <path> && ai-specs sync`);
- `ai-specs/recipes/worktree-flow/overrides/bin/worktree-cleanup.sh` (removed
  even when you edited it, with one notice — it is not a user-owned surface);
- `ai-specs/recipes/vault-canonical-store/bin/vault-fs-mcp.sh`;
- every `ai-specs/recipes/<id>/README.md` written by an earlier sync, and any
  recipe directory that removal leaves empty.

What replaces them is the CLI itself, reached from the hook wiring sync renders:
`ai-specs worktree-gate --hook <id>`, `ai-specs worktree-cleanup`,
`ai-specs mcp vault-fs`, `ai-specs tracker-card-gate` and
`ai-specs plan-build-gate`. Recipe docs stay in the installed CLI's catalog
(`catalog/recipes/<id>/README.md`); `ai-specs recipe init <id>` prints the
recipe's init brief.

Two cases need a decision:

- **A hand-written `[mcp.vault-canonical]` in `ai-specs.toml` that points at the
  old wrapper.** Sync keeps `vault-fs-mcp.sh` and its lock record while any
  manifest string still mentions it, and prints how to migrate: replace the
  entry with `command = "ai-specs"` and `args = ["mcp", "vault-fs"]`, then run
  `ai-specs sync` again to retire the script.
- **A project synced from a custom CLI home** is pinned to that install: the
  rendered hook commands name its absolute `dist/ai-specs`, so reinstall there
  and run `ai-specs sync` to re-pin. A hook whose CLI is gone exits `0` (fail
  open) with one stderr warning.

Hook policy now comes from the per-project sync snapshot
(`cache/projects/<key>/runtime.toml`), not from `ai-specs.toml`: a `gate_mode`,
`gate_scope`, `repo_topology`, `worktrees_dir` or `integration_branch` edit takes
effect on the next sync. `.git/hooks/post-merge` is regenerated on every sync as
one `exec ai-specs worktree-cleanup` line — it is no longer an override, so a
hand-written hook there is replaced.
`.git/hooks/post-checkout` follows the same rule with one difference: a hook that
is not managed by ai-specs is **preserved** (with a one-line notice), because that
hook was never ours to claim. `--refresh-gates` still refreshes a
materialized hook after backing up its previous bytes, but it no longer owns any
gate hook: it neither rewrites nor removes a stale launcher.

### Added
- **Provider-independent cleanup triggers.** `.git/hooks/post-checkout` runs
  `ai-specs worktree-cleanup --if-integration`, so a pull request merged or
  squashed on the hosting provider cleans up and closes its tracker-ledger row
  when the integration branch is checked out after a fetch — a boundary
  `post-merge` never sees. Both generated hooks probe the verb (the
  `post-checkout` one also the option) and print one actionable line instead of
  doing nothing when the installed CLI is older than the hook that calls it.
- **The tracker ledger fills itself in.** `apply-start` binds the provider card the
  change evidence names — `openspec/changes/<slug>` first, then the branch's ODD
  plan `odd/tasks/<feature>.md` — so both planning modes register automatically.
  A change document that exists without a `## Tracker` section gets a strong
  advisory naming the file, and a grade that refuses to produce a verdict is
  reported instead of disappearing.
- **`ai-specs worktree-cleanup`** — the post-merge cleanup sequence (merged
  worktree removal, remote branch deletion plus verification, local branch
  removal, then the base fast-forward) reads the sync snapshot and fails closed
  (exit 2, nothing deleted) when the project has no snapshot.
- **`ai-specs mcp vault-fs`** — serves the vault filesystem MCP with the same
  `CANONICAL_VAULT_PATH` validation and the same pinned `npx` package as the
  retired wrapper. The generated MCP entry is `command: ai-specs`.
- **`ai-specs tracker-card-gate`** — the Tracker gate in both modes: the
  pre-tool-use hook and the direct `--root <root> --checkpoint
  pre-merge|archive-close [slug]` host.
- **`ai-specs plan-build-gate`** — refuses production writes until the active
  change folder holds a plan (`tasks.md`), and answers `--help` and usage errors
  in argv like every other verb.
- Doctor reports a stale materialized gate launcher, and the retired cleanup
  override, as advisory WARNs with copy-pasteable fixes.

### Changed
- **The merge strategy is the caller's choice.** The provider merge skills no
  longer hardcode `--squash`, and the generated brief says when `git branch -d`
  suffices and when a squash or a rebase needs `-D`.
- **The plan-build execution mode is declared config.** `[recipes.plan-build-flow.config]
mode` now belongs to the recipe schema (`auto | odd | openspec`, absent means
`auto`), so a project manifest that declares it is honoured without being
reported as `unknown config key 'mode' (ignored)`, and
`ai-specs recipe configure --set mode=odd` can set it.
- **Every recipe runtime piece is CLI-served.** Sync renders a shell command
  bound to the install that ran sync (`dist/ai-specs` first, `ai-specs` on `PATH`
  second), and writes no `.sh` file and no recipe `README.md` into the project.
  Only configuration overrides remain under `ai-specs/recipes/<id>/overrides/`,
  such as the Trello card templates.
- Doctor's gate-provenance check no longer asks about the three CLI-served gate
  scripts: a file at one of those paths is stale, which the `worktree-gate`
  check owns. Its other messages are unchanged.

### Fixed
- **The tracker-ledger grade is pure again.** Grading no longer persists a
  conflict snapshot, matching the documented contract that no grade of any
  checkpoint writes store state; the conflict still reaches the verdict.
- **`tracker evidence` keeps its contract.** An explicitly empty slug means "no
  scope" again, and a slug that names no change yields no evidence instead of
  returning the branch's other card.
- **A worktree-cleanup scope that looks like an option is a usage error.**
  `ai-specs worktree-cleanup --dry-run --submodule` used to consume `--submodule`
  as the scope value and run a real cleanup; `--dry-run` now never mutates.
- **`plan-build-gate` reads the changes directory literally.** A checkout whose
  path contains `[` or `*` no longer makes the gate treat a glob as the plan
  lookup, which refused every production write.

## [0.26.2] — 2026-11-22

First published release of the 0.26 line. The `v0.26.0` and `v0.26.1` tags exist
but were never released: their release workflows failed before publishing any
asset. Upgrading from 0.25.x replays the [0.26.0] upgrade notes below.

### Fixed
- **Concurrent `sync` runs no longer fail with `refuse to write ... sync.lock`.**
  The write-containment check reported a cache directory that another run was
  creating or removing at that moment as an unresolvable link, so the second
  run exited with `ERROR: cannot acquire sync lock`. Only an existing symlink
  that cannot resolve is refused now; every other containment refusal is
  unchanged.

## [0.26.1] — 2026-11-22 (tagged, not released)

### Fixed
- **The worktree gate's ledger contract test no longer depends on the host's
  `init.defaultBranch`.** Its fixture repository now starts on `main`
  explicitly, so the release workflow passes on runners whose git defaults to
  `master`.

## [0.26.0] — 2026-11-20 (tagged, not released)

### Upgrade notes
After upgrading, run `ai-specs sync` in each project to refresh hook launchers.
Until then, `worktree-cleanup.sh` fails closed with `no verified Go implementation available`;
the gate enforces only while its old cached gate exists, otherwise it warns and does
not enforce. Upgrade the CLI across the team together: an older CLI re-renders old
launchers and the tracked cleanup override flips between versions; the gate warns
and does not block when the CLI is too old. Customized `worktree-gate.sh` files
are preserved; refresh them with `ai-specs sync --refresh-gates`. Delete a
customized `worktree-cleanup.sh` override and run `ai-specs sync` to refresh it.
If you set `WORKTREE_CLEANUP_BIN`, unset it: the cleanup launcher now refuses to
run while it is set (exit 2, nothing deleted).

Upgrading from a pre-0.26 install takes two commands. The `ai-specs upgrade` you
run first is the older program: it fast-forwards the checkout and prints
`Upgraded: <old> -> 0.26.0`, but it cannot replace `$AI_SPECS_HOME/dist/ai-specs`.
Run any `ai-specs` command once more: the launcher checks the installed copy
against this checkout and, if it is not proven current, downloads the verified
0.26.0 binary (or rebuilds it with Go) and records
`<version> <sha256> <size>:<mtime>:<ctime>:<inode>` in `dist/VERSION`. If it
cannot (offline, no committed digest, no Go) it prints one line,
`ai-specs: warning: could not verify the installed binary for version <want> (<reason>); re-run install.sh or run 'ai-specs upgrade' to reinstall it`,
and keeps running the existing binary. `ai-specs version` after that second run
is the proof, not the `Upgraded:` line. A locally built CLI belongs in
`AI_SPECS_GO_BIN`, which the launcher never checks or replaces.

Agent links (`CLAUDE.md`, `.claude/skills`, ...) created before 0.26 are not
recorded as ai-specs'; when their agent is retired, sync keeps them and prints
one notice. Delete them yourself if ai-specs wrote them. MCP servers a pre-0.26
sync generated are adopted automatically when they still match what sync
renders; an edited one is kept and reported. Delete that entry and run `sync`
to regenerate it.

### Changed
- **The worktree gate ships inside the CLI.** Separate `worktree-gate` release
  assets, their checksum trust root, the standalone gate adapter, and
  `scripts/build-gate.sh` are retired. The launcher no longer uses the
  project-local pin or cached gate binary. `WORKTREE_GATE_BIN` remains available
  for the write gate; a set `WORKTREE_CLEANUP_BIN` no longer runs anything — the
  cleanup launcher aborts (exit 2, nothing deleted) and asks the caller to unset
  it to run cleanup through the installed CLI.
- **`sync` now removes what it generated when the source disappears.** A recipe
  removed or disabled in `ai-specs/ai-specs.toml` is unwired from every agent
  runtime (`.claude/settings.json`, `.cursor/hooks.json` and `.cursor/hooks/*.sh`,
  `.opencode/plugin/*.ts`, `.pi/extensions/*.ts`, `.omp/extensions/*.ts`), its
  files under `ai-specs/recipes/<id>/` (except `overrides/`) and its command
  copies are deleted. A hook dropped from a still-enabled recipe, or one whose
  event changed, is unwired and its shim replaced. An agent removed from
  `[agents].enabled` loses the instruction and skills links, command copies, MCP
  servers, hook wiring and shims ai-specs generated for it, and a skill dropped
  from a still-enabled recipe's `[provides].skills` is pruned from the recipe
  cache when the cache records it as copied by ai-specs (an existing cache
  records first and prunes from the next run; a hand-made copy is kept). Only what the lock records as ai-specs' is touched: user files and
  untracked copies survive (an untracked legacy command copy stays with one
  warning).
- **MCP servers merge per server.** `sync` adds, updates and removes only the
  servers it recorded for each target, so a user-added server survives and a
  server dropped from the manifest is removed even when no server remains. Codex
  `.codex/config.toml` gets its MCP tables inside one managed block; bytes
  outside the markers, and every comment, ordering and formatting choice, are
  left exactly as written. A block ai-specs did not record is refused instead of
  rewritten.
- **Recipe configuration is no longer replaced by a reconcile stamp.** When a
  recipe's declared value differs from the project's own
  `[recipes.<id>.config]` value, `sync` keeps the project value and exits 0 with
  one notice naming the recipe and the differing key and pointing at
  `ai-specs configure-recipes`. The notice repeats while the values differ. The
  configuration wizard that offers the change is a separate feature.
- **Stale lock records are pruned.** `sync` drops `[hooks]` records whose shim is
  gone, `[deps.*]` entries the manifest no longer declares, and `[managed.*]`
  entries whose recipe is retired and whose artifact is already absent.

### Added
- **Ownership records in `ai-specs/.ai-specs.lock`.** `[managed.*]` with
  `kind = "recipe-command"` (path → sha256 of the generated copy), `[hooks]`
  (generated shim → owning hook), `[mcp."<target>"]` (managed server name →
  rendered entry hash), `[mcp-block."<target>"]` (hash of the Codex managed
  block) and the existing `[deps.*]` hashes. These records, not file content, are
  what licenses a later deletion; the `[recipes.*]` and `[skills]` tables are
  read but never written.

### Fixed
- **`vault-canonical-store` sync vendors its kepano Obsidian skills again.** Upstream
  moved them to `plugins/obsidian/skills/<id>`, so the recipe's dep paths follow and
  sync stops failing with `SKILL.md not found`.
- **An unparseable hook or MCP JSON target is backed up and regenerated.** The
  exact bytes are copied to `<file>.bak` (or the first free `.bak.N`), sync warns
  naming the file and the backup, and then rewrites the file, so user content is
  never lost silently. Bare `NaN`/`Infinity` count as invalid JSON, and a recipe
  MCP document that contains them is refused with one error line instead of
  being written.
- **A real directory at `<agent>/skills` is refused, not deleted.** `sync` and
  `sync-agent` exit 1 with
  `    ✗ refuse to overwrite non-symlink: <path> — move or delete it so ai-specs can create the symlink`
  and leave the directory untouched; the legacy `rm -rf` is gone.
- **Every write and delete stays inside the project.** A symlinked agent
  directory is accepted when it resolves inside the project root and refused
  (rc 1, nothing written) when it resolves outside; a refused write never leaves
  a half-applied run, and a symlink cannot redirect a project or cache write
  outside the tree.
- **Containment also covers the CLI cache entries sync materializes.**
  A symlinked `<cache>/commands/<id>.md`, a recipe's `<cache>/.recipe/<id>/skills`
  directory and a `<cache>/backups` entry are refused before the first write
  (rc 1, `refuse to write`), so a recipe command copy, a bundled skill
  replacement and a `sync --refresh-gates` snapshot can no longer follow the
  link and write or delete outside the CLI home.
- **A disabled worktree-flow never cleans up.** `worktree-cleanup` checks the
  main checkout's manifest first: recipe disabled or absent exits 0 with
  `worktree-cleanup: worktree-flow is not enabled in <manifest>; nothing to clean`;
  a missing or unreadable manifest, or a bare repository, exits 2 and deletes
  nothing. A hook left behind by a disabled recipe can no longer remove
  worktrees or branches (JD-A-004).
- **An upgraded legacy install refreshes its launcher copy.** `bin/ai-specs`
  trusts `dist/ai-specs` only when its bytes are proven: a stamp binding the
  version to the binary's SHA-256 (re-hashed when size, mtime, ctime or inode
  change) or the committed digest in `bin/SHA256SUMS`. Otherwise it fetches the
  verified asset once; a failed refresh prints exactly one warning and runs the
  existing binary. `install.sh` writes the stamp, and `ai-specs upgrade` honors
  `AI_SPECS_RELEASE_BASE` (JD-A-005). Known limit: an in-place same-size
  rewrite with its mtime restored within the same second is not detected; the
  stamp is a cache, not a security boundary.
- **Retired agent links are deleted only when ai-specs created them.** A new
  `[links]` lock section records each link sync creates; links that already
  existed, or that predate 0.26, are kept with one notice (JD-B-001).
- **Pre-0.26 MCP servers are adopted, user servers are never overwritten.** A
  same-named server whose value is exactly what sync renders is recorded and
  managed from then on; any other is kept byte-for-byte, and the JSON notice
  says how to regenerate it (JD-B-002).
- **A retired agent's leftovers are pruned atomically.** Recorded command copies
  and links are re-checked before the first delete and again before each unlink;
  a refused or failed delete exits 1 with the project and lock byte-identical.

## [0.25.2] — 2026-11-16

### Fixed
- **`tracker evidence` rejects an invalid slug.** An invalid change slug exits 1 with
  `invalid change slug`; an empty slug or a missing change still exits 0. The outfile
  is written with mode 0600. (#551)
- **A launcher home without `VERSION` creates nothing and downloads nothing.** (#553)
- **`upgrade --dry-run` now fetches**, and both the dry run and the real upgrade use
  the explicit refspec `+refs/heads/main:refs/remotes/origin/main`. (#554)
- **`hook normalize-path --nul` keeps paths with tabs or newlines unambiguous.** The
  plan-build gate reads that output, with a tab-separated fallback, and still fails
  closed when `tool_name` is missing or empty. (#556, #557)
- **`skills add` only rolls back unusable vendors.** A failed sync removes the new
  registration only when the vendor contains no `SKILL.md`; a usable vendor stays
  registered when sync fails for another reason. Rollback rechecks the manifest
  immediately before restoring it, skips rollback if the post-append reread fails,
  and removes a newly created dep directory only when its `.deps` parent
  predated the add; a newly created parent is removed only if empty.

## [0.25.1] — 2026-11-15

### Upgrade notes
A 0.24.x install that was upgraded to 0.25.0 keeps a leftover `lib/` directory
that makes `ai-specs upgrade` stop with "Working tree is dirty" (`?? lib/`). If
you hit that, run `rm -rf "${AI_SPECS_HOME:-$HOME/.ai-specs}/lib"` and then
`ai-specs upgrade`, or re-run `install.sh`. Installs that go from 0.24.x
straight to this release are not affected.

### Fixed
- **A failed `skills add` no longer breaks every later `sync`.** `skills add` (and
  `add-dep`) registered the `[[deps]]` block and then ran `sync`; when the source
  could not be vendored (bad `--ref`, bad `--subdir`, unreachable URL) the block
  stayed in `ai-specs.toml` and every later `sync` failed on it until `skills
  remove`. The manifest is now restored when that sync fails (only while it is
  still exactly what the add wrote), a `.deps/<id>` the add did not create is never
  removed, and the exit code stays the sync's.
- **`doctor` flags a registered dep that was never installed.** A `[[deps]]` entry
  with no copy under `ai-specs/.deps/<id>` now gets a `WARN deps` line pointing at
  `ai-specs sync`; installed deps add no line.
- **A migrated install can upgrade again.** The removed Python runtime leaves
  `lib/_vendor` behind; the 0.24.x tree ignored it and the 0.25.x tree did not, so
  after the fast-forward it showed as an untracked leftover and `ai-specs upgrade`
  (even `--dry-run`) and `install.sh` refused the "dirty" tree. `/lib/` is ignored
  now, `install.sh` skips untracked files under `lib/` when checking for dirt, and
  the upgrade scenario test covers a second `upgrade` after the migration.
- **`doctor` no longer fails projects that have no tracker.** `ai-specs sync`
  always writes the ledger witness; an `unbound` one records that no tracker is
  configured, so it no longer puts the tracker ledger in play. Projects without
  `worktree-flow` (which never acquires a gate) used to get `ERROR tracker-ledger`
  and exit code 1 with advice that could not help. A bound or ambiguous witness,
  an enabled tracker recipe or an `openspec` tracking declaration still do.
- **Invalid input fails loudly.** An unknown agent in `[agents].enabled` no longer
  exits 0: the other agents still sync, then the run ends 1 with a summary. A
  non-list `[agents].enabled`, and a manifest without `[project]`, make `sync`
  exit 1 (before any write for the latter); `skills list` and `recipe list` exit 1
  on an unparseable manifest (`recipe list` now names the error).
- **Concurrent `sync` runs on one project no longer corrupt each other.** Four
  parallel syncs used to fail with raw `mkdir`/`unlinkat` errors in the shared
  cache; they are serialized by a lock under the project cache (a second sync
  waits up to 120 s, then exits 1). Not covered: standalone `sync-agent`, and
  different `AI_SPECS_HOME` values on one project.
- **A regular `CLAUDE.md` (or other instructions file) no longer stops the other
  agents.** The file is left untouched and the refusal now says what to do (move or
  delete it, then re-run sync); the remaining agents are synced and the run ends 1.
- **`help <unknown>` and `version <extra>` are rejected** with exit 2 instead of
  silently succeeding, and a leading UTF-8 BOM in `ai-specs.toml` is accepted
  instead of failing with a cryptic TOML error.

## [0.25.0] — 2026-11-14

### Upgrade notes
The first `ai-specs` command after `ai-specs upgrade` downloads and verifies the
native binary once (it needs network access); nothing else is required and
Python is no longer needed. Then run `ai-specs sync` in each project to refresh
the lock and the worktree-gate hook. If the download fails, re-run `install.sh`.

### Changed
- **Single Go binary (GO-20).** Every verb is served by the native `ai-specs`
  binary; `bin/ai-specs` is only a launcher. The Python and shell runtime under
  `lib/` is removed, `install.sh` and the production sync/doctor/recipe paths no
  longer require Python, and the worktree-gate bridge flags are retired.
- **Pi MCP config in the Go platform tables.** Pi's MCP servers render into
  `.pi/mcp.json` (Claude Code keeps `.mcp.json`), in both `sync-agent` and
  `doctor`.

### Fixed
- **Launcher self-heal.** `bin/ai-specs` acquires the native binary itself when
  `$AI_SPECS_HOME/dist/ai-specs` is missing: a SHA-256-verified release asset
  through the committed trust root, or a local `go build`. An `ai-specs upgrade`
  run from 0.24.x only fast-forwards the checkout and installs no binary, so
  every verb used to fail with `native binary not found`; the first verb now
  heals once and runs. An explicitly pinned `AI_SPECS_GO_BIN` is never replaced.
  See `docs/troubleshooting-launcher-self-heal.md`.

## [0.24.5] — 2026-10-18

### Upgrade notes
Run `ai-specs sync` in each project. `sync-agent` now renders declared MCP
servers for pi into `.pi/mcp.json`; until you sync, a project that declared MCP
servers but was synced for pi alone has no file pi reads, so its MCP servers stay
invisible (`ai-specs doctor` reports `mcp-pi .pi/mcp.json missing`). No action is
needed for Claude Code, whose `.mcp.json` is unchanged.

### Added
- **Go actuator bridges (GO-07–GO-10).** The recipe-config TOML writer core, the
  lock writer and copy actuator, the template actuator, and the runtime hook-gate
  actuator now run in Go behind a Python fail-open bridge, each with parity tests
  at its seam (#291, #292, #293, #294).
- **Go gate query migrations.** Orphan planning and application, resolved-config
  projection, managed-override classification, tag-conflict planning, the
  `merge_config` decision, primitive-conflict resolution, reconcile stamps,
  capability bindings with the tracker witness, mode resolution, and the Plan
  Build topology proof now resolve in Go (#274–#290).
- **`qodana-pr-review` skill.** PR-mode Qodana scan that reports only problems new
  relative to `development` before a pull request opens (#320).
- **Jinna capability baseline.** Provider capability baseline and entrypoint
  parity coverage (#271).
- **Stale review-candidate cleanup skill.** Conservative sweep for orphaned native
  review candidate views (#273).

### Changed
- **Tracker ledger is advisory.** The provider-backed ledger no longer gates
  work; grading stays pure and the local lifecycle writers remain
  provider-write-free (#272).

### Fixed
- **Pi MCP config target.** `sync-agent --pi` now renders `[mcp.*]` entries into
  `.pi/mcp.json` instead of the root `.mcp.json`. Pi resolves project MCP
  servers from `.pi/mcp.json` (project config dir) only, so a project synced for
  pi alone got a config file pi never read and every declared MCP stayed
  invisible. The root `.mcp.json` remains Claude Code's target and is unchanged.
  `doctor` mirrors the new path, so a project synced before this fix reports
  `mcp-pi .pi/mcp.json missing` with the `ai-specs sync` guidance (#379).
- **Advisory hardening (C1–C5).** Bridge advisories and template-guard parity
  mirrors, TOML writer envelope/dedup/bounded coverage, hook relative-path
  escapes and refresh rollback, template destination containment with symlink
  refusal, and lock control-character guard-branch coverage (#296–#300).

## [0.24.0] — 2026-09-18

### Upgrade notes
Run `ai-specs sync` in each project to materialize the updated Worktree cleanup and release-flow assets.

### Added
- **Worktree Ledger port.** Worktree cleanup now evaluates a provider-neutral Go domain port with deterministic observations, outcomes, and golden-corpus coverage.
- **Evidence-bound cleanup.** Linked and stale worktree cleanup accepts provider PR merge evidence only when it is bound to the current branch tip, preserving reused branches with new unmerged work.

### Changed
- **Release flow.** The canonical checkout remains on `development` during promotion and tagging; releases tag the fetched `origin/main` commit directly.

## [0.23.1] — 2026-09-18

### Added
- **Flow-agnostic Tracker Ledger lifecycle.** The ledger now has a generic
  `{"kind":"bind",…}` write — open-if-absent plus link in one locked transaction —
  usable by SDD, ODD, and no-flow work alike, with no `## Tracker` / `tracker.none`
  / `openspec/` artifact required and no provider or network call. A managed
  `.git/hooks/post-merge` trigger (worktree-flow, `condition = "not_exists"`)
  invokes the verified cleanup, which closes the matching open item at
  `archive-close` (matched on the Git common dir + branch) before any destructive
  removal; the direct tracker host stays the fallback. Grading remains pure, and
  neither writer touches a provider.

### Changed
- **Tracker lifecycle host strangler.** The redundant
  `lib/_internal/tracker_ledger_host.py` Python host is removed. Its `pre-merge`
  and `archive-close` lifecycle surface now lives in the existing shell bridge
  `catalog/recipes/trello-mcp-workflow/hooks/tracker-card-gate.sh` as a direct
  host mode (`--root <root> --checkpoint pre-merge|archive-close [slug]`, with
  `--stage pre-merge|pre-archive` kept as a compatibility alias). Merge skills,
  commands, and docs call that bridge directly: the same bridge functions resolve
  the A9 ledger mode, acquire a verified binary (fail-open), build `--evidence`
  through `ledger_bridge.py`, and map the one Go `--ledger` verdict, so no new
  Python host and no second grader exist. Tracker item closure stays distinct
  from an OpenSpec archive: the requested checkpoint always decides. Moving the
  effective `ledger_mode` / legacy `gate_mode` resolution into Go remains a
  separate follow-up, since it changes the Go binary and trust root.
- **Authorized local lifecycle writers documented.** The Tracker Ledger spec and
  capability/hook docs state that grading stays pure while the generic `bind`
  writer and the VCS `archive-close` writer are the two authorized local lifecycle
  writers, superseding the archived agent-only L2/DW1 wording. Both are
  provider-write-free, and the worktree `post-merge` hook is documented as
  fail-open for the sealed merge while the destructive cleanup it triggers fails
  closed.

### Fixed
- **Customized-project post-merge cleanup.** The managed `post-merge` hook now
  stamps the project's configured `worktrees_dir`, `integration_branch`, and
  `repo_topology` and passes them to the verified cleanup launcher, so automatic
  cleanup no longer silently falls back to `.worktrees`/current HEAD.

## [0.23.0] — 2026-09-17

### Upgrade notes
Run `ai-specs sync` in each project to materialize the updated Tracker Ledger and Plan Build lifecycle assets. Run `ai-specs doctor` to confirm the resolved tracker and guardian configuration.

### Breaking
- **worktree-flow Bash gate retired.** `gate_impl = "bash"` is rejected at
  sync with an actionable error naming `auto | go` as the only valid values.
  The catalog no longer ships `hooks/worktree-gate-legacy.sh`. Already
  materialized copies are inert (doctor INFO with a manual `rm` hint). When
  no Go binary resolves, the launcher fails open with exactly one stderr
  warning (`ai-specs sync` / `ai-specs sync --refresh-gates` /
  `ai-specs doctor`). Restore coverage by re-acquiring the binary, or install
  the previous CLI and sync.

### Added
- **Tracker Ledger (Go-owned lifecycle grader)**: when the `tracker` capability
  is bound, its lifecycle is graded by one `--ledger` mode on the existing
  verified `worktree-gate` binary — no second binary, release asset, or trust
  root. `ai-specs sync` persists the durable binding witness at
  `<git-common-dir>/ai-specs/ledger/witness.json` (`bound` / `ambiguous` /
  `unbound` / `declared-not-bound`); only `bound` activates the ledger and a
  missing witness stays dormant (`witness-missing`) without guessing a provider.
  The per-identity record lives at
  `<git-common-dir>/ai-specs/ledger/state.json`, written atomically. All five
  checkpoints — `work-start` (plan-build gate), `apply-start` and `pr-review`
  (tracker gate), `pre-merge` and `archive-close` (tracker ledger host) — reach
  the same predicate and exit `0`/`2` (block only). One project `ledger_mode`
  (`always` / `ask` / `warn`, default `warn`; legacy `gate_mode` maps forward;
  `ask` opt-out is checkpoint-scoped). Dormancy surfaces through a
  `tracker-ledger` `doctor` check only. Core item fields stay provider-neutral,
  and the slice performs **no** provider MCP/API create or update call. The
  legacy Python copies of the `## Tracker` validity rule (link parser, tracker
  hook heredoc, doctor) delegate to the Go predicate or are held by parity tests
  that fail on divergence.
- **Tracker Ledger write surface**: `worktree-gate --ledger --write '<json>'`
  records `open` / `link` / `close` / `exempt` beside the existing `--decide`.
  `open` is open-if-absent under the store lock, so a retried open reports
  `already-open` instead of manufacturing a second item or a conflict; `link` writes
  the provider's native id/URL/type/state plus an opaque provider payload onto the
  provider-neutral core fields; `close` never reopens; and `exempt` persists the
  reason supplied by an explicit human/agent write as `Item.Exemption` (the
  human-authored `tracker.none` file is evidence-only — no host auto-records it),
  honored at every checkpoint as allow/exempt. Success adds a `write: {kind, applied, reason}` sidecar to the verdict
  JSON, and `--write`/`--decide` are mutually exclusive. Every declared decision kind
  and core item field now has a production writer, and **grading never writes**.
  Store-lock acquisition is bounded (~100 ms): grade paths fail open on timeout while
  write and `--decide` paths fail closed. Hosts build their own `--evidence` through
  the new acquisition-only `lib/_internal/ledger_bridge.py` (local/code/git — the
  `remote` side stays unwired as a deliberate 3-of-4 reconciliation), and a failed
  write persists nothing and exits `2` with no stdout JSON. The plan-build work-start
  gate, the tracker gate, the tracker-ledger host, and `doctor` resolve their recipe
  id from the binding witness with the legacy literal only as the bridge's fallback
  (no host carries a hardcoded recipe id); `doctor` reports an unhosted
  `work-start` as INFO.
- **Tracker Ledger remote reconciliation (explicit, opt-in)**: `worktree-gate
  --ledger --reconcile '<observation.json>' --reconcile-event <event>` compares one
  transport-acquired observation against the bound item and the recipe-declared
  expectations, and adds a `reconcile` sidecar to the verdict JSON. The comparison is
  provider-neutral and owned by Go: the recipe declares the mapping (`[config.reconcile]`
  — `scope_field`, `max_age_seconds`, and per-event `expectations` of `property` +
  `config_field`), the transport supplies the observation, and no provider vocabulary
  is promoted into the core and no stored item status is read as an expected remote
  state. It is deterministic (the clock is supplied), never writes the store or the
  provider, and leaves the graded exit code unchanged; `--reconcile` is mutually
  exclusive with `--write`/`--decide`, and a conflicting grade's conflict snapshot is
  suppressed instead of recorded. The mapping is a first-class validated recipe section
  that sync validates and carries through unchanged, so a project that does not bind it
  gets an explicit `unconfigured`, never a default — reconciliation is opt-in per
  project, off the edit hooks and off the grade path. Missing, stale, malformed, future,
  unavailable, mis-scoped, or property-mismatched observations never agree; only a
  conditional match of the declared properties for the requested event is `agree`,
  and that is never proof of delivery. Every non-agreeing outcome is a pending explicit
  decision with exactly three closed resolutions (fix remote state and re-observe /
  record observed state as truth by an explicit ledger write / leave pending); the agent
  never resolves it, never infers consent, and never blocks unrelated work, and a
  headless session leaves it pending. Named open gap: a closed or archived item after a
  merge has no safely bound target yet and reports `unbound-identity` rather than being
  guessed.
- **Version-keyed upgrade notices**: a release can declare a required
  post-upgrade action in an `### Upgrade notes` subsection under its
  `CHANGELOG.md` heading. `ai-specs upgrade` replays the notices of every
  version the user crossed, oldest release first, under **Action required**.
  Notices are prose and are never evaluated or executed: `upgrade` runs against
  `~/.ai-specs` and has no consumer project in scope, so anything
  project-dependent stays with `ai-specs doctor`, which has that state.
- **Version crossing summary**: after a successful upgrade, the versions
  crossed are summarized with up to three condensed bullets each (first
  sentence, capped at 100 characters) and an explicit "and N more" rather than
  a silent truncation.
- **Narrowed global install**: `~/.ai-specs` is now a partial clone
  (`--filter=blob:none`) with a cone-mode sparse checkout that excludes
  `openspec/`, `tests/`, `.github/` and `tmp/` — 1842 tracked files down to 958,
  with every runtime path intact. Full commit history is preserved, because
  `ai-specs upgrade` needs `git merge-base --is-ancestor` for its divergence
  guard and a shallow clone would break it. Narrowing is best effort: an
  unsupported git, a dirty tree, or any failure leaves a usable full checkout
  and the upgrade still succeeds. `git -C ~/.ai-specs sparse-checkout disable`
  restores every file.

### Changed
- `ai-specs upgrade` no longer forwards raw `git` output. It prints one labelled
  line per step, adopting the `run_step` contract already used by `ai-specs
  sync`. `-v`/`--verbose` restores the full detail, and a failing step always
  prints everything it produced. Upgrading `0.20.0` to `0.22.0` went from ~250
  lines to 21. No safety check, abort condition, or exit code changed.
- `release-flow` skill: authoring an upgrade notice is now part of the version
  bump, and the tag/release step reflects that CI creates the GitHub Release
  (`softprops/action-gh-release`), so `gh release create` fails with "already
  exists" — the ritual now uses `gh release edit`.

- **`plan-build-flow` Full phase compatibility**: documents provider-neutral
  logical phase dispatch with inline availability fallback, stop-and-preserve
  semantics for malformed results, single-session preflight composition, and
  artifact-derived accept/adjust/stop plan presentation. Standard and Light
  behavior remains unchanged.
- **Artifact guardian ownership and Tracker-domain port migration.**
  `premerge_guardian.py` is now the Plan Build-only, tracker-free artifact
  guardian, and Plan Build's review-branch tail runs verify → canonical
  delta-spec promotion → read-only guardian → archive, with the guardian
  validating promotion parity without writing. The `pre-merge` and
  `archive-close` checkpoints are hosted by the Tracker-domain
  `lib/_internal/tracker_ledger_host.py`, independent of Plan Build and of
  OpenSpec archive; the ledger core stays autonomous, Tracker is a domain port,
  and provider recipes extend it only by declarative `[config.reconcile]`
  mapping. `plan-build-gate.sh` resolves the witness-bound recipe through the
  stamped `ledger_bridge` seam, removing the last hardcoded recipe literal.
- `plan-build-flow` `1.7.0` → `1.8.0`: promotion-before-guardian ownership, the
  tracker-free guardian, and witness-derived `work-start` configuration.
- `trello-mcp-workflow` `1.3.0` → `1.4.0`: the tracker lifecycle host and
  Plan Build-independent `archive-close` guidance.

### Fixed
- **`ai-specs sync` no longer loses a failing step's exit status.** `run_step`
  in `lib/sync.sh` and `lib/sync-agent.sh`, and the hand-rolled
  recipe-materialize capture block, all restored `errexit` *before* printing
  the output they had captured. A failure while printing — a `cat` hitting
  SIGPIPE on an early-closed stdout, or a full disk — aborted the script from
  inside the helper, so the wrapped command's exit status was replaced by
  `cat`'s and the temporary files leaked. Measured on the capture block: exit 1
  with 2 stranded files before, exit 3 with none after. Only bare call sites
  were affected, which is 5 of 6 in `sync.sh` and all 4 in `sync-agent.sh`; a
  guarded `if ! run_step …` was never exposed.
- **Sync no longer strands temporary files.** The recipe-materialize `EXIT`
  trap covers its two capture files, which previously sat outside it entirely,
  and is registered before the temporaries it guards rather than after. Every
  name is `:-` expanded: under `set -u` a trap referencing an unset variable
  dies mid-cleanup and replaces the script's exit status with its own. Leaked
  temporary files per `ai-specs sync` dropped from three to one; the remainder
  comes from `recipe-materialize.py`, tracked separately.
- **A `mktemp` failure now names itself** instead of surfacing later as
  whatever abort message the wrapped command produces. The step still runs, and
  the warning states that its output is unfiltered — compact mode cannot apply
  when nothing is captured.

## [0.22.0] — 2026-08-17

### Upgrade notes
Run `ai-specs sync` in each project to acquire the verified Go worktree-gate
binary. Until you do, the gate keeps falling back to the Bash implementation.
Run `ai-specs doctor` to confirm the resolved implementation; if it reports a
preserved customized gate, use `ai-specs sync --refresh-gates`.

### Added
- **Autocontained Go worktree gate**: the `worktree-flow` gate is now a single
  zero-dependency Go binary (`catalog/recipes/worktree-flow/gate`) with
  byte-for-byte behavioral parity against the frozen Bash reference
  (`hooks/worktree-gate-legacy.sh`), proven by a hermetic 16-case parity corpus
  that runs **both** implementations and asserts identical exit code, stderr
  and candidates. The frozen Bash reference remains the rollback path for one
  minor release (`gate_impl = "bash"`).
- **Thin launcher with a stable materialized path**: `hooks/worktree-gate.sh`
  is now a bash-3.2-safe resolver that keeps the materialized path
  `ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh` unchanged, so all
  five harnesses (claude, cursor, opencode, pi, omp) keep working with zero
  renderer changes and zero re-render churn. Resolution order:
  `$WORKTREE_GATE_BIN` → project-local pin → version-keyed cache → frozen Bash
  reference → one stderr warning + fail open. Handoff is `exec` (stdin and
  exit code untouched).
- **`gate_impl` configuration** (`auto | go | bash`, default `auto`) on the
  `worktree-flow` recipe: `auto` prefers the Go binary and falls back to Bash;
  `go` uses only the binary and fails open when unusable; `bash` needs no
  binary, network, or Go toolchain. The resolved value is validated and
  stamped at sync like `gate_scope` / `repo_topology`.
- **Binary acquisition, verification and cache**: `ai-specs sync` acquires the
  host-platform gate binary into
  `$AI_SPECS_HOME/cache/bin/worktree-gate/<cli-version>/<goos>-<goarch>/`,
  verifying SHA-256 against the committed
  `catalog/recipes/worktree-flow/bin/SHA256SUMS` trust root before install
  (atomic `os.replace`, mode 0755, self-test), and degrading with a warning on
  any failure — acquisition never fails sync. An opt-in local build
  (`AI_SPECS_GATE_BUILD=1`, or offline with a Go toolchain) writes into the
  same cache layout; a Go toolchain is never a user prerequisite.
- **`worktree-gate` doctor check**: reports the resolved implementation,
  binary version, digest state, and any silent fallback (OK / INFO / WARN /
  ERROR per design §6.5), including the "gate is silently failing open" ERROR.
- **Multi-arch build matrix and reproducibility**: `scripts/build-gate.sh`
  builds `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64` with
  `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false` and the CLI version injected
  at link time; repeated builds are byte-identical. A CI release workflow
  builds all four targets on tag push, runs `go vet` + `go test ./...`, emits
  `SHA256SUMS`, diffs it against the committed digests, and attaches the
  assets to the release.
- **Performance**: the Go gate runs a single process per invocation with
  memoized Git facts (~3× faster than the Bash reference; measured 48.5 ms vs
  145.3 ms median over the corpus) and issues strictly fewer `git` invocations
  for multi-candidate events.
- **Subrepo planning context propagation**: one ai-specs request context
  (code/VCS owner, explicit fan-out target set, canonical superrepo planning
  root) now flows through `target-resolve.py`, `sync.sh` / `sync-agent.sh`,
  render metadata, `plan-build-flow`, and `premerge_guardian.py`. A subrepo
  request resolves via `show-toplevel` / validated `.gitmodules`, owns its
  worktree at `<super>/.worktrees/<subrepo>-<slug>`, and keeps planning under
  `<super>/openspec/changes/<slug>/`; `project.subrepos` stays authoritative
  and `monorepo-apps` stays explicit.
- **Conservative, reversible gate refresh**: the last CLI-rendered gate bytes
  are recorded as provenance in the lock/cache. A baseline match updates in
  place; a mismatch or missing provenance preserves the on-disk gate during
  sync. An explicit refresh of a customized gate first saves the exact
  pre-refresh bytes to a cache-only immutable backup, then updates lock and
  cache atomically.
- **Latest-canonical asset freshness for `worktree-flow`**: stale, unknown, and
  user-modified governed assets are replaced by ordinary sync/materialization
  with the latest verified canonical bytes. Replacements are atomic, report the
  prior and new state, and fail closed on any digest, version, self-test,
  backup, write, or lock failure — an unverified asset is never accepted or
  executed. The explicit refresh flag remains a retry/diagnostic path, not a
  prerequisite.
- **Release clean-materialization gate**: `tests/test_release_materialization.py`
  proves an isolated temporary consumer project materializes cleanly through
  init/sync/doctor against the in-tree CLI, and that `SHA256SUMS` declares the
  candidate version and all four platforms. This repository's dogfood
  `ai-specs/.ai-specs.lock` is explicitly not release evidence.

### Changed
- `worktree-flow` recipe `1.4.0` → `1.5.0`: `gate_impl` config, launcher
  distribution, legacy reference materialization.
- `plan-build-flow` `1.4.0` → `1.5.0`: adversarial depth classification compares explicit requests with signal tiers, asks on conflicts, and records resolution annotations in `tasks.md`.
- `plan-build-flow` `1.5.0` → `1.6.0`: tier-specific proposal/spec minima, Standard/Full staged verify evidence gates before archive and merge, and grandfathering guidance for in-flight plans.
- `plan-build-flow` `1.6.0` → `1.7.0`: Full logical phase compatibility,
  composed preflight values, and artifact-derived plan presentation contracts.
    - **`worktree-flow` `gate_mode=ask` consults the user**: a blocked write on a
      protected branch now stops and asks the user for a destination — create a
      dedicated worktree (recommended), create a feature branch in place, or write
      on the protected branch with their explicit override — instead of telling
      the agent to self-bypass with `WORKTREE_GATE_MODE=off`. `always` keeps its
      hard block; `off` stays fully disabled. Version bump for `worktree-flow`
      `1.6.0` and `creation_mode` lands with PR #230, not here.
- Removed the retired `sdd-adaptive-contract` ceremony contract: deleted the
  canonical spec, the `sdd.decision_matrix` section in `openspec/config.yaml`,
  and the `[sdd]` recipe metadata in `docs/recipe-schema.md`; `plan-build-flow`
  (Light/Standard/Full) is now the sole ceremony contract.
- **`plan-build-flow` readiness is decoupled from the artifact store**:
  `artifact_store_default` is now defined as an external-session persistence
  preference only — Engram may mirror planning artifacts, never replace them.
  Readiness enforced by the gate and the pre-merge guardian is always proven by
  the file-backed `openspec/changes/<slug>/` artifacts (`tasks.md`, tier
  minima, committed planning files, `verify-report.md`). Cross-store invariance
  tests assert gate and guardian decisions are identical across
  `openspec | engram | both`.

### Fixed
- Recipe add no longer mutates the manifest when interactive dependencies are unavailable; the dependency gate now runs before writing.
- Worktree gate no longer misclassifies known internal harness URIs (`xd://`,
  `skill://`, `artifact://`, `local://`, `vault://`, `mcp://`, and others) as
  filesystem destinations in PATH mode — they are tool interfaces, not Git
  targets. The bypass applies only to genuine internal URIs in PATH mode:
  SHELL-mode URI-looking literals and candidates masking `../` traversal or an
  absolute path stay fully gated, and unknown schemes (`https://`, `file://`,
  `custom://`) keep normal classification.
- Worktree gate resolves relative candidates against the tool event `cwd`
  (when present and usable) instead of the hook process `$PWD`, fixing false
  positives when a runtime writes external configuration from a repo-launched
  process; the process `$PWD` remains the fallback.
- `tracker-card-gate.sh` no longer fails to parse under `/bin/bash` 3.2 (stock
  macOS). Bash 3.2 mis-tracks backtick literals inside quoted heredocs that sit
  directly inside command substitution, so the embedded Python's backtick
  fence/quote strings broke the whole script at parse time (every gate
  invocation exited 2 with "unexpected EOF while looking for matching
  backtick"). The heredocs now build backticks via `chr(96)`, keeping the
  literal out of the source; behavior is unchanged.
- Gate binary acquisition no longer 404s: `lib/_internal/gate_binary.py` built
  the asset download URL from a hardcoded `nnodes` repository owner while the
  released assets are attached to `parada1104/ai-specs-cli`. The URL is now
  built from canonical `REPO_OWNER` / `REPO_NAME` constants.
- The release workflow parity job no longer depends on undeclared third-party
  `pytest`, which is absent from stock GitHub runners and failed every release.
  It now runs the repository's canonical `unittest` runner.
- Explicit workspace context is preserved across runtimes. The launcher derives
  its installation root from `BASH_SOURCE[0]` (safe under relative and
  symlinked invocation) and resolves project-local and legacy assets through
  the `hooks/../bin` layout instead of process `$PWD`, so a hook started from
  an unrelated directory no longer misses assets sitting beside it. OpenCode
  normalizes an explicit `directory` (outer trim, absolute and existing) rather
  than silently describing one workspace while resolving assets from another,
  and the Go `event.go` now trims outer whitespace on the event cwd so it
  classifies identically to the frozen Bash reference.
- `ai-specs sync` and `ai-specs sync-agent` run under `/bin/bash` 3.2 (stock
  macOS): the unconditional `shopt -s inherit_errexit` is now applied only when
  the running shell supports that option.
- `worktree-cleanup.sh` now detects squash merges for branches with more than
  one commit. The per-commit `git cherry` patch-id proof cannot match a commit
  that combines several branch patches, so cleanup adds two conservative
  second proofs — combined patch-id equivalence from the common ancestor, and
  final tree-entry equivalence for every path the branch changed (NUL-delimited
  paths, so pathnames containing newlines are compared verbatim). A squash that
  was later reverted, and a partial change set, both stay unmerged.
- The pre-merge guardian accepts the OpenSpec provider's canonical dated
  archive path `openspec/changes/archive/YYYY-MM-DD-<slug>/`, which valid
  changes were being blocked for. Exact undated archives remain supported as
  legacy compatibility; the resolver never guesses among multiple candidates
  and never accepts malformed or near-match names. Active folder,
  artifact-minimum, verification, tier, and planning-root gates are unchanged
  once a path resolves.

## [0.21.0] — 2026-08-05

### Added
- **Topology-aware worktree gate scope**: `gate_scope = auto | superrepo | subrepo` separates superrepo central-planning writes from protected subrepo production worktrees in proven `monorepo-submodules` layouts, with fail-safe topology validation and stale-hook migration guidance.

## [0.20.1] — 2026-08-05

### Fixed
- Remove untouched legacy recipe command copies from user-managed `ai-specs/commands/` during sync, while preserving customized local commands.

## [0.20.0] — 2026-08-05

### Added
- **Cross-repo worktree artifact scope**: derives central planning artifacts from recognized repository topology while keeping production writes narrowly scoped to the change subtree.
- **Override ownership and lock governance**: records managed provenance, classifies stale versus user-modified overrides, and applies `auto`, `confirm`, and `never-force` update policies with safe migration.

### Changed
- **plan-build-flow 1.4.0**: derives the central planning root from recognized repository topology for submodule worktrees, while preserving standalone nearest-root behavior and narrowly scoped artifact writes.

## [0.19.0] — 2026-08-02

### Added
- **Tracker card gate** (`trello-mcp-workflow` `gate_mode` = `off|warn|always`, default `warn`): dual pre-tool-use hooks (`tracker-card-gate` + `tracker-card-gate-shell`) require a `## Tracker` link section (or `tracker.none`) before production writes and high-confidence `gh pr create` / archive shell actions. Fail-open; never blocks `openspec/**`; does not intercept Trello MCP.
- **Doctor WARN** for active changes missing a valid `## Tracker` section when the recipe is enabled and the bootstrap marker is present.
- Hermetic tests: `tests/test_trello_link.py`, `tests/test_tracker_card_gate_hook.py`, `tests/test_doctor_tracker_card.py`, `tests/test_trello_mcp_workflow_recipe.py`.
- Live eval client: `tests/evals/run-live-trello.sh` + `eval_trello_mcp_workflow_live.py` with four notes-file scenarios.
- **Compact sync output**: `ai-specs sync` and `ai-specs sync-agent` now print
  one `syncing <label>` line per step by default instead of every detail line.
  Warnings, notices, and errors always pass through untouched, and a failing
  step always prints its full unfiltered output regardless of mode. Pass
  `-v`/`--verbose` to restore the previous full detail; it forwards through
  public-root fan-out to nested `sync-agent` invocations. During development of
  this change (before any release), fan-out briefly lost its terminal `exit 0`
  and would have fallen through into an extra silent parent sync pass; that
  pre-release regression was caught and restored so public-root fan-out still
  terminates after children finish.

- **plan-build-flow delivery contract**: recipe declares a per-project
  `artifact_store_default` (string, default `openspec`, enum
  `[openspec, engram, both]`) that materializes as a brief workflow rule via
  `{config.artifact_store_default}` interpolation — consumable by any runtime's
  session preflight as the project default, with zero dependency on external
  preflight packages. Live evals exercise the contract against real runtimes.

### Changed
- `trello-mcp-workflow` `1.2.0` → `1.3.0`: `gate_mode` config, dual hooks, brief anti-bypass / link-before-apply rules; skip hatch replaced by `tracker.none`; Decision #7 narrowed to availability-only degrade.
- `session-bootstrap`: tracker consult is mandatory for new/ambiguous changes when a tracker capability is bound.
- `openspec/config.yaml`: aligned `sdd.decision_matrix` with `sdd-adaptive-contract`; added declarative `tracking:` section.
- `plan-build-flow` `1.2.0` → `1.3.0`: declarative `artifact_store_default` delivery contract in the recipe brief.

## [0.18.0] — 2026-07-28

### Added
- **TTY opt-in CLI install**: when required `[[deps.cli]]` binaries are missing,
  configure/init may offer Homebrew / apt install (explicit confirm; never
  silent). `npx` and `bb` remain guidance-only. Doctor stays check-only.
- **Harness env layout for direnv**: wizard writes project-root `ai-specs.env`,
  generates `ai-specs.env.example`, and ensures a merge-safe managed block in
  project-root `.envrc` (`dotenv_if_exists` for app `.env` + `ai-specs.env`).
  Migrates legacy `ai-specs/.envrc` exports and nested `ai-specs/.env`. Doctor
  WARNs for missing direnv, managed block, or empty harness keys.

### Fixed
- **direnv allow path mismatch**: secrets no longer land only under `ai-specs/`
  while `direnv allow` targeted the project root (vars never loaded from root).
- **Vault filesystem MCP returned empty tool schemas**: `vault-fs-mcp.sh` now pins
  `zod@3` alongside `@modelcontextprotocol/server-filesystem@2025.7.1`. The package
  inherits `zod` from `@modelcontextprotocol/sdk`, which resolves to zod 4, and its
  `zod-to-json-schema@^3` emits `{"$schema": ...}` with no `type`/`properties` for zod
  4 definitions — so hosts that validate schemas rejected the whole `tools/list`
  (`tools[0].inputSchema.type: Invalid input: expected "object"` on Claude Code). No
  change here caused it: `npx -y` re-resolves transitives on every launch, so zod 4's
  release broke a working pin retroactively. The package pin is intentionally kept —
  `2025.7.29+` replaces argv dirs with MCP client roots with no opt-out, which either
  denies a vault outside the workspace or widens the store's scope to cwd + vault.
- **OpenCode runtime-hook matcher is case-insensitive**: generated
  `tool.execute.before` plugins now use the same `"i"` RegExp flag as pi/omp,
  so lowercase OpenCode tool ids match Claude-style recipe matchers.
- **Internal `test-*` recipes fully excluded from consumers**: fixtures moved
  out of the shipped catalog to `tests/fixtures/recipes/`; `recipe add` /
  `recipe init` reject those ids; materialize refuses them unless the test
  suite opt-in env is set.

### Changed
- **Honest runtime-hook coverage docs**: `docs/runtime-hooks.md` documents
  `omp` as a first-class harness, clarifies that pi/omp `tool_call` is
  per-process (not a cross-process subagent guarantee), and notes that
  worktree/plan-build gates must not be the sole guard for delegated work.
- **worktree-flow pre-delegation brief rule**: always-on workflow rule (plus
  skill/README guidance) requires verifying worktree/branch before dispatching
  write-capable subagents/tasks.

## [0.17.0] — 2026-07-24

### Fixed
- **Recipe override boundary completed for trello/worktree templates**:
  `trello-mcp-workflow` card templates and the `worktree-flow` cleanup
  script now materialize under `ai-specs/recipes/{id}/overrides/` so they
  are committable (previously written to gitignored `templates/`/`bin/`
  paths). Projects synced before this release may delete the orphaned
  old-path copies (`ai-specs/recipes/trello-mcp-workflow/templates/`,
  `ai-specs/recipes/worktree-flow/bin/`); they are gitignored and no
  longer used.

## [0.16.0] — 2026-07-23

### Changed
- **Minimal committed project surface**: Bundled skills and helpers stay under the CLI cache (not committed under `ai-specs/skills/`); lock stamp / toml-deps materialization keeps the project tree leaner after sync (#145).

### Fixed
- **Harness literacy pointer**: AGENTS Useful Commands no longer claim harness skills live under `ai-specs/skills/`; harness-lifecycle docs match cache-flatten / no `.new` sidecars (#146).
- **Tracked bundled leftovers**: Sync and doctor WARN when git still tracks removed bundled skill paths, with `git rm --cached` remediation — CLI never mutates the index (#146).

## [0.15.0] — 2026-07-23

### Added
- **Always-on harness CLI literacy**: Bundled playbooks for CLI lifecycle, recipes, and skills/deps, plus a fixed AGENTS.md Useful Commands pointer so agents can operate the public CLI without relying on README/help alone.
- **Playwright UI flow + MCP add-on**: `ui-browser-testing` base CLI/smoke recipe plus optional `@playwright/mcp` surface for agent UI verification.
- **vault-canonical-store 1.2.0**: Vendors kepano Obsidian skills (`obsidian-markdown`, `obsidian-bases`, `json-canvas`, `obsidian-cli`, `defuddle`) as recipe dep skills; refreshes `vault-context` cross-links and README for env-owned `CANONICAL_VAULT_PATH` (including spaced iCloud paths). Dry + live eval client (`./tests/evals/run-live-vault.sh`).
- **Plan-build pre-tool-use artifact gate**: Non-bypassable hook blocking production edits until an active change folder exists (with eval coverage).
- **Live-eval runtime hook wiring**: Harness wires `[[provides.hooks]]` into the runtime channel so gate scenarios test end-to-end.
- **VCS post-merge base-sync rule**: Surfaced across git/gitlab/bitbucket recipe briefs so agents sync the integration branch after a merged PR/MR.

### Fixed
- **omp native brief slot**: Routes the runtime brief through `.omp/AGENTS.md` (omp's highest-priority provider slot) instead of relying only on the root standalone AGENTS.md.
- **Vault MCP path via env (not `${VAR}` argv)**: `vault-canonical` now runs `vault-fs-mcp.sh`, which reads absolute `CANONICAL_VAULT_PATH` from the process env at exec time. Avoids hosts that leave a bare `"${CANONICAL_VAULT_PATH}"` argv unexpanded (the `~/${path}` workaround class of bugs).
- **OpenCode MCP env substitution**: MCP command args use `{env:VAR}` so OpenCode expands them at config load.
- **Recipe dep skill import path**: `materialize_dep_skill` ensures `lib/_internal` is on `sys.path` so `vendor-skills` can import `skill_contract` when loaded via importlib.

## [0.14.2] — 2026-07-17

### Fixed
- **Minimal project surface on sync**: Shared helpers like `premerge_guardian.py` stay under `$AI_SPECS_HOME` (not copied into `ai-specs/bin/`). Sync removes leftover in-project skill-cache dirs (`.resolved-skills/`, `.internal/`) and stale bin copies, and refreshes the root agent `.gitignore` block so existing projects pick up `.pi/` / `.omp/`.
- **Hide `test-*` catalog fixtures**: Hub, CLI recipe list, and related user-facing surfaces no longer show internal `test-*` catalog recipes.

## [0.14.1] — 2026-07-17

### Added
- **Local `release-flow` skill**: Dogfooded playbook for bump → `development`, promote via disposable `release/v*` → `main`, tag + GitHub release (product policy kept out of `vcs-pr-flow`).
- **VCS behavior evals**: Live/dry scenarios for git/gitlab/bitbucket PR flow, including protected-head and preferred release-head ACs; `cursor-agent` as a first-class eval runtime.

### Fixed
- **Protected merge heads**: Merge cleanup no longer deletes long-lived heads (`development`/`main`/`staging`); prefer `release/v*` into `main`; GitHub `delete_branch_on_merge` preflight before promote.

## [0.14.0] — 2026-07-16

### Added
- **CLI-bound recipes + off-project origin cache**: Enabled recipes bind to the installed CLI catalog (no per-recipe version pins). Origin staging (`.recipe` / `.deps` / managed commands) moves under `$AI_SPECS_HOME/cache/projects/<key>/`; project keeps `ai-specs.toml`, local skills, and recipe docs/overrides.
- **Plan-build multi-runtime evals + pre-merge guardian**: Eval harness coverage for plan-build flow; VCS pre-merge guardian template improvements.
- **VCS auth preflight (multi-account)**: `expected_owner` / `auto_switch_account` config on git-pr-flow, gitlab-mr-flow, and bitbucket-pr-flow so agents pick the right CLI account before PR/MR work.
- **Catalog config `help_text`**: Wizard shows how-to-get guidance for fields like `board_id`, `integration_branch`, `base_branch`, vault paths, and test commands.
- **MCP env var help map**: `ENV_VAR_HELP` for `TRELLO_API_KEY`, `TRELLO_TOKEN`, and `CANONICAL_VAULT_PATH` (prompt + `.envrc.example` comments with links).

### Fixed
- **`configure-recipes` / hub crash on MCP env prompts**: `questionary.text(..., password=)` is invalid in questionary 2.x; secrets now use `questionary.password`. `_offer_envrc` soft-fails instead of aborting the wizard.
- **Config `type = "boolean"`**: Schema normalizes to `"bool"` so the wizard uses confirm prompts (catalog recipes aligned).

## [0.13.1] — 2026-07-13

### Added
- **Hub: Recipes submenu + `recipe add` con wizard integrado**: Recipes ahora es submenu interactivo en el hub (list/add/remove/configure/back). `recipe add` en TTY pregunta si configurar ahora, corre el config wizard, pide MCP env vars, escribe `.envrc` y ejecuta `direnv allow` automaticamente.
- **Hub: configuracion de Agents**: Nueva opcion en el menu para seleccionar que agentes habilitar via checkbox.
- **`recipe remove`**: Nuevo comando para eliminar recipes del manifest. Limpia automaticamente el `.ai-specs.lock`.
- **MCP env vars interactivo**: Las variables de entorno (TRELLO_API_KEY, TRELLO_TOKEN, etc.) se piden interactivamente con masking. Se escriben directo a `.envrc` (no `.envrc.example`).
- **Recipe config wizard + CLI deps + `.envrc.example`**: `[[deps.cli]]` schema on recipes; `dep_check.py` + Doctor WARN for missing required CLIs; hub action **Configure recipes** / `ai-specs configure-recipes`; surgical `[recipes.<id>.config]` write-back; init step 3.5 collects config after recipe selection; generates `ai-specs/.envrc.example` from MCP env refs (never writes `.envrc`).
- **TUI hub** front door: bare `ai-specs` (and `ai-specs hub [path]`) opens an interactive status + command menu when a project is initialized on a TTY. Non-TTY prints a dep-free status summary; uninitialized no-TTY exits 2; uninitialized TTY offers init. Shared `lib/_internal/util.py` deps gate; rich+questionary pre-vendored under `lib/_vendor/`.

### Changed
- **Hub dispatch fix**: `ai-specs recipe list <path>` y `ai-specs skills list <path>` ahora funcionan correctamente desde el hub.
- **Lock cleanup en sync**: `clean_orphans` ahora limpia stale lock entries al correr `sync`.
- **Env vars scaffolding**: Reemplazado `.envrc.example` por escritura directa de `.envrc` con `direnv allow` automatico.

### Removed
- Acciones separadas "Configure recipes" y "Remove recipe" del menu principal del hub — ahora integradas en submenu Recipes.

## [0.12.4] — 2026-07-12
### Changed
- **Hub dispatch fix**: `ai-specs recipe list <path>` y `ai-specs skills list <path>` ahora funcionan correctamente desde el hub.
- **Lock cleanup en sync**: `clean_orphans` ahora limpia stale lock entries al correr `sync`.
- **Env vars scaffolding**: Reemplazado `.envrc.example` por escritura directa de `.envrc` con `direnv allow` automatico.

### Removed
- Acciones separadas "Configure recipes" y "Remove recipe" del menu principal del hub — ahora integradas en submenu Recipes.

### Changed

- **TUI upgraded to Questionary interactive prompts** — agent and recipe
  selection now uses arrow keys + space toggle (checkboxes) instead of
  typing numbers. Project name uses a text input with inline editing.
  Confirm prompt uses y/n with default yes.

### Added

- `install.sh` and `upgrade.sh` now auto-install `rich` + `questionary`
  into `lib/_vendor` as step [2/3] of the install/upgrade flow.
  No manual pip install needed — the TUI works out of the box on fresh installs.
- Empty recipe catalog guard: skips the recipe checkbox instead of rendering
  an empty selectable list.

### Removed

- `_parse_selection` function and its 4 unit tests (dead code after the
  questionary migration replaced text-based selection with checkboxes).

### Fixed

- `upgrade.sh`: TUI deps refresh now runs before the "already up to date"
  early exit — users on latest code with missing deps can recover via
  `ai-specs upgrade`.
- Stale `_ensure_rich` comment updated to `_ensure_deps`.

## [0.12.3] — 2026-07-12

### Added

- **Interactive onboarding TUI** for `ai-specs init` (`--tui` / auto on TTY;
  `--no-tui` keeps classic path). Rich-based wizard selects project name,
  agents, and catalog recipes. Soft-fails to classic init when Rich unavailable.
  Cancel (Confirm 'n', Ctrl-C, Ctrl-D/EOF) exits cleanly without writing a manifest.
- **Recipe tags and conflict detection** (`tags` + `conflicts_with` fields in
  `recipe.toml`). `ai-specs sync` surfaces tag conflicts as advisory warnings.
  Catalog recipes tagged by domain.
- **CLI version pinning** via optional `[tool]` section in `ai-specs.toml`
  (`version` + `policy = "exact"`, or `min_version` + `policy = "min"`).
  Lock `[meta]` records `cli_version` and `synced_at` on sync.
  `ai-specs doctor` reports installed, pinned, and last-synced version.
  `--ignore-cli-version` escape hatch for bypassing pins.
- **Worktree-flow gate modes** (`always` / `ask` / `off`) configurable per project.
- **Plan-build-flow recipe** — two-verb (`/plan`, `/build`) catalog recipe over
  the existing multi-phase change ceremony. Ambient skill-only v2 workflow.
- **VCS pre-merge archive rule** — SDD/OpenSpec artifacts MUST be archived
  before merge; mirrored into GitHub, GitLab, and Bitbucket merge-workflow skills.
- **Post-merge branch cleanup** codified in the GitHub merge-workflow skill
  (worktree removal + branch deletion after squash merge).
- **Recipe eval harness** — opt-in behavior eval for recipes (runtime-level
  verification beyond materialization tests).

### Changed

- `plan-build-flow` v2 is **breaking** for existing `/plan-build-flow` users:
  the skill-only ambient workflow replaces the earlier multi-command ceremony.

### Fixed

- Tag dedup hardening: blank tag values rejected; dedup is order-preserving.

### Migration notes

- Existing projects without `[tool]` behave as before; run `ai-specs sync` once
  to populate lock `[meta]`.
- To pin production projects, add:
  ```toml
  [tool]
  version = "0.12.3"
  policy = "exact"
  ```
  after upgrading the global CLI to that version.

## [0.12.2] — 2026-06-23

Baseline reference for projects already on production tooling. Includes recipe
version pinning, upgrade command, doctor diagnostics, and bundled lock tracking.
