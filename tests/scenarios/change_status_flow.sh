#!/usr/bin/env bash
# Scenario: `changes` tells a change from a worktree that is not a change from facts,
# not from text, and reports the postures and the tracker mode the worktree owes.
#
# Hermetic and backend-agnostic: plain bash, no network, and no writes outside the
# scratch directory it creates (mktemp honours the caller's temp dir). Any backend
# runs the same file with `bash tests/scenarios/change_status_flow.sh`; every scratch
# repository commits its own `ai-specs/ai-specs.toml` base and every assertion goes
# through the public CLI. 20 checks, one scratch repository per case (three for d):
#   a1-a7 S16 — a worktree with no plan, no delta and no product divergence owes
#         nothing (the workstream line, `phase: workstream`, `next: nothing owed`,
#         `posture: none`, `owed: nothing (workstream)`); a product write makes it a
#         change; a `--reason` declaration is recorded and read back; and the plan
#         ledger's `.ai-specs/` path never shows up in `git status` (T11.3).
#   b1    S16 — a `product_exclude` the predicate cannot read is named once (T11.3).
#   c1-c4 S5, S10 — `require = ["merge"]` exits 2 with the `R3:` blocker at
#         `checkpoint: merge (posture require)`; without it, `advise`, exit 0, and an
#         `advice:` line naming R3.
#   d1-d4 S6, S7 — `always|ask|off` per provider, bound by sync's witness: dormant and
#         `ask` without one, `always` blocks the missing item, `ask` asks, both record
#         `--link`, `off` stays dormant and refuses to record.
#   e1-e4 T8b (approved verbatim in the master plan) — a child of `epic/x` integrates
#         into it: `changes target` records the inference, `status`/`next` read it,
#         `--set main` overrides; `status` is read-only, so it shows the default first.
#
# Env: SOURCE_REF=<ref> builds from that committed ref instead of this working tree
# (the RED evidence runs SOURCE_REF=1db1cc60, base development before T11); REPO
# overrides the repository; KEEP=1 keeps the scratch directory.
#
# Exit codes: 0 every check passed, 1 any check failed (the FAIL line names the check
# and the assertion, with the log tails), 77 skipped (no git or go, one-line reason).
# Prerequisites: git and go.

# shellcheck disable=SC2329 # each case function is invoked through run_case.
set -u

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="${REPO:-$(cd "$SCRIPT_DIR/../.." && pwd)}"
SOURCE_REF="${SOURCE_REF:-}"
KEEP="${KEEP:-0}"
CARD_ID="47ab3c9e13e2d38ecd89a567"
EXPECTED_CHECKS=20

say() { printf '%s\n' "$*"; }
pass() { printf 'PASS  %s\n' "$*"; }
skip() { printf 'SKIP  %s\n' "$*" >&2; exit 77; }
# fail <check> [log...]: name the check, dump the log tails, exit 1.
fail() {
    local check="$1" log
    shift
    printf 'FAIL  %s\n' "$check"
    for log in "$@"; do
        [ -f "$log" ] || continue
        printf -- '--- %s (tail) ---\n' "$log"
        tail -n 20 "$log"
    done
    exit 1
}
# has|lacks <check> <output file> <pattern...>: the output does (not) carry each line.
has() {
    local check="$1" file="$2" pattern
    shift 2
    for pattern in "$@"; do
        grep -q -- "$pattern" "$file" 2>/dev/null ||
            fail "$check: '$pattern' is not in the output" "$file"
    done
}
lacks() {
    grep -q -- "$3" "$2" 2>/dev/null && fail "$1: '$3' is in the output" "$2"
}
# code <check> <want> <got> [log...]: the exit code matches, or the logs are dumped.
code() { [ "$2" = "$3" ] || fail "$1: exited $3, want $2" "${@:4}"; }

for tool in git go; do
    command -v "$tool" >/dev/null 2>&1 || skip "missing prerequisite: $tool"
done
# Pin the toolchain before HOME/GIT_CONFIG_GLOBAL change: a shimmed `go` (mise,
# asdf) resolves its install through the caller's real environment.
GO_BIN="$(command -v go)"

if [ -n "${TMPDIR:-}" ]; then
    T="$(mktemp -d "$TMPDIR/ai-specs-changes-flow.XXXXXX")" ||
        skip "could not create a scratch directory under $TMPDIR"
else
    T="$(mktemp -d -t ai-specs-changes-flow.XXXXXX)" ||
        skip "could not create a scratch directory with mktemp"
fi
cleanup() {
    if [ "$KEEP" = 1 ]; then printf 'kept scratch dir: %s\n' "$T"; else rm -rf "$T"; fi
}
trap cleanup EXIT

