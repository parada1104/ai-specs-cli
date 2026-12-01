# artifact-scope-t4 (ODD)

Unit T4 of `odd/tasks/artifact-scope-subrepo.md`: `changes status` reports, without
blocking, the same change name held by another subrepo of the superproject; `changes next`
inherits the note through the shared relay.

## Specs

- **S8** — verbatim in the master plan (`## Specs`); quote it from there.

## Tasks

- T4.1 — `internal/cli/changesstatus_status.go`: `statusSiblings` lists the declared
  `[project].subrepos` (via `planbuild.DeclaredSubrepos(ResolveScope(root).ManifestRoot)`),
  minus the repository the command runs in, that carry `odd/tasks/<change>.md` or
  `odd/changes/<change>/`; `statusSiblingNote` words the note. Specs: S8. route: inline.
  commit: pending.
- T4.2 — `internal/cli/changesstatus.go`: `statusReport.Siblings` (`siblings`, omitempty) and
  the note appended to `postureNotes`, so it prints as `changes status: note: ...` on stderr.
  Specs: S8. route: inline. commit: pending.
- T4.3 — `internal/cli/artifact_scope_status_flow_test.go`: the two delta scenarios (same
  name in two subrepos reported with the exit and stdout unchanged; no note when only one
  subrepo carries it). Specs: S8. route: inline. commit: pending.

## Log

- **L1** — Master plan T4 entry: `changes status` reports the same change name in sibling
  subrepos (text note + JSON), never blocking; `changes next` inherits it. Specs: S8.
  RED: `TestArtifactScopeStatusFlow/the_same_change_name_in_two_subrepos_is_reported`
  failed with `stderr = "", want a note naming thing in apps/web`. GREEN: both
  `TestArtifactScopeStatusFlow` subtests and `TestArtifactScopeGateFlow` pass.
- **L2** — JSON: one new field `siblings: [{"repo","holds"}]`, omitted when empty, so every
  existing report is byte-identical. No gate, ledger or tracker input changes.
