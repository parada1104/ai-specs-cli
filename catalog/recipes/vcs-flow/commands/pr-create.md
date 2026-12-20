# /pr-create

Open a pull request (GitHub) or merge request (GitLab), or a Bitbucket pull request, for the
current feature branch. The provider comes from `[recipes.vcs-flow.config].provider`
(default `github`). This command operationalizes the bundled `vcs-merge-workflow`
skill and its provider adapter: read the skill's **Runtime Preflight (shared)** and
the adapter in `skills/vcs-merge-workflow/adapters/<provider>.md` before acting.

## Configuration

```toml
[recipes.vcs-flow]
enabled = true

[recipes.vcs-flow.config]
provider = "github"          # github | gitlab | bitbucket
base_branch = "main"         # default
expected_owner = ""          # empty skips owner checks
auto_switch_account = false  # GitHub only
pr_template = ""             # optional PR/MR body template path strictly inside the project root
```

If unset, fall back to the defaults above and to the runtime brief (`AGENTS.md`)
for branch context.

## Preconditions

- The user explicitly asked to create a PR/MR (this command does not run unprompted).
- The working branch belongs to one focused change.
- The worktree has no unrelated uncommitted changes.
- Required verification evidence is complete, or the user accepts the gap.
- The adapter's CLI or MCP is installed/connected and authenticated.

## Steps

1. Inspect the current branch, worktree path, and `git status`.
2. Confirm or run the verification required by the runtime brief / change.
3. Run the shared preflight (provider, `expected_owner`) and the adapter preflight
   (CLI install or MCP connection, auth, account/workspace match when `expected_owner` is set). Stop on any blocker
   before pushing.
4. Resolve `$REMOTE` with the adapter snippet, run the shared remote owner check, then push
   the feature branch explicitly:

   ```bash
   git push -u $REMOTE <branch-name>
   ```

5. Resolve the PR/MR body template using the 3-step precedence in `vcs-merge-workflow`
   (**PR/MR Template Resolution**): explicit `[recipes.vcs-flow.config].pr_template`,
   then `ai-specs/recipes/vcs-flow/pr-template.md` (GitHub/Bitbucket) or
   `ai-specs/recipes/vcs-flow/mr-template.md` (GitLab), then the bundled recipe default.
   Populate it strictly from verified evidence (never invent results or check off
   unverified items).
6. Create the PR/MR against `base_branch` with the adapter's create command (see
   the adapter's command table). The `tracker-card-gate` shell hook grades
   the create command at the `pr-review` checkpoint; do not bypass the verdict with
   shell indirection.
7. Record the PR/MR in the delivery ledger:

   ```bash
   ai-specs delivery record --root <main-repo-root> --branch <branch-name> --pr-url <pr-url> --provider <provider> --base <base_branch>
   ```

8. STOP. Do not merge. Report the PR/MR URL and wait for explicit user approval.

For the full merge workflow (approval → approved SHA → merge → cleanup), see the
`vcs-merge-workflow` skill.

## Guardrails

- Never push or create a PR/MR without explicit user instruction.
- Preserve unrelated changes; stop and ask if any step would touch them.
- Never use implicit push options; always push explicitly before creating the PR/MR.
- If the adapter's CLI or MCP is unavailable or unauthenticated, stop with the exact blocker before pushing.
