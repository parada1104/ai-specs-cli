package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	syncpkg "ai-specs.dev/ai-specs/internal/sync"
)

func gwProjectWithNameAndVault(t *testing.T, name, url, vault string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = '" + name + "'\n\n"
	if vault != "" {
		manifest += "[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n" +
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vault + "'\n\n"
	}
	manifest += "[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + url + "'\nauth_env = 'GW_KEY'\nruntime = 'container'\n"
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func gwNoopRunner(context.Context, string, []string, io.Writer, io.Writer) error {
	return nil
}

// (a) Project A + Project B: running gateway up / --recreate from B preserves A's
// mounts and vaults in the shared docker-compose.yml.
func TestGatewayUpMultiProjectPreservesOtherProjectMounts(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	artifact := gwCLIHome(t, home, gwCLIPayload)

	vaultA := filepath.Join(t.TempDir(), "vault-a")
	vaultB := filepath.Join(t.TempDir(), "vault-b")
	for _, v := range []string{vaultA, vaultB} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rootA := gwProjectWithNameAndVault(t, "Project A", fake.srv.URL, vaultA)
	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)

	infoA := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "project-a",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	resA, err := Up(context.Background(), rootA, infoA, Options{Home: home, Out: &bytes.Buffer{}, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up A: %v", err)
	}

	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	resB, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up B: %v", err)
	}

	body, err := os.ReadFile(resB.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		artifact + ":/usr/local/bin/ai-specs:ro",
		vaultA + ":" + vaultA + ":rw",
		vaultB + ":" + vaultB + ":rw",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose after B lacks %q:\n%s", want, text)
		}
	}
	if strings.Count(text, ":/usr/local/bin/ai-specs:ro") != 1 {
		t.Fatalf("duplicate CLI mount in compose:\n%s", text)
	}
	_ = resA
}

// (b) Updating or cleaning mounts in Project B updates only B's entries and
// leaves Project A's mounts intact.
func TestGatewayUpUpdateAndCleanProjectBMountsKeepsA(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	gwCLIHome(t, home, gwCLIPayload)

	vaultA := filepath.Join(t.TempDir(), "vault-a")
	vaultB1 := filepath.Join(t.TempDir(), "vault-b1")
	vaultB2 := filepath.Join(t.TempDir(), "vault-b2")
	for _, v := range []string{vaultA, vaultB1, vaultB2} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rootA := gwProjectWithNameAndVault(t, "Project A", fake.srv.URL, vaultA)
	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB1)

	infoA := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "project-a",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	if _, err := Up(context.Background(), rootA, infoA, Options{Home: home, Out: &bytes.Buffer{}, Runner: gwNoopRunner}); err != nil {
		t.Fatalf("Up A: %v", err)
	}

	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	if _, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner}); err != nil {
		t.Fatalf("Up B1: %v", err)
	}

	// Update B to vault-b2.
	manifestB2 := "[project]\nname = 'Project B'\n\n[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n" +
		"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vaultB2 + "'\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + fake.srv.URL + "'\nauth_env = 'GW_KEY'\nruntime = 'container'\n"
	if err := os.WriteFile(filepath.Join(rootB, "ai-specs", "ai-specs.toml"), []byte(manifestB2), 0o644); err != nil {
		t.Fatal(err)
	}
	resB2, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up B2: %v", err)
	}
	bodyB2, _ := os.ReadFile(resB2.ComposePath)
	if strings.Contains(string(bodyB2), vaultB1) {
		t.Fatalf("old vault-b1 remained after B update:\n%s", bodyB2)
	}
	if !strings.Contains(string(bodyB2), vaultA) || !strings.Contains(string(bodyB2), vaultB2) {
		t.Fatalf("expected vault-a and vault-b2:\n%s", bodyB2)
	}

	// Remove vault from B completely.
	manifestBNoVault := "[project]\nname = 'Project B'\n\n[mcp.plain]\ncommand = 'npx'\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" + fake.srv.URL + "'\nauth_env = 'GW_KEY'\nruntime = 'container'\n"
	if err := os.WriteFile(filepath.Join(rootB, "ai-specs", "ai-specs.toml"), []byte(manifestBNoVault), 0o644); err != nil {
		t.Fatal(err)
	}
	resB3, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up B3: %v", err)
	}
	bodyB3, _ := os.ReadFile(resB3.ComposePath)
	if strings.Contains(string(bodyB3), vaultB2) {
		t.Fatalf("vault-b2 remained after B removed vault:\n%s", bodyB3)
	}
	if !strings.Contains(string(bodyB3), vaultA) {
		t.Fatalf("vault-a was lost when B removed its vault:\n%s", bodyB3)
	}
}

