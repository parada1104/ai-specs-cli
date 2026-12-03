# Encargo 12 batch 14 — provider recipes

Fourteenth batch: **9 files, 4,933 Python lines, 243 cases** plus the qodana skill script. Ships as 5 slices.

## Specs

- S1. The census SHALL be re-measured: 9 files, 4,933 lines, 243 cases. The roadmap's inherited 7 names no files.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test and the assertion.
- S4. A behaviour with no Go counterpart SHALL be ported through the process boundary, not as an in-process mechanism call (lesson 14).
- S5. A case that is vacuous by construction SHALL be recorded as a gap, never counted as coverage (lesson 19).
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean, plus `go -C catalog/recipes/worktree-flow/gate test ./...`, and run the remaining Python suite (program S17).
- S7. `catalog/**` SHALL NOT change. The one exception is `bin/SHA256SUMS` regeneration if a skill edit moves an embedded digest (encargo R-c).
- S8. No dependency SHALL be added.
- S9. `tests/test_blackbox_target.py` SHALL retire in this batch: it loads `test_vault_canonical_store_recipe` by name and asserts no `_FailedTest`, so retiring vault without it fails the Python suite (lesson 7).

## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S2, S3, S4 | `gitlab_mr_flow_recipe` + `bitbucket_pr_flow_recipe` -> two `internal/blackbox` ports | pending |
| T2 | S2, S3, S4, S5 | `jinna_provider_recipe` + `jinna_consumer_recipe` + `jinna_runtime_boundaries` -> three `internal/blackbox` ports | pending |
| T3 | S2, S3, S4 | `trello_mcp_workflow_recipe` + `vault_canonical_store_recipe` -> two `internal/blackbox` ports | pending |
| T4 | S2, S3, S4 | `playwright_ui_flow_recipes` + `qodana_pr_review_report`, and the SARIF filter as Go inside the skill | pending |
| T5 | S2, S3, S4 | `change_paths` -> `internal/blackbox/change_paths_port_test.go` | pending |
| T6 | S1, S3, S6, S9 | parent: delete `test_blackbox_target`, retire the nine Python sources, S17, gate, PR, merge | pending |

## Census

| File | Lines | Cases | Go coverage today | Slice |
|---|---|---|---|---|
| `test_jinna_provider_recipe.py` | 1,353 | 66 | mechanism only: `internal/provider/install_test.go`, `provider_test.go:460`, `sync/buildrecipemcp_test.go:513` | T2 |
| `test_bitbucket_pr_flow_recipe.py` | 894 | 57 | catalog/doc strings only: `recipes_catalog_test.go:236-312` | T1 |
| `test_gitlab_mr_flow_recipe.py` | 829 | 62 | the ambiguity message only: `recipe_prose_port_test.go:513-516` | T1 |
| `test_trello_mcp_workflow_recipe.py` | 568 | 26 | the gate wiring only: `sync/trackergate_test.go:37-80` | T3 |
| `test_playwright_ui_flow_recipes.py` | 424 | 13 | the mcp id and one doc row: `recipes_catalog_test.go:17` | T4 |
| `test_vault_canonical_store_recipe.py` | 331 | 9 | the verb and the retired script: `cli/mcp_vaultfs_test.go`, `sync/vaultfsmcp_test.go:75` | T3 |
| `test_jinna_consumer_recipe.py` | 179 | 1 | lifecycle shape only: `recipe_entrypoint_parity_test.go:167-363` | T2 |
| `test_change_paths.py` | 175 | 12 | the production resolver: `internal/tracker/ledger_test.go:39` | T5 |
| `test_qodana_pr_review_report.py` | 100 | 7 | none | T4 |
| **Total** | **4,933** | **243** | | |

`test_qodana_pr_review_report` was outside the roadmap's provider group; it joins because S8 of the program
forbids leaving Python behind and Robert decided its port (L5 of batch 13).

## Recorded decisions

