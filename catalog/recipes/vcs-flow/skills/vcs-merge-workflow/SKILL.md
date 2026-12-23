---
name: vcs-merge-workflow
description: >
  Provider-neutral merge workflow for feature branches created in worktrees.
  Uses the base branch and provider from [recipes.vcs-flow.config] (base_branch,
  provider). The provider adapter in adapters/ supplies the transport commands:
  GitHub (gh), GitLab (glab + jq) or Bitbucket (Atlassian Remote MCP v2, bitbucket).
license: MIT
metadata:
  author: ai-specs
  version: "1.0"
  generatedBy: "manual-runtime"
  scope: [root]
  auto_invoke:
    - "Merging a feature branch into development"
    - "Creating a pull request or merge request from a worktree"
    - "Cleaning up a worktree after merge"
    - "Finishing work on a feature branch"
    - "Syncing development after a merge"
---

# VCS Merge Workflow

Use this skill only when the user explicitly asks to create a PR/MR, merge, finish
a branch, or clean up after merge.

Use the base branch from `[recipes.vcs-flow.config]` (`base_branch`). The provider
comes from `[recipes.vcs-flow.config]` (`provider`, default `github`). Read the
matching adapter and follow its command table, preflight, remote owner parsing and
merge-commit lookup:

| `provider` | Adapter | Transport |
|------------|---------|-----------|
| `github` (default) | [`adapters/github.md`](adapters/github.md) | `gh` CLI |
| `gitlab` | [`adapters/gitlab.md`](adapters/gitlab.md) | `glab` + `jq` CLI |
| `bitbucket` | [`adapters/bitbucket.md`](adapters/bitbucket.md) | `bitbucket` MCP (Atlassian Remote MCP v2, `https://mcp.atlassian.com/v2/mcp`) |

Honor any no-push/no-merge rules declared for the project. Stop with the exact
blocker when the adapter's CLI or MCP is missing or unauthenticated.

## Artifact ownership

This skill owns provider transport, PR/MR review and merge, and worktree/branch
cleanup only. It does not own SDD/OpenSpec planning, spec promotion, archive, or
the pre-merge artifact guardian, and it imposes no planning-artifact
precondition on the branch.

When the `plan-build-flow` recipe is enabled, that recipe owns artifact
planning, promotion, and archive, together with its own pre-archive and
pre-merge gates; finish them before requesting this skill's merge. A project
that does not enable Plan Build can create and merge a PR/MR with no OpenSpec
change tree.

## Preconditions

- User explicitly requested PR/MR, merge, or cleanup.
- Working branch belongs to one focused change.
- Worktree has no unrelated uncommitted changes.
- Required verification evidence is complete or the user accepts the gap.
- The adapter's CLI or MCP is installed/connected and authenticated.

## Runtime Preflight (shared)

Read the recipe config and validate the provider before anything else:

```bash
# Runtime Preflight: read vcs-flow config (shared)
ROOT=$(git rev-parse --show-toplevel 2>/dev/null || pwd)
TOML_FILE="$ROOT/ai-specs/ai-specs.toml"
[ -f "$TOML_FILE" ] || TOML_FILE="$ROOT/ai-specs.toml"
vcs_cfg() {
  [ -f "$TOML_FILE" ] || return 0
  awk -v key="$1" '
    /^[[:space:]]*\[/ { s = $0; gsub(/^[[:space:]]+|[[:space:]]+$/, "", s); in_sec = (s == "[recipes.vcs-flow.config]"); next }
    in_sec && $0 ~ ("^[[:space:]]*" key "[[:space:]]*=") {
      v = $0; sub(/^[^=]*=[[:space:]]*/, "", v); sub(/[[:space:]]*(#.*)?$/, "", v); gsub(/^["'\'']|["'\'']$/, "", v); print v; exit
    }
  ' "$TOML_FILE"
}
PROVIDER=$(vcs_cfg provider); [ -n "$PROVIDER" ] || PROVIDER=github
EXPECTED_OWNER=$(vcs_cfg expected_owner)
AUTO_SWITCH=$(vcs_cfg auto_switch_account); [ -n "$AUTO_SWITCH" ] || AUTO_SWITCH=false
PR_TEMPLATE=$(vcs_cfg pr_template)
case "$PROVIDER" in
  github|gitlab|bitbucket) ;;
  *) echo "**Blocker**: unknown vcs-flow provider '$PROVIDER' (expected github, gitlab or bitbucket)."; exit 1 ;;
esac
[ -z "$PR_TEMPLATE" ] || echo "pr_template=$PR_TEMPLATE"
```

