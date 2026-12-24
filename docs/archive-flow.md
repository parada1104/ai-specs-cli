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

A change is archived once. For a fix after that (say, from review), rename its
folder to `odd/changes/<change>-r1-fixes` (then `-r2-fixes`) and run
`ai-specs changes finish <change>-r1-fixes --root .`.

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

## 3. Rules are local; there is no CI gate

Every rule in this repository runs from the CLI: `ai-specs gates premerge`,
`ai-specs doctor`, the pre-tool-use hook, and `ai-specs changes prepush`. Nothing
exists only in CI.

**This repository has no pull-request gate in CI.** The
`.github/workflows/pr-gate.yml` workflow that used to re-run `gates premerge` was
retired on 2026-12-03. Its `pull_request_target` event began returning
`startup_failure` with zero jobs, so the check was never created and no pull
request could satisfy it. The two ways out were to move the workflow onto
`pull_request` — which hands the workflow file itself to the candidate and
weakens the trust boundary the gate existed for — or to drop the CI layer, whose
only job was re-running a local verb. The second was chosen: the extra CI was
producing more problems than assurance.

What is left is the harness plus the agent:

- `ai-specs changes finish --root .` promotes, verifies, archives and grades the
  branch before the pull request exists;
- `ai-specs changes prepush` and the `pre-push` hook (§5) report a change that is
  promoted but still active;
- `ai-specs gates premerge` and `ai-specs doctor` are the rules themselves, and
  they run locally for anyone, on any hosting provider.

So there is nothing to wait for in CI. The local grade recorded in the change's
plan is the evidence a reviewer reads, and `git log` plus the pull-request diff
is what they read it against.

`.github/workflows/release-binaries.yml` stays. Building and verifying the
published binaries is a different job from grading a pull request, and it is the
only place `bin/SHA256SUMS` is exercised.

## 4. Do not grade a candidate with its own binary

Whoever grades a change — the agent locally, a person, a reviewer — builds the
evaluator from the branch the change merges **into**, never from the candidate.
Otherwise a branch that rewrites the rules also approves itself.

The consequence: a change that alters the gate's own contract passes under the
new rules only once those rules are on the integration branch. The practice that
keeps that honest is unchanged, and does not need CI:

1. a **support** change that lands the code and tests only, touching no canonical
   spec, graded by the existing evaluator;
2. the **rollout** change with the spec deltas, the migration and its own archive,
   graded once the support change is merged.

A reviewer reading `git log` sees the two steps and why they are two. Do not
grade a candidate with its own binary, and do not add a bypass flag to make the
first grade pass.

## 5. The hooks

`worktree-flow` materializes these advisory hooks, and an existing user hook is
preserved:

- `.git/hooks/post-merge` and `.git/hooks/post-checkout` run the verified
  worktree cleanup;
- `.git/hooks/pre-push` runs `ai-specs changes prepush`, which reports a change
  that is promoted but still active.

The pre-push hook never blocks: it prints what the branch owes and exits 0, and
`git push --no-verify` skips it. `ai-specs doctor` reports the same finding as a
WARN (`pending-archive`), so an author who has no hook installed still learns
about it. A project that does not use ODD installs no hook and loses nothing.
