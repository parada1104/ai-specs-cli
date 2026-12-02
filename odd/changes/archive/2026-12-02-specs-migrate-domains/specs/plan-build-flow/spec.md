# Delta for plan-build-flow

## ADDED Requirements

### Requirement: Full phase compatibility

Full planning SHALL run the logical phases `explore`, `proposal`, `spec/design`,
and `tasks` in dependency order. A host-advertised executor MAY implement the
current phase, but the recipe SHALL remain provider-neutral. If execution is
unavailable, the current phase SHALL run inline. Malformed, partial, or blocked
executor results SHALL stop and preserve existing state rather than rerunning,
skipping, or accepting an incomplete artifact.
