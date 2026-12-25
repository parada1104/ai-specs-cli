package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/obsidian"
)

func vaultTestProject(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	skillsWriteFile(t, filepath.Join(root, "ai-specs", "ai-specs.toml"),
		"[project]\nname = \"p\"\n\n[recipes.vault-canonical-store]\nenabled = true\n\n[recipes.vault-canonical-store.config]\n"+config)
	return root
}

// vaultTestHost has the command installed; reply answers every call.
func vaultTestHost(reply func(args []string) string) obsidian.Host {
	return obsidian.Host{
		GOOS:   "linux",
		Look:   func(string) (string, error) { return "/usr/bin/obsidian", nil },
		Exists: func(string) bool { return false },
		Run: func(_ time.Duration, _ string, args ...string) (string, error) {
			return reply(args), nil
		},
	}
}

func vaultTestNoApp() obsidian.Host {
	return obsidian.Host{
		GOOS:   "linux",
		Look:   func(string) (string, error) { return "", exec.ErrNotFound },
		Exists: func(string) bool { return false },
	}
}

func runVaultTest(host obsidian.Host, stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = runVaultWith(host, args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVaultArguments(t *testing.T) {
	root := vaultTestProject(t, "vault_scope = \"work/app\"\n")
	for _, tc := range []struct {
		args []string
		code int
	}{
		{args: nil, code: 0},
		{args: []string{"--help"}, code: 0},
		{args: []string{"nope"}, code: 2},
		{args: []string{"search", "two", "words"}, code: 2},
		{args: []string{"search", "x", "--limit", "0"}, code: 2},
		{args: []string{"list", "--limit", "3"}, code: 2},
		{args: []string{"read"}, code: 2},
		{args: []string{"read", "x", "--json"}, code: 2},
		{args: []string{"status", "--root"}, code: 2},
	} {
		if code, _, stderr := runVaultTest(vaultTestNoApp(), "", tc.args...); code != tc.code {
			t.Errorf("%v: exit %d, want %d: %s", tc.args, code, tc.code, stderr)
		}
	}
	// A failure is a failure even though the obsidian command would exit 0.
	if code, _, stderr := runVaultTest(vaultTestNoApp(), "", "read", "x", "--root", root); code != 1 || !strings.Contains(stderr, "not found") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestVaultStatusReportsOneCause(t *testing.T) {
	dir := t.TempDir()
	ready := vaultTestHost(func(args []string) string {
		if args[0] == "vaults" {
			return "Demo\n"
		}
		return dir + "\n"
	})
	for _, tc := range []struct {
		name, config string
		host         obsidian.Host
		state        string
		code         int
	}{
		{name: "ready", config: "vault_scope = \"work/app\"\n", host: ready, state: "ready"},
		{name: "no app", config: "vault_scope = \"work/app\"\n", host: vaultTestNoApp(), state: "app-missing", code: 1},
		{name: "no folder", host: ready, state: "folder-unset", code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, _ := runVaultTest(tc.host, "", "status", "--json", "--root", vaultTestProject(t, tc.config))
			var report vaultReport
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatalf("%v: %s", err, stdout)
			}
			if string(report.State) != tc.state || code != tc.code {
				t.Errorf("state %q exit %d, want %q %d", report.State, code, tc.state, tc.code)
			}
			if tc.code != 0 && report.Next == "" {
				t.Error("no next step")
			}
		})
	}
}

func TestVaultUseChecksTheNameWhenItCan(t *testing.T) {
	root := vaultTestProject(t, "")
	host := vaultTestHost(func([]string) string { return "Demo\nOther\n" })
	if code, _, stderr := runVaultTest(host, "", "use", "Nope", "--root", root); code != 1 || !strings.Contains(stderr, "Demo, Other") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if code, _, _ := runVaultTest(host, "", "use", "other", "--root", root); code != 0 {
		t.Errorf("exit %d", code)
	}
	if name, _ := obsidian.VaultName(root); name != "Other" {
		t.Errorf("stored %q, want Obsidian's own spelling", name)
	}
	if code, stdout, _ := runVaultTest(vaultTestNoApp(), "", "use", "Later", "--root", root); code != 0 || !strings.Contains(stdout, "Not checked yet") {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "ai-specs", "ai-specs.toml"))
	if err != nil || strings.Contains(string(manifest), "Later") {
		t.Errorf("the personal vault name reached the manifest (%v):\n%s", err, manifest)
	}
}

func TestMatchVaultRefusesAmbiguousNames(t *testing.T) {
	for _, tc := range []struct {
		names []string
		name  string
		want  string
	}{
		{[]string{"Work", "Home"}, "work", "Work"},
		{[]string{"Work", "work"}, "work", ""},
		{[]string{"Work", "Work"}, "Work", ""},
		{[]string{"Work"}, "Other", ""},
	} {
		got, err := matchVault(tc.names, tc.name)
		if got != tc.want || (tc.want == "") != (err != nil) {
			t.Errorf("matchVault(%v, %q) = %q, %v; want %q", tc.names, tc.name, got, err, tc.want)
		}
	}
}

