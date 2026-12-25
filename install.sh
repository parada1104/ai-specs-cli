#!/usr/bin/env bash
# install.sh — Install ai-specs globally.
#
# Clones (or updates) this repo to $AI_SPECS_HOME (default: ~/.ai-specs) — the
# data home, the trust anchor (the committed digests) and where the still-shell
# verbs live — then installs the compiled ai-specs binary as the entrypoint in
# $INSTALL_BIN (default: ~/.local/bin), verifying a release asset against the
# committed digests when one exists and building locally otherwise.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/parada1104/ai-specs-cli/main/install.sh | bash
#   bash install.sh                       # from a local clone
#
# Env overrides:
#   AI_SPECS_HOME=~/path        Where to clone the repo (default: ~/.ai-specs)
#   INSTALL_BIN=~/path          Where to install the entrypoint (default: ~/.local/bin)
#   AI_SPECS_REPO=git://...     Repo URL for first install (default: github.com/parada1104/ai-specs-cli)
#   AI_SPECS_REF=tag-or-branch  Git ref to checkout (default: main)
#   AI_SPECS_RELEASE_BASE=url   Release download base (default: this repo's releases for VERSION)
#   AI_SPECS_TRUST_ROOT_FILE=p  Committed digests to verify against (default: <home>/bin/SHA256SUMS)

set -e

AI_SPECS_HOME="${AI_SPECS_HOME:-$HOME/.ai-specs}"
INSTALL_BIN="${INSTALL_BIN:-$HOME/.local/bin}"
AI_SPECS_REPO="${AI_SPECS_REPO:-https://github.com/parada1104/ai-specs-cli.git}"
AI_SPECS_REF="${AI_SPECS_REF:-main}"

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
RED='\033[0;31m'
BOLD='\033[1m'
NC='\033[0m'

echo -e "${BOLD}ai-specs installer${NC}"
echo "==================="
echo -e "Home: ${BOLD}$AI_SPECS_HOME${NC}"
echo -e "Bin:  ${BOLD}$INSTALL_BIN/ai-specs${NC}"
echo ""

command -v git >/dev/null 2>&1 || { echo -e "${RED}error: git is required${NC}" >&2; exit 1; }

# 1. Clone or update the repo
if [ -d "$AI_SPECS_HOME/.git" ]; then
    echo -e "${YELLOW}[1/2]${NC} Updating existing install at $AI_SPECS_HOME"

    # Detect dirty working tree before attempting any update.
    # Mode-only dirt (e.g. chmod applied to 100644 files by a previous installer)
    # is auto-remediated: restore tracked modes and continue.  Real content
    # changes still abort.
    # Untracked files under lib/ are the legacy Python runtime a 0.24.x -> 0.25.x
    # migration leaves behind; they are not user changes and must not block this
    # recovery path.
    _dirty() { git -C "$AI_SPECS_HOME" "$@" status --porcelain 2>/dev/null | grep -v '^?? lib/' || true; }
    if [ -n "$(_dirty)" ]; then
        if [ -z "$(_dirty -c core.fileMode=false)" ]; then
            echo "Restoring file modes altered by a previous installer..." >&2
            git -C "$AI_SPECS_HOME" checkout -- . || {
                echo -e "${RED}error: could not restore file modes at $AI_SPECS_HOME${NC}" >&2
                exit 1
            }
        else
            echo -e "${RED}error: working tree at $AI_SPECS_HOME has uncommitted changes${NC}" >&2
            echo ""
            echo -e "  ${BOLD}git -C $AI_SPECS_HOME status${NC}"
            echo ""
            echo "Resolve any modified, added, or deleted files before updating."
            echo "You can stash changes with: git -C $AI_SPECS_HOME stash"
            exit 1
        fi
    fi

    git -C "$AI_SPECS_HOME" fetch --tags origin
    git -C "$AI_SPECS_HOME" checkout "$AI_SPECS_REF"

    if ! git -C "$AI_SPECS_HOME" pull --ff-only origin "$AI_SPECS_REF"; then
        echo -e "${RED}error: git pull failed for $AI_SPECS_HOME (ref: $AI_SPECS_REF)${NC}" >&2
        exit 1
    fi

    # Post-pull verification: HEAD must match origin/<ref>
    LOCAL_HEAD="$(git -C "$AI_SPECS_HOME" rev-parse HEAD)"
    REMOTE_HEAD="$(git -C "$AI_SPECS_HOME" rev-parse "origin/$AI_SPECS_REF")"
    if [ "$LOCAL_HEAD" != "$REMOTE_HEAD" ]; then
        echo -e "${RED}error: after pull, HEAD ($(echo "$LOCAL_HEAD" | head -c 8)) does not match origin/$AI_SPECS_REF ($(echo "$REMOTE_HEAD" | head -c 8))${NC}" >&2
        echo "The repository may be in an unexpected state. Try removing and re-cloning:"
        echo -e "  ${BOLD}rm -rf $AI_SPECS_HOME && curl -fsSL https://raw.githubusercontent.com/parada1104/ai-specs-cli/main/install.sh | bash${NC}"
        exit 1
    fi
