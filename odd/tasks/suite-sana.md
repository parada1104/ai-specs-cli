# Encargo 13 — make the suite honest end to end ("arreglemos todo")

Adds to the suite-go program (encargo 12) and runs right after batch 7, before any further porting.
Goal: `./tests/run.sh` and `./tests/validate.sh` run **all** their phases and finish green on this
Mac, with no tolerated "pre-existing" failures and no silent abort.

## Specs

- S1. `tests/run.sh` SHALL run every phase and fail **at the end**, reporting which phases failed.
  A failing phase SHALL NOT prevent later phases from running.
- S2. The parity harness SHALL NOT be red for a path-aliasing artifact. Temp roots SHALL be resolved
  at the source (`Path.resolve()` / `EvalSymlinks`), not normalized away afterwards.
- S3. Every remaining parity delta SHALL be resolved with evidence: either the frozen expectation is
  updated because the current Go behaviour is correct and something pins it, or the Go behaviour is
  fixed. No fixture SHALL be left red, and no delta SHALL be closed by weakening the comparison.
- S4. The two pre-existing Python failures SHALL be diagnosed to their real cause and fixed in code
  or in the expectation — never skipped, never marked expected-failure.
- S5. The `ac_archive_with_verb_then_ask_before_merge` eval SHALL be aligned to the ODD archive as a
  manifest, which no longer carries `specs/**`.
- S6. The GitHub `pr-gate` `startup_failure` SHALL be investigated with Actions API evidence, and the
  conclusion stated as either a workflow fix (own PR) or a platform/account cause with evidence.
- S7. Every batch that retires or changes a Python test SHALL run the remaining Python suite
  (`python3 -m unittest discover -s tests -p 'test_*.py'`) as part of its verification.
- S8. No batch SHALL be merged without the six standing merge criteria.

## Baseline (measured, before any fix)

| Phase | Basline result |
|---|---|
| `tests/run.sh` | aborts at parity; `unittest discover` never runs |
| `python3 tests/parity/run.py` | **FAIL 30/35** fixtures, both gate modes |
| `python3 -m unittest discover` | 1853 tests, 2 failures, 1 skip, 2 expected failures, 581s |
| `pr-gate` (GitHub) | `startup_failure`, 0 jobs, every PR since 2026-12-03T03:06Z |

## Progress log of this change

- **Parity, step 1 (root fix).** `tests/parity/run.py` built its root with
  `Path(tempfile.TemporaryDirectory(...))`, which on macOS is `/var/folders/...` while the CLI
  resolves `/private/var/folders/...`. Resolving at the source took the corpus from **30 failing to
  21 failing** in both gate modes. That is the aliasing artifact gone (S2), and it proves it was
  only part of the story.
- **Parity, step 2 (real deltas).** The 21 remaining are genuine drift between the frozen goldens
  and the current Go binary, not path aliasing. Example, `all-recipes-enabled`: the goldens carry
  `ai-specs/recipes/*/README.md`, `ai-specs/recipes/plan-build-flow/hooks/plan-build-gate.sh` and a
  different `.ai-specs.lock` digest, none of which the Go binary produces today. `multi-agent-fanout`
  differs on the `skills-as-rules.md` content for every agent. Each delta needs a verdict: golden
  stale (cite what pins the new behaviour) or Go regression (fix Go). Open.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1 | `run.sh`/`validate.sh`: run every phase, aggregate failures, exit non-zero at the end | inline | one |
| T2 | S2 | Resolve parity temp roots at the source | inline | one |
| T3 | S3 | Classify every remaining delta and resolve it with evidence | worker | one |
| T4 | S4 | Diagnose and fix the two Python failures | worker | one |
| T5 | S5 | Align the archive eval to the manifest contract | inline | one |
| T6 | S6 | Investigate `pr-gate` startup_failure with Actions API evidence | inline | own PR |
| T7 | S3 | Fix the doctor false `stale-override` WARN on hooks sync generates itself | worker | one |
| T8 | S3 | Fix `.git/hooks/pre-push` being installed without the execute bit | worker | one |
| T9 | S6 | Retire `pr-gate` from CI entirely: delete the workflow, document that the assurance lives in the harness (`changes finish`, `changes prepush`, the `pre-push` hook), close #700 | inline | own PR |

## Verification

| Spec | Check |
|------|-------|
| S1 | a deliberately broken phase still lets later phases run and the script exits non-zero |
| S2 | `grep -n 'Path(td).resolve()' tests/parity/run.py` |
| S3 | `python3 tests/parity/run.py` exits 0 with `fixtures: 35, failing: 0` in both modes |
| S4 | full Python suite green apart from nothing; no `skip`/`expectedFailure` added |
| S5 | the eval scenario passes against a manifest-mode archive |
| S6 | evidence from `gh api .../actions/runs/<id>` recorded in the plan |
| S7 | Python suite result per batch |
| S8 | six criteria recorded per batch |

## Log

