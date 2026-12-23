---
name: worktree-flow
description: >
  Isolated git worktree workflow for ai-specs change work. Create a dedicated
  worktree under .worktrees/ for any change that writes files, keep pure
  exploration outside a worktree, and clean up merged worktrees safely after
  topologies via the CLI-owned [project].repo_topology and topology-aware
  gate scope via recipes.worktree-flow.config.gate_scope.
license: MIT
metadata:
  author: ai-specs
  version: "1.2"
  scope: runtime
  auto_invoke:
    - "Starting a change that will write files or modify code"
    - "Cleaning up worktrees after a branch is merged"
---

# Worktree Flow

Run file-writing change work in an isolated git worktree under `.worktrees/`,
and remove worktrees safely once their branch is merged. Pure exploration that
writes nothing does not need a worktree.

## When to create a worktree

| Situation | Worktree? |
|---|---|
| Exploration / reading / answering a question (no files written) | No |
| Implementing a change, writing artifacts, editing code | Yes |
| Planning or SDD artifact phases that write files | Yes |
| Any phase that produces committed output | Yes |

## Topology matrix

| Resolved topology | Create | Clean |
|---|---|---|
| `standalone` | `git worktree add <worktrees_dir>/<slug> -b <branch> <integration_branch>` | Single-repo `worktree list` + flush (unchanged) |
| `monorepo-apps` | Same as standalone (naming-only) | Same as standalone |
| `monorepo-submodules` | `git -C <subrepo_path> worktree add <absolute-super>/<worktrees_dir>/<subrepo>-<slug> -b <branch> <integration_branch>` | Enumerate each initialized submodule (`git -C` / `submodule foreach`); never superproject `worktree list` alone |

Topology is CLI-owned: `[project].repo_topology = "auto"` (default) detects
initialized `.gitmodules` entries → `monorepo-submodules`, else `standalone`.
It never auto-selects `monorepo-apps`, it resolves even when this recipe is
disabled, and the deprecated `recipes.worktree-flow.config.repo_topology` alias
is read only for one migration window (the project field wins).

## Gate scope and repository ownership

`gate_scope` is separate from `gate_mode` and `repo_topology`. Classification
requires effective `repo_topology=monorepo-submodules`; explicit
`standalone`/`monorepo-apps` never create a topology bypass:

| Value | Protected owner enforced | Runtime behavior |
|---|---|---|
| `auto` | Proven superrepo and subrepo | Default topology-derived protection; only canonical superrepo planning is excepted. |
| `superrepo` | Proven superrepo only | Subrepo writes are outside this selected enforcement scope. |
| `subrepo` | Proven initialized subrepo only | Superrepo writes are outside this explicit Melón scope. |

Before any write-capable delegation in a cross-repository layout, identify the
owning repository and branch, not just the current directory:

```bash
git rev-parse --show-toplevel
git rev-parse --absolute-git-dir
git rev-parse --git-common-dir
git branch --show-current
```

Central planning artifacts belong to the proven superrepo change tree of the
declared mode (`ai-specs changes status` names it); subrepo code remains subject to its own
protected branch and the separate `plan-build-flow` authorization. If sync or
doctor reports a stale materialized hook without the scope stamp, refresh it
explicitly with `rm <hook-path> && ai-specs sync`; customized hook bytes are
never silently overwritten. The runtime hook is a defense in depth, not the
sole guard for delegated or subprocess writes.

## Request context

Resolve one ai-specs request context with `util.resolve_request_context` before
any create or artifact write: `owner_root` (the repository owning code/VCS for
the request) is distinct from `planning_root` (the canonical planning tree). A
subrepo request owns the submodule but plans under the proven superproject; a
superrepo request owns and plans under the superproject. Missing, ambiguous,
detached, or uninitialized topology fails safe — no owner inference beyond the
toplevel, no planning-root exception. `/worktree-new` is generated Markdown
executed by the agent; there is NO executable `/worktree-new` helper.

