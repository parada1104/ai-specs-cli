package gateway

// Guided install of the MetaMCP gateway the mcp-gateway recipe talks to
// (odd/tasks/metamcp-guided-install.md). The CLI owns the compose file, so a
// project never has to clone MetaMCP by hand, and the first boot creates the
// administrator and the endpoint API key through the API: MetaMCP's own env
// bootstrap is not reliable.
//
// The package never prints or returns a secret except as the value it writes into
// ai-specs.env.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/sync"
)

const (
	// metamcpImage is pinned: `latest` would silently change what a project runs.
	metamcpImage    = "ghcr.io/metatool-ai/metamcp:2.4.22"
	postgresImage   = "postgres:16-alpine"
	composeProject  = "ai-specs-metamcp"
	composeDirName  = "metamcp"
	composeFileName = "docker-compose.yml"
	metamcpPort     = "12008"
	defaultAdmin    = "admin@ai-specs.local"
	apiKeyName      = "ai-specs-endpoint"
)

// Info is what the caller needs to decide whether an install is possible.
type Info struct {
	Active      bool
	Base        string
	Local       bool
	Reachable   bool
	EmailEnv    string
	PasswordEnv string
	AuthEnv     string
	Slug        string
}

// Result reports what the guided run did.
type Result struct {
	AlreadyRunning bool
	Installed      bool
	Bootstrapped   bool
	ComposePath    string
	EndpointURL    string
	CreatedAPIKey  bool
	EnvPath        string
	EnvWrote       bool
}

// Options carries the seams: the runner executes docker, the clock and timeout
// bound the health wait, and the credentials let a caller supply its own.
type Options struct {
	Home     string
	Out      io.Writer
	Runner   func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error
	Timeout  time.Duration
	Interval time.Duration
	Email    string
	Password string
	// KeyName names the endpoint key created in the gateway.
	KeyName string
}

func (o Options) runner() func(context.Context, string, []string, io.Writer, io.Writer) error {
	if o.Runner != nil {
		return o.Runner
	}
	return func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		return cmd.Run()
	}
}

func (o Options) timeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}
	return 3 * time.Minute
}

func (o Options) interval() time.Duration {
	if o.Interval > 0 {
		return o.Interval
	}
	return 2 * time.Second
}

// Inspect reads the project's managed configuration and probes the gateway.
func Inspect(root string) Info {
	cfg := sync.GatewayManagedConfigFor(root)
	info := Info{
		Active:      cfg.Active,
		Base:        cfg.Base,
		EmailEnv:    cfg.EmailEnv,
		PasswordEnv: cfg.PasswordEnv,
		AuthEnv:     cfg.AuthEnv,
		Slug:        cfg.Slug,
	}
	if !cfg.Active {
		return info
	}
	info.Local = IsLocalURL(cfg.Base)
	info.Reachable = sync.GatewayReachable(cfg.Base)
	return info
}

// IsLocalURL reports whether the gateway URL points at this machine, which is the
// only case where the CLI may install anything.
func IsLocalURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "127.0.0.1", "localhost", "::1", "host.docker.internal":
		return true
	}
	return false
}

// Port returns the port the URL asks for, defaulting to MetaMCP's own.
func Port(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Port() == "" {
		return "12010"
	}
	return parsed.Port()
}

// Up brings a local gateway to a working state: it installs and starts it when
// nothing answers, creates the administrator and the endpoint key on a first
// boot, and writes the variable values the recipe reads into ai-specs.env.
func Up(ctx context.Context, root string, info Info, opts Options) (Result, error) {
	if !info.Active {
		return Result{}, fmt.Errorf(
			"no managed mcp-gateway in this project: enable [recipes.mcp-gateway] with mode = \"managed\" and provider = \"metamcp\" first")
	}
	if info.Reachable {
		return Result{AlreadyRunning: true, EndpointURL: endpointURL(info)}, nil
	}
	if !info.Local {
		return Result{}, fmt.Errorf(
			"the gateway at %s does not answer and it is not a local URL: start it where it runs, or set [recipes.mcp-gateway.config] url to a local gateway to let ai-specs install one", info.Base)
	}
	var result Result
	composePath, err := writeCompose(opts.home(), info)
	if err != nil {
		return result, err
	}
	result.ComposePath = composePath
	if opts.Out != nil {
		fmt.Fprintf(opts.Out, "  installing %s (pinned) and starting the gateway…\n", metamcpImage)
	}
	if err := composeUp(ctx, composePath, opts); err != nil {
		return result, err
	}
	result.Installed = true
	if err := waitHealthy(ctx, info.Base, opts); err != nil {
		return result, err
	}
	email, password := opts.Email, opts.Password
	if email == "" {
		email = sync.GatewayEnvValue(root, info.EmailEnv)
	}
	if password == "" {
		password = sync.GatewayEnvValue(root, info.PasswordEnv)
	}
	if email == "" {
		email = defaultAdmin
	}
	if password == "" {
		password = generateSecret()
	}
	keyName := opts.KeyName
	if keyName == "" {
		keyName = apiKeyName
	}
	bootstrap, err := sync.EnsureGatewayAdmin(info.Base, email, password, "ai-specs", keyName)
	if err != nil {
		return result, err
	}
	result.Bootstrapped = true
	result.CreatedAPIKey = bootstrap.CreatedKey
	result.EndpointURL = endpointURL(info)

	values := map[string]string{info.EmailEnv: email, info.PasswordEnv: password}
	if info.AuthEnv == "" {
		if opts.Out != nil {
			fmt.Fprintf(opts.Out, "  ! the recipe declares no auth_env: the endpoint API key was created as %q but not written anywhere; declare auth_env to store its value\n", keyName)
		}
	} else {
		values[info.AuthEnv] = bootstrap.APIKey
	}
	path, wrote, err := sync.MergeHarnessEnvMissing(root, values)
	if err != nil {
		return result, err
	}
	result.EnvPath, result.EnvWrote = path, wrote
	return result, nil
}

