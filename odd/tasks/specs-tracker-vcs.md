# Barrido specs 6 — tracker, vault, VCS y worktrees (batch 2)

## Specs

- S1. `tracker-card-gate` SHALL state the truth: the recipe distributes two non-blocking `pre-tool-use`
  hooks (`tracker-card-gate`, `tracker-card-gate-shell`) served by `ai-specs tracker-card-gate`, every
  verdict is advisory with exit 0 and usage errors exit 2, and the proof is the ledger row written by
  `ai-specs changes tracker --link` (or a recorded `--skip`/`exempt`), never a `## Tracker` text section.
- S2. `tracker-card-gate` SHALL state activation as "the ledger is bound and the effective ledger mode is
  not off", with the mode resolving `TRACKER_LEDGER_MODE` → `ledger_mode` → `gate_mode` → `ask`, and
  product paths coming from `gates.LoadProductScope`.
- S3. `tracker-ledger` SHALL state the v2 store at `ledger/state.json` (with `tracker`, `worktree`, `plan`
  sections; `ledgers/tracker.json` is only a read-only migration source), SHALL replace the "`ask`
  without a terminal is a hard block" claim with "`ask` prompts and otherwise reports and proceeds;
  `always` is the only blocking mode", and SHALL record `always|ask|off` with `warn` deprecated.
- S4. `tracker-ledger` SHALL replace the Python-bridge acquisition/digest/cold-cache scenarios with the
  shipped-in-CLI gate, and SHALL record the explicit `--skip`/`exempt` exemption instead of a persistent
  `tracker.none` file.
- S5. The four Trello skill domains SHALL describe the ledger row as the link source, the `decision`
  card template, the `## Progress: {phase}` comment, and the cache-path bootstrap marker; the
  "3-level consensus (Trello, OpenSpec, OpenMemory)" requirement SHALL be deleted.
- S6. `vault-canonical-store` SHALL record the MCP preset as `command = "ai-specs"`, `args = ["mcp",
  "vault-fs"]` with `CANONICAL_VAULT_PATH` in env.
- S7. `vcs-pr-flow` SHALL delete the `(Previously: …)` brief bullet and the "worktree-flow MUST NOT
  perform base-sync" prohibition (the cleanup verb performs the final `git pull --ff-only`), and SHALL
  allow `-d`, or `-D` after a squash or a rebase.
- S8. `workspace-context` SHALL delete the `BASH_SOURCE` launcher requirement, SHALL describe the
  adapter contract (`AI_SPECS_PROJECT_ROOT` from `import.meta.url`, `sh -c <command>`) and the Go
  directory rule (trim, absolute, existing directory, else process cwd).
- S9. `worktree-flow` SHALL record the `--json headRefOid,mergeCommit` provider evidence, the final
  base sync plus stale-branch sweep and the `skipped (integration target of an open branch)` outcome,
  the canonical `[project].repo_topology` key (the recipe key is a deprecated alias), and SHALL state
  that the ask message offers three destinations and MUST NOT advertise `WORKTREE_GATE_MODE=off`.
- S10. The non-canonical H1s of `worktree-flow` (`# worktree-flow`) and `vcs-pr-flow`
  (`# vcs-pr-flow Specification: Multi-Provider VCS Flow`) SHALL be delivered as
  `# worktree-flow Specification` and `# vcs-pr-flow Specification` by their MODIFIED deltas;
  `tracker-ledger` (`# Tracker Ledger Specification`) likewise becomes `# tracker-ledger Specification`.

## Tasks

| ID | Spec | Route | Commit |
|----|------|-------|--------|
| T1 | S1-S4 | worker | one |
| T2 | S5-S6 | worker | one |
| T3 | S7-S10 | worker | one |

## Log

L1 (verbatim): «Lee y ejecuta el encargo completo en .git/encargos/07-conciliar-specs-codigo.md
(conciliación semántica de los 55 dominios de odd/specs contra el código; cierre de la serie de Robert).
Cierra con el marcador LISTO conciliar-specs-codigo.»
L2: batch 2 of the sweep; T1-T3 land in one PR (`feat/specs-tracker-vcs`).

L3 (evidence): PR #675 holds this change; `ai-specs gates premerge specs-tracker-vcs --root .` reads `premerge-guardian: OK`. One review slice, no merge.
