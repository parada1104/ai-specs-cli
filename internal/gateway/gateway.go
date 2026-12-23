package gateway

// Guided install of the MetaMCP gateway the mcp-gateway recipe talks to
// (odd/tasks/metamcp-guided-install.md). The CLI owns the compose file, so a
// project never has to clone MetaMCP by hand, and the first boot creates the
// administrator and the endpoint API key through the API: MetaMCP's own env
// bootstrap is not reliable.
//
// The package never prints or returns a secret except as the value it writes into
// ai-specs.env or the global credentials store (the administrator values only;
// the endpoint API key goes to ai-specs.env alone).

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/upgrade"
)

const (
	postgresImage   = "postgres:16-alpine"
	composeProject  = "ai-specs-metamcp"
	composeDirName  = "metamcp"
	composeFileName = "docker-compose.yml"
	metamcpPort     = "12008"
	composeDBUser   = "metamcp_user"
	composeDBName   = "metamcp_db"
	defaultAdmin    = "admin@ai-specs.local"
	apiKeyName      = "ai-specs-endpoint"
)

// Info is what the caller needs to decide whether an install is possible.
type Info struct {
	Active bool
	// Invalid is the recipe config validation error (see sync.GatewayManagedConfig).
	Invalid string
	Base    string
	Runtime string
	// Image is the effective MetaMCP image: configured config.image or the
	// pin (sync.GatewayMetaMCPImage); empty means the pin.
	Image       string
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
	// Recreated reports that a live gateway was recomposed and restarted
	// via --recreate (Installed is also set).
	Recreated bool
	// LocalDir and LogPath are set by runtime "local" only.
	LocalDir      string
	LogPath       string
	Bootstrapped  bool
	ComposePath   string
	EndpointURL   string
	CreatedAPIKey bool
	EnvPath       string
	EnvWrote      bool
	// StoredCredentials names the administrator variables this run stored in the
	// global credentials store (names only); CredentialsDir is that store.
	StoredCredentials []string
	CredentialsDir    string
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
	// InstallContainerArtifact installs the missing verified linux artifact
	// for the newest host managed binary (seam; nil installs for real).
	InstallContainerArtifact func(home, tag string) error
	// InstallContainerCLI installs the missing verified linux CLI artifact
	// for a project with a managed CLI server (seam; nil installs for real).
	InstallContainerCLI func(home string) error
	// Recreate skips the already-running early return: every validation
	// and installation step still runs (refusing without writing the
	// compose on failure), then the compose is rewritten and
	// `docker compose up -d` recreates the changed services.
	Recreate bool
	// PortBusy reports a taken local port (seam of runtime "local"; nil dials
	// it for real).
	PortBusy func(port string) bool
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
		Invalid:     cfg.Invalid,
		Base:        cfg.Base,
		Runtime:     cfg.Runtime,
		Image:       cfg.Image,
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

// Port returns the port the URL asks for: the explicit port when present,
// else the scheme's default (80 for http, 443 for https). The 12010
// fallback remains only for a URL that does not parse or uses another
// scheme.
func Port(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "12010"
	}
	if port := parsed.Port(); port != "" {
		return port
	}
	switch {
	case strings.EqualFold(parsed.Scheme, "http"):
		return "80"
	case strings.EqualFold(parsed.Scheme, "https"):
		return "443"
	}
	return "12010"
}

// appURLSuffix renders the published port into APP_URL: port 80 is omitted
// (http://localhost), every other port is explicit, so the default
// http://127.0.0.1:12010 rendering is byte-identical to before.
func appURLSuffix(port string) string {
	if port == "80" {
		return ""
	}
	return ":" + port
}

