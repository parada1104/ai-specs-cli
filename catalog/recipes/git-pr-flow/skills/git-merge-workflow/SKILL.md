---
name: git-merge-workflow
description: >
  Provider-oriented merge workflow for feature branches created in worktrees.
  Uses the configured base branch from [recipes.git-pr-flow.config]
  (base_branch). GitHub via the gh CLI.
license: MIT
metadata:
  author: ai-specs
  version: "2.0"
  generatedBy: "manual-runtime"
  scope: [root]
  auto_invoke:
    - "Merging a feature branch into development"
    - "Creating a pull request from a worktree"
    - "Cleaning up a worktree after merge"
    - "Finishing work on a feature branch"
    - "Syncing development after a merge"
---

# Git Merge Workflow

Use this skill only when the user explicitly asks to create a PR, merge, finish a branch, or clean up after merge.

Use the configured base branch from `[recipes.git-pr-flow.config]` (`base_branch`).
This recipe implements GitHub through the `gh` CLI. Honor any no-push/no-merge rules
declared for the project.

## Artifact ownership

This skill owns provider transport, PR review and merge, and worktree/branch
cleanup only. It does not own SDD/OpenSpec planning, spec promotion, archive, or
the pre-merge artifact guardian, and it imposes no planning-artifact
precondition on the branch.

When the `plan-build-flow` recipe is enabled, that recipe owns artifact
planning, promotion, and archive, together with its own pre-archive and
pre-merge gates; finish them before requesting this skill's merge. A project
that does not enable Plan Build can create and merge a PR with no OpenSpec
change tree.

## Preconditions

- User explicitly requested PR/merge/cleanup.
- Working branch belongs to one focused change.
- Worktree has no unrelated uncommitted changes.
- Required verification evidence is complete or the user accepts the gap.
- `gh` is installed and authenticated when GitHub is the provider.

## Runtime Preflight

Before pushing, run the account-match preflight when `expected_owner` is set in
`[recipes.git-pr-flow.config]`:

```bash
# Runtime Preflight: Account Match (GitHub)
# Config-gated: runs only when expected_owner is a non-empty string.
ROOT=$(git rev-parse --show-toplevel 2>/dev/null || pwd)
TOML_FILE="$ROOT/ai-specs/ai-specs.toml"
[ -f "$TOML_FILE" ] || TOML_FILE="$ROOT/ai-specs.toml"
EXPECTED_OWNER=""
AUTO_SWITCH="false"
if [ -f "$TOML_FILE" ]; then
  EXPECTED_OWNER=$(awk '
    /^[[:space:]]*\[/ { s = $0; gsub(/^[[:space:]]+|[[:space:]]+$/, "", s); in_sec = (s == "[recipes.git-pr-flow.config]"); next }
    in_sec && /^[[:space:]]*expected_owner[[:space:]]*=/ {
      v = $0; sub(/^[^=]*=[[:space:]]*/, "", v); sub(/[[:space:]]*(#.*)?$/, "", v); gsub(/^["'\'']|["'\'']$/, "", v); print v; exit
    }
  ' "$TOML_FILE")
  AUTO_SWITCH=$(awk '
    /^[[:space:]]*\[/ { s = $0; gsub(/^[[:space:]]+|[[:space:]]+$/, "", s); in_sec = (s == "[recipes.git-pr-flow.config]"); next }
    in_sec && /^[[:space:]]*auto_switch_account[[:space:]]*=/ {
      v = $0; sub(/^[^=]*=[[:space:]]*/, "", v); sub(/[[:space:]]*(#.*)?$/, "", v); gsub(/^["'\'']|["'\'']$/, "", v); print v; exit
    }
  ' "$TOML_FILE")
  [ -n "$AUTO_SWITCH" ] || AUTO_SWITCH="false"
fi

if [ -n "$EXPECTED_OWNER" ]; then
  # 1. Version guard
  GH_VER=$(gh --version | head -1 | awk '{print $3}')
  SWITCH_OK=1
  if ! printf '%s\n%s\n' "2.50.0" "$GH_VER" | sort -V -C; then
    echo "⚠ ai-specs: gh auth switch requires gh >= 2.50.0 (have $GH_VER); auto-switch disabled."
    SWITCH_OK=0
  fi

  # 2. Active account (supports multiple logged-in accounts).
  # Field-based: read the token after "account", print it only for the
  # entry the CLI marks "Active account: true".
  ACTIVE=$(gh auth status 2>&1 | awk '
    /Logged in to .* account/ {
      for (i = 1; i <= NF; i++) if ($i == "account") { a = $(i + 1) }
    }
    /Active account: true/ { print a }
  ' | head -1)

  # 3. Target owner — prefer expected_owner
  TARGET="$EXPECTED_OWNER"

  # 4. Compare & react
  if [ "$ACTIVE" = "$TARGET" ]; then
    : # proceed
  elif [ "$AUTO_SWITCH" = "true" ] && [ "$SWITCH_OK" -eq 1 ]; then
    if ! gh auth switch --user "$TARGET" 2>&1; then
      echo "**Blocker**: gh auth switch failed for '$TARGET'. Aborting before push."
      exit 1
    fi
    ACTIVE=$(gh auth status 2>&1 | awk '
      /Logged in to .* account/ {
        for (i = 1; i <= NF; i++) if ($i == "account") { a = $(i + 1) }
      }
      /Active account: true/ { print a }' | head -1)
    [ "$ACTIVE" = "$TARGET" ] || { echo "**Blocker**: switch did not land. Aborting."; exit 1; }
  else
    echo "**Blocker**: active gh account is '$ACTIVE'; expected '$TARGET'."
    echo "Run: gh auth switch --user $TARGET   (or set auto_switch_account = true in ai-specs.toml)"
    exit 1
  fi
fi
```

