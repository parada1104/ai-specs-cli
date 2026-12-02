## MODIFIED Requirements

### Requirement: Validate declared environment values

A recipe MAY declare an accepted value set for an environment reference it materializes, keyed by the
same declaration key as `env` and expressed as `env_allowed` inside the `[[provides.mcp]]` preset.
Declared values are compared case-insensitively because providers accept their enumerated values in any
case.

The interactive configuration flow MUST NOT accept a value outside a declared set: a constrained
variable is prompted as a closed choice. `doctor` MUST report an out-of-set configured value as an early
warning instead of leaving the failure to the provider at runtime. Neither path MAY echo the configured
value, which may be a credential.

A malformed declaration MUST NOT raise an error. It is read entry by entry: what is valid keeps
constraining the variable, and only a variable with nothing valid left stays unconstrained.

- an `env_allowed` value that is not a table, a key that matches no declared environment reference, or a
  value that is not a list leaves that variable unconstrained;
- inside a list, entries that are not non-empty strings are dropped, and the variable stays constrained
  to the entries that remain;
- a list with no valid entry left leaves the variable unconstrained.

#### Scenario: Constrained variable cannot take an out-of-set value

- **Given** an enabled recipe that declares `env_allowed` for one environment reference
- **When** the interactive configuration flow prompts for that variable
- **Then** the flow MUST offer only the declared values
- **And** the persisted value MUST be one of them.

#### Scenario: Out-of-set configured value is reported early

- **Given** `ai-specs.env` holds a value outside the declared set for a constrained variable
- **When** `ai-specs doctor` runs
- **Then** the report MUST include a warning naming the variable and its allowed values
- **And** the warning MUST NOT contain the configured value.

#### Scenario: Unreadable declaration leaves the variable unconstrained

- **Given** a recipe whose `env_allowed` value for a variable is not a list, or is a list with no non-empty string
- **When** the harness collects declared values
- **Then** the variable MUST remain unconstrained
- **And** no error MUST be raised in the configuration or doctor path.

#### Scenario: Bad entries are dropped and the allow-list stays constrained

- **Given** a recipe whose `env_allowed` list for a variable holds `"a"`, an empty string, and a non-string entry
- **When** the harness collects declared values
- **Then** the variable MUST be constrained to `a` alone
- **And** a configured value other than `a` MUST be reported by `doctor`
- **And** no error MUST be raised in the configuration or doctor path.
