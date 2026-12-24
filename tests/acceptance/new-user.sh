#!/usr/bin/env bash
# new-user.sh — the acceptance scenarios of a person who just installed ai-specs.
#
# Runs as an ordinary user in a clean container (see run.sh). Nothing is configured
# that a new user would not configure: the installer runs with its defaults, projects
# are made with `init`, `recipe add` and `sync`, and git is whatever the system ships.
# The only substitution is where the installer downloads from: this tree instead of
# the published release.
#
# ONLY=WT-1,WT-2 runs a subset (IN-1 always runs: the others need the CLI).
# Ids are the ones of docs/acceptance.md.

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=tests/acceptance/lib.sh
. "$HERE/lib.sh"
RELEASE="${RELEASE:-/srv/ai-specs}"
if [ -n "${ONLY:-}" ]; then ONLY="IN-1,$ONLY"; fi

[ "$(id -u)" -ne 0 ] || { echo "run this as an ordinary user"; exit 1; }

RELEASE_URL="http://127.0.0.1:8099"
OLD_RELEASE_URL="http://127.0.0.1:8098"
serve "$RELEASE/release" 8099
serve "$RELEASE/old-release" 8098

# in_new_terminal <command>: PATH as the system's own login files leave it.
in_new_terminal() { env -i HOME="$HOME" USER="$(id -un)" TERM=dumb bash -lc "$1"; }

commit_all() { git add -A && git commit -q -m "$1"; }

# new_repo <dir>: a repository on main with one pushed commit; cwd moves into it.
# (`git init -b` needs git 2.28.)
new_repo() {
    mkdir -p "$(dirname "$1")"
    git init -q --bare "$1.git"
    git --git-dir="$1.git" symbolic-ref HEAD refs/heads/main
    git init -q "$1"
    cd "$1"
    git checkout -q -b main
    echo hi >README.md
    commit_all init
    git remote add origin "$1.git"
    git push -q -u origin main
}

# worktree_project: a new project with worktree-flow and its defaults, in a fresh
# directory. Sets ORIGIN; cwd is the project.
worktree_project() {
    local dir
    dir="$(mktemp -d "$HOME/wt.XXXXXX")"
    new_repo "$dir/app"
    ORIGIN="$dir/app.git"
    OTHER="$dir/colleague"
    ai-specs init </dev/null
    ai-specs recipe add worktree-flow </dev/null
    ai-specs sync </dev/null
    commit_all harness
    git push -q
}

# colleague <branch> <file>: another person commits on that branch and publishes it.
colleague() {
    [ -d "$OTHER" ] || git clone -q "$ORIGIN" "$OTHER"
    git -C "$OTHER" fetch -q
    git -C "$OTHER" checkout -q "$1"
    git -C "$OTHER" pull -q
    echo "$2" >"$OTHER/$2"
    git -C "$OTHER" add -A
    git -C "$OTHER" commit -q -m "colleague: $2"
    git -C "$OTHER" push -q
}

# work_in_worktree <branch>: the documented flow, with one published commit.
work_in_worktree() {
    git worktree add -q ".worktrees/$1" -b "$1" main
    (cd ".worktrees/$1" && echo "$1" >"$1.txt" && commit_all "work $1" && git push -q -u origin "$1")
}

remote_has() { git --git-dir="$ORIGIN" rev-parse -q --verify "refs/heads/$1" >/dev/null || die "origin lost the branch $1"; }
local_has() { git rev-parse -q --verify "refs/heads/$1" >/dev/null || die "the local branch $1 is gone"; }

# --- Installer -------------------------------------------------------------------

in_1() {
    ! command -v go || die "Go is installed: the scenario would not notice a refused download"
    local out
    out="$(installer 2>&1)" || die "the installer failed: $out"
    echo "$out"
    has "$out" "verified release asset"
    [ -f "$HOME/.ai-specs/VERSION" ] || die "VERSION is missing from ~/.ai-specs"
    [ "$(in_new_terminal 'ai-specs version')" = "$(cat "$HOME/.ai-specs/VERSION")" ] ||
        die "a new terminal does not find this version of ai-specs"
}

