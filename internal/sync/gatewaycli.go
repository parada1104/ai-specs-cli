package sync

// Managed CLI servers in the gateway (odd/tasks/gateway-vault-mount.md T1,
// S1-S3, L3): a stdio server whose command is the bare `ai-specs` — the
// vault-canonical recipe's `ai-specs mcp vault-fs` and the general pattern of
// host CLI binaries — is kind "managed CLI", not portable. Inside the
// dockerized MetaMCP it can only run from the verified linux CLI artifact of
// the running version (mounted ro at /usr/local/bin/ai-specs); a vault-fs
// server additionally needs its CANONICAL_VAULT_PATH directory mounted rw at
// the same path (rw because the filesystem MCP server writes the vault's
// notes — internal/cli/mcp_vaultfs.go execs the pinned filesystem server over
// that directory). Registration command stays `ai-specs` unchanged.
//
// This file also derives the mounts `ai-specs gateway up` writes into the
// compose (GatewayProjectMounts, used by internal/gateway, which already
// imports this package — the artifact verification/download itself lives in
// internal/upgrade so both sides share it without an import cycle).

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/upgrade"
)

// managedCLITarget is where the verified linux CLI artifact mounts inside the
// MetaMCP image (on its PATH), read-only.
const managedCLITarget = "/usr/local/bin/ai-specs"

// GatewayVolumeMount is one compose volume the current project needs in the
// CLI-managed container gateway: Source (host) mounted at Target (container
// path) with Mode ("ro"/"rw"), plus the `#` comment the compose carries.
type GatewayVolumeMount struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Mode    string `json:"mode"`
	Comment string `json:"comment,omitempty"`
}

// gatewayContainerCLIArch is the linux arch of this host, matching the
// compose platform the gateway writes.
func gatewayContainerCLIArch() string {
	if _, arch := provider.DetectPlatform(nil, nil); arch != "" {
		return arch
	}
	return runtime.GOARCH
}

// gatewayIsVaultFSArgs reports the `mcp vault-fs` invocation (extra args are
// ignored by the verb, like the retired wrapper script).
func gatewayIsVaultFSArgs(args []string) bool {
	return len(args) >= 2 && args[0] == "mcp" && args[1] == "vault-fs"
}

// gatewayVaultDirProblem validates the registered CANONICAL_VAULT_PATH of a
// vault-fs server (resolved env): it must be an absolute existing directory
// whose path can be written unescaped into the compose mount line — equal
// to its filepath.Clean form (no `..`, redundant separators or trailing
// slash) and free of `:`, `#`, CR/LF and leading/trailing whitespace (spaces
// inside the path are fine). Mounted at the same path inside the container
// so the registered env stays valid. "" means usable; otherwise the problem
// naming the path/mount and why.
// gatewayVaultPath is the registered CANONICAL_VAULT_PATH with one trailing
// slash dropped, so "/vault/" and "/vault" mount the same directory; every
// other unclean form (.., doubled separators) is still refused.
func gatewayVaultPath(env map[string]string) string {
	vault := env["CANONICAL_VAULT_PATH"]
	if len(vault) > 1 && strings.HasSuffix(vault, "/") && !strings.HasSuffix(vault, "//") {
		vault = strings.TrimSuffix(vault, "/")
	}
	return vault
}

func gatewayVaultDirProblem(env map[string]string) string {
	vault := gatewayVaultPath(env)
	if vault == "" {
		return "vault mount: CANONICAL_VAULT_PATH is not set in the server env (an absolute vault directory is mounted at the same path inside the container)"
	}
	mount := "- " + vault + ":" + vault + ":rw"
	if !filepath.IsAbs(vault) {
		return fmt.Sprintf("vault mount %s is not an absolute path", mount)
	}
	if vault == "/" {
		return fmt.Sprintf("vault mount %s would mount the filesystem root read-write into the container", mount)
	}
	if strings.TrimSpace(vault) != vault {
		return fmt.Sprintf("vault mount %s has leading or trailing whitespace", mount)
	}
	if filepath.Clean(vault) != vault {
		return fmt.Sprintf("vault mount %s is not a clean path (it must equal its cleaned form, without .., redundant separators or a trailing slash)", mount)
	}
	if strings.ContainsAny(vault, ":#\n\r") {
		return fmt.Sprintf("vault mount %s contains ':', '#' or a newline, which cannot be written unescaped into the compose file", mount)
	}
	if info, err := os.Stat(vault); err != nil || !info.IsDir() {
		return fmt.Sprintf("vault directory %s for mount %s does not exist", vault, mount)
	}
	return ""
}

