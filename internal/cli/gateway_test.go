package cli

// The guided gateway verb (odd/tasks/metamcp-guided-install.md S1, S5, S6): the
// refusals, the non-TTY next step, and the wizard's offer.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gatewayManifestProject(t *testing.T, config string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "ai-specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "[project]\nname = 'My App'\n"
	if config != "" {
		body += "\n[recipes.mcp-gateway]\nenabled = true\n\n[recipes.mcp-gateway.config]\n" + config
	}
	if err := os.WriteFile(filepath.Join(dir, "ai-specs.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// S1/S5: without a TTY the command never installs on its own and names what to
// run instead.
func TestGatewayUpPrintsTheNextStepWithoutATTY(t *testing.T) {
	root := gatewayManifestProject(t, "mode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:1'\n")
	var stdout, stderr bytes.Buffer
	rc := Run([]string{"gateway", "up", "--root", root}, t.TempDir(), nil, &stdout, &stderr)
	if rc != 1 {
		t.Fatalf("rc = %d, want 1\nstdout: %s\nstderr: %s", rc, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "gateway up --yes") {
		t.Fatalf("stderr = %q, want the --yes hint", stderr.String())
	}
}

// S1: a project without managed mode is not a gateway project.
func TestGatewayUpRefusesWithoutManagedMode(t *testing.T) {
	root := gatewayManifestProject(t, "")
	var stdout, stderr bytes.Buffer
	rc := Run([]string{"gateway", "up", "--root", root}, t.TempDir(), nil, &stdout, &stderr)
	if rc != 1 || !strings.Contains(stderr.String(), "does not enable the managed gateway") {
		t.Fatalf("rc=%d stderr=%q, want the managed-mode refusal", rc, stderr.String())
	}
}

// S4: a remote URL is never installed over.
func TestGatewayUpRefusesARemoteGateway(t *testing.T) {
	root := gatewayManifestProject(t, "mode = 'managed'\nprovider = 'metamcp'\nurl = 'https://mcp.example.com'\n")
	var stdout, stderr bytes.Buffer
	rc := Run([]string{"gateway", "up", "--root", root, "--yes"}, t.TempDir(), nil, &stdout, &stderr)
	if rc != 1 || !strings.Contains(stderr.String(), "not a local URL") {
		t.Fatalf("rc=%d stderr=%q, want the remote refusal", rc, stderr.String())
	}
}

// S5: the flow closes by printing the sync command when it cannot ask.
func TestGatewayUpOffersTheFirstSync(t *testing.T) {
	root := t.TempDir()
	var stdout, stderr bytes.Buffer
	rc := offerFirstSync(root, t.TempDir(), false, false, nil, nil, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("rc = %d, want 0", rc)
	}
	if !strings.Contains(stdout.String(), "next: ai-specs sync "+root) {
		t.Fatalf("stdout = %q, want the printed sync command", stdout.String())
	}
}

// S5: --no-sync always prints the command instead of asking.
func TestGatewayUpNoSyncPrintsTheCommand(t *testing.T) {
	root := t.TempDir()
	var stdout bytes.Buffer
	if rc := offerFirstSync(root, t.TempDir(), true, true, nil, nil, &stdout, &bytes.Buffer{}); rc != 0 {
		t.Fatalf("rc = %d, want 0", rc)
	}
	if !strings.Contains(stdout.String(), "ai-specs sync "+root) {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

// S6: the wizard's offer reuses the verb and, without a TTY, prints it.
func TestGatewayWizardOffersGatewayUp(t *testing.T) {
	root := gatewayManifestProject(t, "mode = 'managed'\nprovider = 'metamcp'\nurl = 'http://127.0.0.1:1'\n")
	var stdout, stderr bytes.Buffer
	offerGatewayUp(root, t.TempDir(), nil, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "ai-specs gateway up --root "+root) {
		t.Fatalf("stdout = %q, want the suggested command", stdout.String())
	}

	plain := gatewayManifestProject(t, "")
	stdout.Reset()
	offerGatewayUp(plain, t.TempDir(), nil, &stdout, &stderr)
	if stdout.Len() != 0 {
		t.Fatalf("a project without the recipe was offered the gateway: %q", stdout.String())
	}

	remote := gatewayManifestProject(t, "mode = 'managed'\nprovider = 'metamcp'\nurl = 'https://mcp.example.com'\n")
	stdout.Reset()
	offerGatewayUp(remote, t.TempDir(), nil, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "remote") {
		t.Fatalf("stdout = %q, want the remote note", stdout.String())
	}
}

// S1/S3: --help documents --recreate; the flag is accepted (not an unknown
// flag), and without it a reachable gateway is still left alone.
func TestGatewayUpRecreateFlagAcceptedAndDocumented(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if rc := Run([]string{"gateway", "up", "--help"}, t.TempDir(), nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("--help rc = %d, want 0\nstdout: %s\nstderr: %s", rc, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "--recreate") {
		t.Fatalf("help = %q, want --recreate documented", stdout.String())
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	root := gatewayManifestProject(t, "mode = 'managed'\nprovider = 'metamcp'\nurl = '"+srv.URL+"'\n")
	home := t.TempDir()

	stdout.Reset()
	stderr.Reset()
	if rc := Run([]string{"gateway", "up", "--root", root}, home, nil, &stdout, &stderr); rc != 0 ||
		!strings.Contains(stdout.String(), "already running") {
		t.Fatalf("reachable without --recreate: rc=%d stdout=%q stderr=%q, want already running", rc, stdout.String(), stderr.String())
	}

	// With --recreate the flag must be accepted: without a TTY and without
	// --yes the command refuses to proceed (rc 1) naming the recreate hint,
	// before any compose write or docker call.
	stdout.Reset()
	stderr.Reset()
	rc := Run([]string{"gateway", "up", "--root", root, "--recreate"}, home, nil, &stdout, &stderr)
	if rc != 1 || strings.Contains(stderr.String(), "unknown flag") || !strings.Contains(stderr.String(), "--recreate") {
		t.Fatalf("reachable with --recreate: rc=%d stdout=%q stderr=%q, want rc 1 naming --recreate", rc, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, "metamcp", "docker-compose.yml")); !os.IsNotExist(err) {
		t.Fatalf("compose written on the no-TTY recreate refusal (stat err = %v)", err)
	}
}

// down stops only the local runtime and says so when nothing runs.
func TestGatewayDownWithNothingRunning(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if rc := Run([]string{"gateway", "down"}, t.TempDir(), nil, &stdout, &stderr); rc != 0 ||
		!strings.Contains(stdout.String(), "no local MetaMCP is running") {
		t.Fatalf("rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
}

// The family dispatches its verb and its usage.
func TestGatewayFamilyUsageAndRoute(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if rc := Run([]string{"gateway", "--help"}, t.TempDir(), nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("rc = %d, want 0", rc)
	}
	if !strings.Contains(stdout.String(), "gateway up") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	stdout.Reset()
	if rc := Run([]string{"gateway"}, t.TempDir(), nil, &stdout, &stderr); rc != 2 {
		t.Fatalf("bare family rc = %d, want 2", rc)
	}
	stderr.Reset()
	if rc := Run([]string{"gateway", "nope"}, t.TempDir(), nil, &stdout, &stderr); rc != 2 ||
		!strings.Contains(stderr.String(), "unknown subcommand 'nope'") {
		t.Fatalf("rc=%d stderr=%q", rc, stderr.String())
	}
}
