# archive-decoupled

El archive pasa a ser local y anterior al PR; ninguna regla lee el manifiesto y ninguna regla depende de la CI.

## Specs

- **S1.** El archive SHALL producirse localmente, antes del pull request, en un solo paso que promueve, verifica la paridad mientras el delta todavía existe, archiva y corre `gates premerge`.
- **S2.** Ningún gate, check de doctor ni hook SHALL leer `archived.md` para decidir; el manifiesto es historial (slug, fecha, dominios, requirements, SHA opcional sin inventar).
- **S3.** Un change archivado está cerrado: R-a no se evalúa para él, y el residual (edición manual de una spec canónica en una rama con change archivado) queda documentado con sus dos defensas locales.
- **S4.** Ninguna regla SHALL depender de la CI: todas viven en el CLI y corren sin hook y sin workflow.
- **S5.** Un hook de pre-push opcional SHALL avisar (nunca bloquear) cuando la rama deba el paso de archive, y `doctor` SHALL reportar el mismo hallazgo como WARN accionable.
- **S6.** El flujo, ambos contratos y el problema de arranque del evaluador-base SHALL quedar documentados con su mitigación como práctica, no como dependencia.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S3 | Verbo atómico `changes finish` y R-a para changes archivados | worker | 07afcb2e |
| T2 | S2 | Manifiesto informativo; ninguna regla lo parsea | worker | 07afcb2e |
| T3 | S5 | `changes prepush`, hook de pre-push y WARN de doctor | worker | 07afcb2e |
| T4 | S4, S6 | `docs/archive-flow.md`, SKILL y regla del brief | parent | 07afcb2e |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/cli/ -run TestChangesFinishArchivesAndGrades` |
| S2 | `go test ./internal/gates/ -run TestArchiveManifestSatisfiesTheContentRule` |
| S3 | `go test ./internal/gates/ -run TestRefuteRa` |
| S4 | `go test ./internal/...` (ninguna regla vive en `.github/workflows`) |
| S5 | `go test ./internal/cli/ -run TestChangesPrepush` |
| S6 | `ai-specs specs promote archive-decoupled --root .` |

## Log

- **L1** — Lee y ejecuta .git/encargos/10-archive-desacoplado.md (archive antes del PR, ninguna regla lee el manifiesto, ninguna regla depende de CI; 2 PRs: mecanismo y migración). Cierra #681/#682 con comentario al abrir los reemplazos. Marcador: LISTO archive-desacoplado.
- **L2** — Decisión de Robert: se descarta el diseño de #681/#682 (reglas que leían el manifiesto y dependían de `pr-gate`). Este change es el mecanismo; la migración de los 17 archives va en un PR posterior.