When `expected_owner` is empty (default), skip this block entirely — no extra CLI calls.

### Runtime Preflight: delete_branch_on_merge (GitHub)

GitHub's `delete_branch_on_merge` is **repo-wide** — it cannot exempt `development`
or other long-lived heads. Before merge (and when advising release PRs), check it:

```bash
# Runtime Preflight: delete_branch_on_merge (GitHub)
REPO=$(gh repo view --json nameWithOwner -q .nameWithOwner)
AUTO_DELETE=$(gh api "repos/$REPO" --jq .delete_branch_on_merge)
if [ "$AUTO_DELETE" = "true" ]; then
  echo "⚠ ai-specs: delete_branch_on_merge is true — long-lived heads"
  echo "  (development/staging) can be wiped if used as a PR head."
  echo "Remediation (needs admin; run only with explicit user approval):"
  echo "  gh api -X PATCH repos/$REPO -f delete_branch_on_merge=false"
  echo "Do not rely on GitHub auto-delete for feature cleanup — this skill"
  echo "deletes feature heads explicitly after merge."
fi
```

Do **not** auto-PATCH without explicit user approval.

## Head branch class

Before merge and cleanup, resolve `HEAD_BRANCH` = the PR head (source) branch name.

**Protected heads** (exact match): `main`, `master`, `development`, `staging`,
plus configured `[recipes.git-pr-flow.config].base_branch` and (when set)
`[recipes.worktree-flow.config].integration_branch`.

**Feature heads**: everything else — including `release/vX.Y.Z`, `feat/*`, `fix/*`.

Prefer shipping to `main` from a disposable `release/vX.Y.Z` head, not from
`development` as the PR head.

## Workflow

1. Inspect current branch, worktree path, and `git status`.
2. Run or confirm any verification required before merge.
3. Run **Runtime Preflight: Account Match** and **delete_branch_on_merge** (above).
4. Push the feature branch:

```bash
git push -u origin <branch-name>
```

5. Create a PR with the configured base branch:

```bash
gh pr create --base <integration-branch> --title "<title>" --body "<summary and verification>"
```

6. Classify `HEAD_BRANCH` (see **Head branch class**). Before the provider merge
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

   Merge only after explicit user approval and required checks/review. The merge
   strategy is the user's choice: ask the user which one to use (merge commit,
   squash, rebase, or fast-forward where the provider allows it) and pass exactly
   that, never a strategy you picked yourself. Merge without asking the hosting
   provider to delete the source branch:

```bash
# <strategy> = --merge | --squash | --rebase, whichever the user chose
gh pr merge <strategy>
```

7. After the PR is merged, run the complete cleanup sequence from the main
   repository worktree. Do not switch the base checkout first: the cleanup
   command must release every feature worktree before touching its branches,
   and must delete and verify the remote branch before deleting the local one.
   The base sync is deliberately LAST:

```bash
cd <main-repo-root>
ai-specs worktree-cleanup
```

The cleanup command owns, in this order, merged-worktree removal, remote branch
deletion plus independent verification, local branch removal, and finally:

```bash
git pull --ff-only origin <integration-branch>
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

Do not use hosting-provider source-branch deletion for this layout: the base
branch is checked out in the main worktree, so provider-side local deletion is
structurally unable to complete the required local/remote cleanup sequence.
Manual deletion is not a substitute for the verified cleanup command.

## Guardrails

- Never merge locally with `git merge` for feature work that should go through PR.
- Never push, merge, delete branches, or remove worktrees without explicit user instruction.
- Never remove a worktree before confirming the PR is merged and no uncommitted work remains.
- Never delete a protected head (`main` / `master` / `development` / `staging` /
  configured base or integration branch) via hosting-provider branch deletion,
  worktree cleanup, or `git push --delete`.
- Preserve unrelated changes; stop and ask if cleanup would touch them.
- If `gh` is unavailable or unauthenticated, stop with the exact blocker.
