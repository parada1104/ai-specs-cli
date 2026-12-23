package gateway

// runtime "local": MetaMCP built from the pinned commit of the fork and
// run on this host, under <AI_SPECS_HOME>/metamcp/local. It needs Node, pnpm, git and a
// Postgres the user already runs; none of them is installed or started here.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/sync"
)

const (
	// LocalDatabaseEnv names the variable holding the Postgres connection URL.
	LocalDatabaseEnv = "METAMCP_DATABASE_URL"

	localNodeMin      = "20.19"
	localPnpmMajor    = 10
	localPostgresMin  = 13
	localBackendPort  = "12009" // hardcoded by the MetaMCP backend
	localInstalledTag = ".ai-specs-installed"
)

// localProcesses are the two MetaMCP services, in start order.
var localProcesses = []string{"backend", "frontend"}

// localVersionScript asks Postgres for its version with the installed driver.
const localVersionScript = `const {Client}=require('pg');const c=new Client({connectionString:process.env.DATABASE_URL});` +
	`c.connect().then(()=>c.query('show server_version_num')).then(r=>{console.log(r.rows[0].server_version_num);return c.end()})` +
	`.catch(e=>{console.error(e.message);process.exit(1)})`

func localRoot(home string) string { return filepath.Join(home, composeDirName, "local") }

func localSourceDir(home string) string {
	return filepath.Join(localRoot(home), sync.GatewayMetaMCPCommit[:7])
}

func localInstalled(home string) bool {
	_, err := os.Stat(filepath.Join(localSourceDir(home), localInstalledTag))
	return err == nil
}

// LocalPlan describes what `gateway up` will do, before it asks.
func LocalPlan(info Info, opts Options) string {
	home := opts.home()
	var b strings.Builder
	if localInstalled(home) && !opts.Recreate {
		fmt.Fprintf(&b, "  plan: start the MetaMCP installed at %s\n", localSourceDir(home))
	} else {
		fmt.Fprintf(&b, "  plan: install MetaMCP on this host (a few minutes)\n")
		fmt.Fprintf(&b, "    source:      %s\n", sync.GatewayMetaMCPRepo)
		fmt.Fprintf(&b, "    commit:      %s\n", sync.GatewayMetaMCPCommit)
		fmt.Fprintf(&b, "    destination: %s\n", localSourceDir(home))
	}
	fmt.Fprintf(&b, "    needs:       Node %s+, pnpm %d, git, a running Postgres %d+ whose URL is in %s\n",
		localNodeMin, localPnpmMajor, localPostgresMin, LocalDatabaseEnv)
	fmt.Fprintf(&b, "    ports:       %s, and %s for the backend, both on 127.0.0.1\n",
		Port(info.Base), localBackendPort)
	return b.String()
}

// LocalPreflight checks what the local install or start needs, changing nothing.
func LocalPreflight(ctx context.Context, root string, info Info, opts Options) error {
	home := opts.home()
	var missing []string
	if version := toolVersion(ctx, "node", "--version"); !atLeast(version, localNodeMin) {
		missing = append(missing, fmt.Sprintf("Node %s or newer (found %s)", localNodeMin, orNone(version)))
	}
	if !localInstalled(home) || opts.Recreate {
		if version := toolVersion(ctx, "pnpm", "--version"); !strings.HasPrefix(version, strconv.Itoa(localPnpmMajor)+".") {
			missing = append(missing, fmt.Sprintf("pnpm %d (found %s; e.g. `npm install -g pnpm@%d`)", localPnpmMajor, orNone(version), localPnpmMajor))
		}
		if _, err := exec.LookPath("git"); err != nil {
			missing = append(missing, "git")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("mcp-gateway: runtime \"local\" needs %s on PATH; install it yourself, then run `ai-specs gateway up` again",
			strings.Join(missing, ", "))
	}
	if err := checkDatabase(sync.GatewayEnvValue(root, LocalDatabaseEnv)); err != nil {
		return err
	}
	if port := Port(info.Base); port == localBackendPort {
		return fmt.Errorf("mcp-gateway: port %s is MetaMCP's own backend port; set another one in [recipes.mcp-gateway.config] url", port)
	}
	if localRunning(home, "backend") || localRunning(home, "frontend") {
		return nil
	}
	return checkPorts(info, opts)
}

func checkPorts(info Info, opts Options) error {
	busy := opts.PortBusy
	if busy == nil {
		busy = func(port string) bool {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort("localhost", port), time.Second)
			if err != nil {
				return false
			}
			_ = conn.Close()
			return true
		}
	}
	for _, port := range []string{Port(info.Base), localBackendPort} {
		if busy(port) {
			return fmt.Errorf("mcp-gateway: port %s is already in use by another program; stop it (a container gateway: `docker compose -p %s stop`), then run `ai-specs gateway up` again", port, composeProject)
		}
	}
	return nil
}

