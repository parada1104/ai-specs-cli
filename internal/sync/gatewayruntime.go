package sync

// Explicit gateway runtime (odd/tasks/gateway-container-modes.md S2,S6,S7,
// L6): where the MetaMCP gateway runs decides which stdio servers may register
// in it. The per-server-kind matrix below is applied at registration time:
// an incompatible server is held (never created/updated, an existing owned
// registration left untouched) with a warning naming server, kind and runtime.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/toml"
)

// GatewayImagePin names one published MetaMCP image.
type GatewayImagePin struct {
	Repository string
	Tag        string
	// Digest is the manifest list's sha256:..., empty to pin by tag only
	// (`docker buildx imagetools inspect`).
	Digest string
	// Platforms are the linux architectures the manifest list publishes.
	Platforms []string
}

// Ref renders repository:tag, plus @digest when one is set.
func (p GatewayImagePin) Ref() string {
	ref := p.Repository + ":" + p.Tag
	if p.Digest != "" {
		ref += "@" + p.Digest
	}
	return ref
}

// GatewayMetaMCPPin is the single pin for the CLI-managed MetaMCP image (public
// fork carrying server-side RFC 9728 discovery, 5xx candidate fallback,
// WWW-Authenticate resource_metadata parsing, runtime 401 refresh, pool
// recovery, OAuth UI, and in-process introspection fixes). A new release of the
// fork only changes these four values.
var GatewayMetaMCPPin = GatewayImagePin{
	Repository: "ghcr.io/parada1104/metamcp",
	Tag:        "2.6.0",
	Digest:     "sha256:0b1f6d00f8403f462ff57701bd9ca85ffb351aea47f6c46dfda16cc609535d6f",
	Platforms:  []string{"amd64", "arm64"},
}

// GatewayMetaMCPImage is the pinned image reference.
var GatewayMetaMCPImage = GatewayMetaMCPPin.Ref()

// runtime "local" installs this commit of the fork, which is newer than the image:
// it keeps the backend on loopback, and that runtime must never lack it. In the
// container the backend's port is not published.
const (
	GatewayMetaMCPRepo   = "https://github.com/parada1104/metamcp"
	GatewayMetaMCPCommit = "664d234312f2d97c1607237fa821d70978242393"
)

// gatewayImageRuntimes are the commands the pinned MetaMCP image ships (probed
// with `docker run --rm --entrypoint sh <image> -c 'command -v ...'`): the
// image has node/npx/npm/uv/uvx/python3, but no docker CLI and no socket.
var gatewayImageRuntimes = []string{"node", "npx", "npm", "uv", "uvx", "python3"}

const (
	gatewayRuntimeLocal     = "local"
	gatewayRuntimeContainer = "container"
	gatewayRuntimeRemote    = "remote"

	gatewayKindHostBinary = "host binary"
	gatewayKindDockerRun  = "docker run"
	gatewayKindPortable   = "portable"
	// gatewayKindManagedCLI is a bare `ai-specs` stdio command: the CLI serves
	// it itself (e.g. `mcp vault-fs`), so under container it runs from the
	// verified linux CLI artifact, not from the image (gatewaycli.go).
	gatewayKindManagedCLI = "managed CLI"
)

// gatewayLookPath is the PATH seam local mode consults for bare commands.
var gatewayLookPath = exec.LookPath

// gatewayRuntimeValue resolves the declared runtime, defaulting to the safe
// container mode (it refuses host paths it cannot mount).
func gatewayRuntimeValue(cfg *toml.Table) string {
	if value := gatewayConfigString(cfg, "runtime"); value != "" {
		return value
	}
	return gatewayRuntimeContainer
}

// gatewayImageValue resolves the effective MetaMCP image: the trimmed
// config.image when set, otherwise the pin (S9/L10).
func gatewayImageValue(cfg *toml.Table) string {
	if value := strings.TrimSpace(gatewayConfigString(cfg, "image")); value != "" {
		return value
	}
	return GatewayMetaMCPImage
}

// gatewayHomeDir normalizes the CLI home the compose and the managed cache
// live under: explicit home first, then $AI_SPECS_HOME, then ~/.ai-specs.
func gatewayHomeDir(home string) string {
	if home != "" {
		return home
	}
	if env := os.Getenv("AI_SPECS_HOME"); env != "" {
		return env
	}
	if userHome, err := os.UserHomeDir(); err == nil {
		return filepath.Join(userHome, ".ai-specs")
	}
	return ".ai-specs"
}

// gatewayServerKind classifies a stdio command: a path separator means a host
// binary, bare docker means docker run, bare ai-specs is the managed CLI,
// any other bare name is portable.
func gatewayServerKind(command string) string {
	if strings.ContainsAny(command, `/\`) {
		return gatewayKindHostBinary
	}
	if command == "docker" {
		return gatewayKindDockerRun
	}
	if command == "ai-specs" {
		return gatewayKindManagedCLI
	}
	return gatewayKindPortable
}

// gatewayContainerArch derives the container arch from a managed host command
// (<tag>/<os>-<arch>/<binary>), falling back to the host arch.
func gatewayContainerArch(hostCommand string) string {
	target := filepath.Base(filepath.Dir(hostCommand))
	if dash := strings.LastIndex(target, "-"); dash >= 0 && dash < len(target)-1 {
		return target[dash+1:]
	}
	if _, arch := provider.DetectPlatform(nil, nil); arch != "" {
		return arch
	}
	return ""
}

// gatewayServerIncompatible returns "" when the server may register under the
// runtime, or the reason it is held. HTTP servers never reach this (compatible
// everywhere); home is the resolved CLI home for the compose/cache checks.
func gatewayServerIncompatible(runtime, kind, command, home string) string {
	switch runtime {
	case gatewayRuntimeLocal:
		switch kind {
		case gatewayKindHostBinary:
			if info, err := os.Stat(command); err != nil || info.IsDir() {
				return fmt.Sprintf("host binary %s does not exist on disk", command)
			}
		default:
			if _, err := gatewayLookPath(command); err != nil {
				return fmt.Sprintf("%s is not on PATH", command)
			}
		}
	case gatewayRuntimeContainer:
		switch kind {
		case gatewayKindHostBinary:
			linux, err := provider.ContainerArtifact(command, &home, gatewayContainerArch(command))
			if err != nil {
				return err.Error()
			}
			mount := "- " + linux + ":" + command + ":ro"
			composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
			if !ComposeHasMount(composePath, linux, command, "ro") {
				return fmt.Sprintf("compose %s does not contain the mount %s; stop the gateway and rerun ai-specs gateway up", composePath, mount)
			}
		case gatewayKindDockerRun:
			return "docker run is not possible inside the MetaMCP image (no docker CLI, no socket)"
		default:
			for _, runtimeBin := range gatewayImageRuntimes {
				if command == runtimeBin {
					return ""
				}
			}
			return fmt.Sprintf("%s is not in the MetaMCP image (%s)", command, strings.Join(gatewayImageRuntimes, ", "))
		}
	case gatewayRuntimeRemote:
		if kind == gatewayKindHostBinary {
			return "a host path does not exist on a remote gateway"
		}
	}
	return ""
}