L1 (verbatim): «Robert: «arreglemos todo». Después de cerrar y mergear el lote 7 (con S17), y ANTES de seguir portando, ejecuta .git/encargos/13-suite-sana.md: run.sh sin aborto silencioso, arnés de paridad sin rojos (/private de raíz + diferencias reales resueltas), los 2 fallos Python preexistentes arreglados sin skip, el eval del archive alineado al manifiesto, e investigación del startup_failure del pr-gate en GitHub. Mismo criterio de merge. Marcador LISTO suite-sana y luego retomas suite-go.»

L2 (evidence): the parity root fix is confirmed by measurement, not by reasoning — 30 failing
fixtures before, 21 after, same command and same gate modes. The 9 that cleared were exactly the
path-aliasing ones.

L3 (evidence, pr-gate hypotheses eliminated): the workflow file is byte-identical on `main` and
`development`, parses as valid YAML, and uses only `actions/checkout@v4` and `actions/setup-go@v5`
with coherent `permissions:` blocks. `gh api repos/.../actions/permissions` reports
`enabled: true, allowed_actions: all, sha_pinning_required: false`, and the workflow state is
`active`. The failing runs have `base: null` and `pull_requests: []`, but so does the last
**successful** run (`46954552970`, 2026-12-02T19:40Z), so that is the API's normal representation for
`pull_request_target` and not the cause. Last green 19:40Z, first red 03:06Z, file unchanged since
25-nov: the remaining candidates are platform- or account-side.

L4 (evidence, pr-gate): the strongest fact found is that **no `pr-gate` check run exists at all**.
`gh pr checks 697` lists only `GitGuardian Security Checks`; the check-runs API on the PR head
returns only that app. So the workflow does not fail and publish a red status — it never produces a
check, which is why no PR can satisfy the required status check. Every run object since
2026-12-03T03:06Z is `conclusion: startup_failure` with `jobs: []` and no log ("log not found").

L5 (open, discrimination needed): every workflow run recorded after the first failure is
`pull_request_target`; nothing else has run since. `release-binaries.yml` triggers only on `v*` tag
pushes and has no `workflow_dispatch`, so history cannot tell "only `pull_request_target` is broken"
from "Actions is broken repo-wide". The discriminating experiment is a throwaway PR adding a
*different* workflow that triggers on `pull_request` and only echoes: if that runs, the fault is
specific to `pull_request_target` and the fix is to move the gate onto `pull_request` in its own PR;
if it also startup-fails, the cause is repository- or account-wide and gets reported with this
evidence instead. Not yet run.

L6 (evidence, S1 and S4 proved together): the new `tests/run.sh` was run end to end:

```
run.sh: > vault-fs-mcp        run.sh: ok vault-fs-mcp
run.sh: > go-gate-module      run.sh: ok go-gate-module
run.sh: > go-root-module      run.sh: ok go-root-module
run.sh: > parity              run.sh: FAILED parity
run.sh: > unittest           run.sh: ok unittest
run.sh: 1 of 5 phases FAILED: parity            (exit 1)
```

Two things are proved at once. The parity phase failed and `unittest` still ran (S1) — the abort
that used to delete every later phase is gone, and the script names what failed and exits 1. And
**`unittest` is green**: both pre-existing failures are fixed (S4), so `tests/run.sh` will report
`all 5 phases passed` as soon as the parity corpus reaches zero.

L7 (evidence, S4 root causes): neither failure was what its name suggested.

- `test_skill_never_recommends_delete_branch` was a **whitespace** failure, not a lost rule. The
  skill says "Merge without asking the hosting provider to delete the source branch", but the line
  wraps between "hosting" and "provider", so a substring with one space could never match. The
  assertion now runs against whitespace-collapsed text and additionally pins the explicit
  prohibition ("Do not use hosting-provider source-branch deletion for this layout"), which is
  stricter than before.
- `test_sync_plan_build_hook` was a **stale golden**, proved by isolation rather than argument:
  rebuilding an install root from the assets at `1d52de3c` and running the *current* binary returns
  the old golden byte for byte, so the binary is unchanged and the drift is entirely asset text
  (`bundled-commands/skills-as-rules.md` and `catalog/recipes/plan-build-flow/recipe.toml`, both
  changed in `e22ab5ef`, plus `c9a97dd3`). The new wording is what the canonical specs require:
  `odd/specs/rules-audit/spec.md:171-173` and `odd/specs/skill-registry-artifact/spec.md:29,45-48`
  (AGENTS.md renders no skill index; verification goes through `ai-specs skills validate`), and
  `odd/specs/plan-build-flow/spec.md:135-139,604-607` for the archive-before-PR rule. The golden
  changed by five lines: one body and four digests.

L8 (evidence, S3 closed): `python3 tests/parity/run.py` now ends `fixtures: 35, failing: 0` in
**both** gate modes, exit 0, and `test_parity_harness` stays green (39 tests). 18 of the 21 fixtures
were stale goldens and were updated each with a Go test or a canonical spec as evidence — lock
sections (`odd/specs/sync-lock/spec.md`, commit `de0b5ba8`), `skills-as-rules.md` (`e22ab5ef`), the
retired `ai-specs/recipes/*/README.md` and `hooks/*.sh` (`docs/go-migration-parity-contract.md:247-258`,
commit `f3a53084`), CLI-served hook wiring, and `mcp-gateway` in `recipe list` (`682165e5`). No
golden was re-captured from the live binary, and `parity.py` gained no normalization.