// checkDatabase validates the connection URL and dials its server. No message
// carries the URL: it holds the password.
func checkDatabase(raw string) error {
	set := fmt.Sprintf("store it with `ai-specs credentials set %s` (postgresql://USER:PASSWORD@HOST:5432/DATABASE), then run `ai-specs gateway up` again", LocalDatabaseEnv)
	if raw == "" {
		return fmt.Errorf("mcp-gateway: runtime \"local\" needs a Postgres you run, and %s is not set; %s", LocalDatabaseEnv, set)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return fmt.Errorf("mcp-gateway: %s is not a postgresql:// URL; %s", LocalDatabaseEnv, set)
	}
	if parsed.Hostname() == "" {
		return nil // a unix socket: the version query checks it
	}
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	address := net.JoinHostPort(parsed.Hostname(), port)
	conn, err := net.DialTimeout("tcp", address, 3*time.Second)
	if err != nil {
		return fmt.Errorf("mcp-gateway: no Postgres answers at %s (from %s); start it, then run `ai-specs gateway up` again", address, LocalDatabaseEnv)
	}
	return conn.Close()
}

// toolVersion returns the version a tool prints, without its "v", or "".
func toolVersion(ctx context.Context, name, flag string) string {
	cmd := exec.CommandContext(ctx, name, flag)
	cmd.Dir = os.TempDir() // away from any package.json that pins another pnpm
	cmd.Env = localPackageEnv(nil)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
}

func atLeast(version, minimum string) bool {
	var major, minor, wantMajor, wantMinor int
	if _, err := fmt.Sscanf(version, "%d.%d", &major, &minor); err != nil {
		return false
	}
	_, _ = fmt.Sscanf(minimum, "%d.%d", &wantMajor, &wantMinor)
	return major > wantMajor || (major == wantMajor && minor >= wantMinor)
}

func orNone(version string) string {
	if version == "" {
		return "none"
	}
	return version
}

// upLocal installs MetaMCP when it is missing, starts it and runs the same
// first boot as the container.
func upLocal(ctx context.Context, root string, info Info, opts Options) (Result, error) {
	home := opts.home()
	unlock, err := acquireMountsLock(home) // one install or start per CLI home
	if err != nil {
		return Result{}, fmt.Errorf("mcp-gateway: %w; another `ai-specs gateway up` is still running", err)
	}
	defer unlock()

	running := localRunning(home, "backend") && localRunning(home, "frontend")
	if info.Reachable && !running {
		return Result{}, fmt.Errorf("mcp-gateway: something else answers at %s; stop it before recreating the local gateway", info.Base)
	}
	if err := LocalPreflight(ctx, root, info, opts); err != nil {
		return Result{}, err
	}
	result := Result{LocalDir: localSourceDir(home), LogPath: filepath.Join(localRoot(home), "metamcp.log")}
	var built string
	if !localInstalled(home) || opts.Recreate {
		if built, err = buildLocal(ctx, opts); err != nil {
			return result, err
		}
		defer os.RemoveAll(built)
	}
	// Stopped only now: a failed build leaves a running gateway alone.
	if err := stopLocal(home); err != nil {
		return result, err
	}
	if err := checkPorts(info, opts); err != nil {
		return result, err
	}
	if built != "" {
		if err := os.RemoveAll(result.LocalDir); err != nil {
			return result, err
		}
		if err := os.Rename(built, result.LocalDir); err != nil {
			return result, err
		}
		result.Installed = true
		result.Recreated = opts.Recreate && info.Reachable
	}
	if err := startLocal(ctx, root, info, opts, result.LogPath); err != nil {
		_ = stopLocal(home)
		return result, err
	}
	// Signing in again is harmless, and a start after a failed first boot
	// still needs the bootstrap.
	if result, err = bootstrapGateway(root, info, opts, result); err != nil {
		_ = stopLocal(home) // the next run boots it again instead of finding it "running"
	}
	return result, err
}

