# Adapter: GitHub (`provider = "github"`)

Transport: the `gh` CLI. Use it for every PR operation. Read the shared
preflight and the shared remote owner check in `../SKILL.md` first.

## Command table

| Step | Command |
|------|---------|
| CLI present | `command -v gh` |
| Auth | `gh auth status` |
| Create PR | `gh pr create --base <base_branch> --title "<title>" --body "<summary and verification>"` |
| View PR | `gh pr view <number> --json url,headRefOid,mergeCommit` |
| Approved head | `APPROVED_SHA=$(gh pr view <number> --json headRefOid --jq .headRefOid)` |
| Merge | `gh pr merge <number> <strategy> --match-head-commit "$APPROVED_SHA"` |
| Merge commit | `gh pr view <number> --json mergeCommit --jq .mergeCommit.oid` |
| Repo flag | `gh api repos/{owner}/{repo} --jq .delete_branch_on_merge` |

`<strategy>` is the user's choice: `--merge`, `--squash` or `--rebase`.

## Preflight

Blockers, in order (stop before pushing on any of them):

1. `command -v gh` fails → **Blocker**: `gh` is not installed. Install it from https://cli.github.com/ and retry.
2. `gh auth status` fails → **Blocker**: `gh` is not authenticated. Run `gh auth login` and retry.
3. Account match, only when `EXPECTED_OWNER` is set (skip otherwise):

```bash
# Runtime Preflight: Account Match (GitHub)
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

4. Run the shared remote owner check after `$REMOTE` is resolved.

### delete_branch_on_merge (advisory)

GitHub's `delete_branch_on_merge` is **repo-wide** — it cannot exempt `development`
or other long-lived heads. Before merge, check it:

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

## Remote and owner parsing

```bash
REMOTE=$(git remote | grep -E '^(origin|github|upstream)$' | head -1)
[ -n "$REMOTE" ] || REMOTE=$(git remote | head -1)
[ -n "$REMOTE" ] || REMOTE="origin"
```

The owner is the first path segment of the remote URL (`git@github.com:<owner>/<repo>.git`
or `https://github.com/<owner>/<repo>.git`); the shared owner check compares it with
`expected_owner`.

## Create the PR

Resolve the PR body template (see **PR/MR Template Resolution** in `../SKILL.md`):
use `[recipes.vcs-flow.config].pr_template` if set (e.g.
`pr_template = ".github/PULL_REQUEST_TEMPLATE.md"`), otherwise the materialized
`ai-specs/recipes/vcs-flow/pr-template.md`, otherwise the bundled default.

```bash
git push -u $REMOTE <branch-name>
gh pr create --base <base_branch> --title "<title>" --body "<summary and verification>"
```

The `tracker-card-gate` shell hook grades `gh pr create` at the `pr-review`
ledger checkpoint. Every tracker gate verdict is **advisory and always exits `0`**
(including in `always`, `ask`, and `warn` modes): a missing or conflicted tracked
item is reported on stderr without blocking `gh pr create`, and it never auto-opens
a ledger row. Do not bypass the verdict with shell indirection.

After creating or merging the PR, sync the delivery ledger read-only with:

```bash
ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider github
```

## Approved SHA and merge

Pin the reviewed head so an unreviewed push cannot merge:

```bash
APPROVED_SHA=$(gh pr view <number> --json headRefOid --jq .headRefOid)
gh pr merge <number> <strategy> --match-head-commit "$APPROVED_SHA"
```

For a **feature** head the source branch is deleted by the verified cleanup step
(`ai-specs worktree-cleanup`), not by a provider flag. For a **protected** head
never delete the source branch: keep the GitHub UI "Delete branch" option off.

## Merge commit (for the delivery ledger)

```bash
MERGED_SHA=$(gh pr view <number> --json mergeCommit --jq .mergeCommit.oid)
```