say "== build the CLI from ${SOURCE_REF:-this working tree}"
SRC="$REPO"
if [ -n "$SOURCE_REF" ]; then
    SRC="$T/src"
    mkdir -p "$SRC"
    git -C "$REPO" archive "$SOURCE_REF" | tar -x -C "$SRC" ||
        fail "build: could not export $SOURCE_REF from $REPO"
fi
BIN="$T/dist/ai-specs"
mkdir -p "$T/dist" "$T/home-base/dist"
(cd "$SRC" && "$GO_BIN" build -trimpath -buildvcs=false \
    -o "$BIN" ./cmd/ai-specs) >"$T/build.log" 2>&1 ||
    fail "build: could not build ./cmd/ai-specs with $GO_BIN" "$T/build.log"

# An isolated CLI home shaped like an install: the assets sync reads (and renders
# `.gitignore` from), prepared once and copied per case so no case sees another.
for asset in catalog templates bundled-skills bundled-commands; do
    [ -d "$SRC/$asset" ] ||
        fail "build: the source tree has no $asset directory to build the CLI home from"
    cp -R "$SRC/$asset" "$T/home-base/$asset"
done
[ -f "$SRC/VERSION" ] && cp "$SRC/VERSION" "$T/home-base/VERSION"
cp "$BIN" "$T/home-base/dist/ai-specs"

# prep_case <scratch dir>: isolated CLI home and git config. Sets $S.
prep_case() {
    S="$1"
    mkdir -p "$S" || skip "could not create the scratch directory $S"
    cp -R "$T/home-base" "$S/home" || fail "prep: could not copy the CLI home"
    export AI_SPECS_HOME="$S/home"
    export GIT_CONFIG_GLOBAL="$S/gitconfig" GIT_CONFIG_NOSYSTEM=1
    git config --global user.email "scenario@example.invalid"
    git config --global user.name "scenario"
    git config --global init.defaultBranch main
    git config --global --add safe.directory '*'
    unset TRACKER_LEDGER_MODE TRACKER_CARD_GATE_MODE TRACKER_CARD_GATE_PATHS
}

# fixture <dir> [extra toml]: a scratch repository whose BASE commit carries
# ai-specs/ai-specs.toml, so every linked worktree inherits the manifest.
fixture() {
    local dir="$1" extra="${2:-}" mode="${3:-odd}"
    git init -q "$dir" || fail "fixture: git init failed in $dir"
    mkdir -p "$dir/ai-specs" "$dir/src"
    cat >"$dir/ai-specs/ai-specs.toml" <<EOF
[project]
name = "changes-status-flow"

[recipes.worktree-flow]
enabled = true
[recipes.worktree-flow.config]
worktrees_dir = ".worktrees"
integration_branch = "main"

[recipes.plan-build-flow]
enabled = true
[recipes.plan-build-flow.config]
mode = "$mode"
$extra
EOF
    printf 'package main\n\nfunc main() {}\n' >"$dir/src/app.go"
    # A case's worktrees are not content: never stage one as an embedded repo.
    printf '.worktrees/\n' >"$dir/.gitignore"
    (cd "$dir" && git add -A && git commit -q -m "scratch base") ||
        fail "fixture: could not commit the scratch repository $dir"
}

# worktree <repo> <path> <branch> [from]: a linked worktree, off the base commit
# unless a starting point is named.
worktree() {
    # shellcheck disable=SC2086 # an absent start point must disappear, not be empty.
    git -C "$1" worktree add -q "$2" -b "$3" ${4:-} ||
        fail "worktree: git worktree add -b $3 $2${4:+ from $4} failed"
}

# product <worktree> <lines>: a committed product-path change of that many lines.
product() {
    local i
    : >"$1/src/new.go"
    for i in $(seq 1 "$2"); do printf 'var v%s = %s\n' "$i" "$i" >>"$1/src/new.go"; done
    (cd "$1" && git add -A && git commit -q -m "product write") ||
        fail "product: could not commit the product write in $1"
}

# synchronize <repo>: `ai-specs sync`, then commit what it rendered, so a later
# cleanliness assertion is about the case and not about sync's own output.
synchronize() {
    (cd "$1" && "$BIN" sync) >"$S/sync.log" 2>&1 ||
        fail "sync: ai-specs sync failed in $1" "$S/sync.log"
    (cd "$1" && git add -A && { git diff --cached --quiet || git commit -q -m sync; }) ||
        fail "sync: could not commit the sync output in $1" "$S/sync.log"
}