// buildLocal fetches exactly the pinned commit into a temporary directory and
// builds it there; the caller renames it into place.
func buildLocal(ctx context.Context, opts Options) (dir string, err error) {
	parent := localRoot(opts.home())
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	if dir, err = os.MkdirTemp(parent, ".build-"); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	logPath := filepath.Join(parent, "build.log")
	logFile, err := create0600(logPath)
	if err != nil {
		return dir, err
	}
	defer logFile.Close()
	env := localPackageEnv(map[string]string{
		"CI": "true", "NEXT_TELEMETRY_DISABLED": "1", "TURBO_TELEMETRY_DISABLED": "1",
		"npm_config_manage_package_manager_versions": "false",
	})
	for _, step := range [][]string{
		{"git", "init", "-q"},
		{"git", "fetch", "-q", "--depth", "1", sync.GatewayMetaMCPRepo, sync.GatewayMetaMCPCommit},
		{"git", "checkout", "-q", "--detach", "FETCH_HEAD"},
		{"git", "rev-parse", "HEAD"},
		{"pnpm", "install", "--frozen-lockfile"},
		{"pnpm", "build"},
	} {
		line := strings.Join(step, " ")
		if opts.Out != nil {
			fmt.Fprintf(opts.Out, "  %s…\n", line)
		}
		var head strings.Builder
		cmd := exec.CommandContext(ctx, step[0], step[1:]...)
		cmd.Dir, cmd.Env = dir, env
		cmd.Stdout, cmd.Stderr = logFile, logFile
		if step[1] == "rev-parse" {
			cmd.Stdout = &head
		}
		if err := cmd.Run(); err != nil {
			return dir, fmt.Errorf("mcp-gateway: `%s` failed (%w); see %s", line, err, logPath)
		}
		if step[1] == "rev-parse" && strings.TrimSpace(head.String()) != sync.GatewayMetaMCPCommit {
			return dir, fmt.Errorf("mcp-gateway: the fetched commit %q is not the pinned %s", strings.TrimSpace(head.String()), sync.GatewayMetaMCPCommit)
		}
	}
	return dir, os.WriteFile(filepath.Join(dir, localInstalledTag), []byte(sync.GatewayMetaMCPCommit+"\n"), 0o600)
}

