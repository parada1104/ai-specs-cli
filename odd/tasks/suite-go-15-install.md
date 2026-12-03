# Encargo 12 batch 15 — install, upgrade, launcher

Fifteenth batch: **15 files, 3,466 Python lines, 98 cases** (110 executed: `UpgradeNoticeTests` inherits and
re-runs the 12 `UpgradeOutputTests`). Ships as 4 slices.

## Specs

- S1. The census SHALL be re-measured: 15 files, 3,466 lines, 98 declared cases. The roadmap's inherited 15 holds by membership here, unlike batches 13 and 14.
- S2. Every assertion of every ported case SHALL survive; none relaxed, none dropped.
- S3. A case whose behaviour a Go test already pins SHALL be deleted naming that Go test and the assertion.
- S4. A behaviour with no Go counterpart SHALL be ported through the process boundary — `bash install.sh`, the `bin/ai-specs` launcher — not as an in-process engine call (lesson 14).
- S5. A test whose name overstates its coverage SHALL be recorded as a gap (program S7).
- S6. Each slice SHALL leave `go test ./cmd/... ./internal/...`, `gofmt -l` and `go vet` clean, plus `go -C catalog/recipes/worktree-flow/gate test ./...`, and run the remaining Python suite (program S17).
- S7. `catalog/**` SHALL NOT change; `install.sh`, `bin/ai-specs` and `scripts/**` SHALL NOT change (this batch ports their tests, it does not edit them).
- S8. No dependency SHALL be added. Comments minimal and in English.
## Tasks

| ID | Specs | Route | Commit |
|---|---|---|---|
| T1 | S2, S3, S4 | six `install_*` files -> `internal/blackbox/install_sh_port_test.go` | pending |
| T2 | S2, S3, S4 | `launcher_flip` + `launcher_self_heal` -> `internal/blackbox/launcher_port_test.go` | pending |
| T3 | S2, S3, S4, S5 | `upgrade` + `upgrade_mode_dirt` + `upgrade_output` + `upgrade_notices` | pending |
| T4 | S2, S3, S4 | `upgrade_scenario` + `cli_release_trust_root` + `release_materialization` | pending |
| T5 | S1, S3, S6 | parent: retire the fifteen Python sources, S17, gate, PR, merge | pending |

## Census

| File | Lines | Cases | Go coverage today | Slice |
|---|---|---|---|---|
| `test_launcher_self_heal.py` | 612 | 16 | the Go engine's dist refresh (`upgrade_test.go:619-800`), a different implementation | T2 |
| `test_upgrade_mode_dirt.py` | 497 | 10 | the upgrade half only (`upgrade_test.go:354`) | T3 |
| `test_upgrade.py` | 313 | 15 | in-process `internal/upgrade/upgrade_test.go` | T3 |
| `test_install_dist_copy.py` | 296 | 3 | the stamp format (`cli/upgrade_test.go:36`), not the installer | T1 |
| `test_upgrade_output.py` | 274 | 12 | `upgrade_test.go:458,478,490,154` | T3 |
| `test_upgrade_notices.py` | 215 | 12 | changelog parse primitives only (`changelog/changelog_test.go:112-214`) | T3 |
| `test_release_materialization.py` | 210 | 1 | none composes this | T4 |
| `test_cli_release_trust_root.py` | 186 | 6 | an exact `go-version` and the `needs:` list only | T4 |
| `test_install_binary_entry.py` | 178 | 3 | none | T1 |
| `test_install_no_python.py` | 166 | 6 | none | T1 |
| `test_upgrade_scenario.py` | 145 | 3 | `cli/upgrade_test.go:36` carries the release-base case | T4 |
| `test_install_legacy_lib_dirt.py` | 111 | 3 | none | T1 |
| `test_install_narrow_checkout.py` | 110 | 2 | none | T1 |
| `test_launcher_flip.py` | 86 | 3 | `cli/upgrade_route_test.go:144` runs the launcher once with `AI_SPECS_GO_BIN` pinned | T2 |
| `test_install_no_lib_chmod.py` | 67 | 3 | none | T1 |
| **Total** | **3,466** | **98** | | |

## Recorded decisions

- **Static greps of `install.sh`, the workflow and `scripts/`.** Three groups, decided separately:
  (a) guards against Python returning (`python3`, `pip install`, `_vendor`, `questionary`,
  `AI_SPECS_SKIP_TUI_DEPS` absent; the `python3` PATH shim never called) are ported as Go tests — they are the
  reason batch 16 can delete Python at all; (b) dead-mechanism negatives (`chmod lib/*.sh`,
  `_internal/*.py`, `ln -sf` entry symlink, no mention of `lib/_internal/narrow-checkout.sh`) are retired with
  the artifact they protect, recorded with that reason, because a test asserting the absence of a file that
  cannot exist measures nothing (lesson 19); (c) live contract reads (`[1/2]`/`[2/2]`, `error: git is required`,
  `go build` still present, the four 64-hex digests and the `go1.24.13` header) are ported.
- **`tests/scenarios/upgrade_from_0_24.sh`** needs a real `v0.24.0` tag and a toolchain and exits 77 otherwise.
  It stays outside `run.sh` (program S8: live, environment-bound scenarios are documented, not suite phases).
  Its static assertions (`bash -n`, no version literal) come over as Go tests. `fresh_install_home.sh` has no
  runner at all and stays untouched: deleting it is not this batch's business.
- **The release-tag-only reproducibility test** ports with its tag-only skip preserved, so it is still a
  release-time check rather than a silently vacuous one; the skip is asserted, not assumed.
