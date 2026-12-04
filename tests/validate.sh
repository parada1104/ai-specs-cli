#!/usr/bin/env bash
# validate.sh runs every check, then the whole suite, and fails at the end.
#
# Same reason as run.sh: with `set -e` a failing check deleted every check after
# it. It also fixes a latent bug — `gofmt -l` exits 0 even when it lists
# unformatted files, so formatting drift was reported but never failed.
set -o pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

checks_ran=0
checks_failed=0
failed_names=""

check() {
    local name="$1"
    shift
    checks_ran=$((checks_ran + 1))
    printf 'validate.sh: > %s\n' "$name"
    if "$@"; then
        printf 'validate.sh: ok %s\n' "$name"
    else
        printf 'validate.sh: FAILED %s\n' "$name" >&2
        checks_failed=$((checks_failed + 1))
        failed_names="$failed_names $name"
    fi
}

# lib/ was deleted in GO-20 U2e T5 (PR4b); the shell surface that remains is the
# launcher, the vault fs test script and this file. There is no Python here: the
# CLI test suite is Go, and the eval harness's Python tests run on their own.
check shell-syntax bash -n bin/ai-specs tests/*.sh

gofmt_clean() {
    local out
    out="$(gofmt -l catalog/recipes/worktree-flow/gate cmd internal ./*.go)"
    if [ -n "$out" ]; then
        echo "unformatted Go files:" >&2
        echo "$out" >&2
        return 1
    fi
}

if command -v go >/dev/null 2>&1; then
    check gofmt gofmt_clean
else
    checks_ran=$((checks_ran + 1))
    checks_failed=$((checks_failed + 1))
    failed_names="$failed_names gofmt"
    echo "validate.sh: FAILED gofmt — 'go' not found on PATH" >&2
fi

# The suite is one phase: run.sh already aggregates its own phases and reports
# them, so a failing suite is a failing validate, but its detail stays in run.sh.
check suite ./tests/run.sh

echo
if [ "$checks_failed" -eq 0 ]; then
    echo "validate.sh: all $checks_ran checks passed"
    exit 0
fi
echo "validate.sh: $checks_failed of $checks_ran checks FAILED:$failed_names" >&2
exit 1
