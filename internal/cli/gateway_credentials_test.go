package cli

// S4 (odd/tasks/rob-3-global-credentials.md): the MetaMCP administrator values are
// asked for at recipe add / configure-recipes, stored in the global credentials
// store, and reported by name only.

import (
	"bytes"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/gateway"
)

const managedGatewayConfig = "mode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:1'\n"

// fakeAdminAsker scripts the two administrator prompts and records which names
// were asked, in order.
type fakeAdminAsker struct {
	email, password string
	asked           []string
}

func (f *fakeAdminAsker) Text(name, _ string) (string, bool) {
	f.asked = append(f.asked, name)
	return f.email, true
}

func (f *fakeAdminAsker) Password(name, _ string) (string, bool) {
	f.asked = append(f.asked, name)
	return f.password, true
}

// isolatedAdminCredentials gives one test its own global credentials store and
// clears the administrator variables from the process environment.
func isolatedAdminCredentials(t *testing.T) credentials.Store {
	t.Helper()
	t.Setenv("AI_SPECS_HOME", t.TempDir())
	t.Setenv("METAMCP_ADMIN_EMAIL", "")
	t.Setenv("METAMCP_ADMIN_PASSWORD", "")
	return credentials.Store{Dir: credentials.DefaultDir()}
}

// S4: endpoint mode never prompts and never prints anything.
func TestCollectGatewayAdminSkipsEndpointMode(t *testing.T) {
	store := isolatedAdminCredentials(t)
	root := gatewayManifestProject(t, "mode = 'endpoint'\nprovider = 'executor'\n")
	ask := &fakeAdminAsker{email: "admin@example.test", password: "test-placeholder-never-printed-" + t.Name()}
	var out bytes.Buffer
	names, err := collectGatewayAdmin(root, ask, store, &out)
	if err != nil || len(names) != 0 || len(ask.asked) != 0 || out.Len() != 0 {
		t.Fatalf("names=%v err=%v asked=%v out=%q, want nothing in endpoint mode", names, err, ask.asked, out.String())
	}
}

// S4: a name that already resolves (here the process environment) is not prompted.
func TestCollectGatewayAdminPromptsOnlyUnresolvedNames(t *testing.T) {
	store := isolatedAdminCredentials(t)
	t.Setenv("METAMCP_ADMIN_EMAIL", "from-process@example.test")
	root := gatewayManifestProject(t, managedGatewayConfig)
	password := "test-placeholder-never-printed-" + t.Name()
	ask := &fakeAdminAsker{password: password}
	names, err := collectGatewayAdmin(root, ask, store, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if strings.Join(ask.asked, ",") != "METAMCP_ADMIN_PASSWORD" {
		t.Fatalf("asked = %v, want only the unresolved password", ask.asked)
	}
	if strings.Join(names, ",") != "METAMCP_ADMIN_PASSWORD" {
		t.Fatalf("stored = %v, want only METAMCP_ADMIN_PASSWORD", names)
	}
	values, _ := store.Values()
	if _, copied := values["METAMCP_ADMIN_EMAIL"]; copied || values["METAMCP_ADMIN_PASSWORD"] != password {
		t.Fatalf("store = %v, want the password only", values)
	}
}

// S4: non-blank answers are stored, and neither value is echoed.
func TestCollectGatewayAdminStoresAnswersWithoutEchoing(t *testing.T) {
	store := isolatedAdminCredentials(t)
	root := gatewayManifestProject(t, managedGatewayConfig)
	password := "test-placeholder-never-printed-" + t.Name()
	ask := &fakeAdminAsker{email: "admin@example.test", password: password}
	var out bytes.Buffer
	names, err := collectGatewayAdmin(root, ask, store, &out)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if strings.Join(names, ",") != "METAMCP_ADMIN_EMAIL,METAMCP_ADMIN_PASSWORD" {
		t.Fatalf("stored = %v", names)
	}
	values, _ := store.Values()
	if values["METAMCP_ADMIN_EMAIL"] != "admin@example.test" || values["METAMCP_ADMIN_PASSWORD"] != password {
		t.Fatalf("store = %v, want both answers", values)
	}
	for _, secret := range []string{"admin@example.test", password} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("output echoed %q: %s", secret, out.String())
		}
	}
}

