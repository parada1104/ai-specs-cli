# Migrating from `0.x` to `1.0.0`

This guide covers every behavioral change and migration step when upgrading a project from `ai-specs` `0.x` (through `0.50.0`) to `1.0.0`.

> [!TIP]
> After upgrading the CLI (`ai-specs upgrade`), run `ai-specs sync` followed by `ai-specs doctor` in each project. Most layout migrations run automatically and preserve any user edits via immutable backups in the project cache.

See [`docs/README.md`](README.md) for the full documentation map and [`CHANGELOG.md`](../CHANGELOG.md) for the complete `1.0.0` release summary.

## Quick checklist

```bash
ai-specs upgrade            # or reinstall from main / v1.0.0
cd my-project
ai-specs sync               # runs automatic migrations and refreshes bundles
ai-specs doctor             # verify 0 errors and review any warnings
ai-specs recipe files       # inspect materialized [[provides.user_files]]
```

---

## 1. Agent `commands` symlinks & `.opencode` copy mode

**What changed:**
- `.claude/commands`, `.cursor/commands`, and `.omp/commands` are now **directory symlinks** pointing at the project's cache-resolved `merged-commands` directory (matching the `skills` symlink model).
- `.opencode/commands` stays in **copy mode** (OpenCode requires real files) and preserves unrecognized user-authored command files untouched.

**What `ai-specs sync` does automatically:**
- Removes legacy copied managed commands from `.claude/commands`, `.cursor/commands`, and `.omp/commands` and replaces the directory with a symlink.
- Backs up any divergent, unrecorded user-modified legacy command (in symlink mode or before overwriting live `.opencode/commands/*.md`) into the immutable project cache backup directory, **preserving its original extension** (`.md`).
- Retires legacy lock-recorded `ai-specs/recipes/vault-canonical-store/bin/vault-fs-mcp.sh` and retired gate launchers with immutable backups (MCP now runs via `ai-specs mcp vault-fs`).
- Removes `ai-specs/recipes/` automatically when it becomes empty.

**Action required:**
- Run `ai-specs sync`. If `sync` prints a backup notice (`your copy is saved at ...`), merge any custom edits you want to keep into `ai-specs/commands/`.
- Move any custom `.opencode/commands/<name>.md` you want `ai-specs` to manage across all agents into `ai-specs/commands/`.

---

## 2. `overrides/` retirement → declarative `[[provides.user_files]]`

**What changed:**
- The legacy `overrides/` mechanism has been retired.
- Recipes now declare user-editable, committable files via `[[provides.user_files]]` in `recipe.toml`, materialized under `ai-specs/recipes/<recipe>/` (with optional `when_config` scoping).
- `ai-specs/.gitignore` uses a managed denylist/allowlist so user-owned `[[provides.user_files]]` files stay committable while ephemeral runtime caches stay ignored.

**Inspect and reset user files:**

```bash
ai-specs recipe files [<recipe-id>] [--root <dir>]
ai-specs recipe files --reset <recipe-id> [--file <rel>] [--root <dir>]
```

- `sync` never overwrites a user-modified `[[provides.user_files]]` target (classified as `current`, `modified`, `missing`, or `untracked`).
- `--reset <id>` restores catalog defaults for active `user_files` (saving a backup preserving the original extension before overwriting a modified copy). Pass `--file <rel>` to reset a single file by target, source, or basename.

**Action required:**
- Review any legacy `ai-specs/recipes/<recipe>/overrides/` files surfaced during `ai-specs sync` / `ai-specs doctor`, move desired customizations into the corresponding declared `[[provides.user_files]]` target under `ai-specs/recipes/<recipe>/`, and commit them.

---

## 3. `vcs-flow` provider-native PR/MR templates

**What changed:**
- `vcs-flow` now ships provider-native templates via `[[provides.user_files]]`:
  - `provider = "github"` or `"bitbucket"` → `ai-specs/recipes/vcs-flow/pr-template.md`
  - `provider = "gitlab"` → `ai-specs/recipes/vcs-flow/mr-template.md`
- `[recipes.vcs-flow.config].pr_template` overrides the materialized file.

**Template precedence order:**
1. Explicit `[recipes.vcs-flow.config].pr_template` (must stay strictly inside the project root; e.g. `.github/PULL_REQUEST_TEMPLATE.md` or `.gitlab/merge_request_templates/Default.md`).
2. Materialized user file: `ai-specs/recipes/vcs-flow/pr-template.md` (GitHub/Bitbucket) or `ai-specs/recipes/vcs-flow/mr-template.md` (GitLab).
3. Bundled recipe default (`templates/github-pr.md`, `templates/gitlab-mr.md`, or `templates/bitbucket-pr.md`).

**`ai-specs doctor` validation:**
- Validates that configured `pr_template` stays strictly inside the project root and exists on disk.
- Reports missing or modified `[[provides.user_files]]` states without overwriting user edits.

