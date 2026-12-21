# Promoted specs: read first, plan against, verify against

Promoted specs are the project's canonical, already-merged contract for each
domain. They exist so a session does **not** rediscover a domain from source code
every time. This reference expands Section 3.1 of the skill.

| Mode | Canonical promoted specs (read first) | History (do NOT bulk-read) |
|---|---|---|
| `odd` | `odd/specs/<domain>/spec.md` | `odd/tasks/`, `odd/evidence/`, `odd/changes/archive/` |
| `openspec` | `openspec/specs/<domain>/spec.md` | `openspec/changes/archive/`, `openspec/changes/<other-slug>/` |

## 1. Discovery (explore and plan preflight)

Run discovery **before** any broad codebase scan (grep sweeps, directory walks,
explorer fan-out):

```bash
ai-specs changes status --root <root> --json   # promoted_specs: sorted relative paths
ai-specs changes status --root <root>          # "specs:" summary line when non-empty
ls odd/specs/ 2>/dev/null || ls openspec/specs/   # fallback without the CLI
```

`promoted_specs` is a report, never a grade: it never blocks, never changes the
exit code, and is absent when the tree is empty (an empty tree just means there
is nothing to read yet — proceed with a normal explore).

Pick the domains the request touches by directory name, the spec's `## Purpose`,
and its requirement headings. Read those specs in full; skim headings only for
borderline domains. Do not read every spec "just in case".

## 2. Explorer / subagent delegation contract

Whenever the orchestrator delegates exploration — a host `Explore` or `Agent`
task, an orchestrator's explore phase, any explorer subagent — the delegation
prompt MUST:

1. List the matching promoted spec paths explicitly (absolute or repo-relative).
2. Instruct the explorer to read them **first**, before scanning source code.
3. Ask it to extract: invariants, API contracts, schemas/tables, state
   transitions, error codes, and entry-point file paths.
4. Scope the code scan to verifying those details and filling gaps — not to
   rediscovering the whole domain.
5. Ask it to report drift: every place where code contradicts a spec.
6. Tell it NOT to bulk-read task logs, evidence, or archives.

Prompt skeleton:

```text
Read these promoted specs FIRST, before scanning any source code:
- odd/specs/<domain-a>/spec.md
- odd/specs/<domain-b>/spec.md
From them extract: invariants, API contracts, schemas/tables, state transitions,
error codes, entry-point file paths. Then inspect code only to verify those
details, find current signatures, and fill gaps for: <question>.
Report any drift (code contradicting a spec) with file paths.
Do not bulk-read odd/tasks/, odd/evidence/ or any archive/ folder.
```

An explorer that was given no spec paths is a delegation defect: re-issue the
prompt with the paths instead of accepting a from-scratch domain survey.

## 3. Promoted specs vs. historical task logs

- **Promoted specs** are the current contract: read first, every time a touched
  domain has one.
- **Task logs, evidence, archives** record how and why past changes happened.
  Open one only to trace a specific historical rationale (for example "why was
  this rule introduced?"), and then read only that file. They are never the
  source of the current contract.

## 4. Trust but verify: drift reconciliation

- Specs orient the session and preserve business invariants.
- Code is ground truth for current signatures, file layout, and line numbers.
- When code contradicts a promoted spec:
  1. Surface the drift in the plan presentation (Risks / Open questions).
  2. Decide with the human which side is right when it is a product decision.
  3. Reconcile in the change's delta: `MODIFIED` the requirement to match the
     intended behavior (or fix the code to honor the spec). Never leave a known
     contradiction unrecorded, and never hand-edit the canonical tree — the
     promoter is the only writer.

## 5. Plan: author the delta against the promoted spec

- For each touched domain, write the delta under the change folder
  (`odd/changes/<change>/specs/<domain>/spec.md` or
  `openspec/changes/<slug>/specs/<domain>/spec.md`).
- Use `ADDED` / `MODIFIED` / `REMOVED` blocks keyed by the **exact**
  requirement names of the promoted spec; a `MODIFIED` block restates the whole
  requirement. Do not create a parallel domain that duplicates an existing one.
- A brand-new domain is `ADDED` only; its first promotion creates the spec.

## 6. Verify coherence

Verify the implementation against BOTH:

1. the change's own delta and tasks; and
2. the existing invariants, contracts, state transitions, and error codes of
   every touched promoted spec that the delta does not modify.

A passing test suite that breaks an unmodified promoted invariant is a contract
regression: fix the code, or make the change explicit with a `MODIFIED` /
`REMOVED` delta approved by the human.

## 7. Authoring discipline for promoted specs

Promoted specs are read at the start of every future explore, so they must stay
high-signal and cheap to read:

- **Do write**: a 1-3 line `## Purpose`; requirements as normative SHALL/MUST
  statements; invariants; API and CLI contracts (inputs, outputs, exit codes);
  schemas/tables and their key fields; state transitions; error codes and
  messages that callers depend on; entry-point file paths; short
  GIVEN/WHEN/THEN scenarios.
- **Do not write**: narrative changelogs ("in PR #123 we ..."), task progress,
  code dumps, line numbers (they drift), investigation transcripts, or anything
  that belongs in a task log or archive.
- One domain per spec; split a spec that mixes unrelated domains instead of
  growing it.
- Prefer stable identifiers (command names, config keys, file paths) over
  prose descriptions that need re-deriving from code.
- When a delta is promoted, the history stays in the task log and archive; the
  promoted spec keeps only the resulting contract.
