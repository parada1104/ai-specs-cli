# Adapter: Bitbucket (`provider = "bitbucket"`)

Transport: the `bb` CLI from **`@pilatos/bitbucket-cli`** (npm). Use it for every
PR operation. Read the shared preflight and the shared remote owner check in
`../SKILL.md` first.

Install: `npm i -g @pilatos/bitbucket-cli`. Its `bb --version` prints a bare
semver such as `2.2.1`. Other `bb` binaries are not supported by this adapter.

## Command table

| Step | Command |
|------|---------|
| CLI present | `command -v bb` |
| Version | `bb --version` (bare semver, e.g. `2.2.1`) |
| Auth | `bb auth show` |
| Create PR | `bb pr create --source <branch-name> --destination <base_branch> --title "<title>" --body "<summary and verification>"` |
| View PR (JSON) | `bb pr view <pr-id> --json` |
| Comments | `bb pr comments add \| reply \| resolve` |
| Merge | `bb pr merge <pr-id> --strategy squash` (or the strategy the user chose) |

## Preflight

Blockers, in order (stop before pushing on any of them):

1. `command -v bb` fails → **Blocker**: `bb` is not installed. Install it with `npm i -g @pilatos/bitbucket-cli` and retry.
2. `bb --version` does not print a bare semver (for example `2.2.1`) → **Blocker**: the `bb` on PATH is not `@pilatos/bitbucket-cli`. Install that package and retry.
3. `bb auth show` fails → **Blocker**: `bb` is not authenticated. Run `bb auth show` for the auth state and log in with the `@pilatos/bitbucket-cli` setup flow, then retry.

```bash
# Runtime Preflight: Bitbucket CLI identity and auth
command -v bb >/dev/null 2>&1 || { echo "**Blocker**: bb is not installed. Run: npm i -g @pilatos/bitbucket-cli"; exit 1; }
BB_VERSION=$(bb --version 2>&1 | head -1)
printf '%s\n' "$BB_VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "**Blocker**: bb --version printed '$BB_VERSION'; install @pilatos/bitbucket-cli."; exit 1; }
bb auth show >/dev/null 2>&1 || { echo "**Blocker**: bb is not authenticated. Check: bb auth show"; exit 1; }
```

There is no account switch in this CLI. When `expected_owner` is set, the owner
check against the remote (below) is the account guard: a mismatch blocks, and
`auto_switch_account` has no effect.

## Remote and owner parsing

```bash
REMOTE=$(git remote | grep -E '^(origin|bitbucket|upstream)$' | head -1)
[ -n "$REMOTE" ] || REMOTE=$(git remote | head -1)
[ -n "$REMOTE" ] || REMOTE="origin"
```

The owner is the workspace segment of the remote URL (`git@bitbucket.org:<workspace>/<repo>.git`
or `https://bitbucket.org/<workspace>/<repo>.git`); the shared owner check compares
it with `expected_owner`.

## Create the PR

```bash
git push -u $REMOTE <branch-name>
bb pr create --source <branch-name> --destination <base_branch> --title "<title>" --body "<summary and verification>"
```

Push explicitly before creating the PR. Do not run `bb pr create --help` as a
probe: use the flags above.

## Approved SHA and merge

**Open verification gap:** the `bb pr view <pr-id> --json` field that carries the
source head commit is not verified in this recipe. Read the JSON output and use
its head commit field only if it is present; otherwise stop and ask the user to
confirm the reviewed revision in the Bitbucket UI. Do not guess field names.

```bash
bb pr view <pr-id> --json
```

Merge with the strategy the user chose:

```bash
bb pr merge <pr-id> --strategy squash
```

Source-branch deletion is not a `bb` flag in this recipe. Feature-head cleanup is
the verified `ai-specs worktree-cleanup` step. Never delete a protected head.

## Merge commit (for the delivery ledger)

**Open verification gap:** the merge commit SHA is read from the `--json` output of
`bb pr view <pr-id>` once the PR is merged; the field name is not verified here. If
it cannot be read, record only the `pr_url` and report the gap rather than guessing.

You can also probe read-only with:

```bash
ai-specs delivery sync --root <main-repo-root> --branch <branch-name> --provider bitbucket
```

## Notes

- Keep Bitbucket UI "Close source branch" off for protected heads.
- Feature-head cleanup (worktree, local branch, remote branch) is done by
  `ai-specs worktree-cleanup`. The manual fallback in `../SKILL.md` is only for
  when that command is unavailable.