// S4: a blank answer skips its name; gateway up then defaults or generates it.
func TestCollectGatewayAdminSkipsBlankAnswers(t *testing.T) {
	store := isolatedAdminCredentials(t)
	root := gatewayManifestProject(t, managedGatewayConfig)
	ask := &fakeAdminAsker{email: "   ", password: ""}
	names, err := collectGatewayAdmin(root, ask, store, &bytes.Buffer{})
	if err != nil || len(names) != 0 {
		t.Fatalf("names=%v err=%v, want nothing stored", names, err)
	}
	values, _ := store.Values()
	if len(values) != 0 {
		t.Fatalf("store = %v, want empty", values)
	}
}

// S4: without a terminal nothing is asked; the exact set commands are printed.
func TestCollectGatewayAdminWithoutTTYPrintsHints(t *testing.T) {
	store := isolatedAdminCredentials(t)
	root := gatewayManifestProject(t, managedGatewayConfig)
	var out bytes.Buffer
	names, err := collectGatewayAdmin(root, nil, store, &out)
	if err != nil || len(names) != 0 {
		t.Fatalf("names=%v err=%v, want nothing stored", names, err)
	}
	for _, hint := range []string{"ai-specs credentials set METAMCP_ADMIN_EMAIL", "ai-specs credentials set METAMCP_ADMIN_PASSWORD"} {
		if !strings.Contains(out.String(), hint) {
			t.Fatalf("output = %q, want the hint %q", out.String(), hint)
		}
	}
}

// S4: the verb's result names the stored variables and the endpoint API key, and
// never a value.
func TestGatewayUpReportsNamesAndTheAPIKeyOnly(t *testing.T) {
	info := gateway.Info{AuthEnv: "GW_KEY"}
	var out bytes.Buffer
	printGatewayUpResult(&out, info, gateway.Result{
		Bootstrapped:      true,
		StoredCredentials: []string{"METAMCP_ADMIN_EMAIL", "METAMCP_ADMIN_PASSWORD"},
		CredentialsDir:    "/home/x/.ai-specs/credentials",
		EnvPath:           "/proj/ai-specs.env",
		EnvWrote:          true,
		EndpointURL:       "http://127.0.0.1:12010/metamcp/my-app/mcp",
	})
	got := out.String()
	for _, want := range []string{
		"gateway: stored METAMCP_ADMIN_EMAIL, METAMCP_ADMIN_PASSWORD in ai-specs credentials (/home/x/.ai-specs/credentials)",
		"gateway: wrote the endpoint API key (GW_KEY) to /proj/ai-specs.env",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output = %q, want %q", got, want)
		}
	}
}

// S4: when the key was already set, the line says so and no store line appears
// without stored names.
func TestGatewayUpKeptAPIKeyLine(t *testing.T) {
	var out bytes.Buffer
	printGatewayUpResult(&out, gateway.Info{AuthEnv: "GW_KEY"}, gateway.Result{
		EnvPath: "/proj/ai-specs.env", EndpointURL: "http://127.0.0.1:12010/metamcp/my-app/mcp",
	})
	got := out.String()
	if !strings.Contains(got, "gateway: the endpoint API key is already set in /proj/ai-specs.env (kept)") {
		t.Fatalf("output = %q, want the kept line", got)
	}
	if strings.Contains(got, "stored") {
		t.Fatalf("output = %q, want no store line without stored names", got)
	}
}

// Item 5 (ROB-3 R2): only blank detection trims a secret. A password's leading and
// trailing spaces are part of the value, so it is stored intact and never echoed.
func TestCollectGatewayAdminKeepsSecretSpaces(t *testing.T) {
	store := isolatedAdminCredentials(t)
	root := gatewayManifestProject(t, managedGatewayConfig)
	password := "  test-placeholder-never-printed-" + t.Name() + "  "
	ask := &fakeAdminAsker{email: "admin@example.test", password: password}
	var out bytes.Buffer
	if _, err := collectGatewayAdmin(root, ask, store, &out); err != nil {
		t.Fatalf("collect: %v", err)
	}
	values, _ := store.Values()
	if values["METAMCP_ADMIN_PASSWORD"] != password {
		t.Fatalf("stored %d bytes, want the %d-byte answer intact", len(values["METAMCP_ADMIN_PASSWORD"]), len(password))
	}
	if strings.Contains(out.String(), strings.TrimSpace(password)) {
		t.Fatal("output echoed the password")
	}
}