// (c) Paths with spaces are safely double-quoted in YAML.
func TestGatewayUpQuotesSpacedPathsInYAML(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	gwCLIHome(t, home, gwCLIPayload)

	vaultSpaced := filepath.Join(t.TempDir(), "Mobile Documents", "Vault Alpha")
	if err := os.MkdirAll(vaultSpaced, 0o755); err != nil {
		t.Fatal(err)
	}
	root := gwProjectWithNameAndVault(t, "Spaced App", fake.srv.URL, vaultSpaced)
	info := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "spaced-app",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	res, err := Up(context.Background(), root, info, Options{Home: home, Out: &bytes.Buffer{}, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(res.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	wantLine := `- "` + vaultSpaced + `:` + vaultSpaced + `:rw"`
	if !strings.Contains(string(body), wantLine) {
		t.Fatalf("compose lacks YAML-quoted mount %s:\n%s", wantLine, body)
	}
}

// (d) Collision detection during generation: when two projects claim the same
// container target pointing to different host paths, generation fails clearly
// without overwriting docker-compose.yml or invoking docker.
func TestGatewayUpRefusesMountCollisionAcrossProjects(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	gwCLIHome(t, home, gwCLIPayload)

	// Project A mounts /shared/data from hostA (seeded via legacy compose or registry).
	hostA := filepath.Join(t.TempDir(), "host-a")
	if err := os.MkdirAll(hostA, 0o755); err != nil {
		t.Fatal(err)
	}
	// Seed a compose where /usr/local/bin/ai-specs was mounted from a different binary path.
	otherCLI := filepath.Join(t.TempDir(), "other-ai-specs")
	if err := os.WriteFile(otherCLI, []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n      - " + otherCLI + ":/usr/local/bin/ai-specs:ro\n"
	composePath := gwSeedCompose(t, home, before)

	vaultB := filepath.Join(t.TempDir(), "vault-b")
	if err := os.MkdirAll(vaultB, 0o755); err != nil {
		t.Fatal(err)
	}
	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	ran := false
	_, err := Up(context.Background(), rootB, infoB, Options{
		Home: home, Out: &bytes.Buffer{}, Recreate: true,
		Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "/usr/local/bin/ai-specs") || !strings.Contains(err.Error(), "collision") {
		t.Fatalf("err = %v, want mount collision error naming /usr/local/bin/ai-specs", err)
	}
	after, readErr := os.ReadFile(composePath)
	if readErr != nil || string(after) != before {
		t.Fatalf("compose changed after collision refusal:\n%s", after)
	}
	if ran {
		t.Fatalf("docker ran despite mount collision")
	}
}

// (e) Backward compatibility: an existing docker-compose.yml without mounts.json
// preserves its mounts (including spaced paths) when Project B recreates.
func TestGatewayUpPreservesPreExistingComposeWithoutRegistry(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	artifact := gwCLIHome(t, home, gwCLIPayload)

	legacyVault := filepath.Join(t.TempDir(), "Legacy Vault")
	vaultB := filepath.Join(t.TempDir(), "Vault B")
	for _, v := range []string{legacyVault, vaultB} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	preExisting := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
		"      - " + artifact + ":/usr/local/bin/ai-specs:ro\n" +
		`      - "` + legacyVault + `:` + legacyVault + `:rw"` + "\n"
	gwSeedCompose(t, home, preExisting)

	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	body, err := os.ReadFile(res.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		artifact + ":/usr/local/bin/ai-specs:ro",
		`"` + legacyVault + `:` + legacyVault + `:rw"`,
		`"` + vaultB + `:` + vaultB + `:rw"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose lacks %q:\n%s", want, text)
		}
	}
}

func gwCLIHomeVersion(t *testing.T, home, version string) string {
	t.Helper()
	arch := containerArch()
	asset := "ai-specs-linux-" + arch
	sum := sha256.Sum256(gwCLIPayload)
	sums := "# Expected SHA-256 digests of the published ai-specs release assets (v" + version + ").\n" +
		hex.EncodeToString(sum[:]) + "  " + asset + "\n"
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte(version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "cache", "bin", "ai-specs", version, "linux-"+arch, "ai-specs")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, gwCLIPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// Finding 1: upgrading AI_SPECS_HOME VERSION (0.32.0 -> 0.33.0) with two active
// projects must not deadlock /usr/local/bin/ai-specs; gateway up --recreate
// from Project B upgrades the shared CLI mount and preserves both vaults.
func TestGatewayUpMultiProjectCLIUpgradeSurvivesWithoutCollision(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	art32 := gwCLIHomeVersion(t, home, "0.32.0")

	vaultA := filepath.Join(t.TempDir(), "vault-a")
	vaultB := filepath.Join(t.TempDir(), "vault-b")
	for _, v := range []string{vaultA, vaultB} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rootA := gwProjectWithNameAndVault(t, "Project A", fake.srv.URL, vaultA)
	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)

	infoA := Info{Active: true, Base: fake.srv.URL, Local: true, Runtime: "container", Slug: "project-a",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	if _, err := Up(context.Background(), rootA, infoA, Options{Home: home, Out: &bytes.Buffer{}, Runner: gwNoopRunner}); err != nil {
		t.Fatalf("Up A (0.32.0): %v", err)
	}

	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
	if _, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner}); err != nil {
		t.Fatalf("Up B (0.32.0): %v", err)
	}

	// Upgrade host CLI VERSION to 0.33.0.
	art33 := gwCLIHomeVersion(t, home, "0.33.0")

	res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up B after upgrade (0.33.0) failed: %v", err)
	}
	body, err := os.ReadFile(res.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, art32) {
		t.Fatalf("stale 0.32.0 CLI mount remained in compose:\n%s", text)
	}
	for _, want := range []string{
		art33 + ":/usr/local/bin/ai-specs:ro",
		vaultA + ":" + vaultA + ":rw",
		vaultB + ":" + vaultB + ":rw",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose after upgrade lacks %q:\n%s", want, text)
		}
	}
}

// Finding 1 (legacy seeding): pre-existing docker-compose.yml with 0.32.0 CLI
// mount and Legacy Vault upgrades cleanly to 0.33.0 when Project B recreates.
func TestGatewayUpLegacyComposeCLIUpgradeSurvivesWithoutCollision(t *testing.T) {
	fake := newFakeGateway(t)
	home := t.TempDir()
	art32 := gwCLIHomeVersion(t, home, "0.32.0")

	legacyVault := filepath.Join(t.TempDir(), "Legacy Vault")
	vaultB := filepath.Join(t.TempDir(), "Vault B")
	for _, v := range []string{legacyVault, vaultB} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	preExisting := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
		"      - " + art32 + ":/usr/local/bin/ai-specs:ro\n" +
		`      - "` + legacyVault + `:` + legacyVault + `:rw"` + "\n"
	gwSeedCompose(t, home, preExisting)

	art33 := gwCLIHomeVersion(t, home, "0.33.0")
	rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
	infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}

	res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
	if err != nil {
		t.Fatalf("Up B after legacy upgrade failed: %v", err)
	}
	body, err := os.ReadFile(res.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, art32) {
		t.Fatalf("stale 0.32.0 CLI mount remained in compose:\n%s", text)
	}
	for _, want := range []string{
		art33 + ":/usr/local/bin/ai-specs:ro",
		`"` + legacyVault + `:` + legacyVault + `:rw"`,
		`"` + vaultB + `:` + vaultB + `:rw"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compose lacks %q:\n%s", want, text)
		}
	}
}

// Ronda 2 Finding 1: concurrent gateway up --recreate calls for Project A and
// Project B over the same AI_SPECS_HOME serialize via <home>/metamcp/.mounts.lock
// so neither mounts.json nor docker-compose.yml drops the other project's vault.
func TestGatewayUpConcurrentProjectsPreserveBothVaults(t *testing.T) {
	fake := newFakeGateway(t)

	for round := 0; round < 8; round++ {
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)

		vaultA := filepath.Join(t.TempDir(), "vault-a")
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		for _, v := range []string{vaultA, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}

		rootA := gwProjectWithNameAndVault(t, "Project A", fake.srv.URL, vaultA)
		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoA := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-a",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}

		ready := make(chan struct{})
		var startWG sync.WaitGroup
		startWG.Add(2)
		var doneWG sync.WaitGroup
		doneWG.Add(2)
		errs := make([]error, 2)

		runOne := func(idx int, root string, info Info) {
			defer doneWG.Done()
			startWG.Done()
			<-ready
			_, errs[idx] = Up(context.Background(), root, info, Options{
				Home:     home,
				Out:      &bytes.Buffer{},
				Recreate: true,
				Runner:   gwNoopRunner,
			})
		}
		go runOne(0, rootA, infoA)
		go runOne(1, rootB, infoB)
		startWG.Wait()
		close(ready)
		doneWG.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d worker %d Up failed: %v", round, i, err)
			}
		}

		composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
		body, err := os.ReadFile(composePath)
		if err != nil {
			t.Fatalf("round %d read compose: %v", round, err)
		}
		text := string(body)
		for _, want := range []string{
			artifact + ":/usr/local/bin/ai-specs:ro",
			vaultA + ":" + vaultA + ":rw",
			vaultB + ":" + vaultB + ":rw",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("round %d compose missing %q:\n%s", round, want, text)
			}
		}

		reg, existed, err := syncpkg.LoadGatewayMountRegistry(home)
		if err != nil || !existed {
			t.Fatalf("round %d registry existed=%v err=%v", round, existed, err)
		}
		if len(reg.Projects) != 2 {
			t.Fatalf("round %d mounts.json has %d projects, want 2: %+v", round, len(reg.Projects), reg.Projects)
		}
		lockPath := filepath.Join(home, "metamcp", ".mounts.lock")
		if _, err := os.Stat(lockPath); err != nil {
			t.Fatalf("round %d missing lock file %s: %v", round, lockPath, err)
		}
	}
}

