# Pull Request: <!-- short title -->

## Summary

<!-- Describe what this pull request changes and why. -->

## Changes

- <!-- Bullet per focused change -->

## Verification / Evidence

<!-- Paste only commands actually run and their real outcomes (never invent results). -->

- `<!-- command -->`: <!-- pass / fail / skipped with reason -->

## Reviewers / Branch Handling

- Reviewers: <!-- @reviewer-handles or workspace reviewers -->
- Branch handling: keep `closeSourceBranch: false` when creating and merging this Bitbucket pull request so protected heads are never closed by Bitbucket.
- Follow-up: after merge, run `ai-specs worktree-cleanup` from the main worktree to remove the feature worktree, verify remote deletion, delete the local branch, and fast-forward the base branch.

## Linked Issue / Card

- <!-- Issue / Jira key / tracker card URL or ID -->

## Checklist

<!-- Check off only items verified on the current pull request HEAD. -->

- [ ] Required checks, mergeability checks, and tests are green
- [ ] Diff is scoped strictly to this change (no unrelated edits)
- [ ] Docs and tests are updated where behavior changed
