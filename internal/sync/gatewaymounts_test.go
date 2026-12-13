package sync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeVolumeFormatAndParseRoundTrip(t *testing.T) {
	mounts := []GatewayVolumeMount{
		{Source: "/usr/local/bin/ai-specs-linux", Target: "/usr/local/bin/ai-specs", Mode: "ro"},
		{Source: "/Users/robert/Mobile Documents/Vault Alpha", Target: "/Users/robert/Mobile Documents/Vault Alpha", Mode: "rw"},
		{Source: `/tmp/dir with "quotes"`, Target: `/tmp/dir with "quotes"`, Mode: "rw"},
	}

	var b strings.Builder
	b.WriteString("services:\n  postgres:\n    volumes:\n      - ai-specs-metamcp-pgdata:/var/lib/postgresql/data\n  app:\n    volumes:\n")
	for _, m := range mounts {
		b.WriteString("      # " + SingleLineComposeComment(m.Source) + "\n")
		b.WriteString("      - " + FormatComposeVolumeSpec(m) + "\n")
	}
	// Also test single-quoted YAML scalar compatibility.
	b.WriteString("      - '/tmp/Single Quoted:/tmp/Single Quoted:ro' # trailing comment\n")

	parsed, err := ParseComposeAppVolumes(b.String())
	if err != nil {
		t.Fatalf("ParseComposeAppVolumes: %v", err)
	}
	if len(parsed) != 4 {
		t.Fatalf("parsed %d mounts = %+v, want 4", len(parsed), parsed)
	}
	for i, want := range mounts {
		if !sameVolumeMount(parsed[i], want) {
			t.Errorf("mount %d = %+v, want %+v", i, parsed[i], want)
		}
	}
	if parsed[3].Source != "/tmp/Single Quoted" || parsed[3].Target != "/tmp/Single Quoted" || parsed[3].Mode != "ro" {
		t.Errorf("single-quoted mount = %+v", parsed[3])
	}
	// Verify plain path stays unquoted and spaced path is double-quoted.
	if got := FormatComposeVolumeSpec(mounts[0]); strings.HasPrefix(got, `"`) {
		t.Errorf("plain path unexpectedly quoted: %s", got)
	}
	if got := FormatComposeVolumeSpec(mounts[1]); !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) {
		t.Errorf("spaced path not double-quoted: %s", got)
	}
}

func TestGatewayMountRegistryAtomicSaveAndDeterministicMerge(t *testing.T) {
	home := t.TempDir()
	reg := GatewayMountRegistry{
		Version:  1,
		Projects: map[string]GatewayProjectMountEntry{},
	}
	SetRegistryProject(&reg, "", "/tmp/proj-b", "proj-b", []GatewayVolumeMount{
		{Source: "/cache/ai-specs", Target: "/usr/local/bin/ai-specs", Mode: "ro"},
		{Source: "/vault/b", Target: "/vault/b", Mode: "rw"},
	})
	SetRegistryProject(&reg, "", "/tmp/proj-a", "proj-a", []GatewayVolumeMount{
		{Source: "/cache/ai-specs", Target: "/usr/local/bin/ai-specs", Mode: "ro"},
		{Source: "/vault/a", Target: "/vault/a", Mode: "rw"},
	})

	if err := SaveGatewayMountRegistry(home, reg); err != nil {
		t.Fatalf("SaveGatewayMountRegistry: %v", err)
	}
	regPath := GatewayMountsRegistryPath(home)
	info, err := os.Stat(regPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mounts.json mode = %v, want 0600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(regPath))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != GatewayMountsRegistryFile {
		t.Fatalf("unexpected files in metamcp dir: %v", entries)
	}

	loaded, existed, err := LoadGatewayMountRegistry(home)
	if err != nil || !existed {
		t.Fatalf("LoadGatewayMountRegistry = %v, %v", existed, err)
	}
	combined, collision := CombineGatewayMounts("", nil, loaded)
	if collision != nil {
		t.Fatalf("unexpected collision: %v", collision)
	}
	if len(combined) != 3 {
		t.Fatalf("combined = %+v, want 3 deduplicated mounts", combined)
	}
	// Deterministic sorted order: proj-a (/usr/local/bin/ai-specs, /vault/a) then proj-b (/vault/b).
	if combined[0].Target != "/usr/local/bin/ai-specs" || combined[1].Target != "/vault/a" || combined[2].Target != "/vault/b" {
		t.Fatalf("unexpected mount order: %+v", combined)
	}
}

func TestCombineGatewayMountsDetectsModeAndSourceCollisions(t *testing.T) {
	reg := GatewayMountRegistry{
		Version: 1,
		Projects: map[string]GatewayProjectMountEntry{
			"/tmp/proj-a": {
				Slug:   "proj-a",
				Mounts: []GatewayVolumeMount{{Source: "/host/a", Target: "/shared/vault", Mode: "rw"}},
			},
			"/tmp/proj-b": {
				Slug:   "proj-b",
				Mounts: []GatewayVolumeMount{{Source: "/host/b", Target: "/shared/vault", Mode: "rw"}},
			},
		},
	}
	_, collision := CombineGatewayMounts("", nil, reg)
	if collision == nil || !strings.Contains(collision.Error(), "/shared/vault") {
		t.Fatalf("collision = %v, want target /shared/vault collision", collision)
	}

	// Same source and target, different mode (ro vs rw) is also a collision.
	reg.Projects["/tmp/proj-b"] = GatewayProjectMountEntry{
		Slug:   "proj-b",
		Mounts: []GatewayVolumeMount{{Source: "/host/a", Target: "/shared/vault", Mode: "ro"}},
	}
	_, collision = CombineGatewayMounts("", nil, reg)
	if collision == nil || !strings.Contains(collision.Error(), "ro") || !strings.Contains(collision.Error(), "rw") {
		t.Fatalf("mode collision = %v, want ro vs rw collision", collision)
	}
}