# case_a — S16: a worktree that is not a change owes nothing; facts decide.
case_a() {
    prep_case "$T/a"
    say "== a: a worktree with no plan, no delta and no product divergence (S16)"
    fixture "$S/p"
    synchronize "$S/p"
    worktree "$S/p" .worktrees/ws ws/audit
    W="$S/p/.worktrees/ws"

    "$BIN" changes workstream --root "$W" >"$S/a1.out" 2>"$S/a1.err"
    code a1 0 $? "$S/a1.err" "$S/a1.out"
    has a1 "$S/a1.out" '^changes workstream: workstream — '
    pass "a1 changes workstream reports a workstream"

    "$BIN" changes status --root "$W" >"$S/a2.out" 2>&1
    code a2 0 $? "$S/a2.out"
    has a2 "$S/a2.out" '^phase:    workstream' '^next:     nothing owed'
    pass "a2 changes status: phase workstream, nothing owed"

    "$BIN" changes next --root "$W" >"$S/a3.out" 2>&1
    code a3 0 $? "$S/a3.out"
    has a3 "$S/a3.out" '^next: nothing owed' '^posture: none'
    pass "a3 changes next: nothing owed, posture none"

    "$BIN" changes tracker --root "$W" >"$S/a4.out" 2>&1
    code a4 0 $? "$S/a4.out"
    [ "$(cat "$S/a4.out")" = "owed: nothing (workstream)" ] ||
        fail "a4: changes tracker did not report that a workstream owes nothing" "$S/a4.out"
    pass "a4 changes tracker: owed nothing (workstream)"

    printf 'package x\n' >"$W/src/new.go"
    "$BIN" changes status --root "$W" >"$S/a5.out" 2>&1
    code a5 0 $? "$S/a5.out"
    has a5 "$S/a5.out" '^phase:    open' '^posture:  advise at the merge checkpoint'
    pass "a5 a product write turns it into a change (phase open, posture advise)"

    # The declaration is the CLI's own record (S14): the next run reads it back.
    worktree "$S/p" .worktrees/audit audit/one
    A="$S/p/.worktrees/audit"
    "$BIN" changes workstream --root "$A" --reason "audit" >"$S/a6.out" 2>"$S/a6.err"
    code a6 0 $? "$S/a6.err" "$S/a6.out"
    has a6 "$S/a6.out" '^changes workstream: declared '
    "$BIN" changes workstream --root "$A" >"$S/a6b.out" 2>&1
    has a6 "$S/a6b.out" 'declared ("audit")'
    pass "a6 the workstream declaration is recorded and read back"

    # The plan ledger's predecessor path is repository state under .ai-specs/, so the
    # managed root ignore block keeps it out of a worktree's status (T11.3).
    mkdir -p "$A/.ai-specs" && printf '{}\n' >"$A/.ai-specs/plan-ledger.jsonl"
    git -C "$A" status --porcelain >"$S/a7.status" 2>&1
    lacks a7 "$S/a7.status" '\.ai-specs'
    git -C "$A" check-ignore -q .ai-specs/plan-ledger.jsonl ||
        fail "a7: the managed ignore block does not cover .ai-specs/ (T11.3)" "$S/a7.status"
    pass "a7 the managed ignore block keeps .ai-specs/ out of git status"
}

# case_b — a scope fact the predicate could not read is named once (T11.3).
case_b() {
    prep_case "$T/b"
    say "== b: an unreadable product_exclude is named once on stderr (S16)"
    fixture "$S/p" 'product_exclude = "internal/**"'
    worktree "$S/p" .worktrees/ws ws/audit
    W="$S/p/.worktrees/ws"
    "$BIN" changes workstream --root "$W" >"$S/b1.out" 2>"$S/b1.err"
    code b1 0 $? "$S/b1.err" "$S/b1.out"
    has b1 "$S/b1.out" '^changes workstream: workstream — '
    [ "$(grep -c 'changes workstream: note: `product_exclude` in ' "$S/b1.err")" = 1 ] ||
        fail "b1: the scope note is not printed exactly once" "$S/b1.err" "$S/b1.out"
    pass "b1 changes workstream names the unreadable product_exclude exactly once"
}