// startLocal migrates the database, starts both services detached and waits for
// the gateway to answer. The database URL reaches them by environment only.
func startLocal(ctx context.Context, root string, info Info, opts Options, logPath string) error {
	home := opts.home()
	source := localSourceDir(home)
	backend := filepath.Join(source, "apps", "backend")
	frontend := filepath.Join(source, "apps", "frontend")
	database := sync.GatewayEnvValue(root, LocalDatabaseEnv)
	port := Port(info.Base)
	appURL := "http://localhost" + appURLSuffix(port)
	env := localEnv(map[string]string{
		"NODE_ENV": "production", "LOG_LEVEL": "info", "NEXT_TELEMETRY_DISABLED": "1",
		"DATABASE_URL": database, "APP_URL": appURL, "NEXT_PUBLIC_APP_URL": appURL,
		"BACKEND_HOST":                           "127.0.0.1",
		"BETTER_AUTH_SECRET":                     composeAuthSecret(home),
		"TRANSFORM_LOCALHOST_TO_DOCKER_INTERNAL": "false",
	})

	logFile, err := create0600(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	node := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "node", args...)
		cmd.Dir, cmd.Env = backend, env
		out, err := cmd.CombinedOutput()
		text := redact(string(out), database)
		_, _ = io.WriteString(logFile, text)
		return strings.TrimSpace(text), err
	}
	version, err := node("-e", localVersionScript)
	if err != nil {
		return fmt.Errorf("mcp-gateway: cannot connect to Postgres with %s: %s", LocalDatabaseEnv, version)
	}
	if number, _ := strconv.Atoi(version); number < localPostgresMin*10000 {
		return fmt.Errorf("mcp-gateway: Postgres %d or newer is needed (server_version_num %s)", localPostgresMin, version)
	}
	if opts.Out != nil {
		fmt.Fprintln(opts.Out, "  running the migrations and starting the gateway…")
	}
	if _, err := node(filepath.Join("node_modules", "drizzle-kit", "bin.cjs"), "migrate"); err != nil {
		return fmt.Errorf("mcp-gateway: the database migrations failed (%w); see %s", err, logPath)
	}
	host := "127.0.0.1"
	if parsed, err := url.Parse(info.Base); err == nil && parsed.Hostname() == "::1" {
		host = "::1"
	}
	commands := map[string]struct {
		dir  string
		args []string
	}{
		"backend": {backend, []string{filepath.Join("dist", "index.js")}},
		"frontend": {frontend, []string{filepath.Join("node_modules", "next", "dist", "bin", "next"),
			"start", "--hostname", host, "--port", port}},
	}
	for _, name := range localProcesses {
		cmd := exec.Command("node", commands[name].args...)
		cmd.Dir, cmd.Env = commands[name].dir, env
		cmd.Stdout, cmd.Stderr = logFile, logFile
		if err := startDetached(cmd, localPIDFile(home, name)); err != nil {
			return fmt.Errorf("mcp-gateway: starting the %s failed: %w", name, err)
		}
	}
	return waitLocal(ctx, info.Base, opts, logPath)
}

// waitLocal is waitHealthy that also gives up as soon as a service exits.
func waitLocal(ctx context.Context, base string, opts Options, logPath string) error {
	deadline := time.Now().Add(opts.timeout())
	for {
		for _, name := range localProcesses {
			if !localRunning(opts.home(), name) {
				return fmt.Errorf("mcp-gateway: the %s exited while starting; see %s", name, logPath)
			}
		}
		if sync.GatewayReachable(base) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("mcp-gateway: the gateway did not answer at %s within %s; see %s", base, opts.timeout(), logPath)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(opts.interval()):
		}
	}
}

// Down stops the local gateway; stopped is false when none was running.
func Down(opts Options) (stopped bool, err error) {
	home := opts.home()
	stopped = slices.ContainsFunc(localProcesses, func(name string) bool { return localRunning(home, name) })
	return stopped, stopLocal(home)
}

// ContainerComposePath is the CLI-managed compose file, or "" when none exists.
func ContainerComposePath(opts Options) string {
	path := filepath.Join(opts.home(), composeDirName, composeFileName)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func localPIDFile(home, name string) string {
	return filepath.Join(localRoot(home), name+".pid")
}

// localInherited is what MetaMCP, its build and its migrations get from the
// shell that ran gateway up, which may export secrets: these names and LC_*.
var localInherited = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "LANG", "TZ",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy",
	"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR",
}

// localEnv is the allowed part of the process environment plus the given values.
func localEnv(values map[string]string) []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := values[name]; replaced || !(slices.Contains(localInherited, name) || strings.HasPrefix(name, "LC_")) {
			continue
		}
		env = append(env, entry)
	}
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	return env
}

// localPackageEnv adds the package manager's own settings, which the install and
// the build need and the running services do not.
func localPackageEnv(values map[string]string) []string {
	env := localEnv(values)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := values[name]; !replaced && (name == "PNPM_HOME" || strings.HasPrefix(name, "npm_config_")) {
			env = append(env, entry)
		}
	}
	return env
}

// redact removes the database URL and its password from tool output.
func redact(text, database string) string {
	text = strings.ReplaceAll(text, database, "<"+LocalDatabaseEnv+">")
	if parsed, err := url.Parse(database); err == nil && parsed.User != nil {
		if password, ok := parsed.User.Password(); ok && password != "" {
			text = strings.ReplaceAll(text, password, "<password>")
		}
	}
	return text
}

func create0600(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return file, file.Chmod(0o600)
}
