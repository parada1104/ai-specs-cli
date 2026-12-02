# ODD Tasks: Move every remaining openspec canonical domain into odd/specs

## Specs

- **S1.** Every domain directory still under `openspec/specs/` moves to `odd/specs/` with `specs migrate-to-odd`: `spec.md` bytes are unchanged, and git records the move as a rename.
- **S2.** After the run, `openspec/specs/` holds no domain directory.
- **S3.** The command reports no conflict and no refused domain, and its remaining-reference report is reviewed: a reference the CLI still needs stays, and a stale one is reported for a later change instead of being rewritten here.
- **S4.** The migration touches no embedded asset tree (`catalog/`, `templates/`, `bundled-skills/`, `bundled-commands/`), so `bin/SHA256SUMS` is not part of this change.
- **S5.** The pre-merge gate passes for this change; the canonical-tree move never edits spec content, and the delta it requires is declared without changing a single requirement.

## Tasks

| ID | Spec | Tarea | Ruta | Commit |
| --- | --- | --- | --- | --- |
| T1 | S1, S2 | Run `specs migrate-to-odd` over the remaining domains in this worktree | openspec/specs, odd/specs | pending |
| T2 | S3 | Review the remaining-reference report and record what stays and what does not | odd/tasks/specs-migrate-domains.md | pending |
| T3 | S5 | Declare the delta the canonical-tree move requires, with no requirement change | odd/changes/specs-migrate-domains | pending |
| T4 | S4, S5 | Verify the gate, the CLI suite and the byte-identical rename | — | pending |

## Verification

- **S1: PASS** — `test 52 = "$(git diff -M --summary origin/development | grep -c 'rename .*spec.md')"`, exit 0
- **S2: PASS** — `test -z "$(ls -A openspec/specs 2>/dev/null)"`, exit 0
- **S3: PASS** — `go run ./cmd/ai-specs specs migrate-to-odd --root . --dry-run`, exit 0
- **S4: PASS** — `bash -c "! git diff --name-only origin/development | grep -qE '^(catalog|templates|bundled-skills|bundled-commands|bin/SHA256SUMS)'"`, exit 0
- **S5: PASS** — `go run ./cmd/ai-specs gates premerge --root . --change specs-migrate-domains --base origin/development`, exit 0

## Log

- **L1** — Robert: "Después, con development ya incluyendo #659 y #660, corre specs migrate-to-odd sobre los dominios restantes en su propia rama y abre su PR a development (renombre puro; recuerda que al declarar los deltas que pida R-a no se edita contenido de specs; si el PR toca assets embebidos, regenera bin/SHA256SUMS en el mismo PR). NO mergees ese PR de migración: queda para autorización aparte."
- **L2** — Sized from the dry run before the move: 52 domains under `openspec/specs/`, none conflicting with the 3 already in `odd/specs/`.
- **L3** — The sweep broke two docs-contract tests that read `openspec/specs/vcs-pr-flow/spec.md` by path (`internal/gates/docs_contract_test.go`). The helper now follows the tree to `odd/specs/vcs-pr-flow/spec.md`, exactly as the T12 change did for plan-build-flow; no spec content changed.
