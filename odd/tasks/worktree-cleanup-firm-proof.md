# ODD Tasks: worktree-cleanup-firm-proof — never delete what is not provably ours and integrated

- **Branch:** `rparada1104/fix-worktree-flow-borrado` (base `development` `a2a652ad`; integrates into `epic/fallos-altos-prueba-en-vivo`)
- **Mode:** `odd`

## Specs
- S1 (WT-1, WT-2, WT-3): "nada se borra en el remoto sin una prueba firme de que la rama es propia y está integrada"
- S2 (WT-4): a worktree without commits of its own does not count as integrated.
- S3 (WT-5): "auto_remove_merged = false apaga todo el borrado"
- S4: "Tests que fallen antes y pasen después."

## Tasks
- [x] T1 reproduce WT-1..WT-5 in a container with a local bare remote (8 checks fail on `a2a652ad`)
- [x] T2 (S2) `OwnCommits` in the worktree port, read from the branch reflog
- [x] T3 (S1) deletion limited to worktrees under `worktrees_dir`, with a pending-cleanup record for retries
- [x] T4 (S1) remote deletion proof: exact live tip, published from this clone, integrated in the live remote base, lease
- [x] T5 (S3) `auto_remove_merged` in the snapshot, the verb and the legacy `worktree-gate --cleanup` route
- [x] T6 docs, CHANGELOG, `bin/SHA256SUMS`, close

## Log
- L1: Ownership is proven by the reflog of the remote-tracking ref: every movement is `update by push` and the first one creates the ref. Reading the commit author was discarded: a squash or a pair commit makes it meaningless, and it says nothing about who else uses the branch.
- L2: A new worktree and a fast-forward-merged branch are the same graph, so ancestry cannot tell them apart; the branch reflog can. An expired reflog (90 days by default) preserves the worktree.
- L3: Cleanup does not fetch to complete a proof. After `git pull` the live base tip is already local; in the other cases the branch waits for the next pass.
- L4: A snapshot without `auto_remove_merged` removes nothing until the next sync, because 1.0.0 did not record the user's `false`. A `false` in the manifest stops the pass at once.
- L5: Independent verification through the installed CLI and its real hooks found more ways to lose work, all present in 1.0.0: a nested ignored worktree (also a submodule's), a merged branch name reused for a new worktree, a merge that only another remote has or a remote with several URLs, the pending record carried by `git branch -m/-c`, and a tag named like the base. All closed with a test that failed first.
- L6: Accepted limits, all of them keep things: a worktree whose last commit came from a pull or predates it, a fork whose own base is behind, clones with `--single-branch`, and branches a 1.0.0 cleanup left behind are not cleaned automatically. This clone cannot know about a remote branch of the same name that it never fetched, and `git rebase --force-rebase` in a new worktree counts as its own work. A standalone clone inside an ignored directory of a merged worktree still goes with it, as before.
