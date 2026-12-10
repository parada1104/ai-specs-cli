package sync

// Runtime matrix (odd/tasks/gateway-container-modes.md S1-S7, L6): the explicit
// local|container|remote runtime decides, per server kind, whether sync
// registers a server in the managed gateway or holds it (no create/update, an
// existing owned row untouched in the namespace).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/provider"
)

func rtHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("AI_SPECS_HOME", home)
	return home
}

func rtProject(t *testing.T, fake *fakeMetaMCP, config, mcp string) string {
	t.Helper()
	root := t.TempDir()
	writeManaged(t, root, fake, config, mcp)
	return root
}

func rtStdio(command string) string {
	return "\n[mcp.srv]\ncommand = '" + command + "'\n"
}

func rtRuntimeConfig(runtime string) string {
	if runtime == "" {
		return ""
	}
	return "runtime = '" + runtime + "'\n"
}

// rtPathDir swaps the LookPath seam: only the named bare commands resolve.
func rtPathDir(t *testing.T, names ...string) {
	t.Helper()
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	old := gatewayLookPath
	gatewayLookPath = func(file string) (string, error) {
		if allowed[file] {
			return "/stub/" + file, nil
		}
		return "", exec.ErrNotFound
	}
	t.Cleanup(func() { gatewayLookPath = old })
}

const rtTag = "v0.1.0"

