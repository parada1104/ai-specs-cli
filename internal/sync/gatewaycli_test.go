package sync

// Gateway mounts from the merged server set sync registers
// (odd/tasks/gateway-vault-mount.md T1 fix): the real vault-canonical case
// enables only [recipes.vault-canonical-store]; the server comes from the
// recipe preset (vaultMCPPresetConfig renders command `ai-specs`, args
// `mcp vault-fs`, env CANONICAL_VAULT_PATH = "$CANONICAL_VAULT_PATH"), and
// the $VAR (non-braced) form resolves through gatewayResolvedEnv exactly as
// at registration. Also: vault paths written unescaped into the compose are
// refused (hold in sync, refusal in gateway up) unless clean and free of
// compose-significant characters; spaces stay accepted.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gwcliCatalogHome lays down a minimal installed catalog in home carrying
// the vault-canonical-store preset in its real shape, plus the CLI version
// and trust root (rtCLIHome). Returns the verified artifact path.
func gwcliCatalogHome(t *testing.T, home string) string {
	t.Helper()
	artifact := rtCLIHome(t, home, "verified")
	dir := filepath.Join(home, "catalog", "recipes", "vault-canonical-store")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	recipe := "[recipe]\nid = \"vault-canonical-store\"\nname = \"Vault Canonical Store\"\n" +
		"description = \"Durable decisions and handoffs in a configured vault MCP\"\nversion = \"1.2.0\"\n" +
		"\n[[provides.mcp]]\nid = \"vault-canonical\"\ncommand = \"ai-specs\"\nargs = [\"mcp\", \"vault-fs\"]\n" +
		"env = { CANONICAL_VAULT_PATH = \"$CANONICAL_VAULT_PATH\" }\ntimeout = 30000\n"
	if err := os.WriteFile(filepath.Join(dir, "recipe.toml"), []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	gwDir := filepath.Join(home, "catalog", "recipes", "mcp-gateway")
	if err := os.MkdirAll(gwDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gwRecipe := "[recipe]\nid = \"mcp-gateway\"\nname = \"MCP Gateway\"\ndescription = \"Opt-in MCP gateway\"\nversion = \"1.0.0\"\n"
	if err := os.WriteFile(filepath.Join(gwDir, "recipe.toml"), []byte(gwRecipe), 0o644); err != nil {
		t.Fatal(err)
	}
	return artifact
}

func gwcliWriteProject(t *testing.T, root, manifest string) {
	t.Helper()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A project that only enables vault-canonical-store (no [mcp.*] of its own)
// still gets both mounts: the preset server is in the merged set sync
// registers, and its "$CANONICAL_VAULT_PATH" env resolves through
// gatewayResolvedEnv (ai-specs.env first, process env second).
func TestGatewayProjectMountsRecipeProvidedVaultServer(t *testing.T) {
	manifest := "[project]\nname = 'My App'\n\n" +
		"[recipes.vault-canonical-store]\nenabled = true\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\n" +
		"mode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12010'\nauth_env = 'GW_KEY'\nruntime = 'container'\n"

	assertMounts := func(t *testing.T, root, home, vault, artifact string) {
		t.Helper()
		mounts, hasManaged, err := GatewayProjectMounts(root, home)
		if err != nil {
			t.Fatalf("GatewayProjectMounts: %v", err)
		}
		if !hasManaged {
			t.Fatalf("recipe-provided vault-canonical not seen as managed CLI (mounts=%v)", mounts)
		}
		foundCLI, foundVault := false, false
		for _, m := range mounts {
			if m.Source == artifact && m.Target == "/usr/local/bin/ai-specs" && m.Mode == "ro" {
				foundCLI = true
			}
			if m.Source == vault && m.Target == vault && m.Mode == "rw" {
				foundVault = true
			}
		}
		if !foundCLI || !foundVault {
			t.Fatalf("mounts = %+v, want CLI %s ro and vault %s rw", mounts, artifact, vault)
		}
	}

	t.Run("process env", func(t *testing.T) {
		home := rtHome(t)
		artifact := gwcliCatalogHome(t, home)
		vault := t.TempDir()
		t.Setenv("CANONICAL_VAULT_PATH", vault)
		root := t.TempDir()
		gwcliWriteProject(t, root, manifest)
		assertMounts(t, root, home, vault, artifact)
	})

	t.Run("ai-specs.env wins over process env", func(t *testing.T) {
		home := rtHome(t)
		artifact := gwcliCatalogHome(t, home)
		vault := t.TempDir()
		t.Setenv("CANONICAL_VAULT_PATH", filepath.Join(t.TempDir(), "from-process-env"))
		root := t.TempDir()
		gwcliWriteProject(t, root, manifest)
		if err := os.WriteFile(filepath.Join(root, "ai-specs.env"), []byte("CANONICAL_VAULT_PATH="+vault+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		assertMounts(t, root, home, vault, artifact)
	})
}

// Vault paths with compose-significant shapes are refused naming the path
// and why; a path with spaces is accepted.
func TestGatewayProjectMountsVaultPathShapes(t *testing.T) {
	base := t.TempDir()
	mk := func(rel string) string {
		t.Helper()
		path := filepath.Join(base, rel)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bad := map[string]string{
		"colon-space":  mk("c: d"),
		"hash":         mk("a #b"),
		"colon":        mk("e:f"),
		"dotdot":       base + "/sub/..",
		"trailing-ws":  mk("vault "),
		"relative":     "relative/vault",
		"colon-in-rel": "x:y",
	}
	for _, vault := range []string{base + "/ok\n", base + "/ok\r"} {
		if problem := gatewayVaultDirProblem(map[string]string{"CANONICAL_VAULT_PATH": vault}); problem == "" {
			t.Errorf("vault %q accepted, want refusal", vault)
		}
	}
	good := mk(filepath.Join("Mobile Documents", "vault x"))

	for name, vault := range bad {
		t.Run(name+" refused", func(t *testing.T) {
			home := rtHome(t)
			rtCLIHome(t, home, "verified")
			root := t.TempDir()
			gwcliWriteProject(t, root, "[project]\nname = 'My App'\n"+rtVaultStdio(vault))
			_, _, err := GatewayProjectMounts(root, home)
			if err == nil {
				t.Fatalf("vault %q accepted, want refusal", vault)
			}
			if !strings.Contains(err.Error(), strings.TrimSpace(vault)) && !strings.Contains(err.Error(), "vault") {
				t.Fatalf("error %q does not name the path %q", err, vault)
			}
			if name != "relative" && name != "colon-in-rel" {
				if !strings.Contains(err.Error(), vault) {
					t.Fatalf("error %q does not name the path %q", err, vault)
				}
			}
		})
	}

	t.Run("trailing slash accepted and mounted without it", func(t *testing.T) {
		home := rtHome(t)
		rtCLIHome(t, home, "verified")
		root := t.TempDir()
		clean := mk("slashed")
		gwcliWriteProject(t, root, "[project]\nname = 'My App'\n"+rtVaultStdio(clean+"/"))
		mounts, _, err := GatewayProjectMounts(root, home)
		if err != nil {
			t.Fatalf("GatewayProjectMounts with a trailing slash: %v", err)
		}
		found := false
		for _, m := range mounts {
			if m.Source == clean && m.Target == clean && m.Mode == "rw" {
				found = true
			}
		}
		if !found {
			t.Fatalf("mounts = %+v, want %s mounted rw without the trailing slash", mounts, clean)
		}
	})

	t.Run("spaces accepted", func(t *testing.T) {
		home := rtHome(t)
		rtCLIHome(t, home, "verified")
		root := t.TempDir()
		gwcliWriteProject(t, root, "[project]\nname = 'My App'\n"+rtVaultStdio(good))
		mounts, hasManaged, err := GatewayProjectMounts(root, home)
		if err != nil {
			t.Fatalf("GatewayProjectMounts with spaces: %v", err)
		}
		if !hasManaged {
			t.Fatalf("hasManagedCLI = false, want true")
		}
		found := false
		for _, m := range mounts {
			if m.Source == good && m.Target == good && m.Mode == "rw" {
				found = true
			}
		}
		if !found {
			t.Fatalf("mounts = %+v, want the spaced vault mounted rw", mounts)
		}
	})
}

// The same shape refusal holds the server in sync with the existing held
// message naming server, kind, runtime and the mount.
func TestGatewayRuntimeContainerManagedCLIBadVaultShapeHeld(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	artifact := rtCLIHome(t, home, "verified")
	vault := filepath.Join(t.TempDir(), "c: d")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	rtCompose(t, home, "services:\n  app:\n    volumes:\n      - "+artifact+":"+rtCLIMount()+"\n")
	root := rtProject(t, fake, rtRuntimeConfig("container"), rtVaultStdio(vault))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertHeld(t, fake, stderr, "my-app-vault", "managed CLI", "container",
		`server my-app-vault (managed CLI "ai-specs") is incompatible with runtime "container"`,
		vault)
}

// A project with no managed-CLI server derives no mounts and no error even when
// it enables a recipe the catalog does not carry: gateway up keeps its previous
// behavior for projects this feature does not affect (sync reports the recipe).
func TestGatewayProjectMountsUnknownRecipeWithoutManagedCLI(t *testing.T) {
	home := rtHome(t)
	gwcliCatalogHome(t, home)
	root := t.TempDir()
	gwcliWriteProject(t, root, "[project]\nname = 'My App'\n\n[recipes.does-not-exist]\nenabled = true\n\n[mcp.fs]\ncommand = 'npx'\nargs = ['-y', 'fs-server']\n")
	mounts, hasManaged, err := GatewayProjectMounts(root, home)
	if err != nil || hasManaged || len(mounts) != 0 {
		t.Fatalf("GatewayProjectMounts = %+v, %v, %v; want no mounts, false, nil", mounts, hasManaged, err)
	}
}

// The filesystem root is never mounted read-write into the gateway container.
func TestGatewayVaultDirProblemRefusesRoot(t *testing.T) {
	problem := gatewayVaultDirProblem(map[string]string{"CANONICAL_VAULT_PATH": "/"})
	if !strings.Contains(problem, "filesystem root") {
		t.Fatalf("problem = %q, want a refusal naming the filesystem root", problem)
	}
}

// A spaced vault path rendered YAML-quoted in docker-compose.yml must be
// recognized by sync so vault-canonical registers instead of being held.
func TestGatewayRuntimeContainerManagedCLISpacedQuotedComposeRegisters(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	artifact := rtCLIHome(t, home, "verified")
	vault := filepath.Join(t.TempDir(), "Mobile Documents", "Vault Alpha")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	cliMount := "- " + artifact + ":" + rtCLIMount()
	vaultMount := `- "` + vault + `:` + vault + `:rw"`
	rtCompose(t, home, "services:\n  app:\n    volumes:\n      "+cliMount+"\n      "+vaultMount+"\n")
	root := rtProject(t, fake, rtRuntimeConfig("container"), rtVaultStdio(vault))
	_, _, stderr := mustManaged(t, root, fake)
	rtAssertRegistered(t, fake, "my-app-vault", "ai-specs")
	if strings.Contains(stderr, "incompatible") {
		t.Fatalf("stderr = %q, want no hold warning for YAML-quoted spaced mount", stderr)
	}
}
