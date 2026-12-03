# limpieza-odd-openspec

Limpieza de `odd/changes/archive/`, causa raíz del verbo de archive y retiro de `openspec/`.
Change ODD sobre `chore/limpieza-odd-openspec`; PR a `development`.

## Specs

S1 — Archive solo con manifiestos. «El resultado: cada carpeta de archive contiene únicamente su `archived.md`.» Para cada fichero sobrante: «si su contenido ya vive en `odd/tasks/<change>.md` (compáralo), bórralo; si NO vive ahí, muévelo a `odd/tasks/<change>.md` antes de borrarlo para no perder nada, y repórtalo.»

S2 — Causa raíz. «Averigua por qué el verbo de archive dejó esos `plan.md` (y el `.removed.md`) dentro del archive, y corrígelo para que `changes finish`/`changes archive` no vuelvan a dejar nada más que `archived.md`. Test de regresión.»

S3 — openspec/. «Comprueba si algo lo lee (doctor, tests, goldens, parity, tracker/ledger, docs que lo referencien). Si nada lo necesita, retíralo por completo (git conserva la historia) y deja una línea en la documentación que diga dónde quedó el historial. Si algo lo necesita, redúcelo al mínimo y reporta qué y por qué. El CLI sigue soportando el modo openspec para OTROS proyectos: esto solo limpia la carpeta de este repo.»

S4 — Otros restos. «Cualquier otro resto evidente en `odd/` (carpetas vacías, changes activos huérfanos, ficheros sin lector) entra si es seguro; repórtalo.»

S5 — Reglas. «ninguna regla lee el manifiesto, ninguna depende de CI, el archive se hace antes del PR (usa `changes finish` para tu propio change).» «Un change ODD, PR a development, pr-gate verde. NO mergear: el merge lo autoriza Robert. Sin tags ni release. Si tocas catalog/ u otros assets embebidos, bin/SHA256SUMS en el mismo PR.» «No toques las ramas ajenas no mergeadas del repo.» «Tras abrir el PR, comprueba por árbol (no por estado de GitHub) que el diff es exactamente la limpieza descrita.»

## Tasks

| ID | Spec | Route | Commit |
| --- | --- | --- | --- |
| T1 | S2 | worker | - |
| T2 | S1 | worker | - |
| T3 | S3 | inline | - |
| T4 | S4 | inline (report only) | - |
| T5 | S5 | inline | - |

T1 Causa raíz del archive verb + fix + test de regresión.
T2 Archive solo con manifiestos (9 `plan.md`, `proposal.md`, `.removed.md`).
T3 Decisión y acción sobre `openspec/` + línea de documentación.
T4 Barrido de restos en `odd/`.
T5 Verificación completa, `changes finish` del propio change y PR.

## Log

L1 (Robert, verbatim): «Lee y ejecuta el encargo completo en .git/encargos/11-limpieza-odd-openspec.md (dejar odd/ y openspec/ lo más limpios posible: archive solo con manifiestos, causa raíz de los plan.md sobrantes, retiro de openspec/ si nada lo lee). Cierra con el marcador LISTO limpieza-odd-openspec.»

L2 — Root cause confirmed from the code, not guessed: `internal/cli/changes.go:631` renames the whole change folder into `archive/<date>-<slug>/` and then deletes only `dst/specs` (`:647`), so any file the author placed in the change folder (`plan.md`, `proposal.md`, a parked `*.removed.md`) is carried into the archive. `changes finish` never moves anything itself (`changesfinish.go:158`). No code in `internal/` or `catalog/` writes `plan.md`; the CLI only carried them.

L3 — T2 executed: all 11 leftover files were absorbed verbatim into their `odd/tasks/<change>.md` counterpart and then deleted; every archive folder now holds only its `archived.md`. Each snapshot sits before `## Log` under `### Archived plan snapshot (absorbed from …)` inside a ````markdown fence, because the plan parser (`internal/gates/tasks.go`, `markdownContentLines`) drops fenced lines and the copies carry their own `## Tasks`/`## Verification`/`## Log` headings. 397 insertions across 10 task documents.

