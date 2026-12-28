# Design rules

What the CLI guarantees and the reason is not obvious from the code. These rules used to
live only in `odd/specs`; each was checked against the code when that tree was removed.
Usage is in the other documents. Change a rule here in the same pull request that changes
the code.

## What sync may overwrite or delete

- **The lock is the only authority to delete.** `sync` prunes only what
  `ai-specs/.ai-specs.lock` records as its own: command copies, hook shims, agent links and
  MCP servers. Anything unrecorded is kept and reported, even when it looks generated. A
  record whose file is already gone is dropped, so a file written there later is safe.
- **No message asks the user to delete what ai-specs did not write.** Notices about
  unrecorded files say to delete them only if ai-specs wrote them.
- **An edited governed file is never overwritten.** `sync` records the SHA-256 of what it
  wrote in `[managed."<path>"]`. A file edited since then stays. A file with no record is
  recorded in silence when it equals the rendered content, and otherwise kept with a
  warning. To take the catalog version again: `rm <target> && ai-specs sync`.
- **`update_policy` decides what happens to an unedited copy that is behind the catalog.**
  `auto` (default) renews it; `confirm` and `never-force` keep it with a warning. Any other
  value fails validation. `doctor` warns about edited, diverged and stale non-`auto` files.
- **A recorded command copy or hook shim of a disabled recipe is removed even if edited.**
  Edited command bytes are backed up first. A command that changes during the same run is
  kept for the next sync. Retiring an agent is different: an edited command copy stays.
- **Old gate launchers are backed up before they are removed.** The exact bytes go to a
  content-hash-named backup in the project cache, and the path is printed. Without a backup
  the launcher is kept.
- **Bundled skill copies left in a project are removed only when untouched:** every file
  equals the bundled source or the hash in the lock (CRLF normalized). One edit or one extra
  file keeps the whole copy, which then wins as a local skill.
- **Moves of retired trees are all or nothing.** The overrides of a retired recipe, and the
  old `ai-specs/.recipe/<id>/overrides/`, never overwrite an existing destination: the old
  tree stays with a warning. A symlinked directory or an unreadable lock also stops the
  move, and a failed lock write rolls it back. `ai-specs/.deps/` is never a leftover.
- **A path that leaves the project refuses the run.** If a hook directory resolves through a
  symlink outside the project root, `sync` exits 1 before deleting anything.
- **A user's MCP server is never replaced or removed,** even with the name of one in the
  manifest. A hand-edited ai-specs block in `.codex/config.toml` makes `sync` exit 1 and
  leaves the file as it is.
- **Hook wiring goes when its source goes:** the recipe or hook is disabled, its event
  changes, or the agent leaves `[agents].enabled`. User entries stay. Only the full `sync`
  retires agents, not `sync-agent --<agent>`.

## Sync

- **Fan-out is declared only.** `[project].subrepos` is the only set of targets;
  `.gitmodules` never adds one. `sync` stops at the first target that fails and does not
  undo earlier writes.
- **`[[hooks]]` run in declaration order.** The first `validate-config` failure fails the
  sync. `link-tracker-item`, `sync-item-state` and `comment-verification` only print that
  they are left to the agent; an unknown action is a warning.
- **A repeated sync does not dirty the lock.** `[meta].synced_at` is kept while
  `cli_version` is unchanged.
- **Compact output hides lines that start with `✓`, `·`, `⇢` or `▸`,** and blank lines. A
  notice that must be seen starts with something else (`ℹ`, `!`, `✗`).
- **Sync never acts on host needs.** It prints at most one `host needs:` line and never
  installs, asks, uses the network or fails for that reason.
- **Generated OpenCode, Pi and omp hooks ignore the case of tool names,** because their ids
  can arrive in lowercase.

## Migrations of retired recipes

- **A migration that cannot be exact changes nothing.** The VCS and tracker migrations
  refuse, with `ai-specs.toml` byte for byte intact, when the new recipe is already
  declared, two retired ids are declared, the old value is not a table, or its config
  already sets `provider`. A refusal in one stops the write of both.
