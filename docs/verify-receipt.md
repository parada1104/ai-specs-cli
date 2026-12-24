# Verify receipt

`ai-specs verify` runs the project's declared test commands at HEAD and records
each exit code as a receipt, so that "the tests passed" names the commit it is true
for. No other command requires one: run it before a pull request and quote its result.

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

## When a receipt counts

A receipt passes only when all three hold:

1. the file exists for the current HEAD;
2. its `(scope, cmd)` list equals the current declared list, in order (otherwise
   the receipt is stale: the declared commands changed);
3. every entry has `exit_code` `0`.

Each receipt is for one HEAD. Any new commit needs a new `ai-specs verify`.

## Declaring the commands

```toml
[project]
test_command = "go test ./..."           # or an array of commands
```

Per-subrepo commands go in `[project.test_commands]`, keyed by a name listed in
`[project].subrepos`. `ai-specs sync` moves the `test_command` of the retired
`tdd-flow` recipe to `[project].test_command`.