// Up brings a local gateway to a working state: it installs and starts it when
// nothing answers, creates the administrator and the endpoint key on a first
// boot, stores the administrator values in the global credentials store, and
// writes only the endpoint API key into ai-specs.env.
func Up(ctx context.Context, root string, info Info, opts Options) (Result, error) {
	if !info.Active {
		return Result{}, fmt.Errorf(
			"no managed mcp-gateway in this project: enable [recipes.mcp-gateway] with mode = \"managed\" and provider = \"metamcp\" first")
	}
	if info.Reachable && !opts.Recreate {
		return Result{AlreadyRunning: true, EndpointURL: endpointURL(info)}, nil
	}
	runtimeMode := info.Runtime
	if runtimeMode == "" {
		runtimeMode = "container"
	}
	if !info.Local {
		return Result{}, fmt.Errorf(
			"the gateway at %s does not answer and it is not a local URL: start it where it runs, or set [recipes.mcp-gateway.config] url to a local gateway to let ai-specs install one", info.Base)
	}
	if runtimeMode == "remote" {
		return Result{}, fmt.Errorf(`runtime "remote": ai-specs does not install a remote MetaMCP; start it where it runs`)
	}
	if runtimeMode == "local" {
		return upLocal(ctx, root, info, opts)
	}
	if err := upPreflight(ctx, info, opts); err != nil {
		return Result{}, err
	}
	if err := opts.ensureContainerArtifact(); err != nil {
		return Result{}, err
	}
	extraMounts, hasManagedCLI, err := sync.GatewayProjectMounts(root, opts.home())
	if err != nil {
		return Result{}, fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
	}
	if hasManagedCLI || sync.GatewayRegistryNeedsManagedCLI(opts.home()) {
		if err := opts.ensureContainerCLI(); err != nil {
			return Result{}, err
		}
	}
	if err := opts.ensureCustomImageAvailable(ctx, info); err != nil {
		return Result{}, err
	}
	var result Result
	// On disk registration is closed, except during the start that needs it open.
	composePath, err := writeComposeForProject(opts.home(), root, info, extraMounts, true)
	if err != nil {
		return result, err
	}
	result.ComposePath = composePath
	if opts.Out != nil {
		label := "pinned"
		if effectiveImage(info) != sync.GatewayMetaMCPImage {
			label = "configured"
		}
		verb := "installing"
		if opts.Recreate {
			verb = "recreating"
		}
		fmt.Fprintf(opts.Out, "  %s %s (%s) and starting the gateway…\n", verb, effectiveImage(info), label)
	}
	users, err := hasUsers(ctx, composePath, opts)
	if err != nil {
		return result, err
	}
	start := func(closed bool) error {
		if _, err := writeComposeForProject(opts.home(), root, info, extraMounts, closed); err != nil {
			return err
		}
		if err := composeUp(ctx, composePath, opts); err != nil {
			return err
		}
		return waitHealthy(ctx, info.Base, opts)
	}
	if users {
		if err := start(true); err != nil {
			return result, err
		}
		result.Installed, result.Recreated = true, opts.Recreate && info.Reachable
		if result.Recreated {
			// A live gateway already has its administrator and endpoint key: the
			// first-boot bootstrap would only risk a new key or new env writes.
			result.EndpointURL = endpointURL(info)
			return result, nil
		}
		return bootstrapGateway(root, info, opts, result)
	}

	// The administrator is created through sign-up: open for this one start.
	if err = start(false); err == nil {
		result.Installed = true
		result, err = bootstrapGateway(root, info, opts, result)
	}
	if err == nil {
		if opts.Out != nil {
			fmt.Fprintln(opts.Out, "  restarting the gateway with registration closed…")
		}
		err = start(true)
	}
	if err != nil {
		// Whatever failed, it may be running open: stopped, the next run tries again
		// instead of finding it "running". An interrupted ctx must not prevent it.
		ctx := context.WithoutCancel(ctx)
		_, closeErr := writeComposeForProject(opts.home(), root, info, extraMounts, true)
		if stopErr := errors.Join(closeErr, composeStop(ctx, composePath, opts)); stopErr != nil {
			err = fmt.Errorf("%w (and the gateway could not be stopped, so %w: %w)", err, sync.ErrSignUpOpen, stopErr)
		}
	}
	return result, err
}

// hasUsers is Up's call to databaseHasUsers, a seam for the fake docker runners.
var hasUsers = databaseHasUsers

// databaseHasUsers starts the gateway's database alone and reports whether anyone
// has an account. A database that MetaMCP never migrated has nobody.
func databaseHasUsers(ctx context.Context, composePath string, opts Options) (bool, error) {
	compose := []string{"compose", "-f", composePath, "-p", composeProject}
	if err := opts.runner()(ctx, "docker", append(slices.Clone(compose), "up", "-d", "postgres"), opts.Out, opts.Out); err != nil {
		return false, fmt.Errorf("mcp-gateway: docker compose up failed: %w; see the docker output above", err)
	}
	deadline := time.Now().Add(opts.timeout())
	query := func(sql string) (string, error) {
		for {
			var out, errOut bytes.Buffer
			err := opts.runner()(ctx, "docker", append(slices.Clone(compose), "exec", "-T", "postgres",
				"psql", "-U", composeDBUser, "-d", composeDBName, "-Atc", sql), &out, &errOut)
			if err == nil {
				return strings.TrimSpace(out.String()), nil
			}
			if time.Now().After(deadline) {
				return "", fmt.Errorf("mcp-gateway: the gateway's database did not answer within %s: %w: %s",
					opts.timeout(), err, strings.TrimSpace(errOut.String()))
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(opts.interval()):
			}
		}
	}
	if table, err := query("select to_regclass('public.users')"); err != nil || table == "" {
		return false, err
	}
	answer, err := query("select exists (select 1 from users)")
	return answer == "t", err
}