- **The gateway migration never guesses.** An existing `[mcp.<server_name>]` entry wins. A
  section without `provider` counts as `executor` only when the project shows it was used
  that way. If the entry is the user's own, nothing is written and `sync` gives both ways
  out. A `custom` provider without `url` fails with the manifest unchanged.
- **Only `sync` writes a migration.** `sync-agent` and the worktree bootstrap render the same
  result without touching `ai-specs.toml`.

## Skills and commands

- **Four tiers: local, recipe, dependency, bundled with the CLI.** The first one that has
  the id wins with its whole directory; files are never merged. In-project dependencies
  (`ai-specs/.deps`) come before cached ones.
- **The same skill id twice in one tier:** the first directory by name wins, with a warning.
  Two enabled recipes that declare the same skill id fail.
- **Commands:** `ai-specs/commands/` wins over a recipe's, and a recipe's over the CLI's.
- **`skills remove` never touches `ai-specs/skills/`,** not even a directory with that id.

## Recipes

- **A `[config.X]` table without `required` is not a field.** It is kept as a section of its
  own, with no error. A field table rejects unknown keys. A `validation.regex` that does not
  compile fails when the recipe is read, not at sync.
- **Tag conflicts are advisory,** also with `conflicts_with`. An invalid `[[bindings]]` entry
  fails the sync.
- **MCP presets merge shallowly.** A key in the manifest replaces the preset's whole value.
- **A recipe README is never written to the project.**
- **`recipe list` shows a recipe that does not parse** as `error (<detail>)`.
- **`test-*` ids are internal fixtures:** `recipe add`, `recipe init` and `sync` refuse them.
- **`recipe configure --sync` does not roll back.** If the sync fails, the status is
  `partial`, the write stays and the failing step is named.
- **`recipe configure` compares values, not text.** An equal value written differently is a
  `no-op`. A value that spans several lines is refused, so no comment is lost.
- **`--ignore-cli-version` is recorded in the report** and passed on to sync. A doctor summary
  that cannot be read is reported as such, never as zero findings.
- **A failed offer to fill `ai-specs.env` does not undo the configuration.**
- **Shape of a recipe's `init.md`** (a convention; no code checks it): `Questions`,
  `MCP Discovery` when `[init].needs_mcp` is set, `TOML Target` and `Post-write`. Each
  question is a `### <key>` that exists in `[config]`. An agent that follows it never writes a
  secret, changes the credentials of a configured MCP, writes a key left at its default, or
  runs `sync` without being told.

## AGENTS.md

- **A `[brief].render` that is not a boolean does not turn rendering off.** `doctor` reports an
  ERROR and `sync` warns.
- **`render = false`:** `doctor` says so as INFO, and warns when enabled recipes declare
  `[provides.brief]` lines nobody will see. `init` writes a one-line placeholder when the
  file is missing. `sync-agent` fails for a subrepo with no `AGENTS.md`.
- **A failed render during `init`** leaves the existing file, or a placeholder, and exits 0.
- **Literal values in `[mcp.*].env` print as `***REDACTED***`.** Only `env` is redacted:
  `command` and `args` print as written.
- **`{config.KEY}` is replaced only in recipe lines.** Project `[brief]` entries are verbatim.
- **The integration branch** comes from the recipe bound to `worktree-isolation`, then
  `worktree-flow`, then `vcs-flow`'s `base_branch`.

## init, guide and setup

- **`init` pre-checks only the agents the repository shows signs of,** never the ones
  installed on the machine. Cancelling writes nothing and exits 1; no agent is a valid choice.
- **`guide init` and `guide brief` in a subfolder of a configured project** name that project
  and say not to run `init` there.
- **`setup` never leaves a chosen agent without its copy.** A copy is kept while a chosen
  agent depends on it. If a link makes two destinations the same file, the file stays.
- **`setup` changes only what it wrote.** An identical `SKILL.md` it did not create is taken
  over; removal deletes `SKILL.md`, and the folder only when empty. A damaged `setup.json`
  stops it with nothing changed.
- **The one-time question appears only in the standard install** (`~/.ai-specs`) with a
  supported agent on the machine, never from a development checkout.

## Host tools