# case_c — S5/S10: advise by default, require per project. In openspec mode: the merge-time
# rules R3-R5 are not evaluated in odd mode.
case_c() {
    prep_case "$T/c"
    say "== c: postures (S5, S10)"
    fixture "$S/require" 'require = ["merge"]
risk_thresholds = { lines = 1, modules = 5 }' openspec
    worktree "$S/require" .worktrees/ch feat/one
    product "$S/require/.worktrees/ch" 3
    R="$S/require/.worktrees/ch"

    "$BIN" changes status --root "$R" >"$S/c1.out" 2>&1
    code c1 2 $? "$S/c1.out"
    has c1 "$S/c1.out" '^posture:  require at the merge checkpoint' '^blocked:  R3:'
    pass "c1 require: changes status exits 2 with the R3 blocker"

    "$BIN" changes next --root "$R" >"$S/c2.out" 2>&1
    code c2 2 $? "$S/c2.out"
    has c2 "$S/c2.out" '^checkpoint: merge (posture require)' '^blocked: R3:'
    pass "c2 require: changes next exits 2 at the merge checkpoint with the R3 blocker"

    fixture "$S/advise" 'risk_thresholds = { lines = 1, modules = 5 }' openspec
    worktree "$S/advise" .worktrees/ch feat/one
    product "$S/advise/.worktrees/ch" 3
    A="$S/advise/.worktrees/ch"

    "$BIN" changes status --root "$A" >"$S/c3.out" 2>&1
    code c3 0 $? "$S/c3.out"
    has c3 "$S/c3.out" '^posture:  advise at the merge checkpoint' '^advice:   R3:'
    pass "c3 advise: changes status exits 0 and reports the R3 advice"

    "$BIN" changes next --root "$A" >"$S/c4.out" 2>&1
    code c4 0 $? "$S/c4.out"
    has c4 "$S/c4.out" '^checkpoint: merge (posture advise)' '^advice: R3:'
    pass "c4 advise: changes next exits 0 at the merge checkpoint with the R3 advice"
}

# case_d — S6/S7: the tracker mode per provider, bound by sync's witness.
case_d() {
    prep_case "$T/d"
    say "== d: tracker modes always|ask|off (S6, S7)"
    local mode extra P C rc
    for mode in always ask off; do
        extra="[recipes.tracker-flow]
enabled = true
[recipes.tracker-flow.config]
provider = \"trello\"
board_id = \"7WKHD7dO\"
ledger_mode = \"$mode\""
        P="$S/$mode"
        fixture "$P" "$extra"
        worktree "$P" .worktrees/ch feat/one
        product "$P/.worktrees/ch" 1
        C="$P/.worktrees/ch"

        if [ "$mode" = always ]; then
            # No sync yet, so no witness: the ledger cannot bind the provider and the
            # mode falls back to ask instead of reading the project's own setting.
            "$BIN" changes tracker --root "$C" >"$S/d1.out" 2>&1
            code d1 0 $? "$S/d1.out"
            has d1 "$S/d1.out" '^mode: ask' '^verdict: dormant (witness-missing)'
            pass "d1 without sync's witness the ledger is dormant and the mode reads ask"
        fi

        synchronize "$P"
        grep -q '"state": "bound"' "$P/.git/ai-specs/ledger/witness.json" 2>/dev/null ||
            fail "d-$mode: sync wrote no bound tracker witness" "$S/sync.log"
        "$BIN" changes tracker --root "$C" >"$S/d-$mode.out" 2>&1
        code "d-$mode" 0 $? "$S/d-$mode.out"
        has "d-$mode" "$S/d-$mode.out" '^provider: tracker-flow' "^mode: $mode"

        "$BIN" changes tracker --root "$C" --link "$CARD_ID" \
            >"$S/d-$mode.link.out" 2>"$S/d-$mode.link.err"
        rc=$?
        case "$mode" in
        always)
            has d2 "$S/d-$mode.out" '^verdict: block (needs-item)'
            code d2 0 "$rc" "$S/d-$mode.link.err" "$S/d-$mode.link.out"
            has d2 "$S/d-$mode.link.out" "^item: $CARD_ID" '^verdict: allow' '^recorded: link'
            pass "d2 always: the missing item blocks, and --link records the card"
            ;;
        ask)
            has d3 "$S/d-$mode.out" '^verdict: ask (needs-item)'
            code d3 0 "$rc" "$S/d-$mode.link.err" "$S/d-$mode.link.out"
            has d3 "$S/d-$mode.link.out" '^verdict: allow' '^recorded: link'
            pass "d3 ask: the missing item is asked for, and --link records the answer"
            ;;
        off)
            has d4 "$S/d-$mode.out" '^verdict: dormant'
            code d4 1 "$rc" "$S/d-$mode.link.err" "$S/d-$mode.link.out"
            has d4 "$S/d-$mode.link.err" 'ledger_mode is off, so --link was not recorded'
            # Unchanged means no ledger write at all, not only a dormant report.
            [ -e "$P/.git/ai-specs/ledger/state.json" ] &&
                fail "d4: --link wrote a ledger even though ledger_mode is off" "$S/d-$mode.link.err"
            "$BIN" changes tracker --root "$C" >"$S/d-off.after.out" 2>&1
            has d4 "$S/d-off.after.out" '^verdict: dormant'
            lacks d4 "$S/d-off.after.out" '^item: '
            pass "d4 off: the ledger stays dormant and refuses --link without recording it"
            ;;
        esac
    done
}