When `expected_owner` is empty (default), skip the owner check below entirely.
Otherwise, after the adapter's `$REMOTE` is resolved, verify the remote owner:

```bash
# Remote owner check (shared; $REMOTE comes from the adapter)
if [ -n "$EXPECTED_OWNER" ]; then
  REMOTE_URL=$(git remote get-url "$REMOTE")
  REMOTE_OWNER=$(printf '%s\n' "$REMOTE_URL" | sed -E 's#^(https?://[^/]+/|ssh://[^/]+/|[^@/]+@[^:/]+:)##' | cut -d/ -f1)
  if [ "$REMOTE_OWNER" != "$EXPECTED_OWNER" ]; then
    echo "**Blocker**: remote '$REMOTE' owner is '$REMOTE_OWNER'; expected '$EXPECTED_OWNER'."
    exit 1
  fi
fi
```

The adapter preflight (CLI install or MCP connection, authentication, and any account match) runs
before the push. A blocker there stops the flow before anything is pushed.

## PR/MR Template Resolution

Before creating a PR/MR, resolve the body template using this exact 3-step precedence:

1. Explicit `[recipes.vcs-flow.config].pr_template` (e.g. `.github/PULL_REQUEST_TEMPLATE.md`
   or `.gitlab/merge_request_templates/Default.md`), if set and resolving to a regular
   file inside the project root.
2. Materialized project user file:
   - `ai-specs/recipes/vcs-flow/pr-template.md` (`provider = "github"` or `"bitbucket"`)
   - `ai-specs/recipes/vcs-flow/mr-template.md` (`provider = "gitlab"`)
3. Bundled recipe default template under the `vcs-flow` catalog (`templates/github-pr.md`,
   `templates/gitlab-mr.md`, or `templates/bitbucket-pr.md`).

Populate the PR/MR body strictly from verified evidence collected on the current
branch HEAD: never invent test or check results, and never check off unverified
checklist items. If a verification step was skipped or failed, record that fact
honestly.

## Head branch class

Before merge and cleanup, resolve `HEAD_BRANCH` = the PR/MR source branch name.

**Protected heads** (exact match): `main`, `master`, `development`, `staging`,
plus configured `[recipes.vcs-flow.config].base_branch` and (when set)
`[recipes.worktree-flow.config].integration_branch`.

**Feature heads**: everything else — including `release/vX.Y.Z`, `feat/*`, `fix/*`.

Prefer shipping to `main` from a disposable `release/vX.Y.Z` head, not from
`development` as the PR/MR source.

## Workflow

1. Inspect current branch, worktree path, and `git status`. Verify the repository,
   worktree and branch (`git rev-parse --show-toplevel`, `git branch --show-current`).
2. Run or confirm any verification required before merge.
3. Run the **Runtime Preflight (shared)** above and the adapter's preflight.
4. Resolve `$REMOTE` with the adapter snippet, run the remote owner check, then
   push the feature branch explicitly:

```bash
git push -u $REMOTE <branch-name>
```

5. Resolve the PR/MR body template (see **PR/MR Template Resolution**) and fill it
   strictly from verified evidence. Create the PR/MR against `base_branch` with the
   adapter's create command. Then sync the PR/MR into the delivery ledger (or record
   manually):

```bash
ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider <provider>
# Or record manually:
# ai-specs delivery record --root <main-repo-root> --branch <branch-name> --pr-url <pr-url> --provider <provider> --base <base_branch>
```

6. STOP. Do not merge. Report the PR/MR URL and wait for explicit user approval.
7. After approval, pin the approved head commit (adapter command) and record it in the
   delivery ledger, from the feature worktree whose tree is clean and pushed:

```bash
APPROVED_SHA=$(git rev-parse HEAD)
ai-specs delivery record --root <main-repo-root> --branch <branch-name> --approved-sha "$APPROVED_SHA"
```

   For Bitbucket, read `source.commit.hash` via `getBitbucketRepoPullRequest`
   with `responseFields` and confirm it matches `APPROVED_SHA`.
