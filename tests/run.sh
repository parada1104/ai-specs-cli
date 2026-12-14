#!/usr/bin/env bash
# Every phase runs even when an earlier one fails.
#
# The suite used to run under `set -euo pipefail`, so the parity harness exiting
# non-zero aborted the script and `unittest discover` never ran: a broken phase
# silently deleted the phases after it. A phase now records its verdict, the
# next one runs regardless, and the script fails once at the end naming what
# failed. `set -e` is deliberately absent for that reason; `pipefail` stays so a
# failing stage inside a pipe is still a failure.
set -o pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# Offline vendor for kepano/obsidian-skills when vault-canonical-store is enabled in tests.
export AI_SPECS_VENDOR_FIXTURE_ROOT="${AI_SPECS_VENDOR_FIXTURE_ROOT:-$ROOT/tests/fixtures/kepano-obsidian-skills}"
# The sync binding path acquires the gate binary, so the suite must stay
# network-hermetic. Tests that need acquisition pin it explicitly.
export AI_SPECS_GATE_OFFLINE=1

phases_ran=0
phases_failed=0
failed_names=""

phase() {
    local name="$1"
    shift
    phases_ran=$((phases_ran + 1))
    printf 'run.sh: > %s\n' "$name"
    if "$@"; then
        printf 'run.sh: ok %s\n' "$name"
    else
        printf 'run.sh: FAILED %s\n' "$name" >&2
        phases_failed=$((phases_failed + 1))
        failed_names="$failed_names $name"
    fi
}

phase vault-fs-mcp bash "$ROOT/tests/test_vault_fs_mcp.sh"

if command -v go >/dev/null 2>&1; then
    phase go-gate-module go -C catalog/recipes/worktree-flow/gate test ./...
    phase go-root-module go test -timeout 25m ./cmd/... ./internal/... ./ai-specs/skills/qodana-pr-review/sarifnew
else
    # A missing toolchain is a failed phase, not a silent skip: the suite must
    # never report green while the Go tests were not measured.
    phases_ran=$((phases_ran + 2))
    phases_failed=$((phases_failed + 2))
    failed_names="$failed_names go-gate-module go-root-module"
    echo "run.sh: FAILED go-gate-module, go-root-module — 'go' not found on PATH" >&2
fi

# The CLI suite is Go and shell only. The eval harness keeps its own Python
# tests because it drives live models, so it is not a hermetic phase:
#   python3 -m unittest tests.test_eval_runner_primitives \
#       tests.test_eval_hook_wiring tests.test_eval_assisted_configure_live

echo
if [ "$phases_failed" -eq 0 ]; then
    echo "run.sh: all $phases_ran phases passed"
    exit 0
fi
echo "run.sh: $phases_failed of $phases_ran phases FAILED:$failed_names" >&2
exit 1
