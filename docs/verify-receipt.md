# Verify receipt

`ai-specs verify` runs the project's declared test commands at HEAD and records
each exit code as a receipt. The pre-merge gates read that receipt instead of
grading self-reported evidence (`## Verification` rows or `verify-report.md`).

## Command

```sh
ai-specs verify --root <repo-root> [--json]
```

- Runs every command from `[project].test_command` (and the subrepo
  `[project.test_commands]`) with `sh -c` in its scope directory, in declaration
  order. Every command runs, even after one fails. Output streams through.
- Prints one summary line per command (`verify: <cmd> (scope <s>): exit <n>`) and
  the receipt path. `--json` prints the receipt JSON on stdout instead, and moves
  command output to stderr so stdout stays machine-readable.
- Exit `0`: every command exited `0`. Exit `1`: at least one failed (the receipt is
  still written). Exit `2`: a usage error or a refusal, with nothing written.

Refusals (exit `2`, nothing written):

- no test command declared: `no test command declared: set [project].test_command`;
- an invalid declaration (wrong type, empty string, a `[project.test_commands]` key
  that is not in `[project].subrepos`);
- no git HEAD, or not a git repository;
- tracked changes in the worktree. A receipt certifies a commit, not a dirty tree:
  commit the work first. Untracked files do not block.

## Receipt shape

Stored at `<git-common-dir>/ai-specs/verify/<head_sha>.json`, one file per HEAD:

```json
{
  "head_sha": "604a441...",
  "receipts": [
    {
      "kind": "test",
      "scope": ".",
      "cmd": "go test ./...",
      "exit_code": 0,
      "head_sha": "604a441..."
    }
  ]
}
```

There are no timestamps: the same inputs produce byte-identical files. The file is
written atomically (temp file plus rename). The git common directory is shared by
all worktrees of a repository, so a receipt is reachable from any of them.

## How the gate uses it

A receipt passes the gate only when all three hold:

1. the file exists for the current HEAD;
2. its `(scope, cmd)` list equals the current declared list, in order (otherwise
   the receipt is stale: the declared commands changed);
3. every entry has `exit_code` `0`.

Otherwise the blocker names the reason and the fix, for example
`missing receipt for <sha>: run \`ai-specs verify --root <root>\``,
`failing \`npm test\` exit 1 (in web)`, or `stale: declared commands changed`.

Who grades the receipt:

- **openspec `standard`**: the pre-archive gate and `ai-specs gates premerge`.
  `light` and `none` never grade it (advisory).
- **odd**: `ai-specs gates premerge` grades it only when `[project].test_command`
  is declared. With no declaration, odd behaves as before. An invalid declaration
  is a blocker.
- `ai-specs changes finish` grades the receipt in its pre-archive step, and not in
  the post-archive grade it runs before the archive commit: no receipt can bind a
  HEAD that does not exist yet.

The `gates premerge` merge-time refutation R5 (opt-in through `require = ["merge"]`)
uses the same receipt.

## Typical flow

1. Commit the work.
2. `ai-specs verify --root <root>`: records the receipt for that HEAD.
3. `ai-specs changes finish --root <root>` (openspec standard runs the pre-archive
   gate here, against the receipt from step 2).
4. Commit the archive. The HEAD changed, so run `ai-specs verify` again.
5. `ai-specs gates premerge --root <root>` before the pull request.

Each receipt is for one HEAD. Any new commit needs a new `ai-specs verify`.

## Migration from `## Verification` rows

- Remove nothing to start. The `## Verification` section is no longer read, and its
  rows record nothing the gate checks. A plan that still has them is accepted.
- Declare the commands once in `ai-specs/ai-specs.toml`:

  ```toml
  [project]
  test_command = "go test ./..."           # or an array of commands
  ```

  Per-subrepo commands go in `[project.test_commands]`, keyed by a name listed in
  `[project].subrepos`.
- Replace each `- **S1: PASS** — \`cmd\`, exit 0` row with a run of
  `ai-specs verify`. One receipt covers the whole declared list, not one row per `S#`.
- A standard change no longer needs `verify-report.md`. Delete it at your
  convenience; the gate ignores it.
- The former `tdd-flow` recipe `test_command` is migrated to `[project].test_command`
  by `ai-specs sync`.
