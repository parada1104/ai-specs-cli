// Ported from tests/test_envrc_scaffold.py and tests/test_sync_recipe_capture.py
// (batch 10, slice 10I): the cases the existing env-step and spine tests do not
// pin. The mktemp PATH shim is the one spine_test.go already installs.
package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const scafPortTrelloRecipe = `[recipe]
id = "tracker-flow"
name = "Trello"
description = "D"
version = "1.0"

[[provides.mcp]]
id = "trello"
command = "npx"
env = { TRELLO_API_KEY = "$TRELLO_API_KEY", TRELLO_TOKEN = "$TRELLO_TOKEN" }
`

const scafPortVaultRecipe = `[recipe]
id = "vault-canonical-store"
name = "Vault"
description = "D"
version = "1.0"

[[provides.mcp]]
id = "vault"
command = "npx"
env = { CANONICAL_VAULT_PATH = "$CANONICAL_VAULT_PATH" }
`

const scafPortLiteralRecipe = `[recipe]
id = "literal-env"
name = "L"
description = "D"
version = "1.0"

[[provides.mcp]]
id = "svc"
command = "echo"
env = { MODE = "production", TOKEN = "$TOKEN" }
`

const scafPortNoMCPRecipe = `[recipe]
id = "session-context"
name = "Session"
description = "D"
version = "1.0"
`

// scafPortExample reads the example the env step wrote.
func scafPortExample(t *testing.T, root string) string {
	t.Helper()
	return envBody(t, filepath.Join(root, "ai-specs.env.example"))
}

// Python: test_env_var_help_map_has_known_vars (and the trello/vault name,
// order and purpose needles of test_collect_from_mcp_env,
// test_generate_writes_export_lines, test_generate_includes_env_var_help_comments).
// TestEnvScaffoldExampleBytes only reaches the TRELLO_TOKEN and OPENPROJECT_AUTH
// help; the other two sentences render here, byte for byte.
func TestScafPortExampleHelpForKnownVars(t *testing.T) {
	root, home := newEnvOfferWorkspace(t,
		envRecipeFixture{id: "tracker-flow", body: scafPortTrelloRecipe},
		envRecipeFixture{id: "vault-canonical-store", body: scafPortVaultRecipe},
	)
	rc, _, stderr := runEnvStep(t, root, home)
	if rc != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", rc, stderr)
	}
	want := envOracleExampleHeader + "\n" +
		"CANONICAL_VAULT_PATH=  # required by vault (vault-canonical-store) " + envOracleHelpVaultPath + "\n" +
		"TRELLO_API_KEY=  # required by trello (tracker-flow) " + envOracleHelpTrelloAPIKey + "\n" +
		"TRELLO_TOKEN=  # required by trello (tracker-flow) " + envOracleHelpTrelloToken + "\n"
	if got := scafPortExample(t, root); got != want {
		t.Errorf("example bytes =\n%q\nwant\n%q", got, want)
	}
	if strings.Contains(scafPortExample(t, root), "export ") {
		t.Errorf("example carries an export line")
	}
}

// Python: test_non_reference_env_ignored. A literal env value is not a
// variable reference: MODE never reaches the example, TOKEN does.
func TestScafPortNonReferenceEnvIgnored(t *testing.T) {
	root, home := newEnvOfferWorkspace(t, envRecipeFixture{id: "literal-env", body: scafPortLiteralRecipe})
	rc, _, stderr := runEnvStep(t, root, home)
	if rc != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", rc, stderr)
	}
	want := envOracleExampleHeader + "\n" + "TOKEN=  # required by svc (literal-env)\n"
	if got := scafPortExample(t, root); got != want {
		t.Errorf("example bytes =\n%q\nwant\n%q", got, want)
	}
}

// Python: test_no_enabled_mcp_recipes_writes_empty_template. TestEnvScaffoldExampleNoVariablesLiteral
// drives a disabled recipe; an ENABLED recipe with no [[provides.mcp]] is a
// different input that must land on the same literal, with no nested .envrc.
func TestScafPortEnabledRecipeWithoutMCPWritesNoVariables(t *testing.T) {
	root, home := newEnvOfferWorkspace(t, envRecipeFixture{id: "session-context", body: scafPortNoMCPRecipe})
	rc, _, stderr := runEnvStep(t, root, home)
	if rc != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", rc, stderr)
	}
	want := envOracleExampleHeader + "\n" + envOracleNoVariables
	if got := scafPortExample(t, root); got != want {
		t.Errorf("example bytes =\n%q\nwant\n%q", got, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty: nothing is required", stderr)
	}
	if envExists(filepath.Join(root, "ai-specs", ".envrc")) {
		t.Errorf("ai-specs/.envrc must never be written")
	}
}

// ── recipe capture block ──────────────────────────────────────────────────

// scafPortSync runs the real spine against a fresh minimal project.
func scafPortSync(t *testing.T, home, extraManifest string, args ...string) (rc int, stdout, stderr string) {
	t.Helper()
	project := spineProject(t, spineManifest+extraManifest)
	var out, errW bytes.Buffer
	rc = Run(append([]string{"sync", project}, args...), home, strings.NewReader(""), &out, &errW)
	return rc, out.String(), errW.String()
}