// bootstrapGateway is the first boot of a gateway that answers: administrator,
// endpoint API key and the key's line in ai-specs.env.
func bootstrapGateway(root string, info Info, opts Options, result Result) (Result, error) {
	email, password := opts.Email, opts.Password
	if email == "" {
		email = defaultAdmin
	}
	if password == "" {
		password = generateSecret()
	}
	// Stored before the bootstrap: a failed first boot then retries with the same
	// administrator values instead of losing the password it was created with. The
	// bootstrap signs in with the effective values: what already resolves, or the
	// winner a concurrent first boot stored first.
	email, password, stored, credDir, err := storeAdminCredentials(root, info, email, password)
	result.StoredCredentials, result.CredentialsDir = stored, credDir
	if err != nil {
		return result, err
	}
	keyName := opts.KeyName
	if keyName == "" {
		keyName = apiKeyName
	}
	bootstrap, err := sync.EnsureGatewayAdmin(info.Base, email, password, "ai-specs", keyName, info.Runtime == "local")
	if err != nil {
		return result, err
	}
	result.Bootstrapped = true
	result.CreatedAPIKey = bootstrap.CreatedKey
	result.EndpointURL = endpointURL(info)

	apiKeyEnv := map[string]string{} // only the endpoint API key; admin values live in ai-specs credentials
	if info.AuthEnv == "" {
		if opts.Out != nil {
			fmt.Fprintf(opts.Out, "  ! the recipe declares no auth_env: the endpoint API key was created as %q but not written anywhere; declare auth_env to store its value\n", keyName)
		}
	} else {
		apiKeyEnv[info.AuthEnv] = bootstrap.APIKey
	}
	path, wrote, err := sync.MergeHarnessEnvMissing(root, apiKeyEnv)
	if err != nil {
		return result, err
	}
	result.EnvPath, result.EnvWrote = path, wrote
	return result, nil
}

// storeAdminCredentials settles the administrator values the bootstrap uses. A
// name that already resolves (process env, ai-specs.env or the store) keeps that
// value: it is neither overwritten nor copied, and the bootstrap signs in with it.
// A name that nothing resolves is stored with SetIfMissing, so concurrent first
// boots keep one winner and each boot uses the effective value (S2/S4).
func storeAdminCredentials(root string, info Info, email, password string) (string, string, []string, string, error) {
	dir := credentials.DefaultDir()
	var stored []string
	names := []string{info.EmailEnv, info.PasswordEnv}
	values := []string{email, password}
	for i, name := range names {
		if name == "" {
			continue
		}
		if resolved := sync.GatewayEnvValue(root, name); resolved != "" {
			values[i] = resolved
			continue
		}
		if dir == "" {
			return "", "", stored, dir, fmt.Errorf("mcp-gateway: no home directory for the ai-specs credentials store (set AI_SPECS_HOME)")
		}
		effective, created, err := (credentials.Store{Dir: dir}).SetIfMissing(name, values[i])
		if err != nil {
			return "", "", stored, dir, fmt.Errorf("mcp-gateway: storing %s: %w", name, err)
		}
		values[i] = effective
		if created {
			stored = append(stored, name)
		}
	}
	return values[0], values[1], stored, dir, nil
}

// effectiveImage is the image the compose runs: the configured one verbatim
// (trimmed), or the pin when none is set (S9/L10).
func effectiveImage(info Info) string {
	if image := strings.TrimSpace(info.Image); image != "" {
		return image
	}
	return sync.GatewayMetaMCPImage
}

