package gateway

// What the container install needs, checked before anything is written,
// installed or pulled, with one message per cause.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"ai-specs.dev/ai-specs/internal/sync"
)

// hostArch is the fallback when the Docker server does not name its own.
var hostArch = runtime.GOARCH

// upPreflight is Up's call to Preflight, a seam for the fake docker runners.
var upPreflight = Preflight

// Preflight checks Docker, Compose v2, the daemon and the pinned image's
// architecture. It does nothing for a runtime other than container.
func Preflight(ctx context.Context, info Info, opts Options) error {
	if info.Runtime != "" && info.Runtime != "container" {
		return nil
	}
	run := opts.runner()
	if err := run(ctx, "docker", []string{"compose", "version"}, io.Discard, io.Discard); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("mcp-gateway: docker is not installed; install Docker with Compose v2, then run `ai-specs gateway up` again")
		}
		return fmt.Errorf("mcp-gateway: Docker Compose v2 is missing; install the compose plugin so `docker compose version` works, then run `ai-specs gateway up` again")
	}
	var out, errOut bytes.Buffer
	if err := run(ctx, "docker", []string{"version", "--format", "{{.Server.Arch}}"}, &out, &errOut); err != nil {
		reason, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
		if reason == "" {
			reason = err.Error()
		}
		return fmt.Errorf("mcp-gateway: the Docker daemon does not answer (%s); start Docker, check with `docker version`, then run `ai-specs gateway up` again", reason)
	}
	if effectiveImage(info) != sync.GatewayMetaMCPImage {
		return nil
	}
	arch := strings.TrimSpace(out.String())
	if arch == "" {
		arch = hostArch
	}
	if slices.Contains(sync.GatewayMetaMCPPin.Platforms, arch) {
		return nil
	}
	return fmt.Errorf("mcp-gateway: the pinned MetaMCP image has no %s build yet (published: linux/%s); your Docker is fine. "+
		"Either build the image from the fork with `docker build -t metamcp:local %s.git#%s` and set [recipes.mcp-gateway.config] image = \"metamcp:local\", "+
		"or set [recipes.mcp-gateway.config] runtime = \"local\"; then run `ai-specs gateway up` again",
		arch, strings.Join(sync.GatewayMetaMCPPin.Platforms, ", linux/"), sync.GatewayMetaMCPRepo, sync.GatewayMetaMCPCommit)
}