## Conventions

- Shared layout: worktrees live under the **superproject**
  `<worktrees_dir>/<…>` (default `.worktrees/`). Under submodules the directory
  is `<subrepo>-<slug>`.
- Branch off the integration branch declared in recipe config
  (`integration_branch`, default `main`).
- Branch name and directory slug match so cleanup can map them 1:1.
- Add `<worktrees_dir>/` to the superproject `.gitignore`.
- Before dispatching a write-capable subagent or task, verify **which git
  repository**, worktree, and branch yourself (`git rev-parse --show-toplevel`,
  `git branch --show-current`, `git worktree list`). Under
  `monorepo-submodules`, confirming the toplevel (which submodule / linked wt)
  is mandatory — not only branch + worktree list. Runtime pre-tool-use hooks
  may not fire for delegated/subprocess tool calls on opencode/pi/omp — do not
  treat the gate as the sole guard for delegated writes.
- If a structured Edit/Write/MultiEdit call is blocked or errors for any
  reason while on a protected branch, that is never grounds to retry the
  write via bash/shell (heredoc, `python3 -c`, `cat >`, `tee`, `sed -i`) —
  using bash to write bypasses the worktree gate entirely.
  - `gate_mode = always`: create a dedicated worktree
    (`/worktree-new`) and write there instead.
  - `gate_mode = ask`: **ask the user** which destination to use and
    wait — a dedicated worktree (recommended), a feature branch in the
    current checkout, or an explicit override to write on the protected
    branch. Do not pick a destination yourself, and do not re-run with
    `WORKTREE_GATE_MODE=off` as a self-authorization shortcut.
  - `gate_mode = off`: the gate does not block; work where the user directs.

## Asking the user (per harness)

When `gate_mode = ask` blocks a write, surface the three destinations with
the harness's **native user-question mechanism** and stop until the user
answers:

| Harness | Mechanism |
|---|---|
| pi | `ask_user_question` (structured options) |
| claude | `AskUserQuestion` (or a direct conversational question) |
| opencode / cursor / omp | the interactive user prompt / inline question |

The user's answer decides the destination; never decide for them, and never
treat the block as permission to bypass the guard.

## Creating a worktree

Prefer the `/worktree-new` command.

### Automatic bootstrap & env inheritance

When `sync_on_create = true` (default) and the managed `.git/hooks/post-checkout`
hook is installed, `git worktree add` automatically runs
`ai-specs sync --worktree-bootstrap --root "$PWD"` on the initial checkout
(`$1 = 0000000000000000000000000000000000000000`). The bootstrap is offline,
cache-only, fail-open, and zero-dirty:

- Materializes only gitignored agent/runtime outputs (skills/commands symlinks,
  MCP configs, hooks, `.agents/plugins/ai-specs/`). Never edits tracked files
  (`AGENTS.md`, `ai-specs/.ai-specs.lock`, `.gitignore`, `ai-specs.env.example`,
  `ai-specs/ai-specs.toml`, `[[provides.user_files]]`) and never clones deps.
- **Nested linked worktrees** (inside `primaryRoot`, e.g. `.worktrees/<slug>`):
  get no `.envrc`; MCP servers read the primary checkout's values.
- **External linked worktrees** (outside `primaryRoot`): receive symlinks for
  each allowlisted file in `inherit_env` (default `"ai-specs.env"`; allowed:
  `ai-specs.env`, `.env`, `"none"`, or `""`) only when absent locally, present
  in `primaryRoot`, and confirmed ignored via `git check-ignore -q`. Existing
  local files are never overwritten. `.envrc` is written only when gitignored
  and the primary checkout's `.envrc` has the old `# managed-by: ai-specs` block.
- Env precedence for CLI and `doctor`:
  `process env > <worktree>/ai-specs.env > <primaryRoot>/ai-specs.env > global ai-specs credentials`.
  Disable automatic bootstrap with `sync_on_create = false`.

