# Artifact scope: moving ODD artifacts from the superproject into the subrepos

Audience: a `monorepo-submodules` project whose ODD artifacts (`odd/tasks/<change>.md`,
`odd/changes/<change>/`, `odd/specs/**`) still live in the superproject root and that
wants each subrepo to carry its own. Reference for the key:
[`ai-specs-toml.md`](ai-specs-toml.md#project).

## What changes

With `[project].artifact_scope = "subrepo"`:

- the artifact root is the repository the session runs in, so a change touching one
  subrepo needs no superproject PR to carry its plan and delta;
- the manifest, recipes, deps, MCP and the `sync` fan-out stay in the superproject, and a
  session inside a submodule discovers that manifest by itself (pass `--root <the
  submodule>` to the CLI, never the superproject);
- the superproject owes no ODD artifact for its own transversal docs and config work;
- the default `"root"` is the previous behavior, so nothing moves until you declare the key.

## Why there is no mover command

Each move belongs to the branch, worktree and pull request of the repository that
receives the artifacts. One command spanning several repositories would write into
checkouts it does not own and could not be tested against real topologies without being
destructive. So the CLI reports (`ai-specs doctor`, check `artifact-scope-migration`,
naming the exact files) and the operator moves.

## Runbook

Do the steps in order. Steps 3 and 4 are repeated per change.

1. **Declare the key** in `ai-specs/ai-specs.toml` of the superproject, on its own
   branch and PR (this is transversal configuration, so the superproject needs no plan
   or change for it):

   ```toml
   [project]
   repo_topology = "monorepo-submodules"
   subrepos = ["apps", "api"]
   artifact_scope = "subrepo"
   ```

2. **Scaffold the subrepos**: run `ai-specs sync` from the superproject. Each declared
   subrepo target that has no `odd/` gets an empty `odd/specs`, `odd/tasks` and
   `odd/changes`; an existing `odd/` tree is left byte-identical and no superproject spec
   is copied. Commit the first artifact you put there in that repository.

3. **Move each change into the repository it touches.** In that repository's own
   worktree, on a branch of THAT repository, move the files with `git mv` or copy them
   and delete the originals in the superproject PR:

   - `odd/tasks/<change>.md` → `<subrepo>/odd/tasks/<change>.md`
   - `odd/changes/<change>/` → `<subrepo>/odd/changes/<change>/`

   Canonical specs that describe one repository's behavior move to
   `<subrepo>/odd/specs/<domain>/spec.md`. Move them byte for byte and commit the
   submodule first: the superproject's `gates premerge` (R-a) pairs each deleted spec
   with an addition of the same bytes in the diff of a checked-out submodule whose
   pointer the PR moves, so a pure move needs no delta. A changed byte, a submodule that
   is not checked out, or a deletion with no counterpart still blocks. Archived changes
   (`odd/changes/archive/`) are history: leave them where they are or move them with the
   change they belong to, as you prefer.

4. **Coordinate a cross-repo change by name.** A change that touches two repositories
   becomes two changes with the same name, one `odd/tasks/<change>.md` in each. The CLI
   creates no cross-repo artifact; wiring the two is yours.

5. **Keep the transversal pieces in the superproject**: the manifest
   `ai-specs/ai-specs.toml`, recipes, deps, MCP, and docs that belong to no single repo
   (README, runbooks). Any plan the superproject still holds is graded as before.

6. **Verify.**

   - `ai-specs doctor --root <superproject>`: `artifact-scope` is INFO (`subrepo`);
     `artifact-scope-scaffold` (a declared subrepo without `odd/`) and
     `artifact-scope-migration` (change artifacts still held by the superproject) are
     WARNs and must be gone; `artifact-scope-topology` (the topology does not resolve to
     `monorepo-submodules`) must not appear. An `ERROR` on `artifact-scope` means the
     value is not `"root"` or `"subrepo"`; it resolves to `"root"` until fixed.
   - `ai-specs changes status --root <subrepo>` for each moved change: the phase and
     the plan are resolved in the subrepo, and a same-named change in a sibling subrepo
     shows up as a note (never a blocker, never a change of exit code).

## Rollback

Remove the key or set it to `"root"`. Nothing else is rewritten by the CLI; move the
files back the same way if you want the artifacts in the superproject again.