elif [ -e "$AI_SPECS_HOME" ]; then
    echo -e "${RED}error: $AI_SPECS_HOME exists but is not a git repo${NC}" >&2
    exit 1
else
    echo -e "${YELLOW}[1/2]${NC} Cloning $AI_SPECS_REPO → $AI_SPECS_HOME"
    # Partial clone (blobs on demand) keeps the full commit graph, which
    # `ai-specs upgrade` needs for its `merge-base --is-ancestor` divergence
    # guard. A shallow clone would break that check, so it is not used here.
    # Older git has no --filter: fall back to a plain clone.
    #
    # git removes the destination itself when a clone fails cleanly (verified
    # for a bad ref and an unreachable remote), but an interrupted transfer can
    # leave residue behind — and then the retry would die with "destination
    # path already exists" instead of falling back. Clear it first, and only
    # when this script is the one that created it.
    if ! git clone --filter=blob:none --branch "$AI_SPECS_REF" \
            "$AI_SPECS_REPO" "$AI_SPECS_HOME" 2>/dev/null; then
        # Only reachable from the branch where $AI_SPECS_HOME did not exist
        # beforehand, so any residue here was created by the failed clone. The
        # non-empty guard is defense against a future refactor moving this.
        if [ -n "$AI_SPECS_HOME" ] && [ -e "$AI_SPECS_HOME" ]; then
            rm -rf "$AI_SPECS_HOME"
        fi
        git clone --branch "$AI_SPECS_REF" "$AI_SPECS_REPO" "$AI_SPECS_HOME"
    fi
fi

