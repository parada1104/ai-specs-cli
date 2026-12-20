# Plan / Build Flow — Refutations, Scope & Cross-Repo Boundaries

Expanded reference for [SKILL.md](../SKILL.md). Consult this file when a change
with no folder hits an R-a/R-b refutation, when configuring `high_risk_paths`,
`product_exclude`, `require`, or `risk_thresholds`, or when working under a
submodule topology.

### Refutations of a `none` change

The CLI cannot prove a small task, so a change with no folder and no archive
is a valid declaration that passes, in `odd` without ever reading its plan. Only a contradiction of the diff
refutes it, graded at the pre-merge guardian and (for R1 and R2) at the write gate:

- **R-a** — the branch changes `odd/specs/**` or `openspec/specs/**` and the
  change carries no delta, active or archived. That is a promotion bypass.
  Exit: write the delta under `<mode>/changes/<change>/specs/` and run
  `ai-specs specs promote`. The blocker names the canonical spec, the change and
  the delta path. A pure move between the two canonical trees does not count:
  an added spec whose git blob equals a spec the same diff deletes from the
  other tree, one deletion per addition. A changed byte, a copy, or a deletion
  with no counterpart still blocks.
- **R-b** — the branch changes a path the project declares as high-risk. The
  list is opt-in and project-owned: `[recipes.plan-build-flow.config]
  high_risk_paths` in `ai-specs/ai-specs.toml`, an array of path patterns where a
  trailing `/**` covers a prefix and anything else is a whole-path shell-style
  match. The key is not declared in the recipe schema, so write it by hand; a
  project that declares nothing is never refused by R-b. The response is
  per-mode: in `openspec` the change must carry a plan (tier light), because the
  plan is where the verification evidence lives (enforced at both the write gate
  and the pre-merge guardian); in `odd` one commit of the
  range must carry a `Risk: item N (<reason>)` trailer, N in 1..6 — a bare
  `Risk: none` does not satisfy it — and the write gate never blocks a pending
  write before a commit can exist, enforcing `Risk:` once a high-risk edit is
  committed (and at `gates premerge`). The six items are: 1 data or irreversible
  effects that cannot be rebuilt (migrations, rewriting or deleting stored data,
  format changes, writing stored data without validation); 2 security (auth,
  permissions, credentials, secrets, guards, sandbox); 3 contracts others
  already consume (public API, CLI flags, config formats, exports, mirrored
  prompts — adding a flag or a command is not); 4 concurrency; 5 delivery or
  environment (installers, release, CI, deploy, dependencies); 6 no test would
  catch a regression in what changes. The change's author records the trailer:
  choosing the item is part of the change's evidence, exactly like naming its
  artifacts, and never a permission the user has to grant first — a blocked
  agent picks the item that actually applies and closes the change with it.

No diff computable means no refutation: without a base ref, in a shallow clone
or outside a repository, the guardian refutes nothing rather than blocking every
small change. `--base <ref>` pins it, and CI passes the pull request's base sha.

## Product Scope, `changes next` & Target Branch

Product scope is one predicate, not a folder list: product work is any graded
path — never agent configuration, never the planning artifacts — outside the
planning trees `odd/` and `openspec/`. The write gate's `work-start` checkpoint,
the workstream discriminator, the divergence list and `ai-specs changes status`
all read it, so a change that only touches `internal/` or `cmd/` is a change like
any other. A project that generates, vendors or otherwise does not own a tree
names it in `[recipes.plan-build-flow.config] product_exclude` of
`ai-specs/ai-specs.toml`: an array of path globs where `**` covers any number of
segments and `*` stays inside one, written by hand like `high_risk_paths`
because the recipe schema only describes scalar fields. A malformed value is
reported as a note and never applied, so the scope never changes silently.

`ai-specs changes next --root <repo-root>` is the one-step projection of
`ai-specs changes status`: the next step, the `target:` it was graded against,
the `checkpoint:` with its posture and every `blocked:` / `advice:` / `unknown:`
line, exit `0`/`2`/`3`. Advise is the default, so R3 (the product diff over the
size or module threshold), R4 (a deleted `high_risk_paths` path) and R5 (a plan
whose `S#` requirements HEAD does not certify with a verify receipt) never change the exit; a
project declares `require = ["merge"]` and/or `risk_thresholds = { lines = 1000,
modules = 5 }` in `[recipes.plan-build-flow.config]` to require them and to
override the CLI defaults. Both keys are written by hand like `product_exclude`,
because the recipe schema models scalars only; a malformed value is reported as
a note and not applied, so the CLI default stays and an unreadable declaration
never looks like an absent one. The branch a worktree integrates into is a
per-worktree fact: `ai-specs changes target --root <repo-root>` records it,
inferred from the branch the worktree was cut from, and `--set <branch> --reason
<text>` records an explicit override. `integration_branch` stays the default for
every branch with no record, and `status`/`next`, the local merge proof and
`worktree-cleanup` read the recorded target.

Tracker item closure is recorded by `ai-specs worktree-cleanup` after the merge.
The Tracker-domain checkpoint this guardian stays separate from is `pre-merge`
(`ai-specs tracker-card-gate --root <root> --checkpoint pre-merge`): it is not
this OpenSpec archive, it never moves the change folder, and this guardian never
grades or writes tracker state.

## Cross-Repository Boundaries (Expanded)

- For a recognized initialized submodule linked worktree in the supported shared
  layout, derive the planning root from repository **topology** and use the
  containing **superproject** as the central source of truth.
- The canonical `openspec/changes/<slug>/` tree belongs to that superproject.
  Central active-plan lookup and planning-artifact writes are allowed only under
  `openspec/changes/**`, including its archive subtree; this is not a bypass for
  superproject production paths.
- **Standalone** repositories and non-submodule worktrees retain nearest-root
  behavior. If the relationship cannot be established, resolution is **fail-safe**
  and falls back to that nearest repository rather than guessing a parent.
- **`artifact_scope = "subrepo"`** (`[project]`, default `"root"`) inverts the two
  rules above: the ODD artifacts of a change live in the repository the session
  runs in, so `--root` is that repository (the submodule), never the
  superproject, and the CLI discovers the central `ai-specs.toml` itself. The
  superproject then owes no plan and no change for its own transversal docs and
  config work. A change that spans two repositories is two changes with the same
  name, one per repository, coordinated by you; `ai-specs changes status` only
  reports the same name in a sibling subrepo and never blocks. Moving a project
  that still holds its artifacts in the superproject is the runbook in
  `docs/artifact-scope.md`. Without the key, the paragraphs above apply as written.
- Keep one canonical plan: no duplication, synchronization, or orchestration
  across subrepositories, and no worktree, branch, or pull-request side effects.