// rtHostSetup lays down the managed jinna cache for home: the host binary at
// <tag>/darwin-arm64/jinna and, per linux ("", "bare", "verified"), a linux
// sibling with or without a verified receipt. Returns host and linux paths.
func rtHostSetup(t *testing.T, home, linux string) (string, string) {
	t.Helper()
	root := provider.CacheRoot(&home)
	host := provider.ManagedBinaryPath(root, rtTag, "darwin", "arm64")
	linuxPath := provider.ManagedBinaryPath(root, rtTag, "linux", "arm64")
	for _, path := range []string{host, linuxPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(host, []byte("host-binary\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if linux == "" {
		return host, linuxPath
	}
	content := []byte("linux-binary\n")
	if err := os.WriteFile(linuxPath, content, 0o755); err != nil {
		t.Fatal(err)
	}
	if linux == "verified" {
		sum := sha256.Sum256(content)
		receipt := map[string]any{
			"status":         "verified",
			"repository":     provider.Repository,
			"release_tag":    rtTag,
			"target":         "linux-arm64",
			"binary_sha256":  hex.EncodeToString(sum[:]),
			"archive":        "jinna_v0.1.0_linux_arm64.tar.gz",
			"archive_sha256": strings.Repeat("0", 64),
		}
		raw, err := json.Marshal(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(linuxPath), "install.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return host, linuxPath
}

func rtCompose(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, "metamcp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rtSeedOwned(t *testing.T, fake *fakeMetaMCP, gwName, command string) string {
	t.Helper()
	uuid := fake.seedServer(gwName, managedOwner)
	row := fake.server(gwName)
	row["type"] = "STDIO"
	row["command"] = command
	row["args"] = []any{}
	row["env"] = map[string]any{}
	return uuid
}

func rtAssertRegistered(t *testing.T, fake *fakeMetaMCP, gwName, command string) {
	t.Helper()
	row := fake.server(gwName)
	if row == nil {
		t.Fatalf("server %s was not registered (servers: %v)", gwName, fake.servers)
	}
	if command != "" && row["command"] != command {
		t.Fatalf("server %s command = %v, want %q", gwName, row["command"], command)
	}
}

func rtAssertHeld(t *testing.T, fake *fakeMetaMCP, stderr, gwName, kind, runtime string, subs ...string) {
	t.Helper()
	if fake.server(gwName) != nil {
		t.Fatalf("held server %s was registered: %v", gwName, fake.server(gwName))
	}
	for _, sub := range subs {
		if !strings.Contains(stderr, sub) {
			t.Fatalf("stderr lacks %q:\n%s", sub, stderr)
		}
	}
	if !strings.Contains(stderr, "not registered (an existing registration is left untouched)") {
		t.Fatalf("stderr lacks the held tail:\n%s", stderr)
	}
}

// local: a host binary that exists on disk registers with its host path.
func TestGatewayRuntimeLocalHostBinaryExistsRegisters(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	host, _ := rtHostSetup(t, home, "")
	root := rtProject(t, fake, rtRuntimeConfig("local"), rtStdio(host))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertRegistered(t, fake, "my-app-srv", host)
	if strings.Contains(stderr, "incompatible") {
		t.Fatalf("stderr = %q, want no hold warning", stderr)
	}
}

// local: a missing host binary is held and an existing owned row is neither
// updated nor deleted and stays in the namespace.
func TestGatewayRuntimeLocalHostBinaryMissingHeldKeepsExisting(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	rtHome(t)
	missing := filepath.Join(t.TempDir(), "v0.1.0", "darwin-arm64", "jinna")
	uuid := rtSeedOwned(t, fake, "my-app-srv", missing)
	root := rtProject(t, fake, rtRuntimeConfig("local"), rtStdio(missing))
	_, _, stderr := mustManaged(t, root, fake)
	if fake.server("my-app-srv") == nil {
		t.Fatalf("existing owned row was deleted")
	}
	if fake.count("frontend.mcpServers.delete") != 0 || fake.count("frontend.mcpServers.update") != 0 {
		t.Fatalf("existing row was mutated: %v", fake.calls)
	}
	found := false
	for _, member := range fake.members("my-app") {
		if member == uuid {
			found = true
		}
	}
	if !found {
		t.Fatalf("held existing row left the namespace: %v", fake.members("my-app"))
	}
	for _, sub := range []string{
		`server my-app-srv (host binary "` + missing + `") is incompatible with runtime "local"`,
		"not registered (an existing registration is left untouched)",
	} {
		if !strings.Contains(stderr, sub) {
			t.Fatalf("stderr lacks %q:\n%s", sub, stderr)
		}
	}
}

// local: portable and docker commands must be on PATH.
func TestGatewayRuntimeLocalBareCommandsNeedPath(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		kind    string
	}{
		{"portable", "npx", "portable"},
		{"docker", "docker", "docker run"},
	} {
		t.Run(tc.name+" on PATH registers", func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			rtHome(t)
			rtPathDir(t, tc.command)
			root := rtProject(t, fake, rtRuntimeConfig("local"), rtStdio(tc.command))
			mustManaged(t, root, fake)
			rtAssertRegistered(t, fake, "my-app-srv", tc.command)
		})
		t.Run(tc.name+" missing from PATH held", func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			rtHome(t)
			rtPathDir(t)
			root := rtProject(t, fake, rtRuntimeConfig("local"), rtStdio(tc.command))
			_, _, stderr := mustManaged(t, root, fake)
			rtAssertHeld(t, fake, stderr, "my-app-srv", tc.kind, "local",
				fmt.Sprintf(`server my-app-srv (%s %q) is incompatible with runtime "local"`, tc.kind, tc.command))
		})
	}
}

// container (also the default when runtime is absent): a host binary with a
// verified linux artifact and the exact compose mount line registers with the
// host path unchanged.
func TestGatewayRuntimeContainerHostBinaryVerifiedMountRegisters(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	host, linux := rtHostSetup(t, home, "verified")
	rtCompose(t, home, "services:\n  app:\n    volumes:\n      - "+linux+":"+host+":ro\n")
	root := rtProject(t, fake, "", rtStdio(host))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertRegistered(t, fake, "my-app-srv", host)
	if strings.Contains(stderr, "incompatible") {
		t.Fatalf("stderr = %q, want no hold warning", stderr)
	}
	if cfg := GatewayManagedConfigFor(root); cfg.Runtime != "container" {
		t.Fatalf("absent runtime resolved to %q, want container", cfg.Runtime)
	}
}

// container: a host binary without a linux artifact is held, naming the server,
// kind, runtime and the gateway up remedy.
func TestGatewayRuntimeContainerHostBinaryNoLinuxHeld(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	host, _ := rtHostSetup(t, home, "")
	root := rtProject(t, fake, rtRuntimeConfig("container"), rtStdio(host))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertHeld(t, fake, stderr, "my-app-srv", "host binary", "container",
		fmt.Sprintf(`server my-app-srv (host binary %q) is incompatible with runtime "container"`, host),
		"ai-specs gateway up")
}

// container: a linux artifact without a receipt is held.
func TestGatewayRuntimeContainerArtifactWithoutReceiptHeld(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	host, _ := rtHostSetup(t, home, "bare")
	rtCompose(t, home, "services: {}\n")
	root := rtProject(t, fake, rtRuntimeConfig("container"), rtStdio(host))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertHeld(t, fake, stderr, "my-app-srv", "host binary", "container", "receipt")
}

// container: a verified artifact whose mount line is missing from the compose
// is held, and the message gives the mount plus the remedy.
func TestGatewayRuntimeContainerComposeMissingMountHeld(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	host, linux := rtHostSetup(t, home, "verified")
	rtCompose(t, home, "services:\n  app:\n    image: x\n")
	root := rtProject(t, fake, rtRuntimeConfig("container"), rtStdio(host))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertHeld(t, fake, stderr, "my-app-srv", "host binary", "container",
		"- "+linux+":"+host+":ro",
		"stop the gateway and rerun ai-specs gateway up")
}

// container: commands the image ships register; others (ai-specs, docker) held.
func TestGatewayRuntimeContainerPortableMatrix(t *testing.T) {
	for _, command := range []string{"npx", "uvx"} {
		t.Run(command+" registers", func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			rtHome(t)
			root := rtProject(t, fake, rtRuntimeConfig("container"), rtStdio(command))
			mustManaged(t, root, fake)
			rtAssertRegistered(t, fake, "my-app-srv", command)
		})
	}
	t.Run("ai-specs held", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		rtHome(t)
		root := rtProject(t, fake, rtRuntimeConfig("container"), rtStdio("ai-specs"))
		_, _, stderr := mustManaged(t, root, fake)
		rtAssertHeld(t, fake, stderr, "my-app-srv", "portable", "container",
			`server my-app-srv (portable "ai-specs") is incompatible with runtime "container"`)
	})
	t.Run("docker run held", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		rtHome(t)
		root := rtProject(t, fake, rtRuntimeConfig("container"), "\n[mcp.srv]\ncommand = 'docker'\nargs = ['run', 'img']\n")
		_, _, stderr := mustManaged(t, root, fake)
		rtAssertHeld(t, fake, stderr, "my-app-srv", "docker run", "container",
			`server my-app-srv (docker run "docker") is incompatible with runtime "container"`)
	})
}