in_2() {
    installer
    # What the 1.0.0 installer ran. git older than 2.35 takes --cone as a directory
    # and drops the files of the root; running the installer again has to repair it.
    git -C "$HOME/.ai-specs" sparse-checkout set --cone bin cmd internal catalog \
        bundled-skills bundled-commands templates scripts docs || true
    [ -f "$HOME/.ai-specs/VERSION" ] || echo "this git breaks the checkout: $(git --version)"
    installer
    [ -f "$HOME/.ai-specs/VERSION" ] || die "a second run did not repair ~/.ai-specs"
    ai-specs version
}

in_3() {
    local real="$HOME" out
    HOME="$(mktemp -d)"
    mkdir "$HOME/.ai-specs"
    echo mine >"$HOME/.ai-specs/notes"
    if out="$(installer 2>&1)"; then die "installed over a directory that is not ours: $out"; fi
    [ "$(cat "$HOME/.ai-specs/notes")" = mine ] || die "the installer took ~/.ai-specs/notes"
    HOME="$real"

    echo "# my change" >>"$HOME/.ai-specs/README.md"
    if out="$(installer 2>&1)"; then die "updated over a local change: $out"; fi
    grep -q "# my change" "$HOME/.ai-specs/README.md" || die "the installer took the local change"
    git -C "$HOME/.ai-specs" checkout -q -- README.md
}

in_4() {
    local next out
    echo "invented-value" | ai-specs credentials set ACCEPTANCE_KEY
    # The next version is published.
    next="$(mktemp -d)"
    git clone -q "$RELEASE/src.git" "$next/src"
    echo 9.9.9 >"$next/src/VERSION"
    git -C "$next/src" commit -q -a -m next
    git -C "$next/src" push -q origin main
    AI_SPECS_RELEASE_BASE="$RELEASE_URL" ai-specs upgrade </dev/null
    [ "$(ai-specs version)" = 9.9.9 ] || die "upgrade did not move to the new version: $(ai-specs version)"
    [ "$(ai-specs credentials get ACCEPTANCE_KEY)" = invented-value ] || die "the credential is gone"
}

in_5() {
    local out
    echo "invented-value" | ai-specs credentials set ACCEPTANCE_KEY
    out="$(installer 2>&1)" || die "the installer refuses because a credential is stored: $out"
    [ "$(ai-specs credentials get ACCEPTANCE_KEY)" = invented-value ] || die "the credential is gone"
}

# new_home: another person on this machine; the scenario's subshell keeps it local.
new_home() {
    HOME="$(mktemp -d)"
    PATH="$HOME/.local/bin:$PATH"
}

in_7() {
    new_home
    local out skill
    out="$(installer 2>&1)" || die "the installer failed: $out"
    has "$out" "ai-specs setup"
    [ ! -e "$HOME/.ai-specs/setup.json" ] || die "the installer chose agents without a terminal"
    out="$(ai-specs setup --agents claude,pi </dev/null)"
    has "$out" "/skill:ai-specs init"
    skill="$HOME/.claude/skills/ai-specs/SKILL.md"
    [ -f "$skill" ] && [ -f "$HOME/.pi/agent/skills/ai-specs/SKILL.md" ] || die "a chosen agent has no skill: $out"
    out="$(installer 2>&1)" || die "the installer refuses after setup: $out"
    [ -f "$skill" ] || die "the second run lost the skill"
}

in_8() {
    new_home
    local next out skill="$HOME/.claude/skills/ai-specs/SKILL.md"
    installer
    ai-specs setup --agents claude </dev/null
    echo "MINE-line" >>"$skill"
    next="$(mktemp -d)"
    git clone -q "$RELEASE/src.git" "$next/src"
    echo 9.9.10 >"$next/src/VERSION"
    git -C "$next/src" -c user.name=next -c user.email=next@example.invalid commit -q -a -m next
    git -C "$next/src" push -q origin main
    out="$(AI_SPECS_RELEASE_BASE="$RELEASE_URL" ai-specs upgrade </dev/null 2>&1)" || die "upgrade failed: $out"
    [ "$(ai-specs version)" = 9.9.10 ] || die "upgrade did not move: $(ai-specs version)"
    grep -q MINE-line "$skill" || die "upgrade overwrote the edited skill"
    has "$out" "$skill was edited by hand"
}

