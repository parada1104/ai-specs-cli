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

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: this is the largest batch and the one that carries the #669 hygiene (surviving tier language, dead
`[sdd]` domain). T1-T3 land in one PR (`feat/specs-planbuild-odd`).

L3 (evidence): PR #674 holds this change; `ai-specs gates premerge specs-planbuild-odd --root .` reads `premerge-guardian: OK`. One review slice, no merge.
