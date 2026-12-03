# The archive: local, before the pull request

`odd/changes/archive/` records what a change promoted. This document states the
two contracts that keep it from becoming a second gate, and the flow they force.

## 1. The archive happens before the pull request

One local step prepares a branch:

```bash
ai-specs changes finish --root .
```

It promotes the change's deltas, verifies their parity while the delta still
exists, archives the change, and grades the branch with `ai-specs gates premerge`.
When it prints `nothing left to do at merge time`, the branch is ready for its
pull request.

Whoever merges — an agent, a person, GitHub, Bitbucket — owes no later step and
needs no agent. A merge is a merge.

This is why the promotion-bypass check lives where it lives: a rule that grades
the pull-request diff could only guess, because by then the delta has been
archived. `changes finish` checks while the delta is still on disk, in one atomic
sequence, and an archived change is closed.

**Residual, stated honestly.** After archiving, `gates premerge` does not
re-derive the promotion from the diff: it sees a canonical spec change and an
archived change, and accepts it. A branch that pairs an archived change and then
hand-edits a canonical spec would pass the gate. What still catches that:

- the pre-tool-use hook refuses a canonical-spec write unless the paired change
  carries an active delta (`ai-specs specs promote` is the way in);
- the canonical spec diff is in the pull request, where a reviewer sees it.

Neither is a proof, and no local check can be one without CI. That is the
accepted cost of not depending on CI.

## 2. Nothing reads the manifest

`archived.md` carries the slug, the date, the domains the change promoted and the
requirement names it touched; the promotion commit is optional and never invented
(`uncommitted` when the canonical tree is dirty or git cannot answer).

It is for humans, and for `ai-specs changes status`. **No rule reads it.** Not a
gate, not a doctor check, not a hook. The only archive fact a rule may use is
whether an archive entry exists at all, which is what tells a closed change from
an open one.

Because the manifest is the record, an archive folder holds nothing else:
`changes archive` in odd mode retires every other file it finds in the change
folder, one notice each, and git keeps the bytes. OpenSpec-mode archives still
carry the change folder, because tier derivation reads the archived plan.

The migration of old archives into this form (`AI_SPECS_MIGRATE_ARCHIVES=1 go
test ./internal/specs -run TestMigrateArchives`) is therefore purely cosmetic and
never blocks anything.

## 3. Rules are local; CI is optional

Every rule in this repository runs from the CLI: `ai-specs gates premerge`,
`ai-specs doctor`, the pre-tool-use hook, and `ai-specs changes prepush`. Nothing
exists only in CI.

`.github/workflows/pr-gate.yml` is a convenience trigger for the same local verb.
It is optional, and it is deliberately the *third* assurance layer rather than
the only one: not every hosting provider offers CI, and this project is used on
Bitbucket too.

## 4. The evaluator bootstrap problem

`pr-gate` builds its evaluator from the **base branch** (`actions/checkout` with
`ref: github.event.pull_request.base.sha`) so a candidate cannot grade itself with
its own rules. The consequence: a pull request that changes the gate's own
contract fails its first run, because the base does not understand the new
contract yet.

That is not a bug to be worked around. The practice that keeps it honest is to
split such a change:

1. a **support** change that lands the code and tests only, touching no canonical
   spec, so the existing evaluator grades it normally;
2. the **rollout** change with the spec deltas, the migration and its own archive,
   which goes green once the support change is merged.

A reviewer reading `git log` sees the two steps and why they are two. Do not
disable the check, do not grade a candidate with its own binary, and do not add a
bypass flag to make the first run pass.

## 5. The hooks

`worktree-flow` materializes two advisory hooks, both `not_exists` so an existing
user hook is preserved:

- `.git/hooks/post-merge` and `.git/hooks/post-checkout` run the verified
  worktree cleanup;
- `.git/hooks/pre-push` runs `ai-specs changes prepush`, which reports a change
  that is promoted but still active.

The pre-push hook never blocks: it prints what the branch owes and exits 0, and
`git push --no-verify` skips it. `ai-specs doctor` reports the same finding as a
WARN (`pending-archive`), so an author who has no hook installed still learns
about it. A project that does not use ODD installs no hook and loses nothing.
