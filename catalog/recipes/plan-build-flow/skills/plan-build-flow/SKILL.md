---
name: plan-build-flow
description: >
  Ambient change workflow. In openspec mode derive the change's tier from its
  artifacts; in odd mode ODD owns the plan. Produce the plan and its optional delta, stop for authorization, then implement,
  validate, and close without exposing slash commands. Block PR creation without
  planning files; archive before merge.
license: MIT
metadata:
  author: ai-specs
  version: "1.0"
  scope: runtime
  auto_invoke:
    - "Starting a substantial feature, fix, or refactor that will modify code or artifacts"
    - "User gives a direct implementation task without prior planning artifacts"
    - "User describes a multi-step change that needs planning before implementation"
    - "Continuing implementation after the user authorizes a plan"
    - "Opening a PR or finishing a change: validate artifacts, archive pre-merge, close out"
    - "Deciding how much planning ceremony a change needs (a plan alone or a plan with a delta)"
    - "Deciding how to run planning/build phases when no orchestrator or memory is available"
---

# Ambient Plan / Build Flow

This skill runs invisibly behind normal agent work. There are **no** `/plan` or
`/build` slash commands. Derive what each substantial request needs, write the
plan and its delta, stop for authorization, then implement, validate, and close.

## Detailed References

Load these modular references when executing the corresponding step:

| Reference | When to read |
|---|---|
| [references/tier-and-plan-spec.md](references/tier-and-plan-spec.md) | Authoring a plan, `Depth:` coherence assertion, removed `full` tier, explore criteria, preflight & presentation details, full ODD companion & `openspec` plan grammar, persistence vs. readiness |
| [references/gates-and-archive.md](references/gates-and-archive.md) | Verify receipt contract, promotion composition rules, `openspec/config.yaml`, pre-merge guardian hard blockers, local grade layer, in-flight plans & stale PRs |
| [references/promoted-specs.md](references/promoted-specs.md) | Explore/plan preflight over promoted specs, explorer delegation prompt, specs vs. history, drift reconciliation, verify coherence, promoted-spec authoring hygiene |
| [references/refutations-and-boundaries.md](references/refutations-and-boundaries.md) | R-a/R-b refutations and the 6 `Risk:` items, `high_risk_paths` / `product_exclude` / `require` / `risk_thresholds`, `changes next` & target branch, cross-repo submodule boundaries |

## 1. What plan and build mean (internal)

| Phase | Contract |
|---|---|
| **Plan** | In openspec mode derive the tier from the artifacts; write the plan and, when the change alters a rule, its delta, stop and wait for human review/authorization. Never implement production code. |
| **Build** | Implement an authorized plan, validate, ensure planning files are committed on the review branch, open PR only when the artifact gate passes, and run archive-tail **before merge**. |

Speak to the user in plain language ("here is the plan", "implementing now") —
never expose internal phase names, tier names, or slash verbs.

## 2. The tier is derived from the artifacts (openspec only)

In `openspec` mode the tier is read by the CLI from the artifacts the branch
carries (`odd` mode has no tier: ODD owns planning, Section 4.1):

| Tier | Artifacts | What the guardian grades |
|---|---|---|
| **none** | no plan, no delta, no change folder — a small change | nothing: only R-a and R-b refutations apply (Section 7.4) |
| **light** | a plan alone, or a delta alone | the plan grammar (`## Specs`, `## Tasks`), every `Commit` cell an ancestor of `HEAD`, and delta promotion when present |
| **standard** | a plan and a delta | plan grammar, `## Log` with `L1`, a passing verify receipt for HEAD (`ai-specs verify`), promotion parity, and every `Commit` cell an ancestor of `HEAD` |

A delta with no plan stays light; `Depth: <tier>` and `--tier <tier>` are
coherence assertions, never a choice (contradicting the artifacts blocks). The
removed `full` tier blocks with the migration message pointing at
`Depth: standard`. See [references/tier-and-plan-spec.md](references/tier-and-plan-spec.md)
for explore criteria (`explore.md`), coherence error examples, and migration details.