# Drop subtrees the CLI never reads at runtime (GO-20 U2e U-E: inlined here from
# the former lib helper, deleted at T5). Best effort
# by contract: every failure warns and leaves a usable full checkout; it never
# fails the install. Cone-mode allowlist: name what stays, not what goes.
narrow_checkout() {
    local target="$1"
    local keep_dirs=(bin cmd internal catalog bundled-skills bundled-commands templates scripts docs)
    local excluded_label="non-runtime trees"
    local desired current probe dirty missing dir

    _narrow_warn() { echo "  ! narrow-checkout: $1" >&2; }
    _narrow_restore() {
        if git -C "$target" sparse-checkout disable >/dev/null 2>&1; then
            _narrow_warn "restored the full checkout"
        else
            _narrow_warn "COULD NOT RESTORE the checkout — the installation is incomplete."
            _narrow_warn "run: git -C $target sparse-checkout disable"
        fi
    }

    if [ -z "$target" ]; then _narrow_warn "no target directory given; skipping"; return 0; fi
    if [ ! -d "$target" ]; then _narrow_warn "target $target does not exist; skipping"; return 0; fi
    if ! git -C "$target" rev-parse --git-dir >/dev/null 2>&1; then
        _narrow_warn "target $target is not a git repository; skipping"; return 0
    fi

    # Reconcile against the CURRENT allowlist, not just "is it sparse at all".
    desired="$(printf '%s\n' "${keep_dirs[@]}" | LC_ALL=C sort)"
    current="$(git -C "$target" sparse-checkout list 2>/dev/null | LC_ALL=C sort || true)"
    if [ -n "$current" ] && [ "$current" = "$desired" ]; then
        echo "  checkout already narrowed ($excluded_label excluded)"
        return 0
    fi

    # Probe for sparse-checkout support. `-h`, not `--help`: `git help` may launch
    # a browser under help.format=web. Match the message for an unknown subcommand.
    probe="$(git -C "$target" sparse-checkout -h 2>&1 || true)"
    if [[ "$probe" == *"is not a git command"* || -z "$probe" ]]; then
        _narrow_warn "this git has no sparse-checkout support; keeping the full checkout"
        return 0
    fi

    # Uncommitted work inside an excluded subtree would be discarded: refuse.
    dirty="$(git -C "$target" status --porcelain 2>/dev/null || true)"
    if [ -n "$dirty" ]; then
        _narrow_warn "working tree has uncommitted changes; keeping the full checkout"
        return 0
    fi

    # Not "set --cone": that flag needs git 2.35, and an older git takes it as a
    # pattern, exits 0 and drops every root file. "init --cone" works from 2.25.
    if ! git -C "$target" sparse-checkout init --cone >/dev/null 2>&1 ||
        ! git -C "$target" sparse-checkout set "${keep_dirs[@]}" >/dev/null 2>&1; then
        _narrow_warn "could not apply the sparse checkout"
        _narrow_restore
        return 0
    fi

    # Verify VERSION and every kept directory that exists at HEAD before claiming
    # success.
    missing=""
    if git -C "$target" cat-file -e "HEAD:VERSION" 2>/dev/null; then
        [ -f "$target/VERSION" ] || missing=" VERSION"
    fi
    for dir in "${keep_dirs[@]}"; do
        if git -C "$target" cat-file -e "HEAD:$dir" 2>/dev/null; then
            [ -d "$target/$dir" ] || missing="$missing $dir"
        fi
    done

    if [ -n "$missing" ]; then
        _narrow_warn "sparse checkout left these paths missing:$missing"
        _narrow_restore
        return 0
    fi

    echo "  narrowed checkout ($excluded_label excluded)"
    return 0
}
narrow_checkout "$AI_SPECS_HOME" || true

# Nothing in lib/ is chmod-ed, and neither is bin/ai-specs any more: those files
# are committed 100644 and touching their modes makes git report mode-only dirt,
# which breaks later update runs. The entry is the installed binary below, and it
# gets its executable bit when it is installed.
# Bundled skill scripts (shipped to projects via init)
chmod +x "$AI_SPECS_HOME/bundled-skills/skill-sync/assets/"*.sh 2>/dev/null || true
chmod +x "$AI_SPECS_HOME/bundled-skills/skill-sync/assets/"*.py 2>/dev/null || true

# 2. Install the entrypoint as the compiled binary (GO-20 U1b-2b).
#
#    The checkout above stays the data home: the trust anchor (the committed
#    digests), the catalogue and the still-shell verbs. What changes is the
#    ENTRY — a real compiled file at $INSTALL_BIN/ai-specs instead of a symlink
#    into the checkout. A verified release asset wins; a local `go build` is the
#    fallback; either way the bytes land atomically, so a failure never leaves a
#    broken or unverified entry behind.
VERSION="$(cat "$AI_SPECS_HOME/VERSION" 2>/dev/null || true)"
if [ -z "$VERSION" ]; then
    echo -e "${RED}error: cannot read $AI_SPECS_HOME/VERSION${NC}" >&2
    echo "  The checkout at $AI_SPECS_HOME is incomplete, or ref $AI_SPECS_REF has no VERSION file." >&2
    echo "  Restore every file with: git -C $AI_SPECS_HOME sparse-checkout disable" >&2
    echo "  Then re-run the installer." >&2
    exit 1
fi
echo -e "${YELLOW}[2/2]${NC} Installing the entrypoint"

