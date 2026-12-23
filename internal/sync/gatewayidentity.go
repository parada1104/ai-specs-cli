package sync

// The gateway names everything after the project slug, so two projects can want
// the same rows. The description of each row therefore also records which
// project wrote it, as hashes: other gateway users can read descriptions.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const gatewayNoOrigin = "-"

var (
	// The identity is absent on rows written by a release without it.
	gatewayMarkerRe = regexp.MustCompile(`^` + gatewayOwnerPrefix + `([a-z0-9_-]+)(?: root=([0-9a-f]{16}) origin=([0-9a-f]{16}|-))?$`)
	gatewaySCPRe    = regexp.MustCompile(`^([^/:]{2,}):(.*)$`)
)

type gatewayIdentity struct{ root, origin string }

// gatewayProjectIdentity identifies the project at root: where its repository
// lives, shared by linked worktrees, and where it was cloned from, shared by
// clones. Without git only the first is known.
func gatewayProjectIdentity(root string) gatewayIdentity {
	root = onDiskPath(evalSymlinksOrClean(root))
	holder, rel, origin := root, ".", gatewayNoOrigin
	top := gatewayGit(root, "rev-parse", "--show-toplevel")
	commonDir := gatewayGit(root, "rev-parse", "--git-common-dir")
	if top != "" && commonDir != "" {
		if !filepath.IsAbs(commonDir) {
			commonDir = filepath.Join(root, commonDir)
		}
		commonDir = onDiskPath(evalSymlinksOrClean(commonDir))
		// git's own answer, not a comparison of two spellings of the path.
		rel = filepath.Clean(gatewayGit(root, "rev-parse", "--show-prefix"))
		// A git dir that is not named .git (a submodule's, a bare repository's)
		// shares its parent with unrelated ones, so it stands for itself.
		holder = commonDir
		if filepath.Base(commonDir) == ".git" {
			holder = filepath.Dir(commonDir)
		}
		if raw := gatewayGit(root, "remote", "get-url", "origin"); raw != "" {
			origin = gatewayHash(gatewayNormalizeOrigin(raw, top) + "\n" + filepath.ToSlash(rel))
		}
	}
	return gatewayIdentity{root: gatewayHash(filepath.Join(holder, rel)), origin: origin}
}

// onDiskPath spells an existing path as the disk does. macOS opens ~/Demo as
// ~/demo too, and one folder must give one identity. A part that cannot be
// listed stays as it is.
func onDiskPath(path string) string {
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	name := filepath.Base(path)
	parent = onDiskPath(parent)
	entries, err := os.ReadDir(parent)
	if err != nil || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name }) {
		return filepath.Join(parent, name)
	}
	if want, err := os.Lstat(filepath.Join(parent, name)); err == nil {
		for _, entry := range entries {
			if got, err := entry.Info(); err == nil && os.SameFile(want, got) {
				return filepath.Join(parent, entry.Name())
			}
		}
	}
	return filepath.Join(parent, name)
}

// gatewayGit answers "" when git fails. A git hook that runs sync exports GIT_DIR
// and similar, which would describe the hook's repository instead of root's.
func gatewayGit(root string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_")
	})
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// gatewayNormalizeOrigin makes the ways of writing one remote compare equal. A
// local path is resolved against top, so "../repo.git" in two places differs.
func gatewayNormalizeOrigin(raw, top string) string {
	host, path := "", raw
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil {
			host, path = u.Host, u.Path
			if port := u.Port(); port != "" && port == map[string]string{"ssh": "22", "https": "443", "http": "80"}[u.Scheme] {
				host = u.Hostname()
			}
		}
	} else if m := gatewaySCPRe.FindStringSubmatch(raw); m != nil {
		host, path = m[1][strings.LastIndex(m[1], "@")+1:], m[2]
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(top, path)
	}
	path = strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(path, "/"), ".git"), "/")
	if host == "" {
		return path
	}
	return strings.ToLower(host) + "/" + strings.TrimPrefix(path, "/")
}

func gatewayHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:16]
}

// sameProject reports whether a row stamped with other belongs to this project.
// Two known origins decide by themselves: a path can be reused by another
// project, or be the same on two machines that share a gateway.
func (id gatewayIdentity) sameProject(other gatewayIdentity) bool {
	if id.origin != gatewayNoOrigin && other.origin != gatewayNoOrigin {
		return id.origin == other.origin
	}
	return id.root == other.root
}

// restamps reports whether a row of this project must be written again: it has no
// identity, or lacks the origin we know. Any other difference stays, or two
// clones would rewrite the row in turns.
func (id gatewayIdentity) restamps(stored gatewayIdentity) bool {
	return stored.root == "" || stored.origin == gatewayNoOrigin && id.origin != gatewayNoOrigin
}

// gatewayStampedMarker is the description of a server this project owns.
func gatewayStampedMarker(slug string, id gatewayIdentity) string {
	return gatewayOwnerMarker(slug) + " root=" + id.root + " origin=" + id.origin
}

// gatewayParseMarker reads a description. ok is false for a row ai-specs did not
// write; a zero identity is a row written by a release without one.
func gatewayParseMarker(description string) (slug string, id gatewayIdentity, ok bool) {
	m := gatewayMarkerRe.FindStringSubmatch(description)
	if m == nil {
		return "", gatewayIdentity{}, false
	}
	return m[1], gatewayIdentity{root: m[2], origin: m[3]}, true
}

// gatewaySlugTaken lists the servers another project stamped with slug.
func gatewaySlugTaken(servers []metamcpServer, slug string, id gatewayIdentity) []string {
	var taken []string
	for _, server := range servers {
		owner, other, ok := gatewayParseMarker(server.Description)
		if ok && owner == slug && other.root != "" && !id.sameProject(other) {
			taken = append(taken, server.Name)
		}
	}
	return taken
}

// GatewayNameTakenMessage and GatewayNameTakenFix are what sync and doctor say
// when the project name belongs to another project in the gateway.
func GatewayNameTakenMessage(slug string) string {
	return fmt.Sprintf("mcp-gateway: project name %q: another project already uses that name in this gateway", slug)
}

// GatewayNameTakenFix lists the ways out.
func GatewayNameTakenFix(taken []string) string {
	return fmt.Sprintf("set a different [project].name in ai-specs/ai-specs.toml and sync again; or, if nobody else uses that name any more (this project was moved or changed its origin, or the other one was renamed or removed), delete these servers in MetaMCP and sync again: %s", strings.Join(taken, ", "))
}