// The vault chosen before is never replaced without asking.
func TestVaultStepKeepsTheChosenVault(t *testing.T) {
	for name, answer := range map[string]scriptedSelect{
		"kept":      {answer: "Work", ok: true},
		"cancelled": {},
	} {
		t.Run(name, func(t *testing.T) {
			root := vaultTestProject(t, "")
			if err := obsidian.SaveVaultName(root, "Work"); err != nil {
				t.Fatal(err)
			}
			p := &scriptedWizardPrompts{t: t, selectQ: []scriptedSelect{answer}}
			runVaultStep(vaultTestHost(func([]string) string { return "Personal\n" }), root, p, &bytes.Buffer{})
			if got, _ := obsidian.VaultName(root); got != "Work" {
				t.Errorf("stored %q, want Work", got)
			}
			if len(p.transcript) != 1 || !strings.Contains(p.transcript[0], `choices=[Work Personal] | initial="Work"`) {
				t.Errorf("transcript = %q", p.transcript)
			}
		})
	}
}

// A submodule worktree outside its superproject uses the superproject's manifest,
// even inside another ai-specs project.
func TestVaultProjectOfASubmodule(t *testing.T) {
	base := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "protocol.file.allow=always"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	lib, super, foreign := filepath.Join(base, "lib"), filepath.Join(base, "super"), filepath.Join(base, "foreign")
	for _, dir := range []string{lib, super} {
		git(base, "init", "-q", dir)
		git(dir, "commit", "-q", "--allow-empty", "-m", "x")
	}
	git(super, "submodule", "--quiet", "add", lib, "mod")
	manifest := func(scope string) string {
		return "[recipes.vault-canonical-store]\nenabled = true\n[recipes.vault-canonical-store.config]\nvault_scope = \"" + scope + "\"\n"
	}
	skillsWriteFile(t, filepath.Join(super, "ai-specs", "ai-specs.toml"), manifest("right"))
	skillsWriteFile(t, filepath.Join(foreign, "ai-specs", "ai-specs.toml"), manifest("wrong"))
	tree := filepath.Join(foreign, "tree")
	git(filepath.Join(super, "mod"), "worktree", "add", "-q", tree)
	for _, start := range []string{tree, filepath.Join(super, "mod"), super} {
		if _, scope, err := vaultProject(start); err != nil || scope != "right" {
			t.Errorf("%s: scope %q, %v", start, scope, err)
		}
	}
	if _, scope, err := vaultProject(foreign); err != nil || scope != "wrong" {
		t.Errorf("foreign: scope %q, %v", scope, err)
	}
}

func TestVaultStepAsksOnlyWhatItMust(t *testing.T) {
	for _, tc := range []struct {
		name, vaults string
		prompts      *scriptedWizardPrompts
		want         string
	}{
		{name: "one vault", vaults: "Demo\n", prompts: &scriptedWizardPrompts{t: t}, want: "Demo"},
		{name: "several", vaults: "Demo\nOther\n", prompts: &scriptedWizardPrompts{t: t, selectQ: []scriptedSelect{{answer: "Other", ok: true}}}, want: "Other"},
		{name: "cancelled", vaults: "Demo\nOther\n", prompts: &scriptedWizardPrompts{t: t, selectQ: []scriptedSelect{{}}}, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := vaultTestProject(t, "")
			var out bytes.Buffer
			runVaultStep(vaultTestHost(func([]string) string { return tc.vaults }), root, tc.prompts, &out)
			if name, _ := obsidian.VaultName(root); name != tc.want {
				t.Errorf("stored %q, want %q\n%s", name, tc.want, out.String())
			}
		})
	}
	t.Run("no app", func(t *testing.T) {
		root := vaultTestProject(t, "")
		var out bytes.Buffer
		runVaultStep(vaultTestNoApp(), root, &scriptedWizardPrompts{t: t, textQ: []scriptedTextAnswer{{answers: []string{"Demo"}}}}, &out)
		if name, _ := obsidian.VaultName(root); name != "Demo" || !strings.Contains(out.String(), "ai-specs does not install it") {
			t.Errorf("stored %q\n%s", name, out.String())
		}
	})
}

func TestVaultStepStaysOutOfOtherProjects(t *testing.T) {
	for name, root := range map[string]string{
		"mcp on":      vaultTestProject(t, "mcp = true\n"),
		"no manifest": t.TempDir(),
	} {
		var out bytes.Buffer
		offerVaultStep(root, nil, strings.NewReader(""), &out, false)
		if out.Len() != 0 {
			t.Errorf("%s: printed %q", name, out.String())
		}
	}
	var out bytes.Buffer
	offerVaultStep(vaultTestProject(t, ""), nil, strings.NewReader(""), &out, false)
	if !strings.Contains(out.String(), "ai-specs vault use") {
		t.Errorf("no next step: %q", out.String())
	}
}

func TestVaultCreateNeedsText(t *testing.T) {
	dir := t.TempDir()
	root := vaultTestProject(t, "vault_scope = \"work/app\"\n")
	host := vaultTestHost(func(args []string) string {
		switch {
		case args[0] == "vaults":
			return "Demo\n"
		case args[1] == "create":
			t.Error("an empty note reached Obsidian")
		}
		return dir + "\n"
	})
	if code, _, stderr := runVaultTest(host, " \n", "create", "x", "--root", root); code != 1 || !strings.Contains(stderr, "empty") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
