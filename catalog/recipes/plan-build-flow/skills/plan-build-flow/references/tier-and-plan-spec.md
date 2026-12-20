# Plan / Build Flow — Tier Derivation, Preflight, ODD & Plan Spec

Expanded reference for [SKILL.md](../SKILL.md). Consult this file when authoring
a plan, checking the `Depth:` coherence assertion, handling the removed `full`
tier, or working in ODD companion mode.

## Tier Derivation Details (`openspec` mode)

There is nothing to classify and no size to estimate. In `openspec` mode the
tier of a change is read by the CLI, at the gate and at the pre-merge guardian,
from the artifacts the branch carries (`odd` mode has no tier: ODD owns planning).

A delta with no plan stays light: a delta never forces a plan. Whether a change
needs a plan at all is ODD's Task Size, not an estimate — the outcome is
understood, the risk is contained, and the work stays resumable from the diff.
The number of files, lines, commands or tests never decides the size, and no
line count forces a split; the ~400 authored-line figure slices work units,
never a tier. A change that needs no durable task artifact writes no plan, no
folder and no delta.

`Depth: <tier>` in the plan and `--tier <tier>` on the guardian are coherence
assertions, never a choice: a value that contradicts the artifacts blocks,
naming the derived tier and both exits. Keep the line only when it matches, and
drop it freely.

```text
archive/<folder>: the tier is derived from the artifacts of the change, and they derive 'light', not the declared 'standard' — add a specs/ delta to reach standard, or drop the declaration
```

