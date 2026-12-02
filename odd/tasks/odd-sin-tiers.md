# odd-sin-tiers

ODD mode stops borrowing the OpenSpec tier vocabulary and stops governing the ODD plan: `gates`/`doctor` grade the spec artifacts (`odd/changes/<change>/specs`, `odd/specs`) and the objective refutations only, while `openspec`/`sdd` keeps its tiers untouched. Same change reconciles this repo's own artifacts: mechanical repair of `odd/specs` and the retirement of the residual `openspec/` tree.

## Specs

S1. In a repo whose manifest resolves `mode = "odd"`, the pre-merge guardian reports its verdict without a tier: `premerge-guardian: OK` when the change came from the branch, `premerge-guardian: OK (change <change>)` when a name was supplied. No `none`, `light`, `standard` or `full` word appears in the odd verdict, in its notes or in its blockers.

S2. Odd mode derives no tier at all: `CheckPremergeOdd` and the odd branch of the write gate compute no tier, `gates.Result.Tier` and `writefacts.Verdict.Tier` stay empty in odd, and `gates premerge --tier <any>` in an odd repo refuses with a message naming the rule and the way out, because the tier is openspec-only vocabulary:
   > `--tier is openspec-only: odd mode derives no tier from the artifacts; drop the flag (the change's spec artifacts are graded instead)`

S3. ai-specs does not govern the ODD plan. In odd mode nothing in `gates` or `doctor` parses, validates, classifies or requires `odd/tasks/*.md`: no plan grammar, no `## Specs`/`## Tasks`/`## Verification` grading, no R5 plan-verification refutation, no plan-derived tier, and no message telling the user to write or fix a plan. The plan's shape, its `S#`, and its `## Verification` rows belong to ODD.
   > "Nada en gates/doctor debe exigir, validar o clasificar odd/tasks; si hoy algo lo hace, retíralo en este change."

S4. The only plan-level fact ai-specs keeps in odd mode is a path predicate: the branch pairs a change because a change folder exists, and — when the ODD plan file `odd/tasks/<change>.md` exists as a regular file inside the repository — because that plan exists. That fact decides *which* change a branch pairs and whether a worktree is a change at all; it never changes a verdict, never triggers a refutation and never appears as a demand. Absence of the plan blocks nothing and asks for no authorization.
   > "La ausencia de plan nunca bloquea ni pide autorización."

S5. Odd refutations are objective and plan-independent: R-a (canonical spec touched without a delta), R-b (a declared high-risk path changed), R-c (an asset root changed without `asset_sums`), the promotion parity of `odd/changes/<change>/specs` against `odd/specs` (active and archived), and the archive rules. R3, R4 and R5 are the openspec `none`-change mechanics and are not evaluated in odd; no odd message names a tier or a depth.

S6. openspec (`mode = "openspec"`, the `sdd` artifact store) keeps its tiers exactly as they are: the guardian still prints `premerge-guardian: OK (light|standard)`, `--tier` still asserts coherence and blocks a contradiction, and the Light/Standard/Full artifact minima are unchanged.

S7. Depth and tier vocabulary in flow documentation is scoped to openspec. The `plan-build-flow` recipe SKILL and README, `docs/recipes-catalog.md`, the tracker README and the runtime-brief lines the recipe stamps into `AGENTS.md` name depth/tier only as openspec vocabulary, and the odd-mode text says what odd actually does: spec artifacts plus objective refutations, with ODD owning the plan.

S8. `ai-specs doctor` warns, actionably, when an odd-mode repo still carries an active OpenSpec tree: check `openspec-residual` reports WARN when `mode = "odd"` and `openspec/` holds an active artifact — `openspec/config.yaml`/`config.yml`, or a change folder outside `openspec/changes/archive/` — with the guidance that odd plans live in `odd/tasks/` and deltas in `odd/changes/<change>/specs/`. A retired tree is clean: `openspec/README.md` plus `openspec/changes/archive/` and `openspec/specs/` produce no finding, and a repo in openspec mode is never graded by this check.

