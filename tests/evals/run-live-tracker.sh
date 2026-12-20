#!/usr/bin/env bash
# Opt-in live eval runner for tracker-flow (trello, linear, jinna, jira).
# Does NOT run plan-build-flow, worktree-flow, or other capability clients.
#
# Usage:
#   EVALS_LIVE=1 ./tests/evals/run-live-tracker.sh
#   EVALS_RUNTIMES=pi EVALS_MODEL=openrouter/~deepseek/deepseek-v4-flash-latest \
#     EVALS_SCENARIOS=trello/ac_missing_card_gate_no_bash_skip ./tests/evals/run-live-tracker.sh
#
# Models:
#   claude              → opus (Claude Code subscription)
#   cursor-agent        → composer-2.5 (Cursor Agent subscription; binary cursor-agent|agent)
#   opencode / pi / omp → explicit non-Anthropic provider/model (default cursorapi/composer-2.5)
# Override: EVALS_MODEL / EVALS_MODEL_CURSOR_AGENT / EVALS_MODEL_OPENCODE / EVALS_MODEL_PI …
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

export EVALS_LIVE=1
export EVALS_PREFER="${EVALS_PREFER:-claude,cursor-agent,opencode,pi,omp}"
export EVALS_MODEL="${EVALS_MODEL:-}"
export EVALS_TRIALS="${EVALS_TRIALS:-1}"
export EVALS_TIMEOUT_SEC="${EVALS_TIMEOUT_SEC:-600}"
export EVALS_MAX_TURNS="${EVALS_MAX_TURNS:-16}"

echo "client=tracker-flow"
echo "EVALS_PREFER=$EVALS_PREFER"
echo "EVALS_RUNTIMES=${EVALS_RUNTIMES:-"(from prefer)"}"
echo "EVALS_SCENARIOS=${EVALS_SCENARIOS:-"(all tracker-flow live)"}"
echo "EVALS_MODEL=${EVALS_MODEL:-"(defaults: claude=opus; cursor-agent=composer-2.5; others=cursorapi/composer-2.5)"}"

python3 -m unittest tests.evals.eval_tracker_flow_live -v
