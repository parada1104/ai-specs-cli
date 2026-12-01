# artifact-scope-t1 (ODD)

Unit T1 of `odd/tasks/artifact-scope-subrepo.md`: the resolution core that names the
artifact root and the manifest root separately, plus the manifest readers that must keep
finding the central manifest from a submodule session. No behavior changes for the default
`root` scope.

## Specs

- **S5** — verbatim in the master plan (`## Specs`); quote it from there, never paraphrase.

## Tasks

- T1.1 — `internal/planbuild/scope.go`: `Scope`, `ResolveScope`, `ManifestRoot`,
  `ManifestPathFor`, `DeclaredSubrepos`; the policy is read locally, or centrally when the
  session repository carries no manifest, and resolves to `root` when absent, unreadable or
  unknown. Specs: S5. route: inline. commit: pending.
- T1.2 — Manifest readers follow the central manifest: `planbuild.Resolve`,
  `gates.LoadPosture`, `gates.LoadProductScope`, `gates.IntegrationBranch`,
  `cli.statusTrackerRecipe`, `cli.trackercardgate`. Specs: S5. route: inline. commit: pending.
- T1.3 — Unit coverage: `internal/planbuild/scope_test.go` (default, no manifest, subrepo
  session, superproject session, root policy ignoring the superproject, invalid value,
  standalone) and `internal/gates/scope_manifest_test.go` (mode, posture and integration
  branch survive a subrepo session). Specs: S5. route: inline. commit: pending.

## Log

- **L1** — Master plan T1 entry (scope, spec S5, risks: the manifest/artifact-root
  conflation silently drops mode, posture, product scope and tracker configuration unless
  every manifest reader follows the central manifest).
- **L2** — Design: discovery is file-based and bounded (`centralManifestRoot` walks up to
  8 ancestors). The split happens only when the policy is `subrepo` **and** the session
  repository is a declared subrepo or a Git submodule, so `root` stays byte-identical.
- **L3** — `require` in this repo's posture accepts the checkpoint name `merge`; the unit
  test reflects the accepted vocabulary instead of inventing one.