| Situation | Artifacts |
|---|---|
| A small change leaving no durable task artifact | none: no plan, no folder, no delta |
| Needs a plan and alters no rule | plan alone: `openspec/changes/<slug>/tasks.md` |
| Adds, modifies, or removes an observable rule | plan plus a delta under `specs/<domain>/spec.md` |
| A rule change needing no plan | delta alone |
| "Implement/build/fix now" with no artifact yet | derive first — verbs never skip the plan the change needs |

Trivial read-only questions write nothing.

## 3. Preflight, presentation & lifecycle

- **Preflight**: one session-level authority for **execution mode**, **artifact
  store**, **review budget**, **delivery strategy**, and **chain strategy** —
  never recollect or override them.
- **Presentation**: summarize **Intent**, **Scope**, **Key decisions**,
  **Affected areas**, **Risks**, **Open questions**, and **Recommendations /
  assumptions**. Ask open questions when exposed; the final plan always requires
  explicit **accept**, **adjust**, or **stop**. Unresolved product decisions block.
- **Lifecycle**: **Plan** writes the plan and optional delta, then **stops**;
  **Build** runs `apply -> verify -> artifact/PR gates -> archive-tail (pre-merge)`.
  Explore, plan, and verify read the touched promoted specs first (Section 3.1).

Full table and interactive/automatic rules:
[references/tier-and-plan-spec.md](references/tier-and-plan-spec.md).

## 3.1 Promoted specs first (explore, plan, verify)

Promoted specs are the canonical contract per domain: `odd/specs/<domain>/spec.md`
in `odd` mode, `openspec/specs/<domain>/spec.md` in `openspec` mode.
`ai-specs changes status --root <root> --json` lists them as `promoted_specs`
(a report only: it never blocks).

- **Explore/plan preflight** — before any broad codebase scan, list the promoted
  specs, pick the domains the request touches, and read those specs first.