A request for the removed full tier ("full SDD", "full planning", "flujo
completo") is not a tier any more: explain that it was removed, point at the
artifacts above, and let the delta decide whether the change is light or
standard.

### Standard explore criteria

At Standard, write `explore.md` before authorization when any of these signals
apply: **multi-approach** (two or more plausible approaches with material
trade-offs), **unknown surface** (concrete files cannot yet be named), a docs or
skill **conflict**, user **uncertainty** about the approach or location, or a
prior attempt on the same intent that failed or was reverted.

Skip explore only when concrete paths and expected behavior are known, one
obvious approach exists in a known area, and no conflict, uncertainty, or retry
signal applies. Record the decision in `tasks.md` as one line:
`Explore: skipped — <short reason>`. Missing `explore.md` is a plan-phase gap;
the archive and merge guardians never block on it.

## Removed: the full tier (private)

The former **Full** tier is gone. It used to run a logical phase machine
(`explore -> proposal -> spec/design -> tasks`) with a host-advertised executor
per phase. That dispatch is no longer part of this recipe: a change declaring
`Depth: full`, or graded with `--tier full`, blocks with the migration message
that names the removed tier and `Depth: standard`. Migrate by rewriting the
`Depth:` line to `standard` and keeping the plan plus its spec delta; standard
and light remain collapsed and unchanged, and the recipe stays provider-neutral
with no runtime or model configuration.

## Preflight Composition

Preflight is one session-level authority for **execution mode**, **artifact
store**, **review budget**, **delivery strategy**, and **chain strategy**.
Plan-build consumes those resolved values and passes them through the flow; it
must never recollect or override them, and phase executors cannot replace them.

Interactive mode asks once for unresolved preflight choices, then asks only
phase-specific product questions. Automatic mode does not duplicate those
prompts; it records the resolved values and proceeds according to them. The
artifact store remains a persistence preference, while file-backed readiness and
the existing worktree, verify, archive, topology, and PR gates remain
authoritative.

## Artifact-Derived Plan Presentation

At each review point, derive a concise technical presentation from the
artifacts available so far:

| Field | Evidence |
|---|---|
| **Intent** | The original request and the plan's `## Specs` |
| **Scope** | The `## Specs` requirements and, when the change carries one, the delta |
| **Key decisions** | Plan prose (`## Design` when it exists) and task choices |
| **Affected areas** | The `## Tasks` rows and their paths |
| **Risks** | `explore.md`, trade-offs, and unresolved constraints |
| **Open questions** | Questions recorded by the phase that exposed them |
| **Recommendations / assumptions** | Explicitly labeled conclusions derived from the artifacts |

Interactive mode asks open questions after the phase that exposed them,
especially after explore, and then offers **accept**, **adjust**, or **stop**.
Automatic mode records recommendations as labeled assumptions or decision notes;
unresolved product decisions block rather than being silently decided. The final
plan always requires an explicit **accept**, **adjust**, or **stop**. A
recommendation may be accepted or adjusted; it is never treated as an implicit
product decision.

## ODD Companion Mode Details

Applies only when the repository resolves to `odd` mode: `[recipes.plan-build-flow.config] mode` in the project manifest, default `auto`, which infers `odd` when the Gentle AI state directory exists at `<git-common-dir>/gentle-ai/`. An installed tool or a leftover `odd/tasks/` file is not evidence. In `openspec` mode, standard OpenSpec rules apply unchanged.

- ODD owns planning, approval and verification. Do not classify a tier, write a second proposal/design/tasks, or ask for another go-ahead. Tracker and delivery obligations still apply.
- The change plan is `odd/tasks/<change>.md`, where `<change>` is the last path segment of the branch name (`feat/thing` and `fix/thing` both resolve to `thing`). No guardian demands it: a small ODD change writes none, and the pre-tool-use gate requires no plan for a production write.
- The one protected odd path is the canonical spec tree `odd/specs/`, because promotion is its only writer. A hand write there is refused unless the branch pairs a change that carries a delta under `odd/changes/<change>/specs/`, active or already archived; the refusal names the missing delta and `ai-specs specs promote`. Every other write under `odd/`, and every write under `openspec/changes/`, is allowed.
- Write a delta at `odd/changes/<change>/specs/<domain>/spec.md` only when the change adds, modifies or removes an observable product rule, or corrects a documented rule to match verified behavior. Label a documentation correction as such, never as a behavior change. A behavior-preserving change carries no delta and no change folder.
- Reuse ODD verification as the evidence, then promote with `ai-specs specs promote <slug> --root <root>` before the guardian and merge. In `odd` mode it composes `odd/changes/<slug>/specs/<domain>/spec.md` into `odd/specs/<domain>/spec.md`.
- In companion mode the OpenSpec plan shape and the tier are not graded at all, and the verify receipt is graded only when `[project].test_command` is declared: ODD owns the plan's shape and the evidence. The delta is the only artifact the guardian reads.
- The pre-merge guardian reads the branch pairing and grades only what the change's folder and delta say: no active `odd/changes/<change>/` may remain when the change carries one, the dated archive must hold the change, and every delta must be promoted into `odd/specs/`. It never reads the plan: ODD owns that document's shape and its evidence. A change with no folder and no archive passes with `premerge-guardian: OK` (`OK (change <change>)` when a name was supplied) unless the diff refutes it; odd derives and prints no tier, and `--tier` is refused there.
- Archive before the pull request, in one step: `ai-specs changes finish --root .` promotes the deltas, verifies their parity while the delta still exists, archives the change and grades the branch, so whoever merges owes nothing later. `ai-specs changes archive` (the move alone) remains for the mechanical case: it moves only `odd/changes/<change>/` to `odd/changes/archive/YYYY-MM-DD-<change>/`; the plan stays at `odd/tasks/<change>.md` because it belongs to the feature, not to the change. The verb also accepts a change with no folder: it creates the dated folder holding an `archived.md` marker naming the change and the date, and leaves the plan where it is. Without a folder, nothing requires that archive.

## OpenSpec Plan File Details (Normative)

The plan of a change is one file, `openspec/changes/<slug>/tasks.md`, and the CLI
parses it. Its sections, in this order, are `## Specs`, `## Tasks`, `## Design`
(optional), and `## Log` last; `## Log` is graded from standard up. A `## Verification`
section is ignored: its rows record nothing the gate reads. `S#` quotes the human request
verbatim — it never restates `proposal.md` — and every `## Tasks` row links the
`S#` it implements. `proposal.md` and `design.md` may still be written, but the
plan is what the CLI reads. `verify-report.md` is no longer read: a `standard` change is certified by its verify
receipt for HEAD (never needed in `odd` mode). Any other section is prose the CLI ignores.

```text
# <change>                            (2-3 header lines: what, delta, card)
## Specs
- **S1.** <requirement, one line> — *"<verbatim quote from the human>"*
## Tasks
| ID | Spec | Tarea | Ruta | Commit |
| T1 | S1, S2 | <what is done + its tests> | worker | pending |
## Design                              (optional, only if a decision needs explaining)
## Log
- **L1** — <the human's original request, verbatim>
```

`## Log` with `L1` is required at standard — a plan plus a delta — and optional
for light. A standard change with no `## Log` blocks with
``archive/<folder>/tasks.md: `## Log` section is missing: add `- **L1** — <the human request>` because tier standard requires it``.

Migration: an in-flight change written before this release must be rewritten
into the plan shape before it can be archived.

## Persistence and Readiness

Persistence is separate from readiness. `artifact_store_default` is an
external-session persistence preference rendered into the generated brief; it
never proves readiness.

- **Persistent memory present** — Engram MAY mirror planning artifacts, but a
  memory-only presence never satisfies any readiness check.
- **Absent** — fall back to file artifacts under `openspec/changes/<slug>/`.
- **Default** — when Engram is available but no preflight resolved a store,
  artifacts are written as files under `openspec/changes/<slug>/`, never
  memory-only.

Readiness is always proven by file-backed artifacts in the canonical
change-folder tree, and the readiness artifact is the plan: `tasks.md` with its
`## Specs` and `## Tasks` sections, plus, from standard up, its `## Log` and a
passing verify receipt for HEAD. There are no per-tier file minima beyond that.
`proposal.md` alone is never the readiness marker. The resolved store
(`openspec|engram|both`) is never consulted for readiness and never alters any
artifact gate, PR/archive gate, staged verify gate, or pre-merge guardian
decision. Engram MAY mirror artifacts but never replaces them.