S9. This repo's `odd/specs` is mechanically sound: every domain file keeps one `# <domain> Specification` H1 and one canonical `## Requirements` heading holding `### Requirement:` blocks; no file keeps a delta marker (`## ADDED Requirements`, `## MODIFIED Requirements` with or without a `(from …)` suffix, `## Removed Requirements`), no requirement heading survives twice with a delta block superseding it, and the retired domain keeps its explicit `RETIRED` note. Requirement meaning is not rewritten.

S10. This repo's residual `openspec/` is inert and documented: the three stale tracker bridge changes are archived with a dated folder once their work is proven delivered, `openspec/config.yaml` leaves the active root, the historical archive is preserved, and `openspec/README.md` states that the tree is retired and points at `odd/` for current work. The CLI keeps supporting openspec-mode projects; this retires the folder, not the mode.

S11. The tracker declaration survives the move: `doctor`'s tracker witness and the worktree-flow ledger witness keep reporting a declared tracker in this repo after `openspec/config.yaml` leaves, by reading the declaration from the manifest in odd mode and from `openspec/config.yaml` in openspec mode.

## Tasks

| ID | Spec | Route | Commit |
| --- | --- | --- | --- |
| T1 | S1, S2, S3, S5 | inline W1 (gates code + tests) | 2756385e |
| T2 | S8, S11 | inline W1 (doctor + witnesses + tests) | 40c675e3 |
| T3 | S7 | inline W1 (recipe/docs vocabulary) | 1d52de3c |
| T4 | S9 | W2 (odd/specs mechanical repair) | c1358146 |
| T5 | S10 | W2 (openspec retirement) | c1358146 |
| T6 | S1-S11 | verify: full suite + `./tests/validate.sh` + gate before/after | f510e145 |
| T7 | — | PR to `development` (no merge) | PR #669 |

## Log

L1 (user): «los tiers (none/light/standard) son vocabulario y mecánica del modo openspec/sdd, NO del modo odd. En odd, el tamaño (small/large) es juicio del agente y ese juicio decide si el change lleva deltas de specs; el CLI no impone mínimos por tier: solo refuta con hechos objetivos y nombra la regla.»

L2 (user, aclaración): «ODD no es nuestro — es de gentle-ai/gentle-shell; ai-specs solo le SUMA la capa de specs. Implicancia: en modo odd, ai-specs no gobierna ni juzga el plan/tasks (eso es del harness de gentle-ai, incluido el juicio small/large); ai-specs se limita a los artefactos de specs (deltas en odd/changes y canónicas en odd/specs) y a las refutaciones objetivas. Nada en gates/doctor debe exigir, validar o clasificar odd/tasks; si hoy algo lo hace, retíralo en este change. El cableado con el plan le pertenece a ODD.»

L3 (user): «Change en modo odd bajo la regla nueva: tasks + deltas según tu juicio (tocas contrato de gates: casi seguro ameritan deltas; sé coherente con la regla que implementas).» Decision: this change carries deltas for `plan-build-flow` and `project-doctor`, because it changes the guardian contract and adds a doctor check.

L4 (evidence, before): in this repo (`mode = "odd"`) `gates premerge odd-sin-tiers --root .` printed `premerge-guardian: OK (none)`, and `gates premerge` on the archived changes `specs-migrate-domains` and `plan-build-odd-companion` also printed `OK (none)` even though both carry deltas.

L5 (evidence, before): `ai-specs tracker slug .` prints an empty line today, and two mode-blind readers make the residual tree actively wrong: `internal/tracker/ledger.go:34 ChangeSlug` returns "" because it only reads `openspec/changes` and found three folders, and `catalog/recipes/worktree-flow/gate/ledger/identity.go:123 ActiveChangeSlugs` yields `CollisionChangeAmbiguous`. The stales are not inert: they put the ledger identity into a collision state in an odd repo. Follow-up (not this change): both readers are still mode-blind after the move, so in odd mode they read `openspec/changes` and never `odd/changes`; `ChangeSlug` now returns "" for "no active OpenSpec change" instead of for "ambiguous", which is correct on the collision and still blind to the odd tree.