// gatewayManagedCLIContainerReason is the container-runtime hold reason for a
// managed CLI server, or "" when it may register: the verified linux artifact
// must exist and both mount lines (CLI ro, plus vault rw for vault-fs) must
// be in the generated compose. Every reason names the mount(s) it needs and
// the `ai-specs gateway up` remedy.
func gatewayManagedCLIContainerReason(args []string, env map[string]string, home string) string {
	arch := gatewayContainerCLIArch()
	path, perr := upgrade.ContainerCLIPath(home, arch)
	remedy := "; stop the gateway and rerun ai-specs gateway up"
	if perr != nil {
		return perr.Error() + remedy
	}
	cliMount := "- " + path + ":" + managedCLITarget + ":ro"
	if _, err := upgrade.ContainerCLIArtifact(home, arch); err != nil {
		return err.Error() + fmt.Sprintf("; mount %s", cliMount) + remedy
	}
	type expectedMount struct {
		source, target, mode, text string
	}
	mounts := []expectedMount{{path, managedCLITarget, "ro", cliMount}}
	if gatewayIsVaultFSArgs(args) {
		if problem := gatewayVaultDirProblem(env); problem != "" {
			return problem + remedy
		}
		vault := gatewayVaultPath(env)
		mounts = append(mounts, expectedMount{vault, vault, "rw", "- " + vault + ":" + vault + ":rw"})
	}
	composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
	for _, mount := range mounts {
		if !ComposeHasMount(composePath, mount.source, mount.target, mount.mode) {
			return fmt.Sprintf("compose %s does not contain the mount %s%s", composePath, mount.text, remedy)
		}
	}
	return ""
}

// GatewayProjectMounts derives the compose volumes the current
// project's managed CLI servers need under runtime "container": the verified
// linux CLI artifact (its cache path for the running version; existence is
// enforced by gateway up's install step and by sync's hold check) and, for
// `mcp vault-fs` servers, the CANONICAL_VAULT_PATH directory validated as an
// absolute existing directory. hasManagedCLI is false for a project with no
// bare-`ai-specs` stdio server, which then gets a byte-identical compose and
// no extra calls. Mounts are deduplicated in manifest order.
//
// The server set is the same merged set sync registers
// (MaterializeRecipes: manifest [mcp.*] plus BuildRecipeMCP recipe presets,
// including the vaultMCPPresetConfig rewrite), so a project that only
// enables [recipes.vault-canonical-store] still gets its mounts; env values
// resolve through gatewayResolvedEnv, the registration resolver, so the
// mount source equals the registered CANONICAL_VAULT_PATH. When the home
// carries no catalog on disk there are no presets to merge and the manifest
// set already is the merged set.
func GatewayProjectMounts(root, home string) (mounts []GatewayVolumeMount, hasManagedCLI bool, err error) {
	manifest, err := loadMaterializeManifest(materializeManifestPath(root))
	if err != nil {
		return nil, false, err
	}
	manifestMCP := mcpReadServers(manifest)
	servers := manifestMCP
	catalogDir := filepath.Join(home, "catalog", "recipes")
	if _, statErr := os.Stat(catalogDir); statErr == nil {
		recipes := loadMaterializeRecipes(manifest)
		enabled := make([]materializeRecipe, 0, len(recipes))
		for _, recipe := range recipes {
			if recipe.Enabled {
				enabled = append(enabled, recipe)
			}
		}
		// nil home: provider markers ({dep:jinna}) are not resolved, so deriving
		// mounts never runs a provider binary. A recipe that cannot be read
		// leaves the manifest set (sync already reports that manifest).
		if merged, berr := BuildRecipeMCPFor(catalogDir, materializeRecipeIDs(enabled), manifest, manifestMCP, nil, io.Discard); berr == nil {
			servers = merged
		}
	}
	arch := gatewayContainerCLIArch()
	seen := map[string]bool{}
	warned := map[string]bool{}
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			continue
		}
		command := gatewayObjString(cfg, "command")
		if gatewayServerKind(command) != gatewayKindManagedCLI {
			continue
		}
		// An HTTP-shaped entry never launches a stdio command.
		if url := gatewayObjString(cfg, "url"); url != "" && mcpIsHTTPType(gatewayObjString(cfg, "type")) {
			continue
		}
		hasManagedCLI = true
		path, perr := upgrade.ContainerCLIPath(home, arch)
		if perr != nil {
			return nil, true, perr
		}
		cliLine := path + ":" + managedCLITarget + ":ro"
		if !seen[cliLine] {
			seen[cliLine] = true
			mounts = append(mounts, GatewayVolumeMount{
				Source:  path,
				Target:  managedCLITarget,
				Mode:    "ro",
				Comment: fmt.Sprintf("%s: verified linux-%s managed CLI artifact mounted at %s so the container can run the registered `ai-specs` command", path, arch, managedCLITarget),
			})
		}
		args := gatewayStringList(gatewayObjValue(cfg, "args"))
		if !gatewayIsVaultFSArgs(args) {
			continue
		}
		env := gatewayResolvedEnv(gatewayObjValue(cfg, "env"), gatewayObjValue(cfg, "env_optional"), root, io.Discard, warned, nil)
		if problem := gatewayVaultDirProblem(env); problem != "" {
			return nil, true, fmt.Errorf("%s", problem)
		}
		vault := gatewayVaultPath(env)
		vaultLine := vault + ":" + vault + ":rw"
		if !seen[vaultLine] {
			seen[vaultLine] = true
			mounts = append(mounts, GatewayVolumeMount{
				Source:  vault,
				Target:  vault,
				Mode:    "rw",
				Comment: fmt.Sprintf("%s: vault directory mounted read-write at the same path so the vault-fs server can write its notes", vault),
			})
		}
	}
	return mounts, hasManagedCLI, nil
}
