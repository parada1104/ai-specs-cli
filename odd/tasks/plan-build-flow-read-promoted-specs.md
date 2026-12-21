# Task: `plan-build-flow` reads and leverages promoted specs in explore, plan, and verify

- **Branch**: `feat/plan-build-flow-read-promoted-specs`
- **Delta**: `odd/changes/plan-build-flow-read-promoted-specs/specs/plan-build-flow/spec.md`
- **Why**: benchmark forensics (`XL-melon-carga-masiva`) showed 0 reads of promoted specs before code scans, by both the orchestrator and delegated explorers.

## Checklist

- [x] `SKILL.md` Section 3.1: explore/plan preflight over promoted specs (`odd` and `openspec`), explorer delegation contract, specs vs. history, trust-but-verify drift reconciliation, delta-against-spec plan, verify coherence; kept under 20 KB.
- [x] New `references/promoted-specs.md`: discovery, delegation prompt skeleton, drift procedure, verify coherence, promoted-spec authoring hygiene.
- [x] `README.md` spec loop (read → plan → verify → promote); `docs/recipes-catalog.md` and `CHANGELOG.md` notes.
- [x] `recipe.toml`: one terse brief rule (12th workflow rule); `schema_golden.json` regenerated.
- [x] `internal/planbuild/promotedspecs.go`: `PromotedSpecs(root, mode)` sorted discovery skipping `tasks/`, `evidence/`, `changes/`, `archive/`.
- [x] `ai-specs changes status`: non-blocking `promoted_specs` (JSON, omitted when empty) and a `specs:` text line.
- [x] Tests: planbuild unit, CLI status (odd/openspec, empty vs populated, exit parity, sorting, exclusions), skill/README/brief/sync content assertions.
- [x] Docker `golang:1.24.13-bookworm`: tests, vet, gofmt, `validate.sh`, CLI rebuild and `bin/SHA256SUMS`.

## Notes

- No `oddscaffold` change: the scaffold creates empty directories only and emits no agent instructions; managed rules come from `[provides.brief] workflow_rules`.
- This repository's own dogfooded `AGENTS.md`/`CLAUDE.md` are not re-synced here (workspace syncs ship with releases).