L9 (evidence, S3 — the harness found TWO REAL GO DEFECTS, which is the point of having it):

- **`doctor` emitted two false `stale-override` WARNs** on a freshly synced project. `sync`
  generates `.git/hooks/post-merge` and `post-checkout` itself (`worktreeTemplateServesCLI`),
  records no `[managed]` entry for them, and `checkStaleTemplateOverrides` graded them against the
  catalog anyway. Fixed with a narrow `templateServesCLI` predicate, RED first, plus two guards
  proving a genuinely stale override and the same targets under a different recipe still warn.
  Deliberately narrower than the sync predicate: `doctor` reports the retired `worktree-cleanup.sh`
  through its own check, so suppressing it here would hide a real warning.
- **`.git/hooks/pre-push` was installed `0o644`**, so git never ran it. The template was tracked
  `100644` while its siblings were `100755`, and the actuator copies the on-disk mode. Fixed at the
  template's tracked mode (`git update-index --chmod=+x`), RED first via
  `TestSyncInstallsAnExecutablePrePushHook`. `bin/SHA256SUMS` needed no regeneration and that was
  proved, not assumed: building with the template at 755 and at 644 produces the same binary
  digest, because `embed.FS` stores bytes and not file modes.

Both defects existed on the base commit; neither was a regression from this branch.

L10 (evidence, the red pre-dates the migration): the harness was replayed at `7a4b75bf` (the last
commit to touch the goldens) and `c0769e76`, and was red at both (21 and 19 fixtures). It was green
only at `6ee050bc`, where the goldens were born. Commits near `83f5b3bc` reported "0 red" only
because the gate module was absent there and `run.py` exited 2. So parity has been broken since the
early Go era, not since recently.

L11 (note, reviewability): the goldens carry **mixed** escaping conventions — 32 files escape
non-ASCII (`\u25b8`) and 38 use raw UTF-8 — and all use `indent=1`. A first rewrite normalised them
to one convention and produced a 17,640-line diff across 42 files for a few semantic changes. Each
file is now rewritten with its OWN convention, which collapses the diff to the real content: 42
files, and 42 is exactly 21 changed fixtures times 2 gate modes.

L12 (known debt, out of scope here): `odd/specs/project-recipe-cache/spec.md:30` still says docs and
hooks remain under `ai-specs/recipes/`, and `odd/specs/worktree-flow/spec.md` still names
`worktree-cleanup.sh`. Both contradict `docs/go-migration-parity-contract.md:247-258` and the code.
They are canonical spec text, so they belong to a spec change, not to a suite fix.

L13 (evidence, S6 — cause found): the fault is specific to the **`pull_request_target` event** in
this repository, not the workflow, the account or Actions. A throwaway probe settled it: on the same
pull request, minutes apart, a no-op workflow on `pull_request` ran **green with jobs** while
`pr-gate` on `pull_request_target` returned `startup_failure` with zero jobs. The probe's first
attempt was itself invalid YAML (a plain scalar containing `: `) and was fixed before any conclusion
was drawn; validating it with an independent parser is what prevented a wrong report. The probe PR
was closed and its branch deleted.

L14 (decision — NOT merged, escalated to Robert): PR #700 moves `pr-gate` to the `pull_request`
event, which is the fix the evidence supports, and it works: its own run went green and
`gh pr checks` reported `pr-gate pass`. But that change moves the workflow from the base branch to
the candidate, which **changes the gate's trust model**. The six merge criteria for suite-go batches
do not cover that, so the PR is left OPEN with its evidence and the trade-off written into its body
and into the workflow's own comment. Robert decides. Recorded here so the next session does not
re-derive it or merge it by habit.

L15 (decision, final — `pr-gate` retired, not redirected): Robert chose to drop the CI gate instead
of moving it to `pull_request`. The assurance lives in the harness with the agent: `changes finish`,
`changes prepush` and the `pre-push` hook, plus `ai-specs gates premerge` and `ai-specs doctor` run
locally. The extra CI was producing more problems than assurance. This PR deletes
`.github/workflows/pr-gate.yml`, rewrites `docs/archive-flow.md` §3-§4, the plan-build-flow recipe
README and its SKILL §7.5 to state that there is no CI gate and why, and leaves
`release-binaries.yml` untouched. No Python test, Go test, golden or canonical spec pinned
`pr-gate`; the only pinned prose was SKILL §7.5's *title*, and `tests/test_plan_build_flow_recipe.py`
now asserts the new one plus the explicit "There is no third layer in CI" sentence — updated, not
relaxed. Deleting/rewriting assets under `catalog/` changed all four release digests, so
`bin/SHA256SUMS` was regenerated with the canonical toolchain and verified with
`scripts/verify-cli-sums.sh`.