// scafPortArgsLog returns every mktemp argument line, in call order; the shim's
// probe path for call i (0-based) is probe/temp{i+1}.
func scafPortArgsLog(t *testing.T, shim *mktempShim) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(shim.probe, "args.log"))
	if err != nil {
		t.Fatalf("read args.log: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

// scafPortRecipeTemps returns the global call numbers of the recipe block's
// five temps: three `-t` temps, then the two bare capture files. The first one
// is anchored by its template name, which must be unique in the run.
func scafPortRecipeTemps(t *testing.T, shim *mktempShim) []int {
	t.Helper()
	calls := scafPortArgsLog(t, shim)
	anchor := -1
	for i, args := range calls {
		if strings.Contains(args, "ai-specs-recipe-mcp-") {
			if anchor >= 0 {
				t.Fatalf("recipe temp anchor not unique: calls %d and %d", anchor, i)
			}
			anchor = i
		}
	}
	if anchor < 0 {
		t.Fatalf("recipe temp anchor missing from mktemp calls: %q", calls)
	}
	// BusyBox accepts a template only when it ends in XXXXXX.
	wantArgs := []string{
		"-t ai-specs-recipe-mcp-XXXXXX",
		"-t ai-specs-resolved-config-XXXXXX",
		"-t ai-specs-resolved-hooks-XXXXXX",
		"",
		"",
	}
	numbers := make([]int, len(wantArgs))
	for n, want := range wantArgs {
		if anchor+n >= len(calls) || calls[anchor+n] != want {
			t.Fatalf("recipe temp %d: mktemp args = %q, want %q (calls %q)", n+1, calls[anchor+n:], want, calls)
		}
		numbers[n] = anchor + n + 1
	}
	return numbers
}

// Python: test_capture_files_are_removed_on_success_and_failure.
func TestScafPortCaptureFilesRemovedOnSuccessAndFailure(t *testing.T) {
	home, _ := spineEnv(t)

	shim := installMktempShim(t)
	if rc, out, errW := scafPortSync(t, home, ""); rc != 0 {
		t.Fatalf("success sync rc = %d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	if got := shim.survivors(t); len(got) != 0 {
		t.Errorf("success path stranded captures: %v", got)
	}

	shim = installMktempShim(t)
	rc, _, errW := scafPortSync(t, home, "\n[recipes.test-ghost]\nenabled = true\n")
	if rc != 1 {
		t.Fatalf("failure sync rc = %d, want 1 (stderr=%s)", rc, errW)
	}
	if got := shim.survivors(t); len(got) != 0 {
		t.Errorf("failure path stranded captures: %v", got)
	}
}

// Python: test_trap_covers_temps_from_the_moment_they_exist. A mktemp that
// starts failing at the 4th call must leave nothing behind and fail the sync.
func TestScafPortMktempFailingFromTheFourthCallStrandsNothing(t *testing.T) {
	home, _ := spineEnv(t)
	shim := installMktempShim(t)
	shim.failFrom(t, 4)
	rc, _, errW := scafPortSync(t, home, "")
	if rc != 1 {
		t.Fatalf("sync rc = %d, want 1 (stderr=%s)", rc, errW)
	}
	if got := shim.survivors(t); len(got) != 0 {
		t.Errorf("temporaries were stranded: %v", got)
	}
}

// Python: test_recipe_temps_are_not_stranded_when_the_first_capture_fails. The
// failure lands exactly on the 4th temp of the recipe block (the first capture
// file), so the three `-t` temps created before it are the ones at risk.
func TestScafPortRecipeTempsNotStrandedWhenFirstCaptureFails(t *testing.T) {
	home, _ := spineEnv(t)
	control := installMktempShim(t)
	if rc, out, errW := scafPortSync(t, home, ""); rc != 0 {
		t.Fatalf("control sync rc = %d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	boundary := scafPortRecipeTemps(t, control)[3]

	shim := installMktempShim(t)
	shim.failFrom(t, boundary)
	rc, _, errW := scafPortSync(t, home, "")
	if rc != 1 || !strings.Contains(errW, "cannot create temporary files (check TMPDIR)") {
		t.Fatalf("sync rc = %d, want 1 with the cause named (stderr=%s)", rc, errW)
	}
	if got := shim.survivors(t); len(got) != 0 {
		t.Errorf("the three `-t` temps created before cleanup registration were stranded: %v", got)
	}
	// The failure really landed on the first capture file: its probe was never made.
	if _, err := os.Stat(filepath.Join(shim.probe, "temp"+strconv.Itoa(boundary))); err == nil {
		t.Errorf("temp%d exists although mktemp failed from call %d", boundary, boundary)
	}
}

// Python: test_five_recipe_temps_are_distinct. The recipe block asks mktemp for
// exactly three `-t` temps then two bare ones, and all five paths differ.
func TestScafPortFiveRecipeTempsAreDistinct(t *testing.T) {
	home, _ := spineEnv(t)
	shim := installMktempShim(t)
	if rc, out, errW := scafPortSync(t, home, ""); rc != 0 {
		t.Fatalf("sync rc = %d\nstdout:\n%s\nstderr:\n%s", rc, out, errW)
	}
	numbers := scafPortRecipeTemps(t, shim)
	count, err := os.ReadFile(filepath.Join(shim.probe, ".count"))
	if err != nil {
		t.Fatal(err)
	}
	if served, _ := strconv.Atoi(strings.TrimSpace(string(count))); served < numbers[len(numbers)-1] {
		t.Errorf("mktemp served %d calls, fewer than the last recipe temp %d", served, numbers[len(numbers)-1])
	}
	seen := map[string]bool{}
	for _, n := range numbers {
		path := filepath.Join(shim.probe, "temp"+strconv.Itoa(n))
		if seen[path] {
			t.Errorf("the recipe temps collided on %s", path)
		}
		seen[path] = true
	}
	if len(seen) != 5 {
		t.Errorf("distinct recipe temps = %d, want 5", len(seen))
	}
}
