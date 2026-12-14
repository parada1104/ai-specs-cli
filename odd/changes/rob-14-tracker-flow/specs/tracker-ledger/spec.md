## MODIFIED Requirements

### Requirement: Tracker domain port with declarative provider adapters

The ledger core MUST be an autonomous grader with no provider vocabulary: its item fields, lifecycle state
machine, conflict predicate, and checkpoint verdicts MUST be provider-neutral. Tracker is a **domain port**
of that core, not a provider. A provider recipe (the `tracker-flow` providers `trello`, `linear` and `jinna` today; others later) extends the port by
declaring a **declarative adapter mapping** — native state values bound to neutral properties, e.g.
`[config.reconcile]` with `scope_field`, `max_age_seconds`, and per-event `expectations` — that the Go
core reads from the project manifest. Recipe configuration is an adapter input only: it MUST NOT enable,
disable, or change ledger behavior or grading, and `ledger_mode` / `gate_mode` stay Tracker-domain policy
separate from the mapping surface. An absent or unbound adapter MUST stay dormant or report an explicit
`unconfigured` comparison, never a default, and no provider may be guessed. Adding a provider MUST add
only mapping data: it MUST NOT add provider-specific Go, a second grader, or a core change.

#### Scenario: One core comparator, declarative adapters

- GIVEN the Tracker-domain core and any bound provider recipe
- WHEN a checkpoint grades or reconciles an item
- THEN the comparison runs in the one Go predicate against neutral expectations
- AND the provider contributes only its declarative mapping

#### Scenario: Mapping never conditions ledger behavior

- GIVEN a provider recipe that declares an adapter mapping
- WHEN its `[config.reconcile]` table is inspected
- THEN it declares only native-value-to-neutral-property mapping keys
- AND `ledger_mode` / `gate_mode` are absent from it

#### Scenario: Absent adapter is dormant, never guessed

- GIVEN no bound adapter, or an item whose native state is outside the declared mapping
- WHEN a comparison is requested
- THEN the outcome is dormant or an explicit `unconfigured`
- AND no provider or default state is synthesized
