# Adapter: GitLab (`provider = "gitlab"`)

Transport: the `glab` CLI plus `jq` (SHA pinning and JSON fields). Use it for
every MR operation. Read the shared preflight and the shared remote owner check
in `../SKILL.md` first.

## Command table

| Step | Command |
|------|---------|
| CLI present | `command -v glab` and `command -v jq` |
| Auth | `glab auth status` |
| Create MR | `glab mr create --source-branch <branch-name> --target-branch <base_branch> --title "<title>" --description "<summary and verification>" --yes` |
| Approved head | `APPROVED_SHA=$(glab mr view <mr-iid> --output json \| jq -r '.sha')` |
| Merge (feature) | `glab mr merge <mr-iid> <strategy> --yes --sha "$APPROVED_SHA"` |
| Merge (protected) | `glab mr merge <mr-iid> <strategy> --yes --sha "$APPROVED_SHA"` |
| Merge commit | `glab mr view <mr-iid> --output json \| jq -r '.merge_commit_sha // .squash_commit_sha'` |

`<strategy>` is the user's choice: omit it for a merge commit, or add `--squash` / `--rebase`.

## Preflight

Blockers, in order (stop before pushing on any of them):

1. `command -v glab` fails → **Blocker**: `glab` is not installed. Install it from https://gitlab.com/gitlab-org/cli and retry.
2. `glab auth status` fails → **Blocker**: `glab` is not authenticated. Run `glab auth login` and retry.
3. `command -v jq` fails → **Blocker**: `jq` is not installed (required for SHA pinning). Install it from https://jqlang.github.io/jq/download/ and retry.
4. Account match, only when `EXPECTED_OWNER` is set (skip otherwise):

```bash
# Runtime Preflight: Account Match (GitLab)
if [ -n "$EXPECTED_OWNER" ]; then
  # glab has no "Active account" marker: only trust the result when the
  # status lists exactly one login, otherwise leave it empty so the mismatch
  # blocker fires.
  ACTIVE=$(glab auth status 2>&1 | awk '
    /Logged in to .* as / {
      for (i = 1; i <= NF; i++) if ($i == "as") { a = $(i + 1) }
      n += 1
    }
    END { if (n == 1) print a }
  ')
  if [ "$ACTIVE" != "$EXPECTED_OWNER" ]; then
    echo "**Blocker**: active glab account is '$ACTIVE'; expected '$EXPECTED_OWNER'."
    echo "glab has no 'auth switch'. Run: glab auth login   (or export GLAB_TOKEN=<token>)."
    exit 1
  fi
fi
```

5. Run the shared remote owner check after `$REMOTE` is resolved.

`auto_switch_account` has no effect here: glab has no account switch, so a
mismatch blocks with the guidance above.

## Remote and owner parsing

```bash
REMOTE=$(git remote | grep -E '^(origin|gitlab|upstream)$' | head -1)
[ -n "$REMOTE" ] || REMOTE=$(git remote | head -1)
[ -n "$REMOTE" ] || REMOTE="origin"
```

The owner is the first path segment of the remote URL (`git@gitlab.com:<group>/<project>.git`
or `https://gitlab.com/<group>/<project>.git`); the shared owner check compares it with
`expected_owner`. Nested groups keep the first segment as the owner.

## Create the MR

Resolve the MR body template (see **PR/MR Template Resolution** in `../SKILL.md`):
use `[recipes.vcs-flow.config].pr_template` if set (e.g.
`pr_template = ".gitlab/merge_request_templates/Default.md"`), otherwise the
materialized `ai-specs/recipes/vcs-flow/mr-template.md`, otherwise the bundled default.

```bash
git push -u $REMOTE <branch-name>
glab mr create --source-branch <branch-name> --target-branch <base_branch> --title "<title>" --description "<summary and verification>" --yes
```

Push explicitly before creating the MR; never rely on implicit push options.

## Approved SHA and merge

Pin the reviewed head so only the reviewed commit merges:

```bash
APPROVED_SHA=$(glab mr view <mr-iid> --output json | jq -r '.sha')
```

Feature head (do not delete the source branch through the provider; `ai-specs worktree-cleanup` owns branch cleanup):

```bash
glab mr merge <mr-iid> <strategy> --yes --sha "$APPROVED_SHA"
```

Protected head — never pass `--remove-source-branch`:

```bash
glab mr merge <mr-iid> <strategy> --yes --sha "$APPROVED_SHA"
```

`--sha` makes the merge fail if the branch moved after approval.

## Merge commit (for the delivery ledger)

```bash
MERGED_SHA=$(glab mr view <mr-iid> --output json | jq -r '.merge_commit_sha // .squash_commit_sha')
```

Or sync all PR/MR metadata read-only into the delivery ledger:

```bash
ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider gitlab
```

## Notes

- Keep the GitLab UI "Delete source branch" option off for protected heads.
- Feature-head cleanup (worktree, local branch, remote branch) is done by
  `ai-specs worktree-cleanup`. The manual fallback in `../SKILL.md` is only for
  when that command is unavailable.
