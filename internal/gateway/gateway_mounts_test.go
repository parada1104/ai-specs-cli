package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
