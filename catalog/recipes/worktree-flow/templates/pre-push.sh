#!/usr/bin/env bash
# pre-push — managed worktree-flow archive reminder (advisory, fail-open).
#
# The archive happens locally, before the pull request: whoever merges — a person
# or an agent, on GitHub or Bitbucket — needs no later step. This hook is the
# local reminder that a change promoted but not yet archived is still open, and it
# runs the same predicate doctor and `ai-specs changes prepush` use.
#
# It never blocks a push: a hook is a courtesy, not a rule. Every rule this
# repository enforces lives in the CLI and runs without a hook and without CI.
# An existing user hook at this path is preserved by the recipe's not_exists
# materialization policy, and `git push --no-verify` skips this one.
set -uo pipefail

if [ "${WORKTREE_FLOW_PRE_PUSH_RUNNING:-}" = "1" ]; then
    exit 0
fi

root="$(git rev-parse --show-toplevel 2>/dev/null || true)"
if [ -z "$root" ]; then
    exit 0
fi

cli="$(command -v ai-specs 2>/dev/null || true)"
if [ -z "$cli" ]; then
    exit 0
fi

WORKTREE_FLOW_PRE_PUSH_RUNNING=1 "$cli" changes prepush --root "$root" >&2

exit 0
