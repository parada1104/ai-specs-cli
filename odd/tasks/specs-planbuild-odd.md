# Barrido specs 5 — plan-build y doctor en modo odd (batch 1)

## Specs

- S1. `plan-build-flow` SHALL stop describing ODD planning as a tier chain: the CLI derives `none`,
  `light` or `standard` from the artifacts in `openspec` mode only, `Depth:` and `--tier` are coherence
  assertions that block on contradiction, and a request for the removed `full` tier blocks with the
  migration message naming `Depth: standard`.
- S2. These requirements SHALL be deleted because the machinery is gone: "Full phase compatibility",
  "Adversarial depth conflict detection", "Conflict ask before planning chain", "Depth resolution
  annotation", "Higher decided tier completes its chain", "Depth artifact minima", and the six
  topology requirements ("Topology-aware planning artifact root", "Robust submodule root discovery",
  "Canonical path normalization and symlink boundaries", "Centralized artifact convention",
  "Central artifact writes are narrowly allowed", "Cross-repository planning has no orchestration side
  effects") — the artifact scope requirements that replaced them stay.
- S3. "Change depth classifier" SHALL be replaced by a requirement stating no depth is classified, the
  tier is derived from artifacts, and `odd` mode has no tier at all.
- S4. The PR artifact gate SHALL state the plan parses (`## Specs`/`## Tasks`) or the delta is committed,
  and shall drop "Light without proposal".
- S5. The staged verify gate SHALL state that from `standard` up every declared `S#` needs a
  `## Verification` row, `light` is advisory, and `verify-report.md` is only a legacy fallback.
- S6. The pre-merge guardian blocker list SHALL be: archive holds nothing of the change; the plan grammar
  fails or a `standard` change lacks `## Log` L1; a `standard` `## Verification` is incomplete; a
  `full` depth or `--tier full` was declared; promotion parity for a delta-carrying change.
- S7. The pre-tool-use artifact gate hook SHALL refuse only on a proven refutation (R1 canonical spec
  without a delta, R2 declared high-risk path without evidence) and SHALL require no plan in any mode;
  the production-dir list and `PLAN_BUILD_GATE_PATHS` SHALL be dropped.
- S8. The ODD plan-pairing requirement SHALL keep only the naming rule: a branch pairs a change because a
  change folder or `odd/tasks/<change>.md` exists, and that fact never becomes a demand.
- S9. `sdd-artifact-store` SHALL be removed as a domain: `[sdd].artifact_store` no longer exists.
- S10. `plan-build-flow` SHALL remove the "ODD pre-merge validates the paired plan" scenario and the
  "Standard evidence in tasks.md is rejected" scenario; the acceptance-criteria table SHALL drop its
  dead rows (AC11/AC14/AC15).
- S11. `project-doctor` SHALL describe the bundled-skill check against `{cache}/.bundled/skills/<id>`
  with guidance `ai-specs sync`, SHALL use `.pi/mcp.json` in the Pi MCP scenarios, SHALL list INFO in
  the severity vocabulary, and SHALL remove the "Active-change missing Tracker link" requirement (the
  ledger check supersedes it).
- S12. The non-canonical H1s of `plan-build-flow` (`# Plan-Build-Flow Specification`) and
  `project-doctor` stay canonical as `# <domain> Specification`; the deltas SHALL carry that H1.

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S3 | worker | one |
| T2 | S4-S8 | worker | one |
| T3 | S9-S12 | worker | one |

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-specs-planbuild-odd/plan.md)

````markdown
Reconcile `plan-build-flow`, `project-doctor` and `sdd-artifact-store` with the code after #669 retired the ODD tiers. Delta-only: `odd/specs/` is written by promotion.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1-S3 | plan-build-flow delta: ADDED tier derivation, REMOVED the S2 requirements and the depth classifier | worker | pending |
| T2 | S4-S8 | plan-build-flow delta: MODIFIED PR gate, staged verify gate, promotion ownership, pre-merge guardian, pre-tool-use hook, execution modes, plan pairing and the tier-bound neighbours | worker | pending |
| T3 | S9-S12 | `sdd-artifact-store` removal, `project-doctor` delta, canonical H1 and acceptance-table cleanup after promotion | worker | pending |

## Verification