- **The qodana SARIF filter becomes Go inside the skill** (Robert's decision, batch 13 L5):
  `ai-specs/skills/qodana-pr-review/sarifnew/main.go`, invoked with `go run` from `qodana-pr-review.sh`, no new
  CLI verb, no third-party dependency, same fixtures; `sarif_new_issues.py` and its `__pycache__` are deleted.
- **The ~24 vacuous jinna cases are not coverage.** Nine hardening and thirteen integrity cases enable the
  recipe, stage nothing, and assert a WARN or "unresolved" plus an unchanged cache: the same result whatever
  the named defect is (lesson 19). Each is either replaced by a real fixture (a stub release server, reuse
  `internal/provider/install_test.go`'s harness) or recorded as a gap naming the mechanism test that does pin
  the behaviour. `safe_tar` and `member_limit_boundary` take the same treatment.
- **`recipe.toml` shape assertions parse with `internal/toml`**, not regexps. The blackbox package may import
  `internal/*`; the batch-12 prose port used regexps only because no parser was reachable there.
- **`test_change_paths`** mostly pins the Python helper `_change_paths.py`, whose production resolver is
  already pinned at `internal/tracker/ledger_test.go:39`. Only its product assertions port; the helper
  mechanism cases are deleted naming that test. Its `openspec/` reads go away with the legacy tree in batch 16.
- **`test_blackbox_target`** retires here (S9): it is a harness self-test, not product coverage, and it is the
  one case that would break the Python suite if vault retired first.

## Gaps to port (not just mechanism)

- **jinna_provider:** a process-boundary `sync` with a staged managed release (absolute `.mcp.json` command
  ending `cache/bin/jinna/<tag>/<target>/jinna`, args `["mcp"]`, unresolved -> entry omitted with
  `provider jinna is unresolved`); a `chmod 000` cache degrade; a `[mcp.jinna]` command override left alone;
  the five-agent render of the jinna manifest; `recipe add` rejecting a non-allowlisted repository; a receipt
  with exactly 5 keys left byte-identical; a prior managed candidate surviving; doctor with sentinels never
  executing an installer; the README layout/rollback/unsupported-platform/member-limit pins; the
  `github-release` and `SHA256SUMS` doc pins; the consent-prompt wording.
- **jinna_consumer:** `.mcp.json` and `.cursor/mcp.json` command `jinna`, args `["mcp"]`, `timeout 30000`, env
  values `${NAME}`; `opencode.json` command `["jinna","mcp"]` with `{env:NAME}`.
- **trello:** `gate_mode` override to `always` in the snapshot; worktree/tracker snapshot independence
  (`ask` vs `""`); exactly 2 claude PreToolUse entries with both matchers; cursor skipping the file hook while
  `hooks.json` carries `beforeShellExecution` plus a warning naming the hook; omp matchers; the reconcile table
  stamped on sync (defaults review/done, events `{delivery,review,merge}`, merge -> `published_list` kept or
  absent, no "unknown config key" warning); `recipe.toml` shape (dual hooks, `blocking = false`,
  `ledger_mode` enum and default `ask`, version `1.4.0`); the ~10 prose pins.
- **vault:** the `recipe add` plan line `- mcp: vault-canonical`; `recipe.toml` shape (five kepano dep skills,
  `canonical-store` capability, version `1.2.0`, env keys exactly `["CANONICAL_VAULT_PATH"]`, template target);
  an offline-fixture sync materializing the `vault-context` skill and the 5 `.deps` skills; the five-agent
  render with the spaced path not baked into args; the `vault-context` cross-links and README pins.
- **gitlab/bitbucket:** ~58 and ~50 cases with no Go reader: the recipe prose goldens and the awk account
  extraction, plus both recipes materializing together.
- **playwright:** 12 of 13 cases.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion |
| S4 | every gap above has a process-boundary Go test or a recorded decision |
| S5 | the vacuous list is recorded as gaps with the mechanism test named |
| S6 | `gofmt -l`, `go vet`, `go test ./cmd/... ./internal/...`, `go -C catalog/recipes/worktree-flow/gate test ./...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat catalog/` empty |
| S9 | `tests/test_blackbox_target.py` is gone in the same PR that retires vault |

## Log

L1 (verbatim): «Encadena los lotes 13 a 16 en el mismo turno, sin detenerte entre lotes: al cerrar cada uno
deja el marcador MERGEADO suite-go lote N y arranca el siguiente.»

L2 (evidence): census measured on `development` @ `07c699ef`. The explorer measured 4,758 lines with
`jinna_provider` truncated at 50KB; the record here is 4,933 (1,353 + 894 + 829 + 568 + 424 + 331 + 179 + 175
+ 100). The census is a hypothesis (lesson 13).

L3 (decision, Robert): the qodana SARIF filter ports to Go inside the skill, not to a CLI verb, with no
third-party dependency; the `.py` and `__pycache__` go away; it belongs to this batch.

L4 (decision): the ~24 jinna cases that stage nothing are treated as vacuous-by-construction and either get a
real fixture or are recorded as gaps. They are never counted as coverage.

L5 (decision): `test_change_paths` retires here. Its helper mechanism is superseded by
`internal/tracker/ledger_test.go:39`; its product assertions port.