// Multi-project sync: Project A and Project B share docker-compose.yml with
// spaced vault mounts; syncing Project B registers B's server and leaves A's
// server and compose mounts intact.
func TestGatewayMultiProjectSyncPreservesProjectA(t *testing.T) {
	fake := newFakeMetaMCP(t)
	managedEnv(t)
	home := rtHome(t)
	artifact := rtCLIHome(t, home, "verified")

	vaultA := filepath.Join(t.TempDir(), "Vault A")
	vaultB := filepath.Join(t.TempDir(), "Vault B")
	for _, v := range []string{vaultA, vaultB} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	compose := "services:\n  app:\n    volumes:\n" +
		"      - " + artifact + ":" + rtCLIMount() + "\n" +
		`      - "` + vaultA + `:` + vaultA + `:rw"` + "\n" +
		`      - "` + vaultB + `:` + vaultB + `:rw"` + "\n"
	rtCompose(t, home, compose)

	rootA := t.TempDir()
	writeManagedWithName(t, rootA, fake, "Project A", rtRuntimeConfig("container"), rtVaultStdio(vaultA))
	rootB := t.TempDir()
	writeManagedWithName(t, rootB, fake, "Project B", rtRuntimeConfig("container"), rtVaultStdio(vaultB))

	mustManaged(t, rootA, fake)
	mustManaged(t, rootB, fake)

	rtAssertRegistered(t, fake, "project-a-vault", "ai-specs")
	rtAssertRegistered(t, fake, "project-b-vault", "ai-specs")

	afterCompose, err := os.ReadFile(filepath.Join(home, "metamcp", "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterCompose) != compose {
		t.Fatalf("sync mutated docker-compose.yml:\n%s", afterCompose)
	}
}

func writeManagedWithName(t *testing.T, root string, fake *fakeMetaMCP, projectName, config, mcp string) {
	t.Helper()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = '" + projectName + "'\n" + mcp +
		"\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = '" +
		fake.srv.URL + "'\nauth_env = 'GW_KEY'\n" + config
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Finding 2: '$' must be escaped to '$$' for Docker Compose and unescaped back
// to '$' in ParseComposeAppVolumes / ComposeHasMount.
func TestComposeVolumeDollarEscapingRoundTrip(t *testing.T) {
	vault := "/tmp/vault $HOME $UNSET_VAR"
	m := GatewayVolumeMount{Source: vault, Target: vault, Mode: "rw"}
	formatted := FormatComposeVolumeSpec(m)
	if !strings.Contains(formatted, "$$HOME") || !strings.Contains(formatted, "$$UNSET_VAR") {
		t.Fatalf("formatted = %q, want $$HOME and $$UNSET_VAR", formatted)
	}

	compose := "services:\n  app:\n    volumes:\n      - " + formatted + "\n"
	parsed, err := ParseComposeAppVolumes(compose)
	if err != nil {
		t.Fatalf("ParseComposeAppVolumes: %v", err)
	}
	if len(parsed) != 1 || parsed[0].Source != vault || parsed[0].Target != vault || parsed[0].Mode != "rw" {
		t.Fatalf("parsed = %+v, want exact round-trip for %q", parsed, vault)
	}

	composePath := filepath.Join(t.TempDir(), "docker-compose.yml")
	if err := os.WriteFile(composePath, []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	if !ComposeHasMount(composePath, vault, vault, "rw") {
		t.Fatalf("ComposeHasMount returned false for literal %q", vault)
	}
}

// Finding 4: YAML parser must ignore `- # note: a:b` and enforce direct-child
// hierarchy (services -> app -> volumes).
func TestParseComposeAppVolumesDefensiveYAML(t *testing.T) {
	compose := `services:
  other:
    app:
      volumes:
        - /wrong/nested-app:/wrong/nested-app:ro
  app:
    nested:
      volumes:
        - /wrong/nested-volumes:/wrong/nested-volumes:ro
    volumes:
      - # note: a:b
      - /right/mount:/right/mount:rw
`
	parsed, err := ParseComposeAppVolumes(compose)
	if err != nil {
		t.Fatalf("ParseComposeAppVolumes: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed = %+v, want 1 mount (/right/mount)", parsed)
	}
	if parsed[0].Source != "/right/mount" || parsed[0].Target != "/right/mount" || parsed[0].Mode != "rw" {
		t.Fatalf("parsed[0] = %+v, want /right/mount:/right/mount:rw", parsed[0])
	}
}

// Finding 5: LoadGatewayMountRegistry rejects entries with empty source or target.
func TestLoadGatewayMountRegistryRejectsEmptySourceOrTarget(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"legacy empty source", `{"version":1,"legacy":[{"source":"","target":"/t","mode":"rw"}]}`},
		{"legacy empty target", `{"version":1,"legacy":[{"source":"/s","target":"","mode":"rw"}]}`},
		{"project empty source", `{"version":1,"projects":{"/tmp/a":{"mounts":[{"source":" ","target":"/t","mode":"rw"}]}}}`},
		{"project empty target", `{"version":1,"projects":{"/tmp/a":{"mounts":[{"source":"/s","target":"","mode":"rw"}]}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			regPath := GatewayMountsRegistryPath(home)
			if err := os.MkdirAll(filepath.Dir(regPath), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(regPath, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := LoadGatewayMountRegistry(home); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

// Finding 5: atomic write cleans up temp file when os.Rename fails.
func TestWriteFileAtomic0600CleansTempOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	// Make target an existing non-empty directory so os.Rename fails.
	target := filepath.Join(dir, "mounts.json")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic0600(target, []byte("{}\n")); err == nil {
		t.Fatalf("expected error renaming over non-empty dir")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "mounts.json" {
		t.Fatalf("leftover temp files after rename failure: %v", entries)
	}
}

func TestParseComposeAppVolumesLongSyntax(t *testing.T) {
	compose := `services:
  postgres:
    volumes:
      - type: volume
        source: pgdata
        target: /var/lib/postgresql/data
  app:
    volumes:
      - type: bind
        source: /usr/local/bin/ai-specs-linux
        target: /usr/local/bin/ai-specs
        read_only: true
      - type: bind # inline comment
        source: "/Users/robert/My Vault/$$HOME"
        target: '/Users/robert/My Vault/$$HOME'
        read_only: false
      -
        type: bind
        source: /tmp/plain-rw
        target: /tmp/plain-rw
        bind:
          create_host_path: true
    depends_on:
      - postgres
`
	parsed, err := ParseComposeAppVolumes(compose)
	if err != nil {
		t.Fatalf("ParseComposeAppVolumes: %v", err)
	}
	want := []GatewayVolumeMount{
		{Source: "/usr/local/bin/ai-specs-linux", Target: "/usr/local/bin/ai-specs", Mode: "ro"},
		{Source: "/Users/robert/My Vault/$HOME", Target: "/Users/robert/My Vault/$HOME", Mode: "rw"},
		{Source: "/tmp/plain-rw", Target: "/tmp/plain-rw", Mode: "rw"},
	}
	if len(parsed) != len(want) {
		t.Fatalf("parsed %d mounts = %+v, want %d", len(parsed), parsed, len(want))
	}
	for i := range want {
		if !sameVolumeMount(parsed[i], want[i]) {
			t.Errorf("mount %d = %+v, want %+v", i, parsed[i], want[i])
		}
	}
}

func TestParseComposeAppVolumesRejectsMalformedOrUnsupported(t *testing.T) {
	cases := []struct {
		name    string
		volumes string
	}{
		{"long syntax missing source", "      - type: bind\n        target: /data\n"},
		{"long syntax missing target", "      - type: bind\n        source: /data\n"},
		{"long syntax missing type", "      - source: /a\n        target: /b\n"},
		{"long syntax unsupported type volume", "      - type: volume\n        source: pgdata\n        target: /data\n"},
		{"long syntax unsupported type tmpfs", "      - type: tmpfs\n        target: /tmp\n"},
		{"long syntax invalid read_only", "      - type: bind\n        source: /a\n        target: /b\n        read_only: maybe\n"},
		{"long syntax unknown field", "      - type: bind\n        source: /a\n        target: /b\n        extra_field: 1\n"},
		{"short syntax missing target", "      - /only/source\n"},
		{"short syntax unterminated quote", "      - \"/unclosed:/target:rw\n"},
		{"flow style map", "      - { type: bind, source: /a, target: /b }\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compose := "services:\n  app:\n    volumes:\n" + tc.volumes
			if mounts, err := ParseComposeAppVolumes(compose); err == nil {
				t.Fatalf("expected error for %s, got mounts=%+v", tc.name, mounts)
			}
		})
	}
}

func TestSeedLegacyComposeMountsAbortsOnMalformedVolume(t *testing.T) {
	home := t.TempDir()
	composeDir := filepath.Join(home, "metamcp")
	if err := os.MkdirAll(composeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"),
		[]byte("services:\n  app:\n    volumes:\n      - type: bind\n        source: /a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
	if err := SeedLegacyComposeMounts(home, &reg, nil); err == nil {
		t.Fatalf("expected error for malformed legacy volume, got nil")
	}
	if len(reg.Legacy) != 0 || reg.LegacyNeedsManagedCLI {
		t.Fatalf("registry was mutated on error: %+v", reg)
	}
}

func TestDiagnoseGatewayMountsDetectsLeftoverMount(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	vault := filepath.Join(t.TempDir(), "vault-active")
	retired := filepath.Join(t.TempDir(), "vault-retired")
	for _, v := range []string{vault, retired} {
		if err := os.MkdirAll(v, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[project]\nname = 'My App'\n\n" +
		"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n" +
		"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vault + "'\n\n" +
		"[recipes.mcp-gateway]\nenabled = true\n\n" +
		"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n"
	if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	projMounts, _, err := GatewayProjectMounts(root, home)
	if err != nil || len(projMounts) == 0 {
		t.Fatalf("GatewayProjectMounts: %v, %v", projMounts, err)
	}
	cliSrc := projMounts[0].Source

	if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o700); err != nil {
		t.Fatal(err)
	}
	reg := GatewayMountRegistry{
		Version: 1,
		Projects: map[string]GatewayProjectMountEntry{
			CanonicalProjectKey(root): {
				Slug:            "my-app",
				NeedsManagedCLI: true,
				Mounts:          []GatewayVolumeMount{{Source: vault, Target: vault, Mode: "rw"}},
			},
		},
	}
	raw, _ := json.Marshal(reg)
	if err := os.WriteFile(GatewayMountsRegistryPath(home), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	compose := "services:\n  app:\n    volumes:\n" +
		"      - " + cliSrc + ":/usr/local/bin/ai-specs:ro\n" +
		"      - " + vault + ":" + vault + ":rw\n" +
		"      - " + retired + ":" + retired + ":rw\n"
	if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}

	diag := DiagnoseGatewayMounts(root, home, "my-app")
	if diag.Severity != "WARN" {
		t.Fatalf("diag = %+v, want WARN for leftover retired mount", diag)
	}
	if !strings.Contains(diag.Guidance, "ai-specs gateway up --recreate") {
		t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", diag.Guidance)
	}
}

func TestParseComposeAppVolumesQuotedKeysAndFlowRejections(t *testing.T) {
	t.Run("quoted services, app, volumes, and long-form keys", func(t *testing.T) {
		compose := `"services":
  'app':
    "volumes" :
      - '/tmp/Vault One:/tmp/Vault One:ro' # comment: with colon
      - "/tmp/Vault Two:/tmp/Vault Two:rw" # another: colon
      - "type": "bind"
        'source': "/tmp/Long Source"
        "target" : '/tmp/Long Target'
        'read_only': true
`
		mounts, err := ParseComposeAppVolumes(compose)
		if err != nil {
			t.Fatalf("ParseComposeAppVolumes: %v", err)
		}
		want := []GatewayVolumeMount{
			{Source: "/tmp/Vault One", Target: "/tmp/Vault One", Mode: "ro"},
			{Source: "/tmp/Vault Two", Target: "/tmp/Vault Two", Mode: "rw"},
			{Source: "/tmp/Long Source", Target: "/tmp/Long Target", Mode: "ro"},
		}
		if len(mounts) != len(want) {
			t.Fatalf("mounts = %+v, want %d mounts", mounts, len(want))
		}
		for i := range want {
			if !sameVolumeMount(mounts[i], want[i]) {
				t.Errorf("mount %d = %+v, want %+v", i, mounts[i], want[i])
			}
		}
	})

	t.Run("quoted keys with escapes and single-quoted escaped apostrophe", func(t *testing.T) {
		if k, v, ok := splitYAMLKeyValue(`"volumes":`); !ok || k != "volumes" || v != "" {
			t.Fatalf("splitYAMLKeyValue double-quoted = (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`'volumes' : # note: x`); !ok || k != "volumes" || v != "# note: x" {
			t.Fatalf("splitYAMLKeyValue single-quoted = (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`"a\"b": val`); !ok || k != `a"b` || v != "val" {
			t.Fatalf("splitYAMLKeyValue escaped double-quote = (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`'it''s': val`); !ok || k != "it's" || v != "val" {
			t.Fatalf("splitYAMLKeyValue escaped single-quote = (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`"/Users/robert/My Vault:/Users/robert/My Vault:rw"`); ok {
			t.Fatalf("quoted short-form mount misparsed as KV: (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`'/a:/b:rw' # comment: colon`); ok {
			t.Fatalf("single-quoted short-form mount with comment colon misparsed as KV: (%q, %q, %v)", k, v, ok)
		}
		if k, v, ok := splitYAMLKeyValue(`/a:/b:rw # comment: colon`); ok {
			t.Fatalf("unquoted short-form mount with comment colon misparsed as KV: (%q, %q, %v)", k, v, ok)
		}
		if !isYAMLMapKey(`"volumes" : # inline`, "volumes") || !isYAMLMapKey(`'app':`, "app") {
			t.Fatalf("isYAMLMapKey failed for quoted keys")
		}
	})

	t.Run("allows explicitly empty services or app values", func(t *testing.T) {
		for _, compose := range []string{
			"services: {}\n",
			"services: null\n",
			"services: ~\n",
			"services:\n  app: {}\n",
			"services:\n  app: null\n",
			"services:\n  app: ~\n",
		} {
			mounts, err := ParseComposeAppVolumes(compose)
			if err != nil || len(mounts) != 0 {
				t.Fatalf("compose %q => mounts=%+v err=%v, want 0 mounts nil err", compose, mounts, err)
			}
		}
	})

	t.Run("rejects non-empty flow values on services or app", func(t *testing.T) {
		for _, compose := range []string{
			`services: { app: { volumes: ["/a:/b:rw"] } }`,
			"services:\n  app: { volumes: [\"/a:/b:rw\"] }\n",
			"services:\n  \"app\": { volumes: [\"/a:/b:rw\"] }\n",
		} {
			if mounts, err := ParseComposeAppVolumes(compose); err == nil {
				t.Fatalf("expected error for flow compose %q, got %+v", compose, mounts)
			}
		}
	})
}

func TestSeedLegacyComposeMountsQuotedVolumesKey(t *testing.T) {
	home := t.TempDir()
	composeDir := filepath.Join(home, "metamcp")
	if err := os.MkdirAll(composeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	composePath := filepath.Join(composeDir, "docker-compose.yml")
	compose := "services:\n  app:\n    \"volumes\":\n      - /legacy/quoted-vault:/legacy/quoted-vault:rw\n"
	if err := os.WriteFile(composePath, []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	if !ComposeHasMount(composePath, "/legacy/quoted-vault", "/legacy/quoted-vault", "rw") {
		t.Fatalf("ComposeHasMount did not recognize mount under quoted \"volumes\":")
	}
	reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
	if err := SeedLegacyComposeMounts(home, &reg, nil); err != nil {
		t.Fatalf("SeedLegacyComposeMounts: %v", err)
	}
	if len(reg.Legacy) != 1 || reg.Legacy[0].Source != "/legacy/quoted-vault" {
		t.Fatalf("reg.Legacy = %+v, want /legacy/quoted-vault preserved", reg.Legacy)
	}
}

func TestParseComposeAppVolumesRejectsNonRepresentableBindAndConsistency(t *testing.T) {
	cases := []struct {
		name    string
		volumes string
		wantErr string
	}{
		{
			name:    "bind.create_host_path false",
			volumes: "      - type: bind\n        source: /a\n        target: /b\n        bind:\n          create_host_path: false\n",
			wantErr: "create_host_path",
		},
		{
			name:    "inline flow bind",
			volumes: "      - type: bind\n        source: /a\n        target: /b\n        bind: { create_host_path: false }\n",
			wantErr: "bind",
		},
		{
			name:    "bind.propagation",
			volumes: "      - type: bind\n        source: /a\n        target: /b\n        bind:\n          propagation: rprivate\n",
			wantErr: "propagation",
		},
		{
			name:    "invalid bind.create_host_path",
			volumes: "      - type: bind\n        source: /a\n        target: /b\n        bind:\n          create_host_path: maybe\n",
			wantErr: "create_host_path",
		},
		{
			name:    "consistency cached",
			volumes: "      - type: bind\n        source: /a\n        target: /b\n        consistency: cached\n",
			wantErr: "consistency",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compose := "services:\n  app:\n    volumes:\n" + tc.volumes
			mounts, err := ParseComposeAppVolumes(compose)
			if err == nil {
				t.Fatalf("expected error for %s, got mounts=%+v", tc.name, mounts)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not mention %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestDiagnoseGatewayMountsMissingComposeAndReadError(t *testing.T) {
	setupProject := func(t *testing.T) (home, root, vault string) {
		t.Helper()
		home = t.TempDir()
		root = t.TempDir()
		vault = filepath.Join(t.TempDir(), "vault")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := "[project]\nname = 'My App'\n\n" +
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n" +
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vault + "'\n\n" +
			"[recipes.mcp-gateway]\nenabled = true\n\n" +
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n"
		if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o700); err != nil {
			t.Fatal(err)
		}
		return home, root, vault
	}

	t.Run("missing docker-compose.yml with mounts.json returns WARN", func(t *testing.T) {
		home, root, vault := setupProject(t)
		reg := GatewayMountRegistry{
			Version: 1,
			Projects: map[string]GatewayProjectMountEntry{
				CanonicalProjectKey(root): {
					Slug:            "my-app",
					NeedsManagedCLI: true,
					Mounts:          []GatewayVolumeMount{{Source: vault, Target: vault, Mode: "rw"}},
				},
			},
		}
		raw, _ := json.Marshal(reg)
		if err := os.WriteFile(GatewayMountsRegistryPath(home), raw, 0o600); err != nil {
			t.Fatal(err)
		}

		diag := DiagnoseGatewayMounts(root, home, "my-app")
		if diag.Severity != "WARN" {
			t.Fatalf("diag = %+v, want WARN when docker-compose.yml is missing", diag)
		}
		if !strings.Contains(diag.Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", diag.Guidance)
		}
	})

	t.Run("unreadable docker-compose.yml directory returns ERROR", func(t *testing.T) {
		home, root, _ := setupProject(t)
		composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
		if err := os.MkdirAll(composePath, 0o755); err != nil {
			t.Fatal(err)
		}

		diag := DiagnoseGatewayMounts(root, home, "my-app")
		if diag.Severity != "ERROR" {
			t.Fatalf("diag = %+v, want ERROR when reading docker-compose.yml fails", diag)
		}
		if !strings.Contains(diag.Message, composePath) {
			t.Fatalf("message = %q, want compose path %q", diag.Message, composePath)
		}
		if !strings.Contains(diag.Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", diag.Guidance)
		}
	})
}

func TestParseComposeAppVolumesRejectsMergeKeysAndExtends(t *testing.T) {
	t.Run("rejects merge keys and extends", func(t *testing.T) {
		cases := []struct {
			name    string
			compose string
		}{
			{
				name: "x-common with services.app merge key alone",
				compose: `x-common: &common
  volumes:
    - /legacy/inherited:/legacy/inherited:rw
services:
  app:
    <<: *common
`,
			},
			{
				name: "x-common with services.app merge key before explicit volumes",
				compose: `x-common: &common
  volumes:
    - /legacy/inherited:/legacy/inherited:rw
services:
  app:
    <<: *common
    volumes:
      - /legacy/explicit:/legacy/explicit:rw
`,
			},
			{
				name: "x-common with services.app merge key after explicit volumes",
				compose: `x-common: &common
  volumes:
    - /legacy/inherited:/legacy/inherited:rw
services:
  app:
    volumes:
      - /legacy/explicit:/legacy/explicit:rw
    <<: *common
`,
			},
			{
				name: "services.app spaced and quoted merge keys",
				compose: `x-common: &common
  volumes:
    - /legacy/inherited:/legacy/inherited:rw
services:
  app:
    "<<": *common
`,
			},
			{
				name: "services.app merge key with space before colon",
				compose: `x-common: &common
  volumes:
    - /legacy/inherited:/legacy/inherited:rw
services:
  app:
    << : *common
`,
			},
			{
				name: "services direct child merge key",
				compose: `x-services: &svcs
  app:
    volumes:
      - /legacy/inherited:/legacy/inherited:rw
services:
  <<: *svcs
`,
			},
			{
				name: "services direct child merge key after app",
				compose: `x-services: &svcs
  extra:
    image: alpine
services:
  app:
    volumes:
      - /legacy/explicit:/legacy/explicit:rw
  <<: *svcs
`,
			},
			{
				name: "services.app extends",
				compose: `services:
  base:
    volumes:
      - /legacy/base:/legacy/base:rw
  app:
    extends:
      service: base
`,
			},
			{
				name: "services.app extends after volumes",
				compose: `services:
  app:
    volumes:
      - /legacy/explicit:/legacy/explicit:rw
    extends: base
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if mounts, err := ParseComposeAppVolumes(tc.compose); err == nil {
					t.Fatalf("expected error for %s, got mounts=%+v", tc.name, mounts)
				}
			})
		}
	})

	t.Run("nested services inside x-common does not interfere with top-level services", func(t *testing.T) {
		compose := `x-common:
  services:
    app:
      volumes:
        - /wrong/x-common:/wrong/x-common:ro
services:
  app:
    environment:
      <<: *env
    volumes:
      - /right/top-level:/right/top-level:rw
`
		mounts, err := ParseComposeAppVolumes(compose)
		if err != nil {
			t.Fatalf("ParseComposeAppVolumes: %v", err)
		}
		if len(mounts) != 1 || mounts[0].Source != "/right/top-level" || mounts[0].Target != "/right/top-level" || mounts[0].Mode != "rw" {
			t.Fatalf("mounts = %+v, want single /right/top-level mount", mounts)
		}
	})

	t.Run("SeedLegacyComposeMounts aborts without mutating registry on merge key", func(t *testing.T) {
		home := t.TempDir()
		composeDir := filepath.Join(home, "metamcp")
		if err := os.MkdirAll(composeDir, 0o700); err != nil {
			t.Fatal(err)
		}
		compose := "x-common: &common\n  volumes:\n    - /a:/b:rw\nservices:\n  app:\n    <<: *common\n"
		if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}
		reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
		if err := SeedLegacyComposeMounts(home, &reg, nil); err == nil {
			t.Fatalf("expected error from SeedLegacyComposeMounts on YAML merge key, got nil")
		}
		if len(reg.Legacy) != 0 || reg.LegacyNeedsManagedCLI {
			t.Fatalf("registry was mutated on error: %+v", reg)
		}
	})
}

func TestParseComposeAppVolumesDollarInterpolationAndLiteralRoundTrip(t *testing.T) {
	t.Run("rejects Docker Compose dollar variable interpolation", func(t *testing.T) {
		cases := []struct {
			name    string
			volumes string
		}{
			{"short-form braced", "      - ${HOME}/vault:/vault:ro\n"},
			{"short-form unbraced", "      - $HOME/vault:/vault:ro\n"},
			{"short-form literal plus braced", "      - $$${HOME}/vault:/vault:ro\n"},
			{"short-form default value", "      - ${VAR:-default}:/vault:ro\n"},
			{"long-form source braced", "      - type: bind\n        source: ${HOME}/vault\n        target: /vault\n"},
			{"long-form target unbraced", "      - type: bind\n        source: /vault\n        target: $TARGET_DIR/vault\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				compose := "services:\n  app:\n    volumes:\n" + tc.volumes
				mounts, err := ParseComposeAppVolumes(compose)
				if err == nil {
					t.Fatalf("expected interpolation error for %s, got mounts=%+v", tc.name, mounts)
				}
				if !strings.Contains(err.Error(), "interpolation") || !strings.Contains(err.Error(), "$") {
					t.Fatalf("error %q should mention interpolation and '$'", err.Error())
				}
			})
		}
	})

	t.Run("literal double-dollar paths parse cleanly and round-trip identically", func(t *testing.T) {
		compose := "services:\n  app:\n    volumes:\n" +
			`      - "/tmp/Vault $$HOME:/tmp/Vault $$HOME:rw"` + "\n" +
			`      - "$${LITERAL}:/$${LITERAL}:ro"` + "\n" +
			"      - type: bind\n" +
			`        source: "/tmp/Vault $$HOME"` + "\n" +
			`        target: "/tmp/Target $$HOME"` + "\n" +
			"        read_only: false\n"
		mounts, err := ParseComposeAppVolumes(compose)
		if err != nil {
			t.Fatalf("ParseComposeAppVolumes: %v", err)
		}
		want := []GatewayVolumeMount{
			{Source: "/tmp/Vault $HOME", Target: "/tmp/Vault $HOME", Mode: "rw"},
			{Source: "${LITERAL}", Target: "/${LITERAL}", Mode: "ro"},
			{Source: "/tmp/Vault $HOME", Target: "/tmp/Target $HOME", Mode: "rw"},
		}
		if len(mounts) != len(want) {
			t.Fatalf("mounts = %+v, want %d", mounts, len(want))
		}
		for i := range want {
			if !sameVolumeMount(mounts[i], want[i]) {
				t.Errorf("mount %d = %+v, want %+v", i, mounts[i], want[i])
			}
		}

		// Verify FormatComposeVolumeSpec round-trips each literal mount losslessly.
		var rebuilt strings.Builder
		rebuilt.WriteString("services:\n  app:\n    volumes:\n")
		for _, m := range mounts {
			rebuilt.WriteString("      - " + FormatComposeVolumeSpec(m) + "\n")
		}
		reparsed, err := ParseComposeAppVolumes(rebuilt.String())
		if err != nil {
			t.Fatalf("re-parse after FormatComposeVolumeSpec: %v\n%s", err, rebuilt.String())
		}
		for i := range want {
			if !sameVolumeMount(reparsed[i], want[i]) {
				t.Errorf("round-tripped mount %d = %+v, want %+v", i, reparsed[i], want[i])
			}
		}
	})

	t.Run("SeedLegacyComposeMounts aborts without mutating registry on interpolation", func(t *testing.T) {
		home := t.TempDir()
		composeDir := filepath.Join(home, "metamcp")
		if err := os.MkdirAll(composeDir, 0o700); err != nil {
			t.Fatal(err)
		}
		compose := "services:\n  app:\n    volumes:\n      - ${HOME}/vault:/vault:ro\n"
		if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}
		reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
		if err := SeedLegacyComposeMounts(home, &reg, nil); err == nil {
			t.Fatalf("expected error from SeedLegacyComposeMounts on interpolation, got nil")
		}
		if len(reg.Legacy) != 0 || reg.LegacyNeedsManagedCLI {
			t.Fatalf("registry was mutated on error: %+v", reg)
		}
	})
}

func TestParseComposeAppVolumesIndentedRootAndMergeKeys(t *testing.T) {
	t.Run("uniformly indented root preserves mounts and ignores x-meta decoy", func(t *testing.T) {
		cases := []struct {
			name    string
			compose string
		}{
			{
				name: "2-space indented root",
				compose: "  services:\n" +
					"    app:\n" +
					"      volumes:\n" +
					"        - /a:/b:ro\n",
			},
			{
				name: "leading ---, trailing ..., and x-meta services decoy at indented root",
				compose: "---\n" +
					"  x-meta:\n" +
					"    services:\n" +
					"      app:\n" +
					"        volumes:\n" +
					"          - /decoy:/decoy:ro\n" +
					"  services:\n" +
					"    app:\n" +
					"      volumes:\n" +
					"        - /a:/b:ro\n" +
					"...\n",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				mounts, hasApp, err := parseComposeAppVolumes(tc.compose)
				if err != nil {
					t.Fatalf("parseComposeAppVolumes: %v", err)
				}
				if !hasApp {
					t.Fatalf("expected hasApp=true, got false")
				}
				if len(mounts) != 1 || mounts[0].Source != "/a" || mounts[0].Target != "/b" || mounts[0].Mode != "ro" {
					t.Fatalf("mounts = %+v, want single /a:/b:ro", mounts)
				}
				exported, err := ParseComposeAppVolumes(tc.compose)
				if err != nil {
					t.Fatalf("ParseComposeAppVolumes: %v", err)
				}
				if len(exported) != 1 || !sameVolumeMount(exported[0], mounts[0]) {
					t.Fatalf("exported = %+v, want %+v", exported, mounts)
				}
			})
		}
	})

	t.Run("tracks hasApp for empty and missing services.app", func(t *testing.T) {
		for _, compose := range []string{
			"  services:\n    app: {}\n",
			"  services:\n    app: null\n",
			"  services:\n    app: ~\n",
			"  services:\n    app:\n      image: ghcr.io/example/app:latest\n",
		} {
			mounts, hasApp, err := parseComposeAppVolumes(compose)
			if err != nil || !hasApp || len(mounts) != 0 {
				t.Fatalf("compose %q => mounts=%+v hasApp=%v err=%v, want 0 mounts hasApp=true nil err", compose, mounts, hasApp, err)
			}
		}
		for _, compose := range []string{
			"services:\n  postgres:\n    image: postgres:16-alpine\n",
			"services: {}\n",
			"unrecognized: true\n",
			"  x-meta:\n    services:\n      app:\n        volumes:\n          - /decoy:/decoy:ro\n",
		} {
			mounts, hasApp, err := parseComposeAppVolumes(compose)
			if err != nil || hasApp || len(mounts) != 0 {
				t.Fatalf("compose %q => mounts=%+v hasApp=%v err=%v, want 0 mounts hasApp=false nil err", compose, mounts, hasApp, err)
			}
		}
	})

	t.Run("rejects lines indented less than rootIndent and root-level merge keys", func(t *testing.T) {
		cases := []struct {
			name    string
			compose string
		}{
			{
				name: "indent less than rootIndent before services",
				compose: "  x-meta:\n" +
					"    foo: bar\n" +
					"services:\n" +
					"  app:\n" +
					"    volumes:\n" +
					"      - /a:/b:ro\n",
			},
			{
				name: "indent less than rootIndent after services",
				compose: "  services:\n" +
					"    app:\n" +
					"      volumes:\n" +
					"        - /a:/b:ro\n" +
					"extra: 1\n",
			},
			{
				name: "root merge key at indent 0",
				compose: "x-root: &root\n" +
					"  services:\n" +
					"    app:\n" +
					"      volumes:\n" +
					"        - /a:/b:ro\n" +
					"<<: *root\n",
			},
			{
				name: "root merge key at indented rootIndent",
				compose: "  x-root: &root\n" +
					"    services:\n" +
					"      app:\n" +
					"        volumes:\n" +
					"          - /a:/b:ro\n" +
					"  <<: *root\n",
			},
			{
				name: "quoted root merge key after services",
				compose: "  services:\n" +
					"    app:\n" +
					"      volumes:\n" +
					"        - /a:/b:ro\n" +
					"  \"<<\": *root\n",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if mounts, _, err := parseComposeAppVolumes(tc.compose); err == nil {
					t.Fatalf("expected error for %s, got mounts=%+v", tc.name, mounts)
				}
			})
		}
	})
}

func TestSeedLegacyComposeMountsIndentedRootAndMissingApp(t *testing.T) {
	t.Run("preserves mounts from indented root with --- and x-meta decoy", func(t *testing.T) {
		home := t.TempDir()
		composeDir := filepath.Join(home, "metamcp")
		if err := os.MkdirAll(composeDir, 0o700); err != nil {
			t.Fatal(err)
		}
		compose := "---\n" +
			"  x-meta:\n" +
			"    services:\n" +
			"      app:\n" +
			"        volumes:\n" +
			"          - /decoy:/decoy:ro\n" +
			"  services:\n" +
			"    app:\n" +
			"      volumes:\n" +
			"        - /a:/b:ro\n"
		if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}
		reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
		if err := SeedLegacyComposeMounts(home, &reg, nil); err != nil {
			t.Fatalf("SeedLegacyComposeMounts: %v", err)
		}
		if len(reg.Legacy) != 1 || reg.Legacy[0].Source != "/a" || reg.Legacy[0].Target != "/b" || reg.Legacy[0].Mode != "ro" {
			t.Fatalf("reg.Legacy = %+v, want single /a:/b:ro mount", reg.Legacy)
		}
	})

	t.Run("aborts on non-empty compose lacking services.app", func(t *testing.T) {
		for _, compose := range []string{
			"services:\n  postgres:\n    image: postgres:16-alpine\n",
			"unrecognized_root: true\n",
			"  x-meta:\n    services:\n      app:\n        volumes:\n          - /a:/b:ro\n",
		} {
			home := t.TempDir()
			composeDir := filepath.Join(home, "metamcp")
			if err := os.MkdirAll(composeDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
				t.Fatal(err)
			}
			reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
			if err := SeedLegacyComposeMounts(home, &reg, nil); err == nil {
				t.Fatalf("expected error for compose without services.app:\n%s", compose)
			}
			if len(reg.Legacy) != 0 || reg.LegacyNeedsManagedCLI {
				t.Fatalf("registry was mutated on error: %+v", reg)
			}
		}
	})

	t.Run("allows comment-only or empty services.app compose", func(t *testing.T) {
		for _, compose := range []string{
			"# comment only\n\n",
			"services:\n  app: {}\n",
		} {
			home := t.TempDir()
			composeDir := filepath.Join(home, "metamcp")
			if err := os.MkdirAll(composeDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(composeDir, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
				t.Fatal(err)
			}
			reg := GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}
			if err := SeedLegacyComposeMounts(home, &reg, nil); err != nil {
				t.Fatalf("SeedLegacyComposeMounts(%q): %v", compose, err)
			}
		}
	})
}

func TestDiagnoseGatewayMountsIndentedRootAndMissingApp(t *testing.T) {
	setupProject := func(t *testing.T) (home, root, vault string) {
		t.Helper()
		home = t.TempDir()
		root = t.TempDir()
		vault = filepath.Join(t.TempDir(), "vault")
		if err := os.MkdirAll(vault, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "ai-specs"), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := "[project]\nname = 'My App'\n\n" +
			"[mcp.vault]\ncommand = 'ai-specs'\nargs = ['mcp', 'vault-fs']\n\n" +
			"[mcp.vault.env]\nCANONICAL_VAULT_PATH = '" + vault + "'\n\n" +
			"[recipes.mcp-gateway]\nenabled = true\n\n" +
			"[recipes.mcp-gateway.config]\nmode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:12999'\nruntime = 'container'\n"
		if err := os.WriteFile(filepath.Join(root, "ai-specs", "ai-specs.toml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "VERSION"), []byte("0.32.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, "metamcp"), 0o700); err != nil {
			t.Fatal(err)
		}
		return home, root, vault
	}

	t.Run("indented root compose with project mounts and legacy mount is OK", func(t *testing.T) {
		home, root, vault := setupProject(t)
		projMounts, _, err := GatewayProjectMounts(root, home)
		if err != nil || len(projMounts) == 0 {
			t.Fatalf("GatewayProjectMounts: %v, %v", projMounts, err)
		}
		cliSrc := projMounts[0].Source
		compose := "---\n" +
			"  x-meta:\n" +
			"    services:\n" +
			"      app:\n" +
			"        volumes:\n" +
			"          - /decoy:/decoy:ro\n" +
			"  services:\n" +
			"    app:\n" +
			"      volumes:\n" +
			"        - " + cliSrc + ":/usr/local/bin/ai-specs:ro\n" +
			"        - " + vault + ":" + vault + ":rw\n" +
			"        - /a:/b:ro\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		diag := DiagnoseGatewayMounts(root, home, "my-app")
		if diag.Severity != "OK" {
			t.Fatalf("diag = %+v, want OK for indented root compose", diag)
		}
	})

	t.Run("non-empty compose without services.app returns ERROR", func(t *testing.T) {
		home, root, _ := setupProject(t)
		compose := "services:\n  postgres:\n    image: postgres:16-alpine\n"
		if err := os.WriteFile(filepath.Join(home, "metamcp", "docker-compose.yml"), []byte(compose), 0o600); err != nil {
			t.Fatal(err)
		}

		diag := DiagnoseGatewayMounts(root, home, "my-app")
		if diag.Severity != "ERROR" {
			t.Fatalf("diag = %+v, want ERROR when compose lacks services.app", diag)
		}
		if !strings.Contains(diag.Message, "services.app") {
			t.Fatalf("message = %q, want mention of services.app", diag.Message)
		}
		if !strings.Contains(diag.Guidance, "ai-specs gateway up --recreate") {
			t.Fatalf("guidance = %q, want ai-specs gateway up --recreate", diag.Guidance)
		}
	})
}