- **Order of installers:** the recipe's `github-release`, Homebrew, the pinned official
  release of `gh`, `glab` or `jq` on Linux (SHA-256 checked, `~/.local/bin`, no sudo), then
  `apt-get`, and otherwise only instructions. A file in `~/.local/bin` that ai-specs did not
  install is never overwritten. ai-specs never runs a shell string from a user or
  `curl | sh`, and never installs git, Node or Docker.
- **Unusable is not missing.** A tool that is too old, broken, off the PATH or logged out is
  reported in that state.
- **`doctor` checks the `gh` and `glab` login offline** and, when a recipe needs Docker, that
  the daemon answers.

## Secrets and environment

- **`ai-specs.env` is owner-only after every write** (0600, temp file and rename). A symlink
  stays a symlink. `doctor` names `chmod 600` for a loose file and does not change it.
- **Names with `API_KEY`, `APIKEY`, `TOKEN`, `SECRET` or `PASSWORD` are typed without echo.**
- **`doctor` never prints a value,** only the variable's name.
- **Moving a legacy env file loses nothing.** A key that already has a value wins,
  `ai-specs/.env` goes before `.envrc`, and the source becomes `.bak` only after a good write.
- **A missing required value is a warning in `sync`,** never a failure or a question.
- **`env_allowed` is lenient.** Bad entries are dropped, a variable with none left is not
  constrained, and warnings never show the configured value.

## MCP bridge and gateway

- **`mcp run` follows no redirect,** and its errors never contain a header, token, code or
  resolved URL.
- **OAuth logins are stored encrypted and owner-only,** and one process renews a token at a
  time, so a rotating refresh token survives. Endpoints of an HTTPS server must be HTTPS.
- **`${PWD}` works even when the agent does not export it.**
- **A server with its own OAuth client never goes through the managed gateway,** because a
  personal login cannot run there. It is rendered directly, with a warning.
- **The gateway is never left with sign-up open.** If the first start fails or is
  interrupted, `gateway up` stops the gateway and exits non-zero, with registration closed
  on disk. If the database does not answer, MetaMCP does not start.
- **`METAMCP_DATABASE_URL` never appears** in process arguments, output or logs.

## Worktrees, delivery and tracker

- **The worktree gate lets these internal schemes through:** `xd`, `skill`, `rule`, `agent`,
  `history`, `artifact`, `local`, `vault`, `mcp`, `issue`, `pr`, `omp`. Only for path tools: in a
  shell command they are literal targets. `../` or an absolute path after the scheme is
  graded as a file.
- **A merged PR or MR proves a merge only when its head is the branch's current tip.**
- **`delivery record` with a new PR or approved commit clears the recorded merge,** so a
  branch reused after a squash is not cleaned on old evidence. The command says so and asks to
  record it again with `--merged-sha`.
- **A ledger that cannot be read is never overwritten or replaced by an empty one.** `doctor` and
  `sync` name the file and how to restore it or move it aside.
- **The branch is the ledger's identity, and it is never guessed.** On a detached HEAD, an
  unborn branch or outside Git the verdict is `identity_unavailable` and no item is picked or
  created. A renamed branch is a new identity; one branch in two worktrees is one.

## Upgrade, doctor and release

- **`upgrade` never installs unverified bytes.** The asset must match the digest in
  `bin/SHA256SUMS` before anything is replaced. No digest exits 1, a failed download or check
  exits 4, a diverged checkout exits 3, and the installed binary stays.
- **Changed file modes alone do not block `upgrade`:** they are restored. `--dry-run` writes
  nothing.
- **Only an ERROR makes `doctor` exit non-zero.**
- **`bin/SHA256SUMS` is regenerated in the pull request** that changes the Go code or an
  embedded tree (`catalog/`, `templates/`, `bundled-skills/`, `bundled-commands/`). Only
  the release workflow builds the binaries and compares.

## Rules audit and evals

- **`rules-audit` tolerates a bad source.** A missing one is `absent` and a manifest that does
  not parse is `parse_error`; neither fails. A target that is not a directory exits 2, a
  failed scan exits 1 with no output. It proposes a new setup only when there is no
  `.cursor/rules`, `.cursorrules` or `AGENTS.md`.
- **Live evals run only with `EVALS_LIVE=1`.** A scenario with `requires_hook = true` is skipped
  on a runtime with no hook before file writes, and counts as neither pass nor fail.