8. Classify `HEAD_BRANCH` (see **Head branch class**). Before the provider merge
   command, report the Tracker item state with the tracker gate's direct host
   mode. This is Tracker item reporting, not OpenSpec artifact or archive
   validation; the verb is the single host to the verified Go `--ledger`
   predicate, and it is safe when dormant or unbound. Tracker checkpoints only
   exist when the tracker recipe is installed: without that recipe, skip this
   step (there is no tracker lifecycle to report). The Tracker gate is advisory:
   it reports a `block` / `ask` / `needs-item` verdict on stderr and exits `0`,
   so a non-zero Tracker verdict never blocks the merge or unrelated source work:

```bash
ai-specs tracker-card-gate --root <planning-root> --checkpoint pre-merge <slug>
```

   Merge only after explicit user approval, required checks/review, and the
   approved SHA still matches the head. The merge strategy is the user's choice:
   ask the user which one to use (merge commit, squash, rebase, or fast-forward
   where the provider allows it) and pass exactly that, never a strategy you
   picked yourself. Merge with the adapter's merge command, without asking the
   hosting provider to delete the source branch unless the adapter says otherwise
   for a feature head.

9. After the PR/MR is merged, sync the merge commit into the delivery ledger (or
   record it explicitly with `ai-specs delivery record --merged-sha <sha>`), then run
   the complete cleanup sequence from the main repository worktree. Do not switch the
   base checkout first: the cleanup command must release every feature worktree before
   touching its branches, and must delete and verify the remote branch before deleting
   the local one. The base sync is deliberately LAST:

```bash
ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider <provider>
cd <main-repo-root>
ai-specs worktree-cleanup
```

The cleanup command owns, in this order, merged-worktree removal, remote branch
deletion plus independent verification, local branch removal, and finally:

```bash
git pull --ff-only origin <base_branch>
```

It checks protected names immediately before every destructive operation and
refuses any branch still held by a worktree. The local branch is deleted only
after the remote one is provably gone, so an unreachable remote leaves a branch
a rerun can retry instead of an orphaned remote nothing can find again. It also
inspects local branches left without worktrees; it deletes those only when
positive merge evidence exists — a merged tip, patch equivalence, or identical
tree content. A same-named path existing on the base is not evidence, because
two commits can touch one path with entirely different content and never meet.
Ambiguous evidence is preserved.
The command must be run from the main worktree, never from a feature worktree.

Manual fallback only if `ai-specs worktree-cleanup` is unavailable. Run every
line from the main repo root, and only for a feature head; for a protected head
only the base sync applies:

```bash
cd <main-repo-root>
git worktree remove <absolute-path-to-worktree>
git push "$REMOTE" --delete <branch-name>
git branch -D <branch-name>
git checkout <base_branch>
git pull --ff-only "$REMOTE" <base_branch>
```

Do not use hosting-provider source-branch deletion for this layout: the base
branch is checked out in the main worktree, so provider-side local deletion is
structurally unable to complete the required local/remote cleanup sequence.
Manual deletion is not a substitute for the verified cleanup command.

## Delivery ledger

The delivery section of the change ledger keeps the evidence this flow produced:
`pr_url`, `provider`, `base_branch`, `approved_head_sha`, `merged_sha`, and optional
`tracker_item_id`, keyed by branch. Sync it automatically from `gh` or `glab`
(read-only) with `ai-specs delivery sync --root <main-repo-root> --branch <branch-name>`,
or, for Bitbucket (no CLI), record the facts yourself (including Bitbucket MCP `links.html.href`, `source.commit.hash`,
and `merge_commit.hash`) with `ai-specs delivery record` (only the flags you pass are
changed). Inspect it with
`ai-specs delivery show --root <main-repo-root> --branch <branch-name> --json`.
SHAs must be full 40- or 64-character hex; a rejected record leaves the ledger unchanged.

## Guardrails

- Never merge locally with `git merge` for feature work that should go through a PR/MR.
- Never push, merge, delete branches, or remove worktrees without explicit user instruction.
- Never remove a worktree before confirming the PR/MR is merged and no uncommitted work remains.
- Never delete a protected head (`main` / `master` / `development` / `staging` /
  configured base or integration branch) via hosting-provider branch deletion,
  worktree cleanup, or `git push --delete`.
- Preserve unrelated changes; stop and ask if cleanup would touch them.
- If the adapter's CLI or MCP is unavailable or unauthenticated, stop with the exact blocker.
