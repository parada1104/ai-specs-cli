#!/usr/bin/env bash
# pre-push — managed worktree-flow tracker reminder (advisory, fail-open).
#
# It runs `ai-specs changes prepush`, which reports the branch's tracker item
# before the work leaves this machine. A project without a tracker hears nothing.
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