**Action required:**
- Run `ai-specs sync` to materialize your provider's template. Customize `ai-specs/recipes/vcs-flow/pr-template.md` (or `mr-template.md`) directly, or point `[recipes.vcs-flow.config].pr_template` to your existing repo template.

---

## 4. `tracker-flow` templates, folded `jinna`, and `provider = "jira"`

**What changed:**
- **Provider-native templates (`[[provides.user_files]]`):**
  - `provider = "trello"` → `ai-specs/recipes/tracker-flow/card-template.md`
  - `provider = "linear"` → `ai-specs/recipes/tracker-flow/issue-template.md`
  - `provider = "jira"` → `ai-specs/recipes/tracker-flow/issue-template.md`
  - `provider = "jinna"` → `ai-specs/recipes/tracker-flow/work-package-template.md`
  - Precedence: `[recipes.tracker-flow.config].item_template` → materialized template above → bundled default (`templates/<provider>-*.md` or shared `templates/card-*.md`).
- **Folded `jinna-mcp-recipe`:**
  - The standalone `jinna-mcp-recipe` has been removed from the catalog and folded directly into `tracker-flow` under `provider = "jinna"` (`when_config = { provider = "jinna" }`).
  - `ai-specs sync` automatically migrates manifests still declaring `[recipes.jinna-mcp-recipe]` into `[recipes.tracker-flow]`.
  - Until synced, `ai-specs doctor` emits a warning flagging the unmigrated `[recipes.jinna-mcp-recipe]` block.
- **New `provider = "jira"` (Atlassian Remote MCP v2):**
  - Connects to `https://mcp.atlassian.com/v2/mcp` (Streamable HTTP, **OAuth 2.1 DCR**).
  - **Zero static API tokens** in `ai-specs.env`, and no `npx` or Node.js runtime required.
  - Coexists cleanly with `vcs-flow` (`provider = "bitbucket"`) in the same project under distinct server IDs (`jira` and `bitbucket`).
  - Uses `project_key` (required, matching `^[A-Z][A-Z0-9_]*$`), `native_type = "issue"`, and optional `jira_default_status` (`In Progress`), `jira_review_status` (`In Review`), `jira_done_status` (`Done`).
- **Trello reminder (from `0.50.0`):** `board_id` must be an 8-character shortLink, board URL, or ARI (legacy bare 24-hex objectIds are rejected).

> [!IMPORTANT]
> **Scope boundary (S5):** `tracker-flow` never copies or migrates boards, cards, or issues between providers. Switching `provider` starts fresh in the new tracker; existing items remain untouched in the previous tracker.

---

## 5. `antigravity` native plugin bundle & `SKILL.md` 24 KB limit

**What changed:**
- `antigravity` is now a natively supported agent in `[agents].enabled`.
- `ai-specs sync` generates a native plugin bundle at `.agents/plugins/ai-specs/` containing:
  - `plugin.json`
  - `skills` symlink → project cache `resolved-skills`
  - `mcp_config.json` (literal stdio/HTTP servers only; servers requiring `oauth`, legacy `sse`, or env-var references are omitted with a non-fatal notice)
  - `hooks.json` (`ai-specs-*` managed entries mapped to `PreToolUse`, `PostToolUse`, `SessionStart`, `Stop`)
- **24 KB `SKILL.md` limit:** Antigravity rejects `SKILL.md` files larger than 24 KB. `plan-build-flow` was split into a slim `SKILL.md` (< 20 KB) plus modular reference files under `references/`:
  - `references/tier-and-plan-spec.md`
  - `references/gates-and-archive.md`
  - `references/refutations-and-boundaries.md`

**Validate your plugin bundle:**

```bash
agy plugin validate --strict --json .agents/plugins/ai-specs
```

Expected: `0` errors and `0` warnings.

**Action required:**
- Add `"antigravity"` to `[agents].enabled` in `ai-specs/ai-specs.toml` if you use Antigravity, then run `ai-specs sync`.
- Keep any custom project `SKILL.md` files under 24 KB by moving large reference tables into `references/*.md` alongside `SKILL.md`.

---

## 6. `changes tracker --close --base <branch>` & `delivery.BaseBranch`

**What changed:**
- When closing a tracker row, `ai-specs changes tracker --close` now accepts an explicit `--base <branch>` flag to verify merge ancestry against a non-default target branch (e.g., an epic branch like `epic/v1.0.0`).
- Precedence for the base branch ancestry check:
  1. Explicit `--base <branch>`
  2. Recorded `delivery.BaseBranch` from the branch's delivery record
  3. Worktree target override recorded in the ledger
  4. Default `[project]` / `vcs-flow` integration branch
- When closing with `--merged-sha` on a live branch, `ai-specs` checks that the branch tip still matches `delivery.ApprovedHeadSHA` to protect reused branches from accidental closure.

```bash
ai-specs changes tracker --root "$PWD" --branch <branch> --close --base <target-branch>
```

---

## Verification after upgrading

```bash
ai-specs sync
ai-specs doctor
ai-specs recipe files
# If antigravity is enabled:
agy plugin validate --strict --json .agents/plugins/ai-specs
```