func TestGatewayUpSubprocessHelper(t *testing.T) {
	if os.Getenv("AI_SPECS_GW_SUBPROC") != "1" {
		return
	}
	home := os.Getenv("AI_SPECS_GW_HOME")
	root := os.Getenv("AI_SPECS_GW_ROOT")
	slug := os.Getenv("AI_SPECS_GW_SLUG")
	base := os.Getenv("AI_SPECS_GW_URL")
	readyFile := os.Getenv("AI_SPECS_GW_READY")
	goFile := os.Getenv("AI_SPECS_GW_GO")

	if err := os.WriteFile(readyFile, []byte("ready\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(goFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for go file %s", goFile)
		}
		time.Sleep(2 * time.Millisecond)
	}
	info := Info{
		Active: true, Base: base, Local: true, Reachable: true, Runtime: "container", Slug: slug,
		EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY",
	}
	if _, err := Up(context.Background(), root, info, Options{
		Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner,
	}); err != nil {
		t.Fatalf("subprocess Up(%s): %v", slug, err)
	}
}

func TestGatewayUpConcurrentSubprocessesPreserveBothVaults(t *testing.T) {
	fake := newFakeGateway(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for round := 0; round < 3; round++ {
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)
		vaultA := filepath.Join(t.TempDir(), "vault-a")
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		for _, v := range []string{vaultA, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		rootA := gwProjectWithNameAndVault(t, "Project A", fake.srv.URL, vaultA)
		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)

		syncDir := t.TempDir()
		readyA := filepath.Join(syncDir, "ready-a")
		readyB := filepath.Join(syncDir, "ready-b")
		goFile := filepath.Join(syncDir, "go")

		spawn := func(root, slug, readyFile string) *exec.Cmd {
			cmd := exec.Command(exe, "-test.run=^TestGatewayUpSubprocessHelper$")
			cmd.Env = append(os.Environ(),
				"AI_SPECS_GW_SUBPROC=1",
				"AI_SPECS_GW_HOME="+home,
				"AI_SPECS_GW_ROOT="+root,
				"AI_SPECS_GW_SLUG="+slug,
				"AI_SPECS_GW_URL="+fake.srv.URL,
				"AI_SPECS_GW_READY="+readyFile,
				"AI_SPECS_GW_GO="+goFile,
			)
			return cmd
		}
		cmdA := spawn(rootA, "project-a", readyA)
		cmdB := spawn(rootB, "project-b", readyB)
		var outA, outB bytes.Buffer
		cmdA.Stdout, cmdA.Stderr = &outA, &outA
		cmdB.Stdout, cmdB.Stderr = &outB, &outB
		if err := cmdA.Start(); err != nil {
			t.Fatal(err)
		}
		if err := cmdB.Start(); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			_, errA := os.Stat(readyA)
			_, errB := os.Stat(readyB)
			if errA == nil && errB == nil {
				break
			}
			if time.Now().After(deadline) {
				_ = cmdA.Process.Kill()
				_ = cmdB.Process.Kill()
				t.Fatalf("children not ready: errA=%v errB=%v", errA, errB)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if err := os.WriteFile(goFile, []byte("go\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cmdA.Wait(); err != nil {
			t.Fatalf("round %d cmdA failed: %v\n%s", round, err, outA.String())
		}
		if err := cmdB.Wait(); err != nil {
			t.Fatalf("round %d cmdB failed: %v\n%s", round, err, outB.String())
		}

		body, err := os.ReadFile(filepath.Join(home, "metamcp", "docker-compose.yml"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, want := range []string{
			artifact + ":/usr/local/bin/ai-specs:ro",
			vaultA + ":" + vaultA + ":rw",
			vaultB + ":" + vaultB + ":rw",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("round %d compose missing %q:\n%s", round, want, text)
			}
		}
		rawReg, err := os.ReadFile(filepath.Join(home, "metamcp", "mounts.json"))
		if err != nil {
			t.Fatal(err)
		}
		var reg syncpkg.GatewayMountRegistry
		if err := json.Unmarshal(rawReg, &reg); err != nil {
			t.Fatal(err)
		}
		if len(reg.Projects) != 2 {
			t.Fatalf("round %d mounts.json has %d projects, want 2: %s", round, len(reg.Projects), rawReg)
		}
	}
}

// Ronda 2 Finding 2: legacy docker-compose.yml migration preserves long-form
// bind mounts (read_only, spaces, '$') and aborts without mutating files if a
// volume entry cannot be interpreted.
func TestGatewayUpLegacyLongFormBindAndMalformedAbort(t *testing.T) {
	t.Run("migrates long-form bind mounts with read_only, spaces, and dollar", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)

		legacyRO := filepath.Join(t.TempDir(), "Legacy Vault $RO")
		vaultB := filepath.Join(t.TempDir(), "Vault B")
		for _, v := range []string{legacyRO, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		escapedLegacy := strings.ReplaceAll(legacyRO, "$", "$$")
		preExisting := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
			"      - type: bind\n" +
			"        source: " + artifact + "\n" +
			"        target: /usr/local/bin/ai-specs\n" +
			"        read_only: true\n" +
			"      - type: bind\n" +
			`        source: "` + escapedLegacy + `"` + "\n" +
			`        target: '` + escapedLegacy + `'` + "\n" +
			"        read_only: true\n"
		gwSeedCompose(t, home, preExisting)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		body, err := os.ReadFile(res.ComposePath)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, want := range []string{
			artifact + ":/usr/local/bin/ai-specs:ro",
			`"` + escapedLegacy + `:` + escapedLegacy + `:ro"`,
			`"` + vaultB + `:` + vaultB + `:rw"`,
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("compose lacks %q:\n%s", want, text)
			}
		}
		if strings.Contains(text, "type: bind") {
			t.Fatalf("corrupted type: bind leaked into compose:\n%s", text)
		}
	})

	t.Run("aborts without mutating compose or mounts.json on malformed legacy volume", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		gwCLIHome(t, home, gwCLIPayload)

		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		before := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
			"      - type: bind\n" +
			"        source: /only/source\n"
		composePath := gwSeedCompose(t, home, before)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		ran := false
		_, err := Up(context.Background(), rootB, infoB, Options{
			Home: home, Out: &bytes.Buffer{}, Recreate: true,
			Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		})
		if err == nil {
			t.Fatalf("expected error for malformed legacy volume, got nil")
		}
		after, readErr := os.ReadFile(composePath)
		if readErr != nil || string(after) != before {
			t.Fatalf("compose was mutated on abort:\n%s", after)
		}
		if _, statErr := os.Stat(syncpkg.GatewayMountsRegistryPath(home)); !os.IsNotExist(statErr) {
			t.Fatalf("mounts.json should not exist after aborted migration (stat=%v)", statErr)
		}
		if ran {
			t.Fatalf("docker ran despite malformed legacy volume")
		}
	})

	t.Run("preserves legacy mounts under quoted volumes key", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)

		legacyVault := filepath.Join(t.TempDir(), "Quoted Legacy Vault")
		vaultB := filepath.Join(t.TempDir(), "Vault B")
		for _, v := range []string{legacyVault, vaultB} {
			if err := os.MkdirAll(v, 0o755); err != nil {
				t.Fatal(err)
			}
		}

		preExisting := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    \"volumes\":\n" +
			"      - " + artifact + ":/usr/local/bin/ai-specs:ro\n" +
			`      - "` + legacyVault + `:` + legacyVault + `:rw"` + "\n"
		composePath := gwSeedCompose(t, home, preExisting)
		if !syncpkg.ComposeHasMount(composePath, legacyVault, legacyVault, "rw") {
			t.Fatalf("ComposeHasMount did not recognize quoted volumes mount before migration")
		}

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		if !syncpkg.ComposeHasMount(res.ComposePath, legacyVault, legacyVault, "rw") {
			t.Fatalf("legacy mount lost after migration")
		}
		if !syncpkg.ComposeHasMount(res.ComposePath, vaultB, vaultB, "rw") {
			t.Fatalf("new project mount missing after migration")
		}
	})

	t.Run("aborts on bind.create_host_path false without creating missing source or mutating files", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		gwCLIHome(t, home, gwCLIPayload)

		missingSrc := filepath.Join(t.TempDir(), "does-not-exist-on-host")
		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		before := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
			"      - type: bind\n" +
			"        source: " + missingSrc + "\n" +
			"        target: /data/missing\n" +
			"        bind:\n" +
			"          create_host_path: false\n"
		composePath := gwSeedCompose(t, home, before)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		ran := false
		_, err := Up(context.Background(), rootB, infoB, Options{
			Home: home, Out: &bytes.Buffer{}, Recreate: true,
			Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		})
		if err == nil || !strings.Contains(err.Error(), "create_host_path") {
			t.Fatalf("err = %v, want error mentioning create_host_path", err)
		}
		after, readErr := os.ReadFile(composePath)
		if readErr != nil || string(after) != before {
			t.Fatalf("compose was mutated on abort:\n%s", after)
		}
		if _, statErr := os.Stat(syncpkg.GatewayMountsRegistryPath(home)); !os.IsNotExist(statErr) {
			t.Fatalf("mounts.json should not exist after aborted migration (stat=%v)", statErr)
		}
		if _, statErr := os.Stat(missingSrc); !os.IsNotExist(statErr) {
			t.Fatalf("missing host source %s should still not exist (stat=%v)", missingSrc, statErr)
		}
		if ran {
			t.Fatalf("docker ran despite non-representable bind.create_host_path: false")
		}
	})

	t.Run("aborts without mutating compose or mounts.json on YAML merge key", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		gwCLIHome(t, home, gwCLIPayload)

		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		before := "x-common: &common\n" +
			"  volumes:\n" +
			"    - /legacy/vault:/legacy/vault:rw\n" +
			"services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n" +
			"    <<: *common\n"
		composePath := gwSeedCompose(t, home, before)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		ran := false
		_, err := Up(context.Background(), rootB, infoB, Options{
			Home: home, Out: &bytes.Buffer{}, Recreate: true,
			Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		})
		if err == nil {
			t.Fatalf("expected error for legacy compose with YAML merge key, got nil")
		}
		after, readErr := os.ReadFile(composePath)
		if readErr != nil || string(after) != before {
			t.Fatalf("compose was mutated on abort:\n%s", after)
		}
		if _, statErr := os.Stat(syncpkg.GatewayMountsRegistryPath(home)); !os.IsNotExist(statErr) {
			t.Fatalf("mounts.json should not exist after aborted migration (stat=%v)", statErr)
		}
		if ran {
			t.Fatalf("docker ran despite YAML merge key abort")
		}
	})

	t.Run("aborts without mutating compose or mounts.json on dollar interpolation", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		gwCLIHome(t, home, gwCLIPayload)

		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		before := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
			"      - ${HOME}/vault:/vault:ro\n"
		composePath := gwSeedCompose(t, home, before)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		ran := false
		_, err := Up(context.Background(), rootB, infoB, Options{
			Home: home, Out: &bytes.Buffer{}, Recreate: true,
			Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
		})
		if err == nil {
			t.Fatalf("expected error for legacy compose with dollar interpolation, got nil")
		}
		after, readErr := os.ReadFile(composePath)
		if readErr != nil || string(after) != before {
			t.Fatalf("compose was mutated on abort:\n%s", after)
		}
		if _, statErr := os.Stat(syncpkg.GatewayMountsRegistryPath(home)); !os.IsNotExist(statErr) {
			t.Fatalf("mounts.json should not exist after aborted migration (stat=%v)", statErr)
		}
		if ran {
			t.Fatalf("docker ran despite dollar interpolation abort")
		}
	})

	t.Run("migrates legacy compose with literal double-dollar path cleanly", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)

		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		preExisting := "services:\n  postgres:\n    image: postgres:16-alpine\n  app:\n    image: img\n    volumes:\n" +
			"      - " + artifact + ":/usr/local/bin/ai-specs:ro\n" +
			`      - "/tmp/Vault $$HOME:/tmp/Vault $$HOME:rw"` + "\n"
		gwSeedCompose(t, home, preExisting)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		if !syncpkg.ComposeHasMount(res.ComposePath, "/tmp/Vault $HOME", "/tmp/Vault $HOME", "rw") {
			t.Fatalf("ComposeHasMount did not preserve literal /tmp/Vault $HOME")
		}
		body, err := os.ReadFile(res.ComposePath)
		if err != nil {
			t.Fatal(err)
		}
		wantSpec := `"/tmp/Vault $$HOME:/tmp/Vault $$HOME:rw"`
		if !strings.Contains(string(body), wantSpec) {
			t.Fatalf("formatted compose missing %s:\n%s", wantSpec, body)
		}
	})
}

