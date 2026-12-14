# verify-receipt Specification

## Requirements

### Requirement: Verify receipt command

`ai-specs verify --root <repo-root> [--json]` SHALL run every declared test command
(`[project].test_command`, and the subrepo `[project.test_commands]`) with `sh -c`
in its scope directory, in declaration order. It SHALL run every command even after
a failure, and SHALL record each exit code as the receipt of the committed HEAD. It
SHALL exit `0` when every command exits `0`, `1` when any command fails (the receipt
is still written), and `2` on a usage error or a refusal, with nothing written.

#### Scenario: Refusal writes nothing

- GIVEN a repository with no declared test command, or with tracked changes in its worktree
- WHEN `ai-specs verify --root <repo-root>` runs
- THEN it exits `2`, prints the reason on stderr, and writes no receipt

### Requirement: Verify receipt store

The receipt SHALL be stored at `<git-common-dir>/ai-specs/verify/<head_sha>.json`,
as `{"head_sha": SHA, "receipts": [{"kind","scope","cmd","exit_code","head_sha"}]}`,
with no timestamps, so the same inputs produce byte-identical files. It SHALL be
written atomically, replacing any earlier file for the same HEAD.

#### Scenario: Same inputs, same bytes

- GIVEN the same declared commands and exit codes at the same HEAD
- WHEN the receipt is recorded twice
- THEN the two files are byte-identical

### Requirement: Receipt grading

The receipt grade SHALL pass only when the file exists for the current HEAD, its
ordered `(scope, cmd)` list equals the current declared list, and every entry's
`exit_code` is `0`. Otherwise the blocker SHALL name the reason: the missing receipt
for the HEAD sha, the failing command and its exit code, or the stale declared
commands, together with the fix `ai-specs verify --root <root>`.

#### Scenario: Stale receipt after the declaration changes

- GIVEN a receipt for HEAD recorded for `go test ./...`
- AND the manifest now declares `go test ./internal/...`
- WHEN the receipt is graded
- THEN it fails as stale and names the fix `ai-specs verify --root <root>`