// remote: host binaries held; portable and docker register unchecked (PATH is
// empty, so a PATH check would fail them).
func TestGatewayRuntimeRemoteMatrix(t *testing.T) {
	t.Run("host binary held", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		home := rtHome(t)
		host, _ := rtHostSetup(t, home, "verified")
		root := rtProject(t, fake, rtRuntimeConfig("remote"), rtStdio(host))
		_, _, stderr := mustManaged(t, root, fake)
		rtAssertHeld(t, fake, stderr, "my-app-srv", "host binary", "remote",
			fmt.Sprintf(`server my-app-srv (host binary %q) is incompatible with runtime "remote"`, host))
	})
	for _, tc := range []struct{ name, command string }{
		{"portable unchecked", "ai-specs"},
		{"docker unchecked", "docker"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			rtHome(t)
			rtPathDir(t)
			root := rtProject(t, fake, rtRuntimeConfig("remote"), rtStdio(tc.command))
			mustManaged(t, root, fake)
			rtAssertRegistered(t, fake, "my-app-srv", tc.command)
		})
	}
}

// HTTP servers register the same in every runtime.
func TestGatewayRuntimeHTTPRegistersEverywhere(t *testing.T) {
	for _, runtime := range []string{"local", "container", "remote"} {
		t.Run(runtime, func(t *testing.T) {
			fake := newFakeMetaMCP(t)
			managedEnv(t)
			rtHome(t)
			rtPathDir(t)
			mcp := "\n[mcp.docs]\nurl = 'https://docs.example/mcp'\n"
			root := rtProject(t, fake, rtRuntimeConfig(runtime), mcp)
			mustManaged(t, root, fake)
			row := fake.server("my-app-docs")
			if row == nil || row["type"] != "STREAMABLE_HTTP" || row["url"] != "https://docs.example/mcp" {
				t.Fatalf("http server = %v, want registered", row)
			}
		})
	}
}

// S9: config.image resolves trimmed, defaulting (absent or blank) to the pin.
func TestGatewayManagedConfigImage(t *testing.T) {
	fake := newFakeMetaMCP(t)
	for _, tc := range []struct{ name, config, want string }{
		{"absent defaults to pin", "", GatewayMetaMCPImage},
		{"custom verbatim", "image = 'metamcp:ai-dev-6e8cad1'\n", "metamcp:ai-dev-6e8cad1"},
		{"custom trimmed", "image = '  metamcp:ai-dev-6e8cad1  '\n", "metamcp:ai-dev-6e8cad1"},
		{"blank defaults to pin", "image = '   '\n", GatewayMetaMCPImage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := rtProject(t, fake, tc.config, rtStdio("npx"))
			if cfg := GatewayManagedConfigFor(root); cfg.Image != tc.want {
				t.Fatalf("Image = %q, want %q (cfg=%+v)", cfg.Image, tc.want, cfg)
			}
		})
	}
}

// the exact L6 messages, before any gateway call.
func TestGatewayRuntimeConfigValidation(t *testing.T) {
	t.Run("unknown runtime", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		managedEnv(t)
		root := rtProject(t, fake, "runtime = 'sideways'\n", rtStdio("npx"))
		_, _, _, err := runManaged(t, root, fake)
		want := `mcp-gateway: unknown runtime "sideways" (valid: local, container, remote)`
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if fake.signIns != 0 || len(fake.calls) != 0 {
			t.Fatalf("gateway called before validation")
		}
	})
	t.Run("managed exposes runtime", func(t *testing.T) {
		fake := newFakeMetaMCP(t)
		root := rtProject(t, fake, "runtime = 'local'\n", rtStdio("npx"))
		if cfg := GatewayManagedConfigFor(root); !cfg.Active || cfg.Runtime != "local" {
			t.Fatalf("config = %+v, want active local runtime", cfg)
		}
	})
	t.Run("runtime with endpoint mode", func(t *testing.T) {
		manifest := gatewayManifest(t, "\n[mcp.fs]\ncommand = 'x'\n\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'endpoint'\nprovider = 'composio'\nruntime = 'local'\n")
		merged := mcpReadServers(manifest)
		var stderr strings.Builder
		err := applyGatewayRecipeMCP(merged, manifest, &stderr)
		if err == nil || err.Error() != `mcp-gateway: runtime applies only to mode "managed"` {
			t.Fatalf("error = %v", err)
		}
	})
}