Each row runs after `ai-specs specs promote specs-planbuild-odd --root . --allow-removed` and the manual H1 and acceptance-table edit; verdicts stay PENDING until then.

- **S1: PENDING** — `bash -c 'grep -q "^### Requirement: Change tier derived from artifacts$" odd/specs/plan-build-flow/spec.md && grep -q "naming .Depth: standard." odd/specs/plan-build-flow/spec.md'`
- **S2: PENDING** — `bash -c '! grep -qE "^### Requirement: (Full phase compatibility|Adversarial depth conflict detection|Conflict ask before planning chain|Depth resolution annotation|Higher decided tier completes its chain|Depth artifact minima|Topology-aware planning artifact root|Robust submodule root discovery|Canonical path normalization and symlink boundaries|Centralized artifact convention|Central artifact writes are narrowly allowed|Cross-repository planning has no orchestration side effects)$" odd/specs/plan-build-flow/spec.md'`
- **S3: PENDING** — `bash -c '! grep -q "^### Requirement: Change depth classifier$" odd/specs/plan-build-flow/spec.md'`
- **S4: PENDING** — `bash -c '! grep -q "PR blocked for Light without proposal" odd/specs/plan-build-flow/spec.md'`
- **S5: PENDING** — `bash -c 'grep -q "legacy evidence file" odd/specs/plan-build-flow/spec.md && ! grep -q "Full evidence shape" odd/specs/plan-build-flow/spec.md'`
- **S6: PENDING** — `go run ./cmd/ai-specs gates premerge --root . --change specs-planbuild-odd --base origin/development`
- **S7: PENDING** — `bash -c '! grep -q "PLAN_BUILD_GATE_PATHS" odd/specs/plan-build-flow/spec.md'`
- **S8: PENDING** — `bash -c '! grep -q "the gate SHALL block the production write" odd/specs/plan-build-flow/spec.md'`
- **S9: PENDING** — `bash -c '! grep -q "^### Requirement:" odd/specs/sdd-artifact-store/spec.md'`
- **S10: PENDING** — `bash -c '! grep -qE "ODD pre-merge validates the paired plan|Standard evidence in tasks.md is rejected|^\| AC(11|14|15) " odd/specs/plan-build-flow/spec.md'`
- **S11: PENDING** — `bash -c '! grep -q "Active-change missing Tracker link" odd/specs/project-doctor/spec.md && grep -q "bundled/skills/" odd/specs/project-doctor/spec.md && grep -q "pi/mcp.json" odd/specs/project-doctor/spec.md'`
- **S12: PENDING** — `bash -c 'head -1 odd/specs/plan-build-flow/spec.md | grep -qx "# plan-build-flow Specification"'`

## Log


- **L2** — I wrote the deltas for `plan-build-flow`, `project-doctor` and `sdd-artifact-store`; they are unpromoted.
````

### Archived plan snapshot (absorbed from odd/changes/archive/2026-12-02-specs-planbuild-odd/sdd-artifact-store.removed.md)

````markdown
# sdd-artifact-store Specification

> Parked outside `specs/` on purpose: `ai-specs specs promote` panics (`internal/specs/compose.go:164`, slice bounds out of range) when REMOVED blocks end at EOF of a canonical spec, as all five requirements of this domain do. Delete the domain directory `odd/specs/sdd-artifact-store/` by hand instead, or move this file to `specs/sdd-artifact-store/spec.md` once the promoter is fixed.

## REMOVED Requirements

### Requirement: Enumeración canónica de modos de almacenamiento

Removed: `[sdd].artifact_store` no longer exists; no manifest field, validator or doctor check reads it.

### Requirement: Modo filesystem

Removed: `[sdd].artifact_store` no longer exists.

### Requirement: Modo hybrid

Removed: `[sdd].artifact_store` no longer exists.

### Requirement: Modo memory (contrato v1)

Removed: `[sdd].artifact_store` no longer exists.

### Requirement: Coherencia con proveedor OpenSpec

Removed: `[sdd].artifact_store` no longer exists.
````

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: this is the largest batch and the one that carries the #669 hygiene (surviving tier language, dead
`[sdd]` domain). T1-T3 land in one PR (`feat/specs-planbuild-odd`).

L3 (evidence): PR #674 holds this change; `ai-specs gates premerge specs-planbuild-odd --root .` reads `premerge-guardian: OK`. One review slice, no merge.