L6 (evidence): the three stale changes are delivered — `review_list`/`done_list` defaults and the reconcile block in `catalog/recipes/trello-mcp-workflow/recipe.toml:69-77,129-143`, the closed observation payload in that recipe's `SKILL.md:269-293` with `TestLedgerReconcileSkillObservationShapeIsCurrent`, and `Store.RecordSnapshot`/`WriteClose` in `catalog/recipes/worktree-flow/gate/ledger/store.go:370-373,509` with `TestApplyWriteCloseRecordsObservedSnapshot`. Their authoritative odd plans `odd/tasks/<same-name>.md` exist with every task checked.

L7 (decision): plan-level path predicate kept (S4) while every judgment built on it is removed. Rationale: in odd mode a change normally carries only a plan, so dropping the predicate would unpair plan-only changes and turn them into ungraded workstreams; the predicate is a `Lstat`, not governance.

L8 (out of scope, reconciled by review): this change *scopes* the canonical requirements *Change depth classifier* and *Depth artifact minima* to openspec mode; it does not rewrite their tier lists, so `Full` still appears inside them while the code removed it, and *Pre-merge merge guardian* is untouched. That spec-versus-code drift is the next change of the series. `docs/recipes-catalog.md` no longer advertises `Full` as a tier after the readability finding on this candidate.

L9 (evidence, after): `gates premerge odd-sin-tiers --root .` prints exactly `premerge-guardian: OK`; `--tier light` exits 2 with `ERROR: --tier is openspec-only: odd mode derives no tier from the artifacts; drop the flag (the change's spec artifacts are graded instead)`; `changes status` reports `plan: plan and delta, refutations: none` with no tier; `doctor` reports no `openspec-residual` on the retired tree; the openspec tier path stays pinned by `TestGatesPremergeOKPrintsTheTier` and the R3/R4/R5 tests, now run in openspec mode.

L10 (decision): `odd/changes/archive/` stays as it is in this change; the report closes with design options for Robert (readers: `gates/archive.go resolveArchive`, `gates/refute.go changeRelative` R-a, `specs/promote.go activeDomainCollisions`, `doctor/checks_scope.go heldChangeArtifacts`, `planbuild/pair.go ActiveChanges`).

L11 (evidence): the recipe brief text is also frozen in `internal/schema/testdata/schema_golden.json`, the differential oracle captured once from the retired Python `lib/_internal/recipe_schema.py`. That file no longer exists, so `testdata/driver.py` cannot regenerate the bundle; the entry for `catalog/recipes/plan-build-flow/recipe.toml` was updated to the Go projection of the same TOML (the workflow rules the change reworded, plus the `plan-build-gate` hook description the second pass scoped to openspec). This makes the frozen oracle a projection of the current Go parser for that one recipe: `TestDifferentialAgainstPython` no longer proves anything about that recipe's text, only that the two sides agree on the rest of the corpus.

L12 (evidence): `test_skill_never_recommends_delete_branch` (`tests/test_git_pr_flow_recipe.py`) fails identically on a clean `development` checkout, so it is pre-existing and out of this change's scope; the suite reports it plus 1 skipped and 2 expected failures.

L13 (verification): `./tests/validate.sh` ends with every Go package `ok` and gofmt clean; the only failing block is the parity harness at `fixtures: 35, failing: 30`, byte-identical to the same harness on a clean `development` checkout (baseline, not a regression). The Python unit suite is green except the pre-existing `test_skill_never_recommends_delete_branch`. The independent verifier graded S1-S11 against the JavaScript-free CLI: S1-S8 and S10-S11 PASS, S9 PARTIAL only because six pre-existing domains on `development` are headed with something other than `# <domain> Specification` (follow-up, not introduced here).

L14 (defect, fixed): commit `7470bd7d` truncated this plan — a rewrite script split the file on the literal `## Tasks`, which S3 quotes inside a sentence, so S4-S11 and the Tasks table were lost. Restored from `f510e145` and re-applied the commit column and the after-evidence; the verifier caught it.
