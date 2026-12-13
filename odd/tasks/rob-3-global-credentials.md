# rob-3-global-credentials

Linear ROB-3: global encrypted `ai-specs credentials` store in Go (stdlib only), doctor status, and MetaMCP
admin credentials moved out of `ai-specs.env`. Branch `feat/rob-3-global-credentials`, base `origin/development`.

## Specs

- **S1.** "`ai-specs credentials` en Go (cero dependencias externas en `go.mod`): Implementar un almacén global
  encriptado propio en Go usando únicamente biblioteca estándar (sin terceros en `go.mod`). Nivel global simple de
  variables de entorno para secretos: sin namespaces por proyecto ni que cada recipe defina qué va ahí."
- **S2.** "Precedencia estricta: `env de proceso > ai-specs.env del proyecto > credentials globales`."
- **S3.** "`ai-specs doctor`: Mostrar el estado del almacén de credenciales sin exponer valores secretos."
- **S4.** "`mcp-gateway`: `admin_email` y `admin_password` configurables al agregar la recipe y almacenados en
  `ai-specs credentials`, dejando solo la API key en `ai-specs.env` (y la URL en `.toml`)."
- **S5.** "Fuera de alcance: No migrar secretos de proyectos que ya usan variables de entorno de CI/CD."

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1 | `internal/credentials` AES-256-GCM store + `ai-specs credentials set/get/unset/list` + help/docs | inline | pending |
| T2 | S2, S5 | Single resolver: process env > ai-specs.env > global credentials (MetaMCP managed sync, gateway up, doctor) | inline | pending |
| T3 | S3 | Doctor `credentials` row: path, count, perms, damage — never values | inline | pending |
| T4 | S4 | mcp-gateway: prompt admin email/password at recipe add, store in credentials; `gateway up` writes only the API key to ai-specs.env; docs | inline | pending |
| T5 | S1-S5 | Isolated E2E QA in `mktemp -d`, `./tests/validate.sh`, `ai-specs gates premerge`, assess/review/verify | inline | pending |

## Log

- **L1.** Encargo `/Users/robert/proyectos/nnodes/ai-specs-cli/.git/encargos/rob-3.md` (verbatim criteria in S1-S5).
  Boundaries: work only in this worktree; local atomic commits allowed; NO push, PR or merge until Cody's review and
  Robert's explicit authorization; validate with unit/integration (incl. negative), isolated CLI E2E in `mktemp -d`
  (never touch `~/.ai-specs`, real `.env` or running containers), `./tests/validate.sh` and `ai-specs gates premerge`;
  close with a visible `Risk:` line, native review when `reviewDue`, independent verify when high risk.
- **L2.** Design decisions (agent-owned): store under `$AI_SPECS_HOME/credentials/` (else `~/.ai-specs/credentials/`):
  a random 32-byte `key` (0600) and `store.enc` (AES-256-GCM, versioned header), directory 0700, atomic writes.
  The key sits next to the store, so encryption protects against accidental disclosure (backups, grep, sharing a file),
  not against a local attacker with the user's file access. No `go.mod` change.