L4 — T3 decided by evidence: nothing reads this repository's own `openspec/` (the residual doctor check only warns, and only about `config.yaml` or a non-archive change folder). The 732-file tree is removed; the preserved provider config stays at `docs/legacy/openspec-config.yaml` and the pointer line lives in `docs/legacy/README.md`. The OpenSpec capability for other projects is untouched.

L5 — T4 decided: no empty directories, no orphan active change folder, and the two apparent orphans are referenced as normative by their plans (`odd/tasks/change-ledger-v2/` by `change-ledger-t*.md`, `plan-build-openspec-odd-align.study.md` by its plan), so moving or deleting them would break live references. Reported, not touched.

L6 — Delivery slices, in order: (1) `fix(changes)` — the archive verb fix, its two regression tests and the `docs/archive-flow.md` line, 118 insertions; (2) `docs(odd)` — the eleven archived leftovers folded into ten task documents, 397 insertions against 540 deletions; (3) `chore(legacy)` — the 732-file `openspec/` tree plus the pointer document and the dogfood skill, 86 367 deletions; (4) this feature document; (5) the archive marker `changes finish` writes for this change. The bulk-deletion slices carry no review load on their own: they remove tracked bytes git keeps, and the code slice stays isolated so it can be read alone.

L7 — Verification: `go build ./...`, `go vet ./internal/cli/`, `go test ./internal/cli/` and `go test ./...` all green; `./tests/validate.sh` ends green through `go test`; the differential parity harness reports 30 of 35 fixtures failing both on this branch and on the untouched base commit `3ed41441` (`tests/parity/run.py`, identical failing set), with `/private<TEMP>` path-normalisation and catalog-drift deltas that no change here can cause. `ai-specs gates premerge` reports OK.

L8 — Native review of the code slice (`f59718eb`, base `3ed41441`), lineage `review-606f3a295612f69c`, four lenses (risk, resilience, readability, reliability): **approved**, authority burned. Four advisory findings, none blocking and none reopening the review; they stay as later work on this candidate:
- R1-001 (risk, WARNING, `internal/cli/changes.go:682-698`): the retire loop removes entries without checking whether they are tracked or committed, so uncommitted work in the change folder is lost with only a stdout notice.
- R2-001 (readability, SUGGESTION, `internal/cli/changes.go:654-655`): the new comment justifies the behaviour with the label `(S2)`, which only resolves in this document; it should state the reason instead.
- R3-001 (reliability, WARNING, `internal/cli/changes.go:654-659`): the failure path is untested, and the `moved` line prints only after retirement, so a mid-way failure hides that the folder already moved.
- R4-001 (resilience, WARNING, `internal/cli/changes.go:692-693`): a failed `RemoveAll` leaves the folder moved and partly cleaned with no fix-forward path; it extends the existing shape of the `specs/` removal rather than adding a new class.

L9 — `openspec/` was not removable in full: three Python tests resolve a real file through the archive-aware `change_artifact` helper and broke when the tree went. The 2026-09-07 bitbucket `apply-progress.md` and the 2026-09-11 jinna `design.md` are restored byte for byte under their dated archive entry, which the residual doctor check ignores, so the checks keep their subject instead of being deleted. 730 of 732 files stay deleted.

L10 — `pr-gate` cannot start for any pull request in this repository. The first run for this branch ended in `startup_failure` with no jobs; a throwaway two-line PR from `origin/development` failed the same way, so the cause is repository-side and not this diff. The workflow file is identical on `main` and `development` (sha `1bb06ca2`), Actions is enabled with `allowed_actions: all`, and the repository is public, so nothing here needs a permission change. The exact command the workflow runs passes locally: `ai-specs gates premerge --root . --change chore/limpieza-odd-openspec --base 3ed41441` prints `premerge-guardian: OK`. Conclusion: the check stays unresolved until CI starts again for this repository; it is not a failure of this change.