_platform_asset() {
    case "$(uname -s)" in
        Darwin) _asset_os="darwin" ;;
        Linux)  _asset_os="linux" ;;
        *)      return 1 ;;
    esac
    case "$(uname -m)" in
        arm64|aarch64) _asset_arch="arm64" ;;
        x86_64|amd64)  _asset_arch="amd64" ;;
        *)             return 1 ;;
    esac
    printf 'ai-specs-%s-%s' "$_asset_os" "$_asset_arch"
}

_release_base() {
    if [ -n "${AI_SPECS_RELEASE_BASE:-}" ]; then
        printf '%s' "$AI_SPECS_RELEASE_BASE"
    else
        printf 'https://github.com/parada1104/ai-specs-cli/releases/download/v%s' "$VERSION"
    fi
}

_sha256_of() {
    if command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    elif command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    else
        return 1
    fi
}

mkdir -p "$INSTALL_BIN"
ENTRY_TMP="$(mktemp "$INSTALL_BIN/.ai-specs.install.XXXXXX")"
ENTRY_READY=0

# Verify BEFORE installing: the network supplies only bytes, the checkout
# supplies the expected digest. No committed digest means no download is used.
ASSET="$(_platform_asset || true)"
TRUST_ROOT="${AI_SPECS_TRUST_ROOT_FILE:-$AI_SPECS_HOME/bin/SHA256SUMS}"
NO_HASH_TOOL=""
if ! command -v shasum >/dev/null 2>&1 && ! command -v sha256sum >/dev/null 2>&1; then
    NO_HASH_TOOL="neither shasum nor sha256sum is installed, so the release download cannot be verified"
    echo -e "${YELLOW}warning:${NC} $NO_HASH_TOOL" >&2
fi
if [ -z "$NO_HASH_TOOL" ] && [ -n "$ASSET" ] && [ -f "$TRUST_ROOT" ] && command -v curl >/dev/null 2>&1; then
    EXPECTED="$(awk -v asset="$ASSET" '$1 !~ /^#/ && $2 == asset { print $1 }' "$TRUST_ROOT" | head -n 1)"
    if [ -n "$EXPECTED" ] && curl -fsSL "$(_release_base)/$ASSET" -o "$ENTRY_TMP"; then
        GOT="$(_sha256_of "$ENTRY_TMP" || true)"
        if [ -n "$GOT" ] && [ "$GOT" = "$EXPECTED" ]; then
            ENTRY_READY=1
            echo "  verified release asset: $ASSET"
        else
            echo -e "${YELLOW}warning:${NC} $ASSET did not match the committed digest; discarding the download" >&2
        fi
    fi
fi

if [ "$ENTRY_READY" -ne 1 ] && command -v go >/dev/null 2>&1; then
    echo "  no verified asset for this platform; building locally with go"
    if (cd "$AI_SPECS_HOME" && go build -trimpath -buildvcs=false -o "$ENTRY_TMP" ./cmd/ai-specs); then
        ENTRY_READY=1
    fi
fi

if [ "$ENTRY_READY" -ne 1 ]; then
    rm -f "$ENTRY_TMP"
    echo -e "${RED}error: could not install the ai-specs binary${NC}" >&2
    echo "  No verifiable release asset for this platform and no usable Go toolchain." >&2
    if [ -n "$NO_HASH_TOOL" ]; then
        echo "  $NO_HASH_TOOL: install one of them and re-run." >&2
    fi
    echo "  Install Go (https://go.dev/dl) and re-run, or point AI_SPECS_RELEASE_BASE at a mirror." >&2
    exit 1
fi

chmod 0755 "$ENTRY_TMP"
mv -f "$ENTRY_TMP" "$INSTALL_BIN/ai-specs"