// endpointURL is the URL the agents point at for this project.
func endpointURL(info Info) string {
	return strings.TrimRight(info.Base, "/") + "/metamcp/" + info.Slug + "/mcp"
}

func (o Options) home() string {
	if o.Home != "" {
		return o.Home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".ai-specs"
	}
	return filepath.Join(home, ".ai-specs")
}

// writeCompose writes the CLI's own compose file for this gateway. Secrets are
// generated once and live only in this 0600 file and in ai-specs.env.
func writeCompose(home string, info Info) (string, error) {
	dir := filepath.Join(home, composeDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, composeFileName)
	port := Port(info.Base)
	body := fmt.Sprintf(`# Managed by ai-specs (recipe mcp-gateway, managed mode). Delete this directory to
# forget the installation; the CLI recreates it with fresh credentials.
services:
  postgres:
    image: %s
    container_name: %s-pg
    environment:
      POSTGRES_USER: metamcp_user
      POSTGRES_PASSWORD: %s
      POSTGRES_DB: metamcp_db
    volumes:
      - %s-pgdata:/var/lib/postgresql/data
  app:
    image: %s
    container_name: %s-app
    depends_on:
      - postgres
    ports:
      - "127.0.0.1:%s:%s"
    environment:
      POSTGRES_HOST: postgres
      POSTGRES_PORT: "5432"
      POSTGRES_USER: metamcp_user
      POSTGRES_PASSWORD: %s
      POSTGRES_DB: metamcp_db
      DATABASE_URL: postgresql://metamcp_user:%s@postgres:5432/metamcp_db
      APP_URL: http://localhost:%s
      NEXT_PUBLIC_APP_URL: http://localhost:%s
      BETTER_AUTH_SECRET: %s
      TRANSFORM_LOCALHOST_TO_DOCKER_INTERNAL: "false"
      LOG_LEVEL: info
volumes:
  %s-pgdata:
`,
		postgresImage, composeProject, composeDBPassword(home), composeProject,
		metamcpImage, composeProject, port, metamcpPort,
		composeDBPassword(home), composeDBPassword(home), port, port,
		composeAuthSecret(home), composeProject)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// composeDBPassword and composeAuthSecret keep the generated secrets stable
// across runs: re-writing the file must not rotate the database credentials of a
// running instance.
func composeDBPassword(home string) string { return persistedSecret(home, "postgres-password") }

func composeAuthSecret(home string) string { return persistedSecret(home, "auth-secret") }

func persistedSecret(home, name string) string {
	path := filepath.Join(home, composeDirName, name)
	if raw, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(raw)) != "" {
		return strings.TrimSpace(string(raw))
	}
	secret := generateSecret()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = os.WriteFile(path, []byte(secret+"\n"), 0o600)
	return secret
}

func composeUp(ctx context.Context, composePath string, opts Options) error {
	run := opts.runner()
	if err := run(ctx, "docker", []string{"compose", "-f", composePath, "-p", composeProject, "up", "-d"},
		opts.Out, opts.Out); err != nil {
		return fmt.Errorf("mcp-gateway: docker compose up failed: %w (is Docker running?)", err)
	}
	return nil
}

// waitHealthy blocks until the gateway answers or the timeout expires.
func waitHealthy(ctx context.Context, base string, opts Options) error {
	deadline := time.Now().Add(opts.timeout())
	for {
		if sync.GatewayReachable(base) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("mcp-gateway: the gateway did not answer at %s within %s; check `docker compose -f %s logs`",
				base, opts.timeout(), filepath.Join(opts.home(), composeDirName, composeFileName))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(opts.interval()):
		}
	}
}

// generateSecret returns a 32-character URL-safe secret.
func generateSecret() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