- **Explorer delegation contract** — when delegating exploration to any explorer
  subagent (a host `Explore`/`Agent` task, an orchestrator's explore phase),
  pass the matching promoted spec paths in the prompt and instruct it to read
  them **first**, extracting invariants, API contracts, schemas/tables, state
  transitions, error codes, and entry-point file paths; code inspection then
  verifies details and fills gaps instead of rediscovering the domain.
- **Specs vs. history** — read canonical promoted specs first. Historical task
  logs, evidence, and archives (`odd/tasks/`, `odd/evidence/`,
  `openspec/changes/archive/`) are NOT bulk-read by default; open one only to
  trace historical rationale.
- **Trust but verify** — specs orient and preserve business invariants; code is
  ground truth for current signatures and line numbers. When code contradicts a
  promoted spec, surface the drift and reconcile it in the change's delta.
- **Plan** — author the delta (`ADDED`/`MODIFIED`/`REMOVED`) against the
  promoted spec of each touched domain, keyed by its requirement names.
- **Verify** — check the implementation against BOTH the change's delta/tasks AND
  the existing invariants of every touched promoted spec (contract regressions).

Prompt skeleton, drift procedure, and authoring hygiene (keep promoted specs
scannable: invariants, contracts, state transitions, error codes, entry points —
no narrative changelogs or code dumps):
[references/promoted-specs.md](references/promoted-specs.md).

## 4. When to invoke

| Situation | Invoke plan? | Invoke build? |
|---|---|---|
| Quick question / read-only exploration | No | No |
| Substantial or direct implementation request without prior artifacts | Yes — derive the artifacts, plan, stop | No |
| User approves a pending plan ("go ahead", "implement it", "build it") | No | Yes |
| User asks to open a PR | No | Yes — only after artifact gate (Section 7) |
| Trivial one-line fix explicitly scoped by user | openspec: light tier — `tasks.md` only, then inline (odd: ODD decides) | Maybe same turn after micro-plan |

Prefer the project's native plan/review UX when available. **All planning
artifacts MUST be written during plan mode**; production code is never
modified while planning.

## 4.1 Companion mode (ODD owns the change)

Applies only when `[recipes.plan-build-flow.config] mode` resolves to `odd`
(default `auto` infers `odd` when `<git-common-dir>/gentle-ai/` exists).

- ODD owns planning, approval, and verification; do not classify a tier or write a second plan.
- Plan path: `odd/tasks/<change>.md` (`<change>` = last path segment of the branch).
- Only protected odd path: `odd/specs/` — write deltas under `odd/changes/<change>/specs/<domain>/spec.md` and promote via `ai-specs specs promote <slug> --root <root>`.
- Verify receipt is graded in `odd` only when `[project].test_command` is declared.
- One-step close before PR: `ai-specs changes finish --root .` promotes deltas, verifies parity, archives `odd/changes/<change>/` to `odd/changes/archive/YYYY-MM-DD-<change>/`, and grades the branch (`odd/tasks/<change>.md` stays).
- `--tier` is refused in `odd` mode.

Full details: [references/tier-and-plan-spec.md](references/tier-and-plan-spec.md).

### 4.2 The plan file (`openspec` mode, normative)

One file: `openspec/changes/<slug>/tasks.md`. Sections in order: `## Specs`,
`## Tasks`, `## Design` (optional), and `## Log` (required at `standard` with `L1`).
`proposal.md` and `design.md` are optional; `verify-report.md` is no longer read
(a `standard` change uses the verify receipt for HEAD).

```text
# <change>                            (2-3 header lines: what, delta, card)
## Specs
- **S1.** <requirement, one line> — *"<verbatim quote from the human>"*
## Tasks
| ID | Spec | Tarea | Ruta | Commit |
| T1 | S1, S2 | <what is done + its tests> | worker | pending |
## Design                              (optional)
## Log
- **L1** — <the human's original request, verbatim>
```

Full grammar and error text: [references/tier-and-plan-spec.md](references/tier-and-plan-spec.md).

## 5. Orchestrator degradation policy

- **Orchestrator present** — let it drive phases via sub-agents.
- **Orchestrator absent** — run equivalent phases inline in one conversation.

## 6. Persistence and readiness

`artifact_store_default` (`openspec|engram|both`) is a persistence preference
only — never consulted for readiness. Engram MAY mirror artifacts but never
replaces file-backed artifacts under `openspec/changes/<slug>/` (plan `tasks.md`,
plus `## Log` and passing verify receipt at `standard`). See
[references/tier-and-plan-spec.md](references/tier-and-plan-spec.md).

## 7. Artifact, PR, and merge gates

### 7.1 Change folder required

In `openspec`, a change carrying a plan MUST have `openspec/changes/<slug>/`
(excluding `archive/`) before implementation. Nothing declares the tier: the
hook infers it from artifacts. A worktree that is not a change (audit, spike,
exploration) is classified by `ai-specs changes workstream` (`--reason <text>`
only when facts cannot separate it).

Exception — `odd` mode (Section 4.1): the plan is `odd/tasks/<change>.md` and no
`openspec/changes/<slug>/` folder is created. A change carrying a delta keeps it
at `odd/changes/<change>/specs/<domain>/spec.md`.

### 7.2 PR creation gate (hard stop)

Do **not** run `gh pr create`, `glab mr create`, or equivalent until:

1. Matching `openspec/changes/<slug>/` exists with the plan (or delta alone). In
   `odd` mode (Section 4.1): satisfied by `odd/tasks/<change>.md` and, when
   carrying a delta, `odd/changes/<change>/`.
2. Plan and optional delta are **committed** (a `standard` change additionally
   needs a passing verify receipt for HEAD in `openspec` mode).
3. Implementation and verification are complete (or user explicitly approves a
   draft-only planning PR).

### 7.3 Pre-merge archive gate (hard stop)

Archive-tail MUST run on the **review branch before merge** in both modes — never
defer until after merge. Standard verification is blocking (`ai-specs verify --root <root>`);
light is advisory. Sequence on the review branch:

1. Implement and verify.
2. Commit and push (Conventional Commits, ~400-line slicing heuristic, SHA in `Commit` cell).
3. Open PR (artifact gate satisfied).
4. Promote canonical specs. Use the promotion helper; only the promoter writes and the guardian only validates (read-only):
   ```bash
   ai-specs specs promote <slug> --root <planning-root>
   ```
   (Use `--allow-removed` only for explicitly approved removals.)
5. In `openspec` mode, before moving the change folder, run the executable
   pre-archive gate and stop if nonzero (`odd` skips `--stage pre-archive`):
   ```bash
   ai-specs gates premerge <slug> --root <planning-root> --stage pre-archive
   ```
6. After the pre-archive gate passes, run archive-tail:
   ```bash
   ai-specs changes archive <slug> --root <planning-root>
   ```
   Moves `openspec/changes/<slug>/` → `openspec/changes/archive/YYYY-MM-DD-<slug>/`
   (in `odd`: only `odd/changes/<slug>/` moves; `odd/tasks/<slug>.md` stays).
   Commit and push to the review branch.
7. Run the pre-merge guardian; merge only after explicit user approval.

Full verify receipt, composition, and archive candidate rules:
[references/gates-and-archive.md](references/gates-and-archive.md).

### 7.4 Pre-merge merge guardian (hard stop)

Before `gh pr merge` / `glab mr merge` / Bitbucket merge, run with the
propagated `--root <planning-root>` (never implicit cwd):

```bash
ai-specs gates premerge <slug> --root <planning-root>
# optional: --tier none|light|standard   (openspec only; coherence assertion)
# optional: --base <ref>                (ref objective refutations grade against)
```

The helper ships with the CLI install under `~/.ai-specs` (not copied into
consumer projects). Hard blockers: active change folder still exists, missing
or ambiguous dated archive, empty/invalid archive or missing `## Log`/`L1` at
standard, missing/failed verify receipt at standard, unpromoted/uncomposable
delta, removed `Depth: full` / `--tier full`, or unresolvable verification command.

For changes with no folder/archive, only diff contradictions refute them:
- **R-a**: modifying `odd/specs/**` or `openspec/specs/**` without a delta (promotion bypass).
- **R-b**: modifying `high_risk_paths` (`openspec`: needs a plan; `odd`: needs a
  `Risk: item N (<reason>)` commit trailer with N in 1..6).

Full blocker list, R-a/R-b rules, the 6 Risk items, `changes next`, and
`changes target`: [references/refutations-and-boundaries.md](references/refutations-and-boundaries.md)
and [references/gates-and-archive.md](references/gates-and-archive.md).

### 7.5 No layer above the agent: the grade is local

**There is no third layer in CI.** `.github/workflows/pr-gate.yml` was retired;
the grade runs locally via `ai-specs changes finish --root .` and is reproduced
with the evaluator built from the integration branch (always pass `--base`):

```bash
go build -o /tmp/evaluator ./cmd/ai-specs
/tmp/evaluator gates premerge \
  --root <candidate-worktree> --change <branch-last-segment> \
  --base <integration-branch-sha>
```

Full rationale and in-flight/stale PR rules:
[references/gates-and-archive.md](references/gates-and-archive.md).

## 8. Change-slug derivation

- Build: last path segment of the current branch (`feat/thing` and `fix/thing` → `thing`); `--change` is the only override.
- Ambiguity is a refusal, not a guess.
- Plan: derive a kebab-case slug from intent and create the folder.

## 9. Worktree deference

- Plan artifacts may be written before a worktree exists when small.
- Build **must** use a dedicated worktree when `worktree-flow` is enabled.

## 10. Cross-repository planning boundaries

- Recognized submodule linked worktrees derive the central planning root from
  repository **topology** (the containing **superproject**; canonical
  `openspec/changes/<slug>/`).
- **Standalone** repositories keep nearest-root behavior (**fail-safe** fallback).
- **`artifact_scope = "subrepo"`** (`[project]`, default `"root"`) inverts this:
  ODD artifacts live in the session repository (the submodule).
- Keep one canonical plan: no duplication, synchronization, or orchestration
  across subrepositories.

Expanded rules: [references/refutations-and-boundaries.md](references/refutations-and-boundaries.md).

## 11. Archive-tail graceful no-op

At step 6 of Section 7.3 (before merge):
- **Change-folder close** — move to `archive/YYYY-MM-DD-<slug>/` (valid ISO date).
- **Vault summary** — no-op with note if canonical store absent.
- **Tracker comment** — no-op with note if tracker absent.