func TestGatewayUpIndentedRootAndMissingAppAbort(t *testing.T) {
	t.Run("preserves /a:/b:ro from uniformly indented root compose with --- and x-meta decoy", func(t *testing.T) {
		fake := newFakeGateway(t)
		home := t.TempDir()
		artifact := gwCLIHome(t, home, gwCLIPayload)

		vaultB := filepath.Join(t.TempDir(), "vault-b")
		if err := os.MkdirAll(vaultB, 0o755); err != nil {
			t.Fatal(err)
		}
		preExisting := "---\n" +
			"  x-meta:\n" +
			"    services:\n" +
			"      app:\n" +
			"        volumes:\n" +
			"          - /decoy:/decoy:ro\n" +
			"  services:\n" +
			"    app:\n" +
			"      volumes:\n" +
			"        - /a:/b:ro\n"
		gwSeedCompose(t, home, preExisting)

		rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
		infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
			EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
		res, err := Up(context.Background(), rootB, infoB, Options{Home: home, Out: &bytes.Buffer{}, Recreate: true, Runner: gwNoopRunner})
		if err != nil {
			t.Fatalf("Up: %v", err)
		}
		body, err := os.ReadFile(res.ComposePath)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, want := range []string{
			artifact + ":/usr/local/bin/ai-specs:ro",
			"/a:/b:ro",
			vaultB + ":" + vaultB + ":rw",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("compose lacks %q:\n%s", want, text)
			}
		}
		if strings.Contains(text, "/decoy:/decoy:ro") {
			t.Fatalf("decoy mount leaked into compose:\n%s", text)
		}
	})

	t.Run("aborts without mutating compose or mounts.json when non-empty compose lacks services.app", func(t *testing.T) {
		cases := []struct {
			name   string
			before string
		}{
			{
				name:   "services without app",
				before: "services:\n  postgres:\n    image: postgres:16-alpine\n",
			},
			{
				name:   "unrecognized YAML root",
				before: "custom_root:\n  key: value\n",
			},
			{
				name: "root-level YAML merge key",
				before: "  x-root: &root\n" +
					"    services:\n" +
					"      app:\n" +
					"        volumes:\n" +
					"          - /a:/b:ro\n" +
					"  <<: *root\n",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				fake := newFakeGateway(t)
				home := t.TempDir()
				gwCLIHome(t, home, gwCLIPayload)

				vaultB := filepath.Join(t.TempDir(), "vault-b")
				if err := os.MkdirAll(vaultB, 0o755); err != nil {
					t.Fatal(err)
				}
				composePath := gwSeedCompose(t, home, tc.before)

				rootB := gwProjectWithNameAndVault(t, "Project B", fake.srv.URL, vaultB)
				infoB := Info{Active: true, Base: fake.srv.URL, Local: true, Reachable: true, Runtime: "container", Slug: "project-b",
					EmailEnv: "METAMCP_ADMIN_EMAIL", PasswordEnv: "METAMCP_ADMIN_PASSWORD", AuthEnv: "GW_KEY"}
				ran := false
				_, err := Up(context.Background(), rootB, infoB, Options{
					Home: home, Out: &bytes.Buffer{}, Recreate: true,
					Runner: func(context.Context, string, []string, io.Writer, io.Writer) error { ran = true; return nil },
				})
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
				after, readErr := os.ReadFile(composePath)
				if readErr != nil || string(after) != tc.before {
					t.Fatalf("compose was mutated on abort:\n%s", after)
				}
				if _, statErr := os.Stat(syncpkg.GatewayMountsRegistryPath(home)); !os.IsNotExist(statErr) {
					t.Fatalf("mounts.json should not exist after aborted migration (stat=%v)", statErr)
				}
				if ran {
					t.Fatalf("docker ran despite migration abort")
				}
			})
		}
	})
}