- **`upgrade` message mismatches.** The Python suite is green against the shipped binary, so its stderr
  expectations are the observable contract. The port asserts the same strings at the process boundary. Where
  the in-process Go test asserts different text (`.git directory`, `symlink appears broken`, "not the standard
  global installation"), the two are different layers, and both stay; if a case proves to be the same layer
  with two contradictory strings, that is a product decision and the parent stops and asks.
- **`TestUpgradeUsageMatchesTheShellSurface` (`cli/upgrade_route_test.go:144`)** pins `AI_SPECS_GO_BIN=bin`, so
  the launcher execs the binary under test: it compares the binary with itself (lessons 3, 19). It SHALL NOT be
  counted as coverage for the `--dry-run`, `--force` and `--verbose` help text.
- **Fixture self-checks** (`test_fixture_runs_the_native_binary`,
  `test_fixture_seeds_no_python_oracle`, `test_reproducibility_skips_without_git`) are deleted as harness
  self-tests, recorded, never counted.

## Gaps to port (not just mechanism)

- **install:** a verified asset becoming the entry (exact bytes, executable, not a symlink), a digest mismatch
  installing nothing, no temp residue in `INSTALL_BIN`; `dist/ai-specs` byte-equal with the `<ver> <sha> <key>`
  stamp, a failed copy failing loudly and naming the path, a bound stamp calling no hash or curl; untracked
  `lib/` not aborting a rerun while a tracked edit still aborts with "uncommitted changes"; excluded dirs
  removed and runtime dirs surviving with the "narrowed checkout" line printed; the `python3` shim never being
  called.
- **launcher:** all 14 verbs plus bare invocation reaching `AI_SPECS_GO_BIN` with their arguments; a missing
  binary exiting 1 with "native binary not found" and the `build-cli.sh` hint with empty stdout; acquisition
  (verified asset installed, digest mismatch refused, `go build` fallback without a digest); staleness
  (outdated copy replaced, downgrade handled, a newer VERSION mtime never the signal); stamp rejection
  (another binary, a same-size copy with a restored mtime); one warning when a copy cannot be replaced, a
  pinned binary never checked, a symlinked home, a home that is not a checkout.
- **upgrade:** `help` listing "upgrade" and "installation"; `upgrade --help` carrying `--dry-run`, `--force`
  and `--verbose`; a missing git dir or broken symlink naming `install.sh` on stderr; the dev channel saying
  "manual" and "git pull"; unset vs set `AI_SPECS_HOME` producing identical stdout, stderr and exit code
  through the real binary; a real run on an up-to-date install printing "up to date"; exit code **4** with
  "Failed to fetch" and git's error visible when origin vanishes; compact mode silencing git noise while
  `--verbose` shows it end to end.
- **upgrade_mode_dirt:** mode plus content still blocking; mode plus an untracked file aborting while the
  untracked file survives; `git status` clean afterwards; the three `install.sh` cases.
- **upgrade_notices:** the whole rendered "What changed" / "Action required" contract — newest-first summary
  against oldest-first notices with no bleed, the notice shown but never run, compact mode keeping the
  notice, nothing printed when up to date, and a garbage changelog degrading to "Upgraded" with no traceback.
  No `_test.go` anywhere contains either string today.
- **cli_release_trust_root:** four platforms with 64-hex digests in `bin/SHA256SUMS`; the header naming
  go1.24.13 and `build-cli.sh`; both scripts existing and `verify-cli-sums.sh` mentioning `ai-specs-`; the
  workflow text (`build-cli:`, the matrix asset name, the `CLI-SHA256SUMS` line, the verify line, no gate-asset
  strings).
- **release_materialization:** init -> sync -> doctor on a consumer project with an `AI_SPECS_HOME` symlink
  farm: lock `cli_version` equals `VERSION`, no `ERROR` line, five agents' output paths exist, CLI-bundled
  skills not copied, `worktree-gate.sh` not materialized while `.claude/settings.json` is wired, and the
  dogfood lock byte-identical.

The fixture to reuse is `driftPortInstall` (`internal/blackbox/docs_drift_port_test.go:157`), whose own comment
says batch 15's upgrade ports need it.

## Verification

| Spec | Check |
|------|-------|
| S1 | the census table matches `wc -l` and the case counts |
| S2 | case-by-case table per slice in the PR |
| S3 | every deletion names the Go test and the assertion |
| S4 | every gap above has a process-boundary Go test or a recorded decision |
| S5 | every name that overstates is recorded as a gap |
| S6 | `gofmt -l`, `go vet`, `go test ./cmd/... ./internal/...`, `go -C catalog/recipes/worktree-flow/gate test ./...`, `python3 -m unittest discover -s tests -p 'test_*.py'` |
| S7 | `git diff --stat catalog/ install.sh bin/ai-specs scripts/` empty |

## Log

L1 (verbatim): «Encadena los lotes 13 a 16 en el mismo turno, sin detenerte entre lotes: al cerrar cada uno
deja el marcador MERGEADO suite-go lote N y arranca el siguiente.»

L2 (evidence): census measured on `development` @ `07c699ef`: 15 files, 3,466 lines, 98 declared cases, 110
executed because of the notice/output inheritance. Every file is one class unless stated.

L3 (decision): the three static-grep groups are split as above: Python-return guards port, dead-mechanism
negatives retire with the artifact, live contract reads port.

L4 (decision): the environment-bound scenario stays outside `run.sh`; its static assertions port.

L5 (decision): the Python stderr expectations are the observable contract because the suite is green against
the shipped binary; a same-layer contradiction would be a product decision and stops the batch.
