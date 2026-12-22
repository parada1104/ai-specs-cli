//go:build unix

package gateway

// runtime "local" against fake git, pnpm and node on PATH: the services are
// real detached processes, so start, liveness and stop are the real ones.

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-specs.dev/ai-specs/internal/sync"
)

const fakeDatabasePassword = "test-placeholder-db-value"

// fakeTools puts git, pnpm and node stand-ins on PATH and returns their call
// log; the environment each of them got goes to the same path plus ".env".
func fakeTools(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "calls.log")
	scripts := map[string]string{
		"git":  `[ "$1" = rev-parse ] && echo ` + sync.GatewayMetaMCPCommit + `; exit 0`,
		"pnpm": `[ "$1" = --version ] && echo 10.29.3; exit 0`,
		"node": `case "$1" in
--version) echo v20.19.0 ;;
-e) echo 160004 ;;
*drizzle-kit*) echo "migrating $DATABASE_URL" ;;
*) exec sleep 60 ;;
esac`,
	}
	for name, body := range scripts {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\n" +
			"{ echo \"== " + name + " $*\"; env; } >> '" + log + ".env'\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// fakeDatabase is a listener standing for the user's Postgres.
func fakeDatabase(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return "postgresql://user:" + fakeDatabasePassword + "@" + listener.Addr().String() + "/db"
}

func TestLocalPreflightRefusals(t *testing.T) {
	root := managedProject(t, "http://127.0.0.1:12010")
	info := Info{Active: true, Base: "http://127.0.0.1:12010", Local: true, Runtime: "local"}
	free := Options{Home: t.TempDir(), PortBusy: func(string) bool { return false }}
	check := func(opts Options, info Info, want ...string) {
		t.Helper()
		err := LocalPreflight(context.Background(), root, info, opts)
		for _, w := range want {
			if err == nil || !strings.Contains(err.Error(), w) {
				t.Errorf("error = %v, want it to contain %q", err, w)
			}
		}
		if err != nil && strings.Contains(err.Error(), fakeDatabasePassword) {
			t.Errorf("error carries the password: %v", err)
		}
	}

	path := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	check(free, info, "Node 20.19 or newer (found none)", "pnpm 10", "git", "install it yourself")
	t.Setenv("PATH", path)

	fakeTools(t)
	t.Setenv(LocalDatabaseEnv, "")
	check(free, info, "ai-specs credentials set METAMCP_DATABASE_URL")
	t.Setenv(LocalDatabaseEnv, "mysql://user:"+fakeDatabasePassword+"@localhost/db")
	check(free, info, "not a postgresql:// URL")
	t.Setenv(LocalDatabaseEnv, "postgresql://user:"+fakeDatabasePassword+"@127.0.0.1:1/db")
	check(free, info, "no Postgres answers at 127.0.0.1:1")

	t.Setenv(LocalDatabaseEnv, fakeDatabase(t))
	busy := free
	busy.PortBusy = func(port string) bool { return port == "12009" }
	check(busy, info, "port 12009 is already in use")
	backendPort := info
	backendPort.Base = "http://127.0.0.1:12009"
	check(free, backendPort, "MetaMCP's own backend port")
}

func TestAtLeast(t *testing.T) {
	for version, want := range map[string]bool{"20.19.0": true, "22.1.0": true, "20.18.9": false, "18.20.0": false, "": false} {
		if got := atLeast(version, localNodeMin); got != want {
			t.Errorf("atLeast(%q) = %v", version, got)
		}
	}
}

func TestGatewayUpLocalInstallsStartsRestartsAndStops(t *testing.T) {
	log := fakeTools(t)
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	isolatedCredentials(t)
	t.Setenv(LocalDatabaseEnv, fakeDatabase(t))
	home := t.TempDir()
	info := adminInfo(fake.srv.URL)
	info.Runtime = "local"
	// The fake gateway holds the port and answers in place of the services.
	opts := Options{Home: home, PortBusy: func(string) bool { return false }}
	t.Cleanup(func() { _, _ = Down(opts) })
	// The fake install holds no apps/ tree; the services need it as their cwd.
	if err := os.MkdirAll(localRoot(home), 0o700); err != nil {
		t.Fatal(err)
	}
	makeApps := func() {
		for _, dir := range []string{"apps/backend", "apps/frontend"} {
			if err := os.MkdirAll(filepath.Join(localSourceDir(home), dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	makeApps()
	if err := os.WriteFile(filepath.Join(localSourceDir(home), localInstalledTag), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := Up(context.Background(), root, info, opts)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if result.Installed || !result.Bootstrapped || !result.EnvWrote || !localRunning(home, "backend") || !localRunning(home, "frontend") {
		t.Fatalf("result = %+v, want started (not installed) and bootstrapped", result)
	}
	logged, err := os.ReadFile(result.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(logged), fakeDatabasePassword) || !strings.Contains(string(logged), "<METAMCP_DATABASE_URL>") {
		t.Fatalf("log = %q, want the database URL redacted", logged)
	}
	for _, path := range []string{result.LogPath, localPIDFile(home, "backend")} {
		if stat, err := os.Stat(path); err != nil || stat.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v, want 0600", path, stat, err)
		}
	}
	calls, _ := os.ReadFile(log)
	if strings.Contains(string(calls), fakeDatabasePassword) {
		t.Fatal("the database URL reached an argument list")
	}
	// It runs commands on this host: registration closes on every first boot,
	// also when the administrator already existed.
	if got := strings.Join(fake.closed, " "); got != "setSignupDisabled setSsoSignupDisabled" {
		t.Fatalf("closed = %q, want both the form and SSO", got)
	}

	// Reachable and running: a no-op.
	up := info
	up.Reachable = true
	if result, err = Up(context.Background(), root, up, opts); err != nil || !result.AlreadyRunning {
		t.Fatalf("second run: %+v, %v", result, err)
	}

	stopped, err := Down(opts)
	if err != nil || !stopped || localRunning(home, "backend") || localRunning(home, "frontend") {
		t.Fatalf("Down = %v, %v", stopped, err)
	}
	if stopped, err = Down(opts); err != nil || stopped {
		t.Fatalf("second Down = %v, %v", stopped, err)
	}
}

// Something else on the URL is never replaced by --recreate.
func TestGatewayUpLocalRecreateRefusesAForeignGateway(t *testing.T) {
	fake := newFakeGateway(t)
	info := adminInfo(fake.srv.URL)
	info.Runtime, info.Reachable = "local", true
	_, err := Up(context.Background(), managedProject(t, fake.srv.URL), info, Options{Home: t.TempDir(), Recreate: true})
	if err == nil || !strings.Contains(err.Error(), "something else answers") {
		t.Fatalf("error = %v", err)
	}
}

// What the shell that ran gateway up exports never reaches the install, the
// build, the migrations or the services.
func TestLocalProcessesGetOnlyTheAllowedEnvironment(t *testing.T) {
	log := fakeTools(t) + ".env"
	t.Setenv("AI_SPECS_TEST_EXPORTED_SECRET", "distinctive-placeholder-value")
	t.Setenv("METAMCP_ADMIN_PASSWORD", "distinctive-placeholder-admin")
	t.Setenv("npm_config_registry", "https://registry.example.test")
	t.Setenv("LC_ALL", "C")
	t.Setenv(LocalDatabaseEnv, fakeDatabase(t))
	fake := newFakeGateway(t)
	root := managedProject(t, fake.srv.URL)
	opts := Options{Home: t.TempDir()}
	t.Cleanup(func() { _, _ = Down(opts) })

	built, err := buildLocal(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"apps/backend", "apps/frontend"} {
		if err := os.MkdirAll(filepath.Join(built, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(built, localSourceDir(opts.Home)); err != nil {
		t.Fatal(err)
	}
	info := adminInfo(fake.srv.URL)
	info.Runtime = "local"
	if err := startLocal(context.Background(), root, info, opts, filepath.Join(t.TempDir(), "log")); err != nil {
		t.Fatal(err)
	}
	var seen string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		raw, _ := os.ReadFile(log)
		seen = string(raw)
		// The services are detached: wait for both to have written theirs.
		if strings.Count(seen, "\nDATABASE_URL=") >= 4 || time.Now().After(deadline) {
			break
		}
	}
	for _, started := range []string{"== pnpm install", "== pnpm build", "== git fetch", "drizzle-kit", "index.js", "next start"} {
		if !strings.Contains(seen, started) {
			t.Fatalf("no environment recorded for %q", started)
		}
	}
	if strings.Contains(seen, "distinctive-placeholder") {
		t.Fatal("an exported variable reached a local process")
	}
	services := seen[strings.Index(seen, "== node -e"):]
	if strings.Contains(services, "npm_config_registry") {
		t.Fatal("the services got the package manager settings")
	}
	for _, want := range []string{"\nPATH=", "\nLC_ALL=C\n", "\nnpm_config_registry="} {
		if !strings.Contains(seen, want) {
			t.Fatalf("the allowed %q was not passed", want)
		}
	}
}

// A failed build leaves nothing installed and no temporary directory.
func TestBuildLocalRefusesAnotherCommit(t *testing.T) {
	fakeTools(t)
	bin := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0]
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho 0000\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if _, err := buildLocal(context.Background(), Options{Home: home}); err == nil || !strings.Contains(err.Error(), "is not the pinned") {
		t.Fatalf("error = %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(localRoot(home), ".build-*")); len(left) != 0 || localInstalled(home) {
		t.Fatalf("left behind: %v", left)
	}
}

func TestLocalBackendStaysOnLoopback(t *testing.T) {
	log := fakeTools(t) + ".env"
	t.Setenv(LocalDatabaseEnv, fakeDatabase(t))
	t.Setenv("BACKEND_HOST", "0.0.0.0")
	fake := newFakeGateway(t)
	fake.failClose = true
	info := adminInfo(fake.srv.URL)
	info.Runtime = "local"
	isolatedCredentials(t)
	opts := Options{Home: t.TempDir(), PortBusy: func(string) bool { return false }}
	t.Cleanup(func() { _, _ = Down(opts) })
	for _, dir := range []string{"apps/backend", "apps/frontend"} {
		if err := os.MkdirAll(filepath.Join(localSourceDir(opts.Home), dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(localSourceDir(opts.Home), localInstalledTag), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if plan := LocalPlan(info, opts); strings.Contains(plan, "all interfaces") || !strings.Contains(plan, "both on 127.0.0.1") {
		t.Fatalf("plan:\n%s", plan)
	}
	// Registration that cannot be closed stops the gateway: the next run boots it again.
	if _, err := Up(context.Background(), managedProject(t, fake.srv.URL), info, opts); err == nil || !strings.Contains(err.Error(), "registration") {
		t.Fatalf("error = %v", err)
	}
	if localRunning(opts.Home, "backend") || localRunning(opts.Home, "frontend") {
		t.Fatal("a gateway with open registration was left running")
	}
	raw, _ := os.ReadFile(log)
	services := ""
	for _, call := range strings.Split(string(raw), "== ") { // git also runs for the CLI itself, with the caller's environment
		if strings.HasPrefix(call, "node -e") || strings.HasPrefix(call, "node dist") || strings.HasPrefix(call, "node node_modules") {
			services += call
		}
	}
	if !strings.Contains(services, "\nBACKEND_HOST=127.0.0.1\n") || strings.Contains(services, "BACKEND_HOST=0.0.0.0") {
		t.Fatal("the services were not told to listen on loopback only")
	}
}
