# Delta for recipe-evals

## MODIFIED Requirements

### Requirement: Opt-in live execution

Live evals SHALL require explicit `EVALS_LIVE=1` plus a supported runtime on
PATH (`claude`, `cursor-agent`, `opencode`, `pi`, `omp`; `cursor-agent` is found as
`cursor-agent` or `agent`). Runtime SHALL be selected via
`EVALS_RUNTIME` or auto-detect. Without the live gate, live modules MUST skip
rather than fail the dry smoke tier.

Default models (overridable with `EVALS_MODEL_<RUNTIME>`, hyphens as underscores, or the global `EVALS_MODEL`):

- `claude` → `opus`
- `cursor-agent` → `composer-2.5`
- `opencode` / `pi` / `omp` → `cursorapi/composer-2.5`

An override for `opencode`, `pi` or `omp` MUST start with `cursorapi/`, and an override for
`cursor-agent` MUST NOT; otherwise the harness fails with an explicit error.

#### Scenario: Dry smoke passes offline

- GIVEN `EVALS_LIVE` is unset
- WHEN `tests/evals/run.sh` runs
- THEN harness smoke tests pass without network or billed LLM calls

### Requirement: Runtime hooks wired for live scenarios

The live-eval harness SHALL wire a recipe's `[[provides.hooks]]` runtime hooks
into the fixture's native runtime channel before invoking the agent, so
scenarios exercise runtime hooks end-to-end (not only the advisory skill/brief
layer). Wiring SHALL re-run `ai-specs sync` with only the runtime's agent enabled
in `[agents].enabled`, so the native renderer wires that agent's channel and no
other, mapping the eval runtime id to the platform agent id (`cursor-agent →
cursor`; others identity).

#### Scenario: Hook wired for a hook-capable runtime

- GIVEN a recipe declaring a `pre-tool-use` blocking hook
- AND the fixture is materialized for the `claude` runtime
- WHEN the harness wires runtime hooks
- THEN the fixture `.claude/settings.json` MUST contain a `PreToolUse` entry
  for that hook

#### Scenario: No file-write hook for cursor

- GIVEN the same recipe
- AND the fixture is prepared for the `cursor-agent` runtime
- WHEN the harness wires runtime hooks
- THEN no file-write (`Edit|Write|MultiEdit|NotebookEdit`) hook is wired for
  cursor (the runtime exposes no pre-file-write event)