// ensureCustomImageAvailable is local-first for a configured image only
// (S9/L10): inspect locally, pull when absent, and fail naming the image.
// The default pinned path issues no extra docker command.
func (o Options) ensureCustomImageAvailable(ctx context.Context, info Info) error {
	image := effectiveImage(info)
	if image == sync.GatewayMetaMCPImage {
		return nil
	}
	run := o.runner()
	if err := run(ctx, "docker", []string{"image", "inspect", image}, io.Discard, io.Discard); err == nil {
		return nil
	}
	if err := run(ctx, "docker", []string{"pull", image}, o.Out, o.Out); err != nil {
		return fmt.Errorf(`mcp-gateway: image %q is not available locally and docker pull failed (%w); build it (see the mcp-gateway recipe docs) or clear [recipes.mcp-gateway.config] image`, image, err)
	}
	return nil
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

// writeCompose writes the CLI's own compose file for this gateway without
// updating a project mount registry (used by unit tests with no project root).
func writeCompose(home string, info Info, extraMounts []sync.GatewayVolumeMount) (string, error) {
	return writeComposeForProject(home, "", info, extraMounts, false)
}

// writeComposeForProject writes the CLI's own compose file for this gateway,
// preserving other active projects' mounts via the persistent registry under
// <home>/metamcp/mounts.json. Secrets are generated once and live only in this
// 0600 file and in ai-specs.env.
//
// closed keeps registration closed on every start of the container: MetaMCP sets
// it from the environment each time, so closing it through the API does not last.
func writeComposeForProject(home, root string, info Info, extraMounts []sync.GatewayVolumeMount, closed bool) (string, error) {
	dir := filepath.Join(home, composeDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	unlock, err := acquireMountsLock(home)
	if err != nil {
		return "", fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
	}
	defer unlock()

	path := filepath.Join(dir, composeFileName)
	port := Port(info.Base)
	arch := containerArch()

	var baseMounts []sync.GatewayVolumeMount
	for _, mount := range provider.ContainerMounts(&home, arch) {
		baseMounts = append(baseMounts, sync.GatewayVolumeMount{
			Source:  mount.Source,
			Target:  mount.Target,
			Mode:    "ro",
			Comment: fmt.Sprintf("%s: verified linux-%s artifact mounted over the host binary so the container executes the linux binary", mount.Source, arch),
		})
	}

	var (
		reg        sync.GatewayMountRegistry
		hasProject = root != ""
	)
	if hasProject {
		loaded, existed, err := sync.LoadGatewayMountRegistry(home)
		if err != nil {
			return "", fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
		}
		reg = loaded
		if !existed {
			if err := sync.SeedLegacyComposeMounts(home, &reg, baseMounts); err != nil {
				return "", fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
			}
		}
		sync.SetRegistryProject(&reg, home, root, info.Slug, extraMounts)
	} else if len(extraMounts) > 0 {
		reg = sync.GatewayMountRegistry{
			Version: 1,
			Projects: map[string]sync.GatewayProjectMountEntry{
				"current": {Slug: info.Slug, Mounts: extraMounts},
			},
		}
	}

	combined, err := sync.CombineGatewayMounts(home, baseMounts, reg)
	if err != nil {
		return "", fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
	}

	var mountsBlock strings.Builder
	for _, mount := range combined {
		if mountsBlock.Len() == 0 {
			mountsBlock.WriteString("    volumes:\n")
		}
		comment := sync.SingleLineComposeComment(mount.Comment)
		if comment == "" {
			comment = fmt.Sprintf("%s: mounted at %s", mount.Source, mount.Target)
		}
		fmt.Fprintf(&mountsBlock, "      # %s\n", comment)
		fmt.Fprintf(&mountsBlock, "      - %s\n", sync.FormatComposeVolumeSpec(mount))
	}
	signUp := ""
	if closed {
		signUp = "      BOOTSTRAP_DISABLE_REGISTRATION_UI: \"true\"\n      BOOTSTRAP_DISABLE_REGISTRATION_SSO: \"true\"\n"
	}
	body := fmt.Sprintf(`# Managed by ai-specs (recipe mcp-gateway, managed mode). Delete this directory to
# forget the installation; the CLI recreates it with fresh credentials.
services:
  postgres:
    image: %s
    container_name: %s-pg
    restart: unless-stopped
    environment:
      POSTGRES_USER: metamcp_user
      POSTGRES_PASSWORD: %s
      POSTGRES_DB: metamcp_db
    volumes:
      - %s-pgdata:/var/lib/postgresql/data
  app:
    image: %s
    container_name: %s-app
    restart: unless-stopped
    platform: linux/%s
%s    depends_on:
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
      APP_URL: http://localhost%s
      NEXT_PUBLIC_APP_URL: http://localhost%s
      BETTER_AUTH_SECRET: %s
      TRANSFORM_LOCALHOST_TO_DOCKER_INTERNAL: "false"
      LOG_LEVEL: info
%svolumes:
  %s-pgdata:
`,
		postgresImage, composeProject, composeDBPassword(home), composeProject,
		effectiveImage(info), composeProject, arch, mountsBlock.String(), port, metamcpPort,
		composeDBPassword(home), composeDBPassword(home), appURLSuffix(port), appURLSuffix(port),
		composeAuthSecret(home), signUp, composeProject)
	if err := sync.WriteFileAtomic0600(path, []byte(body)); err != nil {
		return "", err
	}
	if hasProject {
		if err := sync.SaveGatewayMountRegistry(home, reg); err != nil {
			return "", err
		}
	}
	return path, nil
}

// containerArch is the linux arch this host's managed binaries target.
func containerArch() string {
	if _, arch := provider.DetectPlatform(nil, nil); arch != "" {
		return arch
	}
	return runtime.GOARCH
}

// ensureContainerArtifact installs the verified linux artifact when the
// newest host managed binary has no linux sibling directory yet.
func (o Options) ensureContainerArtifact() error {
	home := o.home()
	goos, hostArch := provider.DetectPlatform(nil, nil)
	if goos == "" {
		return nil
	}
	root := provider.CacheRoot(&home)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var bestTag string
	var bestVersion []*big.Int
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		host := provider.ManagedBinaryPath(root, entry.Name(), goos, hostArch)
		if info, statErr := os.Stat(host); statErr != nil || info.IsDir() {
			continue
		}
		tuple := provider.VersionTuple(entry.Name())
		if len(tuple) == 0 {
			continue
		}
		if bestTag == "" || compareVersionTuples(tuple, bestVersion) > 0 {
			bestTag, bestVersion = entry.Name(), tuple
		}
	}
	if bestTag == "" {
		return nil
	}
	arch := containerArch()
	linuxDir := filepath.Dir(provider.ManagedBinaryPath(root, bestTag, "linux", arch))
	if _, err := os.Stat(linuxDir); err == nil {
		// An existing but unverified sibling (no receipt, wrong digest) refuses
		// here, before the compose is rewritten without its mount.
		host := provider.ManagedBinaryPath(root, bestTag, goos, hostArch)
		if _, verr := provider.ContainerArtifact(host, &home, arch); verr != nil {
			return fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", verr)
		}
		return nil
	}
	if o.InstallContainerArtifact != nil {
		return o.InstallContainerArtifact(home, bestTag)
	}
	_, err = provider.InstallContainerArtifact(&home, arch, bestTag)
	return err
}

// ensureContainerCLI installs the verified linux CLI artifact when the
// current project has a managed CLI server and it is absent; an existing but
// unverified artifact refuses (same pattern as the jinna sibling), before
// the compose is rewritten.
func (o Options) ensureContainerCLI() error {
	home := o.home()
	wrap := func(err error) error {
		return fmt.Errorf("mcp-gateway: %w; the compose was not rewritten", err)
	}
	path, err := upgrade.ContainerCLIPath(home, containerArch())
	if err != nil {
		return wrap(err)
	}
	if _, statErr := os.Stat(path); statErr == nil {
		// Present already: verified or refusal, never a reinstall over it.
		if _, verr := upgrade.ContainerCLIArtifact(home, containerArch()); verr != nil {
			return wrap(verr)
		}
		return nil
	}
	if o.InstallContainerCLI != nil {
		if err := o.InstallContainerCLI(home); err != nil {
			return wrap(err)
		}
		return nil
	}
	if _, err := upgrade.EnsureContainerCLI(home, containerArch(), nil, ""); err != nil {
		return wrap(err)
	}
	return nil
}

func compareVersionTuples(a, b []*big.Int) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if c := a[i].Cmp(b[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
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
		return fmt.Errorf("mcp-gateway: docker compose up failed: %w; see the docker output above", err)
	}
	return nil
}

func composeStop(ctx context.Context, composePath string, opts Options) error {
	return opts.runner()(ctx, "docker", []string{"compose", "-f", composePath, "-p", composeProject, "stop"}, opts.Out, opts.Out)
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
