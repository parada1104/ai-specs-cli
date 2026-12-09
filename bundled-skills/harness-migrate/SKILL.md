---
name: harness-migrate
description: >
  Migrate a project's planning artifacts between SDD (OpenSpec) and ODD +
  plan-build-flow with `ai-specs migrate`, in either direction: plan, relay the
  CLI's reconciliation questions to the user, apply with explicit answers, and
  verify. Trigger: When moving a project from openspec/ to odd/ or back, or when
  a project's mode no longer matches the flow its agents follow.
license: MIT
metadata:
  author: ai-specs
  version: "1.0"
  scope: [root]
  auto_invoke:
    - "Migrate specs from OpenSpec (SDD) to ODD"
    - "Migrate specs from ODD back to OpenSpec (SDD)"
    - "Switch the plan-build-flow mode of a project"
---

# Harness migrate

`ai-specs migrate --to odd|sdd` owns the whole migration: the mapping, the
reconciliation questions, the backup and the mode flip. **You only carry its
plan and its questions to the user and its answers back.** Never decide a
question yourself, never pick the recommendation silently, never edit
`openspec/`, `odd/` or the mode by hand around the command.

Works the same under Gentle Shell / gentle-ai or any other agent: every step is
a CLI call plus a human answer.

## Mapping (what the command does)

| SDD (OpenSpec) | ODD + plan-build-flow |
|----------------|-----------------------|
| `openspec/specs/<domain>/` | `odd/specs/<domain>/` (bytes unchanged) |
| `openspec/changes/<c>/specs/**` (delta) | `odd/changes/<c>/specs/**` (`## ADDED Requirements`) |
| `openspec/changes/<c>/tasks.md` | `odd/tasks/<c>.md` (checkboxes kept) |
| `openspec/changes/<c>/design.md` | `## Design` of the plan |
| `proposal.md`, other change notes | `## Migrated from OpenSpec` of the plan, verbatim |
| `openspec/changes/archive/**` | `odd/changes/archive/**` (bytes unchanged) |
| `openspec/config.yaml` | `odd/openspec-config.md` (verbatim inventory) |

Back to SDD, `proposal.md`/`design.md` come back verbatim when the plan kept
them; otherwise they are **generated skeletons** that the user or you must
complete — the command never invents intent, scope or design.

## Flow

1. **Health first.** `ai-specs doctor .` — note the ERROR/WARN lines so you can
   tell later which ones the migration did not cause.
2. **Plan.** `ai-specs migrate --to <odd|sdd> --root . --json` (dry run is the
   default; nothing is written). Read `status`, `actions`, `unmapped`,
   `warnings`, `questions`, `pending`.
   - `status: "nothing-to-do"` → report it and stop.
   - `status: "refused"` → relay `error` verbatim and stop. Typical causes: the
     declared mode does not match the source, uncommitted changes under
     `openspec/`, `odd/` or the manifest (commit or stash first — ask the user),
     multi-repo topology.
3. **Show the plan.** Summarize the actions by `op` (copy, delta, plan, design,
   context, merge, skeleton, backup, mode), list every `unmapped` entry and
   every `warning` — especially what could not be mapped natively.
4. **Ask.** For each entry of `questions[]`, show `context`, every option with
   its `effect`, and mark `recommended` as a recommendation only. Ask one at a
   time or in one block, with the CLI's options exactly. Collect the user's
   explicit choice per `id`. A kind-wide answer (`<kind>:*=<option>`) is only
   valid when the user explicitly chose it for the whole kind.
5. **Approval.** Ask the user to approve applying the plan with those answers.
   Without explicit approval, stop.
6. **Apply.** `ai-specs migrate --to <target> --root . --apply --answer <id>=<option> ...`
   (or `--answers answers.json` with `{"<id>": "<option>"}`).
   - Exit 3: questions still pending — go back to step 4 for the listed ones.
   - Exit 2: an answer names no question or option — fix the typo, never guess.
   - Exit 1: refused (an `abort` answer or a precondition) — relay and stop.
   - Exit 0: report the backup path the command prints.
7. **Verify** with the target mode:
   - `ai-specs migrate --to <target> --root .` → must say `nothing to do`.
   - `ai-specs sync` then `ai-specs doctor .` → no new ERROR versus step 1.
   - `ai-specs changes status --root .` and `ai-specs changes next --root .`.
   - `ai-specs gates premerge --root .` (an active change still owes its
     promote/archive steps; that is the flow working, not a migration defect).
     The moved canonical specs are byte-identical, so R-a/R1 pairs them as a
     pure move and does not block. Only a spec the target already held leaves
     the source tree with no counterpart; the plan names it in an `R-a:`
     warning, the command never fakes a delta or an archive to silence it, and
     whether to merge is the project's decision. Relay that warning; do not
     work around it.
   - Back to SDD: complete every generated skeleton (`proposal.md`,
     `design.md`) with the user before relying on the change.
8. **Report** what moved, what was not mapped, the answers given, the backup
   path, and the verification results. Commits follow the repository's normal
   policy; the migration never commits, pushes or opens a PR.

## Safety facts

- Nothing is deleted: the old tree is moved whole into
  `<git-common-dir>/ai-specs/migrate-backup/<UTC>-to-<target>/` with a copy of
  `ai-specs.toml`; Git history keeps it too.
- Only `openspec/`, `odd/` and the `mode` line (or the `plan-build-flow` recipe
  declaration, when the user answers `declare`) change. Credentials, other
  config and the gentle-ai harness are untouched.
- A rerun on a migrated tree is `nothing to do` (exit 0).
