# Worktree Flow recipe

Isolated git worktrees under `.worktrees/` for ai-specs change work, with safe
post-merge cleanup.

## What it provides

- **Skill `worktree-flow`** — when to create a worktree (file-writing work) vs.
  stay outside one (pure exploration), naming conventions, and cleanup rules.
- **Commands `/worktree-new`, `/worktree-clean`** — agent-facing flows to create
  a worktree for a change and to reclaim merged worktrees.
- **`ai-specs worktree-cleanup`** — the CLI verb (no materialized script): removes
  only merged + clean worktrees, preserves dirty and unmerged ones, never touches
  protected heads, deletes a remote branch only with [firm proof](#remote-branches), verifies
  remote absence with `git ls-remote --heads`, and closes the matching tracker-ledger
  item at `archive-close` before any destructive removal.
- **Managed `.git/hooks/post-merge` and `.git/hooks/post-checkout` triggers** — two
  short CLI hooks. `post-merge` runs cleanup at a merge boundary (including a
  fast-forward pull). `post-checkout` runs `ai-specs sync --worktree-bootstrap
  --root "$PWD"` (offline, cache-only, zero-dirty, fail-open) on the initial
  checkout of a new linked worktree (`$1 = 0000...0000`), and runs
  `ai-specs worktree-cleanup --if-integration` on subsequent branch checkouts.
  Sync regenerates both while they are its own and preserves any other hook,
  printing how to opt in. They are workflow-agnostic: no SDD/ODD/OpenSpec
  dependency and no provider mutation. Cleanup may perform the documented
  read-only PR merge-commit acquisition when local proofs are inconclusive.

## Enable

```toml
[recipes.worktree-flow]
enabled = true
version = "1.6.0"

[recipes.worktree-flow.config]
worktrees_dir = ".worktrees"
integration_branch = "main"
auto_remove_merged = true
gate_scope = "auto"
gate_impl = "auto"
```

Repository topology is CLI-owned and declared once on the project:

```toml
[project]
repo_topology = "auto"   # auto | standalone | monorepo-apps | monorepo-submodules
```

Planning, sync stamping, the brief, `doctor`, and `status` all read that one
value, and it keeps resolving even when this recipe is disabled.
`recipes.worktree-flow.config.repo_topology` stays readable as a deprecated
alias for one migration window (the project field wins; a recipe-only value is
reported with a deprecation marker), and it is never written by new flows.

Then run `ai-specs sync`. Sync writes the resolved policy (`worktrees_dir`,
`integration_branch`, `auto_remove_merged`, `[project].repo_topology`, protected branches,
`sync_on_create`, `inherit_env`) into the per-project cache snapshot, and
`ai-specs worktree-cleanup` / `ai-specs sync --worktree-bootstrap` read that
snapshot — never `ai-specs.toml`, except that `auto_remove_merged = false` there stops
`worktree-cleanup` at once. Without a snapshot `worktree-cleanup` removes
nothing and exits 2, telling you to run `ai-specs sync` first. There is no
launcher script and no `WORKTREE_CLEANUP_BIN` escape hatch: cleanup always runs
through the installed CLI.

### Zero-dirty bootstrap & non-copying env inheritance

- **Nested linked worktrees** (inside `primaryRoot`, e.g. `.worktrees/<slug>`):
  no `.envrc` is written; MCP servers read the primary checkout's values.
- **External linked worktrees** (outside `primaryRoot`, e.g. `~/orca/workspaces/...`):
  each allowlisted file in `inherit_env` (`ai-specs.env`, optionally `.env`) is
  symlinked from `primaryRoot` only when absent locally, present in `primaryRoot`,
  and confirmed gitignored (`git check-ignore -q`). Local files are never
  overwritten. `.envrc` is written only when gitignored and the primary
  checkout's `.envrc` already has the old `# managed-by: ai-specs` block.
- **Env fallback precedence:**
  `process env > <worktree>/ai-specs.env > <primaryRoot>/ai-specs.env > global ai-specs credentials`.
- `ai-specs doctor` reports inherited provenance cleanly with no false warnings.

## Worktree-gate modes

`worktree-flow` also gates writes to the main worktree on protected branches via
`gate_mode`:

| Mode | Behavior |
|---|---|
| `always` | Current strict behavior: block writes to the main worktree on protected branches. |
| `ask` | Block, and direct the agent to ask the user to choose a destination: a dedicated worktree (recommended), a feature branch in the current checkout, or an explicit protected-branch override. The agent must not self-bypass. |
| `off` | Disable the gate entirely; writes are allowed even on protected branches. |

Default: `always`.

## Gate implementation (`gate_impl`)

The gate ships inside the **single zero-dependency Go CLI**. There is no launcher
script: both gate hooks are CLI-served, so `ai-specs sync` renders the command
`exec <installed CLI> worktree-gate --hook <id>` and materializes nothing at
`ai-specs/recipes/worktree-flow/hooks/worktree-gate.sh`. A copy left there by an
older sync is stale: `ai-specs sync` removes it (one notice when it was edited)
and `ai-specs doctor` warns while it exists.
`gate_impl` accepts `auto` (default) or `go`, both selecting the CLI-provided
gate. `gate_impl = bash` is rejected at sync.

The rendered command resolves the CLI that ran sync (`dist/ai-specs`) first and
`ai-specs` on `PATH` second, and fails open with one warning when neither is
usable. Handoff is `exec`, so stdin and the exit code pass through untouched.
`WORKTREE_GATE_MODE` and `WORKTREE_GATE_SCOPE` remain per-invocation overrides
(read by the gate itself); `WORKTREE_GATE_PROTECTED` overrides the snapshot value.
There is no `WORKTREE_GATE_BIN`: the override existed only in the retired
launcher, together with `WORKTREE_GATE_VERIFY`. The process `$PWD` remains the
gate's fallback for an invalid event cwd.

**Doctor severities (worktree-gate):** `gate_impl = bash` (manifest or stamp) is
ERROR — set `auto` or `go`, then `ai-specs sync`. A leftover
`hooks/worktree-gate-legacy.sh` on disk is INFO (inert; `rm
ai-specs/recipes/worktree-flow/hooks/worktree-gate-legacy.sh`). A missing or
non-executable CLI is ERROR — reinstall ai-specs via `install.sh`. A failing
CLI selftest is ERROR — run `ai-specs upgrade`. Doctor is read-only.

**Recovery:** per invocation, `WORKTREE_GATE_MODE=off`. Full revert is install
the previous CLI and run `ai-specs sync`. The gate ships inside the CLI release
and is covered by the CLI trust root; no separate gate binaries are published.

## Topology-aware gate scope

`gate_scope` is independent from both `gate_mode` (whether enforcement runs)
and `repo_topology` (where worktrees are created and cleaned). The hook stamps
both values and accepts a per-invocation `WORKTREE_GATE_SCOPE` override; invalid
overrides or stale stamps warn and fall back safely to `auto`.

| Scope | Protected owner enforced | Policy |
|---|---|---|
| `auto` | Proven superrepo and subrepo | Topology-derived behavior; canonical superrepo planning paths are the only exception. |
| `superrepo` | Proven superrepo only | Subrepo writes are outside this selected enforcement scope; central planning remains the explicit superrepo exception. |
| `subrepo` | Proven initialized subrepo only | Superrepo writes are outside this selected scope for the Melón workflow; this is intentional and explicit. |
Topology classification requires effective `repo_topology=monorepo-submodules`.
Explicit `standalone` or `monorepo-apps` never gains a central bypass merely
because initialized modules are present. For a proven initialized-submodule
topology, the only protected superrepo planning exceptions are the component-aware
canonical descendants `<superrepo>/openspec/changes/**`, `<superrepo>/odd/changes/**`,
and `<superrepo>/odd/tasks/**` (including archive and nonexistent descendants).
Symlink escapes, prefix lookalikes, unrelated repositories, and ambiguous Git relationships remain blocked or fail open
conservatively. Linked worktrees stay allowed before scope evaluation.
Production authorization remains owned by the `plan-build-flow` gate; a central
plan does not authorize subrepo code writes.

**Delegation caveat:** the gate is a `pre-tool-use` hook. On opencode/pi/omp it
may not see tool calls made inside a delegated subagent/task (separate process
or host gap — see `docs/runtime-hooks.md`). Before dispatching write-capable
subagents, verify worktree and branch yourself; do not rely on the hook alone.

**Shell-write coverage:** the same gate also best-effort blocks shell/bash
commands (`>`, `>>`, `tee`, `sed -i`/`perl -i`, `cp`/`mv`, interpreter
heredoc/`-c` write calls) that would write into the protected main worktree —
closing the gap where an agent falls back to bash after a blocked or errored
Edit/Write. This is a **heuristic, not a sandbox**: obfuscated or multi-stage
writers (`awk`, `dd`, base64-piped content, opaque `bash -c "$(...)"`) can
still evade it by design (fail-open on ambiguity), and coverage is uneven by
harness — see the coverage matrix in `docs/runtime-hooks.md`.

## Config

| Key | Default | Meaning |
|---|---|---|
| `worktrees_dir` | `.worktrees` | Directory that holds per-change worktrees. |
| `integration_branch` | `main` | Branch worktrees are created from and merged into. |
| `auto_remove_merged` | `true` | `false` turns every removal off: worktrees, local branches and remote branches, from the git hooks and from `ai-specs worktree-cleanup`. It takes effect at once; run `ai-specs sync` after setting it back to `true`. |
| `sync_on_create` | `true` | Automatically bootstrap gitignored agent/runtime outputs and env inheritance in new linked worktrees on `post-checkout` (offline, zero-dirty, fail-open). |
| `inherit_env` | `"ai-specs.env"` | Space- or comma-separated allowlist of env files symlinked from `primaryRoot` into external linked worktrees when gitignored. Strictly restricted to `ai-specs.env`, `.env`, `none`, or empty string. |
| `gate_mode` | `always` | Main-worktree gate mode: `always`, `ask`, or `off`. |
| `gate_scope` | `auto` | Scope policy: `auto`, `superrepo`, or `subrepo`; only proven superrepo `openspec/changes/**`, `odd/changes/**`, and `odd/tasks/**` planning paths receive an exception. |
| `gate_impl` | `auto` | Gate implementation: `auto` / `go`. |
| `WORKTREE_GATE_SCOPE` | — | Optional per-invocation override of the stamped scope; invalid values warn and fall back safely. |
| `repo_topology` | — | **Deprecated alias** of `[project].repo_topology`, read-only for one migration window. Declare topology on the project: `auto` (initialized `.gitmodules` → `monorepo-submodules`, else `standalone`), `standalone`, `monorepo-apps` (naming-only; same mechanics as standalone), or `monorepo-submodules`. |
| `WORKTREE_GATE_PROTECTED` | `main development` | Space-separated branch names where the `worktree-gate` hook blocks Edit/Write in the main worktree. Passed to the rendered hook as the `WORKTREE_GATE_PROTECTED` env var. |

The branch a worktree integrates into is a per-worktree fact, not only project
config: `ai-specs changes target --root <repo-root>` records it, inferred from the
branch the worktree was cut from (a branch cut from `epic/x` integrates into
`epic/x`), and `--set <branch> --reason <text>` records an explicit override.
`integration_branch` stays the default for every branch with no record and the
toml is never rewritten. `ai-specs changes status`/`next`, the local merge proof
and `ai-specs worktree-cleanup` read the recorded target: cleanup removes a
worktree proven merged into its own target and preserves one whose branch is
the integration target of an open branch.

## Repo topologies

| Resolved topology | Create | Clean |
|---|---|---|
| `standalone` | `git worktree add <worktrees_dir>/<slug> …` | Single-repo scan (unchanged) |
| `monorepo-apps` | Same as standalone (naming-only) | Same as standalone |
| `monorepo-submodules` | `git -C <subrepo> worktree add <absolute>/<worktrees_dir>/<subrepo>-<slug> …` | Enumerate each initialized submodule and the superproject, each in its own pass; never superproject `worktree list` alone |

Shared layout: worktrees always live under the **superproject**
`<worktrees_dir>/` (default `.worktrees/`). Under submodules the directory name
is `<subrepo>-<slug>`.

## Cleanup ownership

The old `ai-specs/recipes/worktree-flow/overrides/bin/worktree-cleanup.sh` launcher
is retired. It was an override, so a user could edit it; `ai-specs sync` now
removes every copy — including a modified one, with a one-line notice — and never
writes it again. Cleanup lives in the CLI verb, whose config comes from the sync
snapshot, so a local edit would have no effect anyway.

Runtime hook scripts follow gate provenance instead of template policy. Sync
records a baseline of the exact bytes the CLI last rendered for each generated
hook. Since both worktree-flow gate hooks are CLI-served there are no gate bytes
to baseline: a gate copy from an older sync is stale and is removed (or, when
user-edited, removed with one notice), and `doctor` reports it until it is gone.
For a hook a recipe still materializes as a script, the baseline decides:

- baseline matches current bytes → unmodified; sync may force-update the gate
  and re-record the baseline;
- bytes differ from the baseline → user-modified (a byte mismatch); sync
  preserves the gate and warns;
- no baseline → unknown provenance (a missing baseline); sync preserves the gate
  and warns, and records a baseline only when the CLI itself renders the gate.

Runtime hook scripts are no longer rewritten unconditionally.

To explicitly replace a customized gate (after its exact pre-refresh bytes are
saved to a cache-only immutable backup):

```bash
ai-specs sync --refresh-gates
```

or remove the gate and resync: `rm <gate-path> && ai-specs sync`.

After a user-modified warning, re-apply any local customizations to the refreshed
gate as needed.

## Post-merge lifecycle close

Sync writes a managed `.git/hooks/post-merge` hook, a short `sh` script that ends
in `exec ai-specs worktree-cleanup`. At a merge boundary it invokes the CLI,
which closes the matching open
`tracker-ledger` item at `archive-close` (matched on the Git common dir + branch,
ignoring any stored change slug) **before** removing a provably merged worktree or
local branch. The close is idempotent and never reopens a closed row (D17), and it
performs no provider or network call — it writes only the local ledger store under
`<git-common-dir>/ai-specs/ledgers/`.

The hook is fail-open for the merge itself: it reports cleanup failures on stderr
and exits `0`, so it never changes the already-sealed merge outcome. The
destructive cleanup it triggers fails closed: if the ledger close cannot be
persisted, the candidate worktree/branch is preserved instead of removed. Without
the hook, the direct tracker host
(`ai-specs tracker-card-gate --root <root> --checkpoint archive-close`) remains
the fallback.

`ai-specs sync` writes the hook when it is absent or its own (it carries the
worktree-flow marker, or is byte for byte a hook an earlier version generated),
and the same applies to `post-checkout` by marker. Any other hook, including a
versioned one under `core.hooksPath`, and any symlink is preserved, and sync
prints the line to add to opt in, before any `exit` or `exec`. With husky 9 it
names `.husky/<hook>`, because husky rewrites `.husky/_`. The hook carries no policy: the
verb reads the project's snapshot, so a customized project never silently falls
back to `.worktrees`/current HEAD during automatic cleanup. A local edit of a
marked hook is overwritten on the next sync. The hook keeps its git resolution
(`git rev-parse --git-path hooks`), so in a linked worktree it lands in the
shared hooks directory of the main repository.

## Post-merge remote cleanup

GitHub's `delete_branch_on_merge` setting is intentionally false because it is
repo-wide and cannot exempt the long-lived `development` branch. GitHub exposes
no per-PR override. Likewise, `gh pr merge --delete-branch` cannot delete the
local head in this multi-worktree layout when the base branch is already checked
out in the main worktree. Run cleanup as a separate step from the main worktree:

```bash
cd <main-repository-root>
ai-specs worktree-cleanup
```

The Go cleanup command repeats the protected-name check immediately before
worktree removal, local branch deletion, and remote branch deletion.

### Remote branches

A remote branch is deleted only when all of this is true at that moment:

- the integration branch of that same remote already has the work. A merge you have not
  pushed yet does not count;
- the branch's current tip on the remote is itself a commit of that integration branch, as
  after a merge commit, whoever pushed it. After a squash or a rebase it is not, so then the
  tip must be the commit that was proven merged, and every value this clone has seen the
  branch take there must have been pushed from this clone;
- the remote pushes only to the repository it reads.

The deletion is conditional on that tip, so a push that arrives in between wins, and
the remote ref is then verified absent with `git ls-remote`. If any proof is missing,
the remote branch and the local branch stay, one line says why, and a later cleanup
tries again. Some reasons never go away, such as a colleague's push to a branch merged by
squash. To delete such a branch yourself: `git push <remote> --delete <branch>`.

This includes a long-lived branch such as `release/2.0` if you work on it in a worktree
under `worktrees_dir` and it is merged: use a branch of your own there instead.

The cleanup implementation lives in the CLI (`worktree-gate --cleanup`), and its
policy comes from the sync snapshot.

## Worktree ledger port

Cleanup classification is a **domain port** of the autonomous Go ledger core, not an
ad-hoc merge check in the actuator. `ledger.EvaluateWorktree` is a pure evaluator over
one normalized observation — `detached`, `dirty`, `ownCommits`, `localMerged`,
`prMergeCommit`, `mergeCommitInBase` — returning one outcome (`detached` / `dirty` /
`no commits of its own` / `merged` / `unmerged`) in safety order: detached, then dirty,
then merge proof, which counts only for a branch with commits of its own. It never shells
out, reads the clock, touches the filesystem, or calls a provider, and it reuses no
Tracker witness, store, or checkpoint. The Worktree and Tracker ports are separate;
no universal artifact schema is introduced.

The accepted observations are pinned by a JSON golden corpus under
`gate/ledger/testdata/worktree-ledger-corpus/` (detached, dirty, no own commits, local merged, PR merge
commit in base, PR commit outside base, no evidence). Loading it from Go and requiring
at least one preserve and one merged case keeps the corpus from passing vacuously.

**Acquisition stays in cleanup.** `cleanup.go` is the single Go actuator: it gathers
git facts, feeds the port a normalized observation, and owns every destructive check
(protected branches, worktree-held branches, remote-deletion ordering, and the
tracker-ledger close before removal). The optional provider seam is **read-only**:
after local ancestry/patch/tree proofs are inconclusive, cleanup may run
`gh pr list --head <branch> --state all --json mergeCommit` and accept a merge commit
only when it is reachable from an already-resolved local base candidate. Base
resolution never fetches or touches the network, and the seam fails closed — a
missing, failing, or malformed `gh` yields no evidence, so the candidate is preserved.
Cleanup performs no provider API (create/update/move/comment/label) mutation; its
destructive actions remain the host git operations and run only after a proven merge.

## Cleanup contract

| Worktree state | Action |
|---|---|
| Branch merged into base (regular **or** squash/rebase) or PR merge commit proven reachable from a resolved base candidate, clean | removed |
| No commits of its own (a worktree you just created), or its last commit was not made in it (it came from a pull, or it was made before the worktree existed) | preserved (`no commits of its own`) |
| Another worktree inside it, also one of a submodule | preserved (`contains the worktree …`) |
| Local branch without a worktree under `worktrees_dir` | preserved, also on the remote (`kept`) |
| Uncommitted changes | preserved (`dirty`) |
| Branch not merged | preserved (`unmerged`) |
| Main / detached HEAD | never touched |

Squash/rebase merges are detected by patch-id (`git cherry`), since the squashed
commit is not an ancestor of the base branch. The local evidence cleanup accepts,
in order, against each resolved base candidate:

1. the branch tip is an ancestor of the base (regular or fast-forward merge);
2. every branch commit has a patch-id match on the base (`git cherry`, rebase);
3. the branch's combined diff from the merge-base equals the base's;
4. one non-merge base commit since the merge-base carries the branch's combined
   patch-id (a GitLab, Bitbucket or GitHub squash, directly on the target or
   behind a merge commit), and no base commit carries its inverse (a revert);
5. every path the branch changed has the same tree entry on the base.

A squash edited while merging (a conflict resolved on the host) matches none of
these. When no local proof succeeds, cleanup may fall back to the read-only
`gh pr list` merge-commit evidence described above; missing or out-of-base
evidence preserves the candidate.

When a branch is kept as unmerged and the host could not be asked (CLI not
installed, no login, or Bitbucket, which has no CLI), cleanup prints the cause and
the next step once per run. For Bitbucket, record the merged PR with
`ai-specs delivery record --approved-sha <tip> --merged-sha <merge commit>` and
rerun: the record counts only when the approved head is the branch tip and the
merge commit is reachable from the integration branch.

**Submodules.** A merged worktree whose checkout has initialized submodules (detached
HEAD, the git default) is removed with `git worktree remove --force`, because git
refuses a plain removal of such a checkout. That happens only after every
initialized submodule, recursively, is proven integrated: no uncommitted or
untracked change, no stash entry, and no commit on HEAD or a local branch that no
remote-tracking ref contains. Any submodule that fails the proof, or that git cannot
answer for, makes the worktree `dirty` and preserves it; the proof runs again right
before the forced removal. Under the submodule topologies the superproject is cleaned
in its own pass alongside each module; a module scope names modules only and never
falls back to the superproject (on a repository with no initialized submodule the
scope is inert and the single root pass runs). A final base sync of a detached submodule pass is
reported as `skipped base sync <base> (detached HEAD)`; a submodule checked out on a
different branch still fails the sync.

Run with `--dry-run` to preview before removing anything.