# GO-20 U2e: the repo launcher bin/ai-specs execs $AI_SPECS_HOME/dist/ai-specs;
# this is an addition to the U1b-2b install plan. The source is the SAME verified
# file that just became the entry (never a rebuild), and the copy is loud: a
# failed write names the path and aborts the install.
# Canonicalize the HOME DIRECTORY (D-U2e-1), never the binary, so a symlinked
# home still receives dist/ under its real directory.
DIST_HOME="$(cd -P "$AI_SPECS_HOME" 2>/dev/null && pwd -P)" || DIST_HOME="$AI_SPECS_HOME"
DIST_BIN="$DIST_HOME/dist/ai-specs"
if ! mkdir -p "$DIST_HOME/dist"; then
    echo -e "${RED}error: could not create $DIST_HOME/dist${NC}" >&2
    exit 1
fi
if ! cp "$INSTALL_BIN/ai-specs" "$DIST_BIN"; then
    echo -e "${RED}error: could not copy the installed binary to $DIST_BIN${NC}" >&2
    exit 1
fi
if ! chmod 0755 "$DIST_BIN"; then
    echo -e "${RED}error: could not make $DIST_BIN executable${NC}" >&2
    exit 1
fi

# Bind the launcher-copy stamp to the exact bytes that were just placed:
# "<version> <sha256> <size>:<mtime>:<ctime>:<inode>", the same format
# bin/ai-specs writes and verifies (JD-A-005). A fresh install then needs no
# hash on its first run, while a copy replaced later still fails the check.
# A function, never a `case` inside "$(...)": macOS's Bash 3.2 mis-parses that
# and would put shell source in the stamp while still exiting 0.
_dist_cache_key() {
    # The ctime and the inode are what a user cannot restore with utime: any
    # write, rename or chmod moves the ctime, and size+mtime alone cannot tell
    # swapped bytes of equal length apart.
    case "$(uname -s)" in
        Darwin) stat -f '%z:%m:%c:%i' "$1" 2>/dev/null || true ;;
        *)      stat -c '%s:%Y:%Z:%i' "$1" 2>/dev/null || true ;;
    esac
}
DIST_KEY="$(_dist_cache_key "$DIST_BIN")"
DIST_DIGEST="$(_sha256_of "$DIST_BIN" || true)"
if [ -n "$DIST_KEY" ] && [ -n "$DIST_DIGEST" ]; then
    printf '%s %s %s\n' "$VERSION" "$DIST_DIGEST" "$DIST_KEY" > "$DIST_HOME/dist/VERSION" || {
        echo -e "${RED}error: could not record $DIST_HOME/dist/VERSION${NC}" >&2
        exit 1
    }
fi

echo ""
echo -e "${GREEN}✓ Installed ai-specs $VERSION${NC}"
echo ""

if ! echo ":$PATH:" | grep -q ":$INSTALL_BIN:"; then
    echo -e "${YELLOW}note:${NC} $INSTALL_BIN is not in your PATH. Add this to your shell rc:"
    echo -e "  ${BOLD}export PATH=\"$INSTALL_BIN:\$PATH\"${NC}"
    echo ""
fi

# 3. The global ai-specs skill (`ai-specs setup`). Nothing here may fail the
#    install, and a binary from before the verb is left alone.
_machine_setup() {
    [ "${AI_SPECS_NO_SETUP:-}" != 1 ] || return 0
    "$INSTALL_BIN/ai-specs" setup --help 2>/dev/null | grep -q 'ai-specs setup' || return 0
    if [ -f "$AI_SPECS_HOME/setup.json" ]; then
        AI_SPECS_HOME="$AI_SPECS_HOME" "$INSTALL_BIN/ai-specs" setup --refresh
    # `curl | bash` has the script on stdin, so the answers come from /dev/tty.
    elif [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
        AI_SPECS_HOME="$AI_SPECS_HOME" "$INSTALL_BIN/ai-specs" setup </dev/tty
    else
        echo -e "Add the ai-specs skill to your coding agents: ${BOLD}ai-specs setup${NC}"
    fi
}
_machine_setup || echo -e "${YELLOW}warning:${NC} the ai-specs skill was not set up; run: ai-specs setup" >&2
echo ""

echo -e "Test it:             ${BOLD}ai-specs version${NC}"
echo -e "Bootstrap a project: ${BOLD}cd <your-project> && ai-specs init${NC}"
echo -e "Then:                ${BOLD}ai-specs sync${NC}"