in_9() {
    new_home
    local out dir="$HOME/.claude/skills/ai-specs"
    installer
    mkdir -p "$dir"
    echo MINE-skill >"$dir/SKILL.md"
    if out="$(ai-specs setup --agents claude </dev/null 2>&1)"; then die "setup took a folder that is not ours: $out"; fi
    has "$out" "$dir"
    ai-specs setup --agents none </dev/null
    [ "$(cat "$dir/SKILL.md")" = MINE-skill ] || die "the user's skill changed"
}

# From the last published version, with a project made with it. The installer of 1.0.0
# fails on some systems (INS-1); there that version is put in place by hand.
up_1() {
    HOME="$(mktemp -d)"
    PATH="$HOME/.local/bin:$PATH"
    git config --global user.name "Old User"
    git config --global user.email old-user@example.invalid
    git --git-dir="$RELEASE/old.git" show main:install.sh >"$HOME/install.sh"
    AI_SPECS_REPO="file://$RELEASE/old.git" AI_SPECS_RELEASE_BASE="$OLD_RELEASE_URL" bash "$HOME/install.sh" || true
    if [ ! -x "$HOME/.local/bin/ai-specs" ] || [ ! -f "$HOME/.ai-specs/VERSION" ]; then
        git -C "$HOME/.ai-specs" sparse-checkout disable
        mkdir -p "$HOME/.local/bin" "$HOME/.ai-specs/dist"
        install -m 755 "$RELEASE"/old-release/* "$HOME/.local/bin/ai-specs"
        cp "$HOME/.local/bin/ai-specs" "$HOME/.ai-specs/dist/ai-specs"
    fi
    hash -r
    local old new
    old="$(ai-specs version)"
    new="$(git --git-dir="$RELEASE/src.git" show main:VERSION)"
    worktree_project
    git branch release/1.0

    # The next version is published where this install looks for it.
    git -C "$HOME/.ai-specs" remote set-url origin "file://$RELEASE/src.git"
    AI_SPECS_RELEASE_BASE="$RELEASE_URL" ai-specs upgrade </dev/null
    [ "$(ai-specs version)" = "$new" ] || die "upgrade from $old left $(ai-specs version), expected $new"
    git checkout -q -b tmp
    git checkout -q main
    local_has release/1.0

    # That upgrade cannot ask for the global skill. Without a terminal nothing waits.
    local out
    mkdir -p "$HOME/.claude"
    out="$(ai-specs sync </dev/null 2>&1)" || die "sync failed: $out"
    has "$out" "ai-specs setup"
    [ ! -e "$HOME/.ai-specs/setup.json" ] || die "sync chose agents without a terminal"
    git checkout -q tmp
    git checkout -q main
    local_has release/1.0
    ai-specs setup --agents claude </dev/null
    out="$(ai-specs doctor 2>&1)" || die "doctor failed: $out"
    has "$out" "0 ERROR"
    lacks "$out" "ai-specs setup"
}

# --- sync ------------------------------------------------------------------------

sy_1() {
    new_repo "$(mktemp -d)/first"
    ai-specs init </dev/null
    ai-specs sync </dev/null
    commit_all harness
    ai-specs sync </dev/null
    [ -z "$(git status --porcelain)" ] || die "a second sync changed files: $(git status --short)"
    local out
    out="$(ai-specs doctor 2>&1)" || die "doctor failed: $out"
    has "$out" "0 ERROR"
}

# keeps: fails naming every "<file> <marker>" of stdin whose marker left its file.
keeps() {
    local lost="" file marker
    while read -r file marker; do
        grep -qs "$marker" "$file" || lost="$lost
$file ($marker) now in: $(grep -rls "$marker" . | head -n1 || true)"
    done
    [ -z "$lost" ] || die "sync took the user's own content:$lost"
}

# What a project may already have before ai-specs arrives. Every file carries MINE.
sy_2() {
    new_repo "$(mktemp -d)/existing"
    mkdir -p .claude .cursor .opencode/commands
    echo "# MINE-agents" >AGENTS.md
    echo "MINE-ignore/" >.gitignore
    echo '{"mcpServers":{"mine":{"command":"MINE-mcp"}}}' >.mcp.json
    echo '{"mcpServers":{"mine":{"command":"MINE-cursor"}}}' >.cursor/mcp.json
    echo '{"theme":"MINE-theme","mcp":{"mine":{"type":"local","command":["MINE-opencode"]}}}' >opencode.json
    echo '{"permissions":{"allow":["Bash(MINE-permission)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"MINE-hook"}]}]}}' >.claude/settings.json
    echo "MINE-opencode-command" >.opencode/commands/mine.md
    echo "ACCEPTANCE=MINE-env" >ai-specs.env
    for hook in post-merge post-checkout pre-push; do
        printf '#!/bin/sh\necho MINE-%s\n' "$hook" >".git/hooks/$hook"
        chmod +x ".git/hooks/$hook"
    done
    ai-specs init </dev/null
    ai-specs recipe add worktree-flow </dev/null
    printf '\n[mcp.shared]\ncommand = "npx"\nargs = ["-y", "x"]\n' >>ai-specs/ai-specs.toml
    ai-specs sync </dev/null
    ai-specs sync </dev/null

    keeps <<'EOF'
AGENTS.md MINE-agents
.gitignore MINE-ignore
.mcp.json MINE-mcp
.cursor/mcp.json MINE-cursor
opencode.json MINE-theme
opencode.json MINE-opencode
.claude/settings.json MINE-permission
.claude/settings.json MINE-hook
.opencode/commands/mine.md MINE-opencode-command
ai-specs.env MINE-env
.git/hooks/post-merge MINE-post-merge
.git/hooks/post-checkout MINE-post-checkout
.git/hooks/pre-push MINE-pre-push
EOF
}

# A project with its own CLAUDE.md, skills and commands: sync either works beside them
# or stops saying which path is in the way. It never takes them.
sy_5() {
    local agent out
    for agent in claude cursor opencode; do
        new_repo "$(mktemp -d)/$agent"
        mkdir -p ".$agent/skills/mine" ".$agent/commands"
        printf -- '---\nname: mine\ndescription: MINE-skill\n---\n' >".$agent/skills/mine/SKILL.md"
        echo "MINE-command" >".$agent/commands/mine.md"
        echo "# MINE-claude" >CLAUDE.md
        ai-specs init </dev/null
        out="$(ai-specs sync </dev/null 2>&1)" || has "$out" "refuse to overwrite"
        echo "$out"
        printf '%s\n' ".$agent/skills/mine/SKILL.md MINE-skill" ".$agent/commands/mine.md MINE-command" \
            "CLAUDE.md MINE-claude" | keeps
    done
}

# Two projects with the same folder name share ~/.ai-specs and its caches.
sy_3() {
    local dir
    dir="$(mktemp -d)"
    project() {
        new_repo "$dir/$1/demo"
        ai-specs init </dev/null
        ai-specs recipe add "$2" </dev/null
        ai-specs sync </dev/null
    }
    # -L: what agents read is a link into the shared cache.
    fingerprint() { (cd "$dir/one/demo" && find -L . -path ./.git/objects -prune -o -type f -print0 | sort -z | xargs -0 sha256sum); }
    project one worktree-flow
    local before
    before="$(fingerprint)"
    project two vcs-flow
    [ "$before" = "$(fingerprint)" ] || die "syncing two/demo changed one/demo: $(diff <(echo "$before") <(fingerprint))"
    [ -e "$dir/one/demo/.claude/skills/worktree-flow" ] || die "one/demo lost its recipe's skill"
    [ ! -e "$dir/two/demo/.claude/skills/worktree-flow" ] || die "two/demo got the recipe of one/demo"
}

# Turning a recipe off removes what it installed and nothing else.
sy_4() {
    worktree_project
    printf '#!/bin/sh\necho MINE\n' >.git/hooks/pre-commit
    chmod +x .git/hooks/pre-commit
    mkdir -p ai-specs/skills/mine
    printf -- '---\nname: mine\ndescription: mine\n---\n' >ai-specs/skills/mine/SKILL.md
    awk '/^\[/ { in_wt = ($0 == "[recipes.worktree-flow]") } in_wt && /^enabled/ { print "enabled = false"; next } { print }' \
        ai-specs/ai-specs.toml >toml.new
    mv toml.new ai-specs/ai-specs.toml
    grep -A1 '^\[recipes.worktree-flow\]' ai-specs/ai-specs.toml
    ai-specs sync </dev/null
    for hook in post-merge post-checkout pre-push; do
        [ ! -e ".git/hooks/$hook" ] || die "$hook is still installed: $(cat ".git/hooks/$hook")"
    done
    grep -q MINE .git/hooks/pre-commit || die "the user's pre-commit hook is gone"
    [ -f .claude/skills/mine/SKILL.md ] || die "the user's skill is gone"
    [ ! -e .claude/skills/worktree-flow ] || die "the recipe's skill is still there"
}

# --- Recipes with their defaults ---------------------------------------------------

# recipe_defaults <id> [extra configure args]: add, sync, doctor.
recipe_defaults() {
    local id="$1" out
    shift
    new_repo "$(mktemp -d)/app"
    ai-specs init </dev/null
    ai-specs recipe add "$id" </dev/null
    [ $# -eq 0 ] || ai-specs recipe configure "$id" "$@"
    ai-specs sync </dev/null
    commit_all harness
    ai-specs sync </dev/null
    [ -z "$(git status --porcelain)" ] || die "a second sync changed files: $(git status --short)"
    out="$(ai-specs doctor 2>&1)" || die "doctor failed: $out"
    has "$out" "0 ERROR"
}
vc_1() {
    recipe_defaults vcs-flow
    local out
    out="$(ai-specs sync </dev/null 2>&1)"
    has "$out" "gh missing"
    has "$out" "ai-specs deps install"
}
tr_1() { recipe_defaults tracker-flow --set board_id=7WKHD7dO; }
va_1() { recipe_defaults vault-canonical-store --set vault_scope=team/app; }
pw_1() { recipe_defaults playwright-ui-flow; }
en_1() {
    recipe_defaults engram-memory
    local out
    out="$(ai-specs sync </dev/null 2>&1)"
    has "$out" "engram missing"
    has "$out" "Run: ai-specs setup"
}

# A project that used plan-build-flow. Until it syncs, its hook calls plan-build-gate.
ch_2() {
    new_repo "$(mktemp -d)/app"
    ai-specs init </dev/null
    cat >>ai-specs/ai-specs.toml <<'EOF'

[recipes.plan-build-flow]
enabled = true
[recipes.plan-build-flow.config]
mode = "openspec"
require = ["specs"]
product_exclude = ["docs/**"]
EOF
    mkdir -p odd/specs/a openspec/changes/b
    echo "MINE-spec" >odd/specs/a/spec.md
    echo "MINE-plan" >openspec/changes/b/tasks.md
    commit_all "a project with plan-build-flow"
    local out rc=0
    out="$(printf '{"tool_name":"Write","tool_input":{"file_path":"%s/app.py"},"cwd":"%s"}' "$PWD" "$PWD" |
        ai-specs plan-build-gate 2>&1)" || rc=$?
    [ "$rc" = 0 ] && [ -z "$out" ] || die "plan-build-gate: exit $rc: $out"

    out="$(ai-specs sync </dev/null 2>&1)"
    has "$out" "plan-build-flow"
    lacks "$(cat ai-specs/ai-specs.toml)" "[recipes.plan-build-flow"
    has "$(cat ai-specs/ai-specs.toml)" 'product_exclude = ["docs/**"]'
    printf '%s\n' "odd/specs/a/spec.md MINE-spec" "openspec/changes/b/tasks.md MINE-plan" | keeps
    commit_all harness
    out="$(ai-specs sync </dev/null 2>&1)"
    lacks "$out" "plan-build-flow"
    out="$(ai-specs doctor 2>&1)" || die "doctor failed: $out"
    has "$out" "0 ERROR"
}

# --- worktree-flow -----------------------------------------------------------------

# The cleanup does its job, so the scenarios below do not pass because it is idle.
wt_0() {
    worktree_project
    work_in_worktree done
    git merge -q --no-ff --no-edit done
    git push -q
    ai-specs worktree-cleanup
    [ ! -e .worktrees/done ] || die "the merged worktree is still there"
    ! git rev-parse -q --verify refs/heads/done || die "the merged local branch is still there"
    ! git --git-dir="$ORIGIN" rev-parse -q --verify refs/heads/done || die "the merged remote branch is still there"
}

wt_1() {
    worktree_project
    git branch release/2.0
    git push -q origin release/2.0
    colleague release/2.0 hotfix.txt
    git checkout -q -b tmp
    git checkout -q main
    remote_has release/2.0
    git --git-dir="$ORIGIN" log --all --oneline | grep "colleague: hotfix.txt" || die "the colleague's hotfix is gone from origin"

    # The same with a branch that did have a worktree here.
    work_in_worktree shared
    colleague shared late.txt
    git merge -q --no-ff --no-edit shared
    git push -q
    git checkout -q tmp
    git checkout -q main
    ai-specs worktree-cleanup
    git --git-dir="$ORIGIN" log --all --oneline | grep "colleague: late.txt" || die "the colleague's late commit is gone from origin"
}

wt_2() {
    worktree_project
    git branch release/1.0
    git push -q origin release/1.0
    git branch my-local-idea
    git checkout -q -b fix
    git checkout -q main
    ai-specs worktree-cleanup
    local_has release/1.0
    local_has my-local-idea
    local_has fix
    remote_has release/1.0
}

wt_3() {
    worktree_project
    work_in_worktree a
    git merge -q --no-ff --no-edit a
    git checkout -q -b tmp
    git checkout -q main
    remote_has a
    git --git-dir="$ORIGIN" log --all --oneline | grep "work a" || die "origin has no copy of the work"
}

wt_4() {
    worktree_project
    git worktree add -q .worktrees/agent -b agent main
    echo TOKEN=invented >.worktrees/agent/ai-specs.env
    colleague main news.txt
    git pull -q
    git checkout -q -b tmp
    git checkout -q main
    ai-specs worktree-cleanup
    [ "$(cat .worktrees/agent/ai-specs.env)" = TOKEN=invented ] || die "the new worktree lost its ai-specs.env"
    local_has agent
}

wt_5() {
    worktree_project
    sed -i 's/auto_remove_merged = true/auto_remove_merged = false/' ai-specs/ai-specs.toml
    grep "auto_remove_merged = false" ai-specs/ai-specs.toml || die "recipe add no longer writes auto_remove_merged"
    ai-specs sync </dev/null
    commit_all "no cleanup"
    work_in_worktree kept
    git merge -q --no-ff --no-edit kept
    git push -q
    git checkout -q -b tmp
    git checkout -q main
    ai-specs worktree-cleanup
    [ -d .worktrees/kept ] || die "the worktree was removed"
    local_has kept
    remote_has kept
}

wt_6() {
    local out
    new_repo "$(mktemp -d)/app"
    printf '#!/bin/sh\necho "USER post-merge"\n' >.git/hooks/post-merge
    chmod +x .git/hooks/post-merge
    ai-specs init </dev/null
    ai-specs recipe add worktree-flow </dev/null
    out="$(ai-specs sync </dev/null 2>&1)"
    has "$out" "preserved .git/hooks/post-merge"
    [ "$(.git/hooks/post-merge)" = "USER post-merge" ] || die "the hook is not the user's any more: $(cat .git/hooks/post-merge)"

    # A versioned hook under core.hooksPath.
    new_repo "$(mktemp -d)/husky"
    mkdir .husky
    printf '#!/bin/sh\necho "HUSKY post-merge"\n' >.husky/post-merge
    chmod +x .husky/post-merge
    git config core.hooksPath .husky
    commit_all husky
    ai-specs init </dev/null
    ai-specs recipe add worktree-flow </dev/null
    ai-specs sync </dev/null
    [ "$(.husky/post-merge)" = "HUSKY post-merge" ] || die "the versioned hook is not the user's any more"
}

# gate <event json>: its exit code, 2 when it refuses.
gate() {
    local rc=0
    printf '%s' "$1" | ai-specs worktree-gate --hook worktree-gate || rc=$?
    echo "$rc"
}

wt_7() {
    worktree_project
    local dir="$PWD" tool key rc
    for tool in edit write; do
        for key in filePath file_path; do
            rc="$(gate "{\"tool_name\":\"$tool\",\"tool_input\":{\"$key\":\"$dir/src.py\"},\"cwd\":\"$dir\"}" | tail -n1)"
            [ "$rc" = 2 ] || die "$tool with $key on main: exit $rc, expected 2"
        done
    done
    for tool in apply_patch patch; do
        rc="$(gate "{\"tool_name\":\"$tool\",\"tool_input\":{\"patchText\":\"*** Begin Patch\\n*** Update File: src.py\\n@@\\n-a\\n+b\\n*** End Patch\"},\"cwd\":\"$dir\"}" | tail -n1)"
        [ "$rc" = 2 ] || die "$tool on main: exit $rc, expected 2"
    done
    # Work in a worktree goes through: the gate does not simply refuse everything.
    git worktree add -q .worktrees/w -b w main
    dir="$dir/.worktrees/w"
    rc="$(cd "$dir" && gate "{\"tool_name\":\"edit\",\"tool_input\":{\"filePath\":\"$dir/src.py\"},\"cwd\":\"$dir\"}" | tail -n1)"
    [ "$rc" = 0 ] || die "an edit inside a worktree: exit $rc, expected 0"
}

# Work that was never committed survives the cleanup of its merged worktree.
wt_8() {
    worktree_project
    work_in_worktree a
    echo "half done" >.worktrees/a/draft.txt
    git merge -q --no-ff --no-edit a
    git push -q
    ai-specs worktree-cleanup || true
    [ "$(cat .worktrees/a/draft.txt)" = "half done" ] || die "the uncommitted file is gone"
}

# Two projects with a branch of the same name, merged in only one of them.
wt_9() {
    worktree_project
    local first="$PWD"
    work_in_worktree a
    worktree_project
    work_in_worktree a
    git merge -q --no-ff --no-edit a
    git push -q
    ai-specs worktree-cleanup
    [ ! -e .worktrees/a ] || die "this project's merged worktree is still there"
    cd "$first"
    [ -f .worktrees/a/a.txt ] || die "the other project lost its worktree"
    ORIGIN="$first.git"
    local_has a
    remote_has a
}

# -----------------------------------------------------------------------------------

scenario IN-1 in_1 "a new user installs with the README's command, without Go"
if [ -n "$SCENARIOS_FAILED" ]; then
    echo "ai-specs is not installed: nothing else ran"
    finish
fi
PATH="$HOME/.local/bin:$PATH"
git config --global user.name "New User"
git config --global user.email new-user@example.invalid

scenario IN-2 in_2 "running the installer again works and repairs a broken checkout"
scenario IN-3 in_3 "the installer does not take a directory or a change that is not its own"
scenario IN-4 in_4 "ai-specs upgrade works with a stored credential, and keeps it"
scenario IN-5 in_5 "running the installer again works with a stored credential, and keeps it" \
    "medium: ~/.ai-specs/credentials counts as an uncommitted change (ai-specs upgrade works)"
scenario IN-7 in_7 "agents are chosen without a terminal, and installing again keeps them"
scenario IN-8 in_8 "a hand-edited skill survives ai-specs upgrade"
scenario IN-9 in_9 "a skill folder that is not ours is not touched"
scenario UP-1 up_1 "from the last published version, with a project made with it"
scenario SY-1 sy_1 "init and sync on a new project; a second sync changes nothing"
scenario SY-2 sy_2 "sync keeps the files, hooks and settings the project already had"
scenario SY-3 sy_3 "two projects with the same folder name do not touch each other"
scenario SY-4 sy_4 "turning a recipe off removes only what it installed"
scenario SY-5 sy_5 "a project's own CLAUDE.md, skills and commands are never taken"
scenario VC-1 vc_1 "vcs-flow with its defaults; names the missing gh and how to install it"
scenario CH-2 ch_2 "the retired plan-build-flow blocks nothing and leaves with the next sync"
scenario TR-1 tr_1 "tracker-flow with its defaults and a board"
scenario VA-1 va_1 "vault-canonical-store with its defaults and a folder"
scenario PW-1 pw_1 "playwright-ui-flow with its defaults"
scenario EN-1 en_1 "engram-memory with its defaults; names ai-specs setup"
scenario WT-0 wt_0 "a merged branch goes, with its worktree and its copy on origin"
scenario WT-1 wt_1 "a colleague's commits on origin survive changing branches"
scenario WT-2 wt_2 "branches that never had a worktree survive"
scenario WT-3 wt_3 "a merge that was not pushed keeps the branch on origin"
scenario WT-4 wt_4 "a new worktree survives a git pull, with its ignored files"
scenario WT-5 wt_5 "auto_remove_merged = false removes nothing"
scenario WT-6 wt_6 "the user's own post-merge hook survives sync"
scenario WT-7 wt_7 "OpenCode's edits are refused on a protected branch"
scenario WT-8 wt_8 "uncommitted work survives the cleanup of its merged worktree"
scenario WT-9 wt_9 "cleaning one project leaves the other one alone"
finish
