# archive-manifest

`odd/changes/archive/` deja de conservar los deltas promovidos y pasa a ser un manifiesto.

## Specs

- **S1.** An archived ODD change SHALL be represented by `odd/changes/archive/YYYY-MM-DD-<slug>/archived.md`
  recording the slug, the ISO date, every promoted domain, the requirement names the delta touched in
  each domain (split into modified/added and removed), and the promotion evidence. The change's
  `specs/` tree SHALL be removed from the archive once the manifest records it; git history keeps the
  delta bytes.
- **S2.** `ai-specs changes archive` SHALL write that manifest in `odd` mode, SHALL refuse when a delta
  domain is not promoted (unchanged rule), and SHALL NOT invent promotion evidence: it records the commit
  that last modified each canonical spec when that path is clean, and `uncommitted` otherwise. OpenSpec
  mode keeps today's behaviour, because its tier derivation reads the archived plan and delta.
- **S3.** An archive holding only a manifest SHALL satisfy the archive-content rule, and `planbuild.HasDelta`
  SHALL report true for it, so the pre-tool-use gate keeps accepting canonical-spec writes on an archived
  change.
- **S4.** R-a SHALL accept an added manifest as post-archive evidence, but only when the manifest names the
  domain of every canonical spec the diff changes; a manifest that does not cover the changed domain SHALL
  still block as a promotion bypass.
- **S5.** The existing archives SHALL be converted to manifests mechanically, with each record derived from
  its own archived delta and its canonical promotion commit; an archive that cannot be reconstructed with
  certainty SHALL be left untouched and reported.
- **S6.** The canonical text that forbids rewriting a historical archive SHALL be amended: migration is the
  one recorded exception, and it rewrites only the archive's own bookkeeping, never a canonical spec.

## Tasks

| ID | Spec | Task | Route | Commit |
|----|------|------|-------|--------|
| T1 | S1, S2 | Manifest format, writer, parse | worker | pending |
| T2 | S3, S4 | Readers: content rule, HasDelta, R-a | worker | pending |
| T3 | S5 | Migrate the 18 existing archives | parent | pending |
| T4 | S6 | Spec deltas for the archive contract | parent | pending |

## Verification

| Spec | Check |
|------|-------|
| S1 | `go test ./internal/cli/ -run TestChangesArchive` |
| S2 | `go test ./internal/cli/ -run 'TestChangesArchiveRefuses\|TestChangesArchiveWritesTheManifest'` |
| S3 | `go test ./internal/gates/ ./internal/planbuild/ -run 'TestHasDelta\|TestArchive'` |
| S4 | `go test ./internal/gates/ -run TestRefuteRa` |
| S5 | `ai-specs gates premerge` on a migrated archive reports parity OK |
| S6 | `ai-specs specs promote archive-manifest --root .` |

## Log

- **L1** — Lee y ejecuta .git/encargos/09-archive-manifiesto.md (archive como manifiesto, decidido por Robert); cierra con LISTO archive-manifiesto.
- **L2** — Baseline: 18 archives, 656K, 17 carrying deltas (263 requirement headings) and one marker-only.
- **L3** — Landed inline after the writer subagent died on a rate limit before its first edit: `planbuild.ArchiveManifest` (format, Write, Read, Covers), the odd-mode writer in `changes archive`, the archive content rule, `HasDelta` and R-a's domain-coverage check, plus the env-gated migration `TestMigrateArchives`.
- **L4** (evidence) — Migration: 17 archives converted, 1 left untouched (marker-only `2026-11-24-plan-build-openspec-odd-align`, no delta to record); `du -sh odd/changes/archive` 656K → 136K. `go test ./internal/...` green.