# case_e — the integration target of an epic child (T8b, approved verbatim).
case_e() {
    prep_case "$T/e"
    say "== e: a child of epic/x integrates into epic/x (T8b)"
    fixture "$S/p"
    git -C "$S/p" branch epic/x || fail "e: could not create the epic/x branch"
    worktree "$S/p" .worktrees/child feat/child epic/x
    C="$S/p/.worktrees/child"
    product "$C" 1

    # status/next are read-only: before `changes target` records the inference they
    # still report the project default.
    "$BIN" changes status --root "$C" >"$S/e1s.out" 2>&1
    has e1 "$S/e1s.out" '^target:   main (project default)'
    "$BIN" changes next --root "$C" >"$S/e1n.out" 2>&1
    has e1 "$S/e1n.out" '^target: main (project default)'
    pass "e1 before the inference is recorded, status and next show the project default"

    "$BIN" changes target --root "$C" >"$S/e2.out" 2>&1
    code e2 0 $? "$S/e2.out"
    has e2 "$S/e2.out" '^target: epic/x (inferred from epic/x)'
    pass "e2 changes target infers and records epic/x"

    "$BIN" changes status --root "$C" >"$S/e3s.out" 2>&1
    has e3 "$S/e3s.out" '^target:   epic/x'
    "$BIN" changes next --root "$C" >"$S/e3n.out" 2>&1
    has e3 "$S/e3n.out" '^target: epic/x'
    pass "e3 status and next read the recorded target back"

    "$BIN" changes target --root "$C" --set main --reason "x" >"$S/e4.out" 2>&1
    code e4 0 $? "$S/e4.out"
    has e4 "$S/e4.out" '^target: main (override)'
    "$BIN" changes status --root "$C" >"$S/e4s.out" 2>&1
    has e4 "$S/e4s.out" '^target:   main (override)'
    "$BIN" changes next --root "$C" >"$S/e4n.out" 2>&1
    has e4 "$S/e4n.out" '^target: main (override)'
    pass "e4 the explicit override wins over the inference in status and next"
}

# run_case <label> <log> <case function>: a case runs in its own subshell (its own
# CLI home, git config and scratch repos), so a failure never leaks into the next.
CASES=""
ran=0
failed=0
run_case() {
    local label="$1" log="$2" rc why
    shift 2
    ( "$@" ) >"$log" 2>&1
    rc=$?
    cat "$log"
    if [ "$rc" -eq 77 ]; then
        CASES="$CASES
SKIP  $label"
        return 0
    fi
    if [ "$rc" -eq 0 ]; then
        ran=$((ran + 1))
        CASES="$CASES
PASS  $label"
        return 0
    fi
    failed=$((failed + 1))
    why="$(grep -m1 '^FAIL  ' "$log" || printf 'exited %s' "$rc")"
    printf 'FAIL  %s: %s\n' "$label" "${why#FAIL  }"
    CASES="$CASES
FAIL  $label: ${why#FAIL  }"
}

run_case "case a — a worktree that is not a change (S16)" "$T/case-a.log" case_a
run_case "case b — the unreadable product_exclude note (S16)" "$T/case-b.log" case_b
run_case "case c — postures advise/require (S5, S10)" "$T/case-c.log" case_c
run_case "case d — tracker modes always/ask/off (S6, S7)" "$T/case-d.log" case_d
run_case "case e — the epic integration target (T8b)" "$T/case-e.log" case_e

say ""
say "== summary"
printf '%s\n' "${CASES#?}"
checks="$(cat "$T"/case-*.log | grep -c '^PASS  [a-e][0-9]')"
[ "$failed" -eq 0 ] ||
    fail "summary: $failed of $((ran + failed)) cases failed ($checks of $EXPECTED_CHECKS checks passed)"
[ "$checks" = "$EXPECTED_CHECKS" ] ||
    fail "summary: ran $checks checks, expected $EXPECTED_CHECKS" "$T"/case-*.log
printf 'PASS  %s/%s flow cases: S16 workstream + scope note, S5/S10 postures, S6/S7 tracker modes, T8b epic target\n' \
    "$ran" "$((ran + failed))"
printf 'PASS  %s/%s checks\n' "$checks" "$EXPECTED_CHECKS"
exit 0