### standalone / monorepo-apps

```bash
git worktree add <worktrees_dir>/<slug> -b <branch> <integration_branch>
```

### monorepo-submodules (locked contract)

Destination MUST be absolute. Infer or require `<subrepo>`; validate path-then
unique name; reject uninitialized (`git submodule update --init <path>`).
`<subrepo>` selection and the owner/planning-root split are validated by
`util.resolve_request_context` / `util.resolve_subrepo`. A request whose
context is the **superrepo** MUST NOT infer a subrepo: an explicit, validated
`<subrepo>` is required, otherwise hard-error **before any `git worktree add`**.

```bash
super_abs="$(git -C "$super_root" rev-parse --show-toplevel)"
git -C "$super_abs/<subrepo_path>" worktree add \
  "$super_abs/<worktrees_dir>/<subrepo>-<slug>" \
  -b <branch> <integration_branch>
```

cwd inference uses `git -C`/`rev-parse --show-toplevel` and, for linked
worktrees named `<path>-<slug>`, the **longest** matching submodule path
prefix (see `util.resolve_subrepo`).

## Post-merge cleanup

After a branch is merged into the integration branch, reclaim its worktree.

### Leave the worktree first (hard rule)

Never run `git worktree remove` (or the cleanup script) while `$PWD` is inside
the worktree being removed — that yields `fatal: Unable to read current working
directory`. Always:

```bash
cd <main-repo-root>
```

### Script-first (preferred)

Prefer the materialized verified-Go cleanup launcher (or `/worktree-clean`) over
ad-hoc remove sequences. Run it from the main repository worktree; it owns
post-merge remote deletion and independently verifies remote absence:


```bash
ai-specs worktree-cleanup
```

Optional `--submodule` / `--subrepo` scopes to one module; default = all
initialized. Run with `--dry-run` first to preview removals.

The launcher is conservative by design:

- **Removes** a worktree only when its branch is fully merged into the base —
  detecting both regular/fast-forward merges (ancestry) and squash/rebase merges
  (all of the branch's changes already present in base by patch-id).
- **Preserves** worktrees with uncommitted changes (reported as `dirty`).
- **Preserves** worktrees whose branch is not yet merged (`unmerged`).
- **Never touches** the main worktree or detached-HEAD worktrees.
- Refuses loudly before every worktree, local-branch, or remote-branch delete
  when the branch is protected (`main`, `master`, `development`, `staging`,
  or configured base/integration names).
- **Preserves** a worktree whose branch has no commits of its own yet, and every
  local branch that has no worktree under `<worktrees_dir>`.
- Deletes a remote branch only when the integration branch of that remote has its
  current tip in its history, whoever pushed it. After a squash or a rebase it does so
  only when that tip is the commit that was checked and every push came from this
  clone. Otherwise it prints `kept …` with the reason and leaves the remote and the
  local branch. Do not delete a kept branch on your own: ask the user.
- Removes nothing when `auto_remove_merged = false`.
- Under submodules, enumerates per-module lists; uninitialized modules are
  skipped.

### Manual fallback

Only if the script is unavailable: from the main repo root, `git worktree
remove <path>`, then `git branch -d <branch>`. After a squash or a rebase the
commits are rewritten, so `-d` refuses with "not fully merged" and
`git branch -D` is required — the same fallback the script uses. Stop without
deleting if the worktree is dirty.

This honors the project rule: never revert or discard changes you did not make.

### Candidate-view store (separate)

This cleanup covers `.worktrees/` only. Native review candidate views live under
the shared git dir (`.git/gentle-ai/candidate-views`) and are controller-owned.
After the merged-worktree pass, load the `worktree-candidate-cleanup` skill to
audit that store and, only when every eligibility proof holds, reap stale
candidate views and their matching `*.owner.json` markers. Never delete candidate
views or markers ad hoc.
