package sync

// Persistent per-project MetaMCP compose mount registry, safe YAML volume
// formatting/parsing, and mount collision detection.
//
// All projects sharing one host MetaMCP (<AI_SPECS_HOME>/metamcp/docker-compose.yml)
// register their required container mounts under <AI_SPECS_HOME>/metamcp/mounts.json
// so updating or recreating the gateway from Project B never drops Project A's
// mounts (such as vault-canonical directories), while still cleaning up Project B's
// own stale mounts and refusing container-target collisions before writing.
//
// The shared managed CLI mount (<AI_SPECS_HOME>/cache/bin/ai-specs/<VERSION>/linux-<arch>/ai-specs
// -> /usr/local/bin/ai-specs:ro) is persisted version-independently via
// NeedsManagedCLI / LegacyNeedsManagedCLI and resolved against the active
// <AI_SPECS_HOME>/VERSION at combine/diagnose time, so `ai-specs upgrade` never
// deadlocks projects against stale versions while external mounts on
// /usr/local/bin/ai-specs still collide cleanly.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/provider"
	"ai-specs.dev/ai-specs/internal/upgrade"
)

const GatewayMountsRegistryFile = "mounts.json"

// GatewayMountRegistry stores the persistent per-project container volume
// mounts under <AI_SPECS_HOME>/metamcp/mounts.json.
type GatewayMountRegistry struct {
	Version               int                                 `json:"version"`
	LegacyNeedsManagedCLI bool                                `json:"legacy_needs_managed_cli,omitempty"`
	Legacy                []GatewayVolumeMount                `json:"legacy,omitempty"`
	Projects              map[string]GatewayProjectMountEntry `json:"projects,omitempty"`
}

// GatewayProjectMountEntry records one project's active container mounts.
type GatewayProjectMountEntry struct {
	Slug            string               `json:"slug,omitempty"`
	UpdatedAt       string               `json:"updated_at,omitempty"`
	NeedsManagedCLI bool                 `json:"needs_managed_cli,omitempty"`
	Mounts          []GatewayVolumeMount `json:"mounts"`
}

// GatewayOwnedMount pairs a volume mount with the human-readable owner label
// used in collision diagnostics.
type GatewayOwnedMount struct {
	Owner string
	Mount GatewayVolumeMount
}

// GatewayMountCollision describes two mounts claiming the same container target
// with different host sources or modes.
type GatewayMountCollision struct {
	Target string
	First  GatewayOwnedMount
	Second GatewayOwnedMount
}

func (c *GatewayMountCollision) Error() string {
	return fmt.Sprintf(
		"mount collision for container target %q: %s mounts %q (%s) while %s mounts %q (%s)",
		c.Target,
		c.First.Owner, c.First.Mount.Source, normalizeMountMode(c.First.Mount.Mode),
		c.Second.Owner, c.Second.Mount.Source, normalizeMountMode(c.Second.Mount.Mode),
	)
}

// GatewayMountsDiagnosis is the result of DiagnoseGatewayMounts for doctor.
type GatewayMountsDiagnosis struct {
	Severity string // "", "OK", "WARN", "ERROR"
	Message  string
	Guidance string
}

// GatewayMountsRegistryPath returns <home>/metamcp/mounts.json.
func GatewayMountsRegistryPath(home string) string {
	return filepath.Join(home, "metamcp", GatewayMountsRegistryFile)
}

// CanonicalProjectKey normalizes a project root path so callers using symlinked
// paths (e.g. /var vs /private/var on macOS) resolve to the same registry key.
func CanonicalProjectKey(root string) string {
	return canonicalPath(root)
}

func canonicalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return resolveExistingPrefixSymlinks(abs)
}

func resolveExistingPrefixSymlinks(abs string) string {
	clean := filepath.Clean(abs)
	var tail []string
	cur := clean
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Join(parts...)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
	}
}

func sameHostPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ea, eb := canonicalPath(a), canonicalPath(b)
	return ea != "" && ea == eb
}

func normalizeMountMode(mode string) string {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return "rw"
	}
	return mode
}

func sameVolumeMount(a, b GatewayVolumeMount) bool {
	return sameHostPath(a.Source, b.Source) &&
		filepath.Clean(a.Target) == filepath.Clean(b.Target) &&
		normalizeMountMode(a.Mode) == normalizeMountMode(b.Mode)
}

// isManagedCLIMount reports whether m mounts the CLI's own cached linux binary
// (<home>/cache/bin/ai-specs/<version>/linux-<arch>/ai-specs) at
// /usr/local/bin/ai-specs:ro. External paths targeting /usr/local/bin/ai-specs
// return false so real collisions are still caught.
func isManagedCLIMount(home string, m GatewayVolumeMount) bool {
	if home == "" || filepath.Clean(m.Target) != managedCLITarget || normalizeMountMode(m.Mode) != "ro" {
		return false
	}
	cacheBase := filepath.Join(home, "cache", "bin", "ai-specs")
	if matchesManagedCLICacheRel(cacheBase, filepath.Clean(m.Source)) {
		return true
	}
	return matchesManagedCLICacheRel(canonicalPath(cacheBase), canonicalPath(m.Source))
}

func matchesManagedCLICacheRel(base, src string) bool {
	if base == "" || src == "" {
		return false
	}
	rel, err := filepath.Rel(base, src)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 3 {
		return false
	}
	ver, plat, bin := parts[0], parts[1], parts[2]
	return ver != "" && ver != "." && ver != ".." &&
		strings.HasPrefix(plat, "linux-") && len(plat) > len("linux-") &&
		bin == "ai-specs"
}

func activeManagedCLIMount(home string) (GatewayVolumeMount, error) {
	arch := gatewayContainerCLIArch()
	path, err := upgrade.ContainerCLIPath(home, arch)
	if err != nil {
		return GatewayVolumeMount{}, err
	}
	return GatewayVolumeMount{
		Source:  path,
		Target:  managedCLITarget,
		Mode:    "ro",
		Comment: fmt.Sprintf("%s: verified linux-%s managed CLI artifact mounted at %s so the container can run the registered `ai-specs` command", path, arch, managedCLITarget),
	}, nil
}

// FormatComposeVolumeSpec renders Source:Target[:Mode] for docker-compose.yml,
// escaping `$` -> `$$` for Docker Compose and double-quoting in YAML whenever
// the spec contains spaces or YAML-significant characters.
func FormatComposeVolumeSpec(m GatewayVolumeMount) string {
	spec := m.Source + ":" + m.Target
	if m.Mode != "" {
		spec += ":" + m.Mode
	}
	spec = strings.ReplaceAll(spec, "$", "$$")
	if needsYAMLQuote(spec) {
		return quoteYAMLDouble(spec)
	}
	return spec
}

// SingleLineComposeComment collapses newlines so a `#` comment in YAML never
// breaks onto an un-commented line.
func SingleLineComposeComment(comment string) string {
	comment = strings.ReplaceAll(comment, "\r\n", " ")
	comment = strings.ReplaceAll(comment, "\n", " ")
	comment = strings.ReplaceAll(comment, "\r", " ")
	return strings.TrimSpace(comment)
}

func needsYAMLQuote(s string) bool {
	if s == "" || strings.TrimSpace(s) != s {
		return true
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r', '$', '"', '\'', '#', '&', '*', '!', '|', '>', '%', '@', '`', '{', '}', '[', ']', ',', '?', '~':
			return true
		}
	}
	return false
}

func quoteYAMLDouble(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ParseComposeAppVolumes extracts volume mounts declared under
// services -> app -> volumes (strictly enforcing direct-child hierarchy),
// unquoting YAML scalars and unescaping Docker Compose `$$` -> `$`.
func ParseComposeAppVolumes(body string) []GatewayVolumeMount {
	lines := strings.Split(body, "\n")
	inServices := false
	servicesIndent := -1
	servicesChildIndent := -1
	inApp := false
	appIndent := -1
	appChildIndent := -1
	inVolumes := false
	volumesIndent := -1

	var mounts []GatewayVolumeMount
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingSpaces(line)

		if inVolumes {
			if indent < volumesIndent || (indent == volumesIndent && !strings.HasPrefix(trimmed, "-")) {
				inVolumes = false
			} else if strings.HasPrefix(trimmed, "-") {
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
				if spec, ok := unquoteYAMLScalar(rest); ok {
					spec = strings.ReplaceAll(spec, "$$", "$")
					if m, valid := parseVolumeSpec(spec); valid {
						mounts = append(mounts, m)
					}
				}
				continue
			} else {
				continue
			}
		}

		if inApp && indent <= appIndent {
			inApp = false
			appChildIndent = -1
		}
		if inServices && indent <= servicesIndent {
			inServices = false
			servicesChildIndent = -1
			inApp = false
			appChildIndent = -1
		}

		if !inServices {
			if isYAMLMapKey(trimmed, "services") {
				inServices = true
				servicesIndent = indent
				servicesChildIndent = -1
			}
			continue
		}
		if !inApp {
			if !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
				if servicesChildIndent == -1 || indent < servicesChildIndent {
					servicesChildIndent = indent
				}
				if indent == servicesChildIndent && isYAMLMapKey(trimmed, "app") {
					inApp = true
					appIndent = indent
					appChildIndent = -1
				}
			}
			continue
		}
		if !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
			if appChildIndent == -1 || indent < appChildIndent {
				appChildIndent = indent
			}
			if indent == appChildIndent && isYAMLMapKey(trimmed, "volumes") {
				inVolumes = true
				volumesIndent = indent
			}
		}
	}
	return mounts
}

func leadingSpaces(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func isYAMLMapKey(trimmed, key string) bool {
	if !strings.HasPrefix(trimmed, key+":") {
		return false
	}
	rest := strings.TrimSpace(trimmed[len(key)+1:])
	return rest == "" || strings.HasPrefix(rest, "#")
}

func unquoteYAMLScalar(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return "", false
	}
	if raw[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(raw); i++ {
			ch := raw[i]
			if escaped {
				switch ch {
				case '\\', '"':
					b.WriteByte(ch)
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte('\\')
					b.WriteByte(ch)
				}
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				tail := strings.TrimSpace(raw[i+1:])
				if tail != "" && !strings.HasPrefix(tail, "#") {
					return "", false
				}
				return b.String(), true
			}
			b.WriteByte(ch)
		}
		return "", false
	}
	if raw[0] == '\'' {
		var b strings.Builder
		for i := 1; i < len(raw); i++ {
			ch := raw[i]
			if ch == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				tail := strings.TrimSpace(raw[i+1:])
				if tail != "" && !strings.HasPrefix(tail, "#") {
					return "", false
				}
				return b.String(), true
			}
			b.WriteByte(ch)
		}
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '#' && i > 0 && (raw[i-1] == ' ' || raw[i-1] == '\t') {
			raw = raw[:i]
			break
		}
	}
	val := strings.TrimSpace(raw)
	if val == "" {
		return "", false
	}
	return val, true
}

func parseVolumeSpec(spec string) (GatewayVolumeMount, bool) {
	parts := strings.Split(spec, ":")
	switch len(parts) {
	case 2:
		if parts[0] == "" || parts[1] == "" {
			return GatewayVolumeMount{}, false
		}
		return GatewayVolumeMount{Source: parts[0], Target: parts[1]}, true
	case 3:
		if parts[0] == "" || parts[1] == "" || parts[2] == "" {
			return GatewayVolumeMount{}, false
		}
		return GatewayVolumeMount{Source: parts[0], Target: parts[1], Mode: parts[2]}, true
	default:
		return GatewayVolumeMount{}, false
	}
}

// ComposeHasMount reports whether composePath declares a volume under
// services.app.volumes matching source:target:mode (whether YAML-quoted or
// unquoted, including `$$` unescaping).
func ComposeHasMount(composePath, source, target, mode string) bool {
	body, err := os.ReadFile(composePath)
	if err != nil {
		return false
	}
	want := GatewayVolumeMount{Source: source, Target: target, Mode: mode}
	for _, m := range ParseComposeAppVolumes(string(body)) {
		if sameVolumeMount(m, want) {
			return true
		}
	}
	return false
}

// LoadGatewayMountRegistry reads <home>/metamcp/mounts.json and validates all
// mount entries have non-empty source and target. If the file does not exist
// yet, existed is false and an empty v1 registry is returned.
func LoadGatewayMountRegistry(home string) (GatewayMountRegistry, bool, error) {
	path := GatewayMountsRegistryPath(home)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return GatewayMountRegistry{Version: 1, Projects: map[string]GatewayProjectMountEntry{}}, false, nil
		}
		return GatewayMountRegistry{}, false, err
	}
	var reg GatewayMountRegistry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return GatewayMountRegistry{}, true, fmt.Errorf("invalid %s: %w", path, err)
	}
	if reg.Version == 0 {
		reg.Version = 1
	}
	if reg.Projects == nil {
		reg.Projects = map[string]GatewayProjectMountEntry{}
	}
	for _, m := range reg.Legacy {
		if strings.TrimSpace(m.Source) == "" || strings.TrimSpace(m.Target) == "" {
			return GatewayMountRegistry{}, true, fmt.Errorf("invalid %s: legacy mount entry has empty source or target", path)
		}
	}
	for projKey, entry := range reg.Projects {
		if strings.TrimSpace(projKey) == "" {
			return GatewayMountRegistry{}, true, fmt.Errorf("invalid %s: project entry has empty project key", path)
		}
		for _, m := range entry.Mounts {
			if strings.TrimSpace(m.Source) == "" || strings.TrimSpace(m.Target) == "" {
				return GatewayMountRegistry{}, true, fmt.Errorf("invalid %s: project %q has mount entry with empty source or target", path, projKey)
			}
		}
	}
	return reg, true, nil
}

// WriteFileAtomic0600 atomically writes payload with 0600 permissions, ensuring
// the temporary file is removed if chmod, write, close, or rename fails.
func WriteFileAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// SaveGatewayMountRegistry atomically writes <home>/metamcp/mounts.json (0600).
func SaveGatewayMountRegistry(home string, reg GatewayMountRegistry) error {
	path := GatewayMountsRegistryPath(home)
	if reg.Version == 0 {
		reg.Version = 1
	}
	if reg.Projects == nil {
		reg.Projects = map[string]GatewayProjectMountEntry{}
	}
	payload, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	return WriteFileAtomic0600(path, payload)
}

// SeedLegacyComposeMounts imports non-base mounts from an existing
// docker-compose.yml when no mounts.json registry existed previously. Any
// managed CLI mount under <home>/cache/bin/ai-specs/*/linux-*/ai-specs is
// recorded version-independently via LegacyNeedsManagedCLI instead of pinning
// a stale version in Legacy.
func SeedLegacyComposeMounts(home string, reg *GatewayMountRegistry, baseMounts []GatewayVolumeMount) {
	composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
	body, err := os.ReadFile(composePath)
	if err != nil {
		return
	}
	for _, m := range ParseComposeAppVolumes(string(body)) {
		if containsSameMount(baseMounts, m) {
			continue
		}
		if isManagedCLIMount(home, m) {
			reg.LegacyNeedsManagedCLI = true
			continue
		}
		if m.Comment == "" {
			m.Comment = fmt.Sprintf("%s: preserved from pre-existing docker-compose.yml", m.Source)
		}
		reg.Legacy = append(reg.Legacy, m)
	}
}

// GatewayRegistryNeedsManagedCLI reports whether any registered project (or
// pre-existing docker-compose.yml when no registry exists yet) requires the
// shared managed CLI binary mount.
func GatewayRegistryNeedsManagedCLI(home string) bool {
	reg, existed, err := LoadGatewayMountRegistry(home)
	if err != nil {
		return false
	}
	if !existed {
		composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
		body, readErr := os.ReadFile(composePath)
		if readErr != nil {
			return false
		}
		for _, m := range ParseComposeAppVolumes(string(body)) {
			if isManagedCLIMount(home, m) {
				return true
			}
		}
		return false
	}
	if reg.LegacyNeedsManagedCLI {
		return true
	}
	for _, m := range reg.Legacy {
		if isManagedCLIMount(home, m) {
			return true
		}
	}
	for _, entry := range reg.Projects {
		if entry.NeedsManagedCLI {
			return true
		}
		for _, m := range entry.Mounts {
			if isManagedCLIMount(home, m) {
				return true
			}
		}
	}
	return false
}

func containsSameMount(mounts []GatewayVolumeMount, candidate GatewayVolumeMount) bool {
	for _, m := range mounts {
		if sameVolumeMount(m, candidate) {
			return true
		}
	}
	return false
}

// SetRegistryProject replaces the entry for root (matching across symlinks) in
// reg, persisting any managed CLI mount via NeedsManagedCLI so CLI upgrades
// never deadlock against stale cache paths.
func SetRegistryProject(reg *GatewayMountRegistry, home, root, slug string, mounts []GatewayVolumeMount) {
	if reg.Projects == nil {
		reg.Projects = map[string]GatewayProjectMountEntry{}
	}
	for k := range reg.Projects {
		if sameHostPath(k, root) {
			delete(reg.Projects, k)
		}
	}
	key := CanonicalProjectKey(root)
	var (
		needsCLI bool
		filtered = make([]GatewayVolumeMount, 0, len(mounts))
	)
	for _, m := range mounts {
		if isManagedCLIMount(home, m) {
			needsCLI = true
			continue
		}
		filtered = append(filtered, m)
	}
	reg.Projects[key] = GatewayProjectMountEntry{
		Slug:            slug,
		UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
		NeedsManagedCLI: needsCLI,
		Mounts:          filtered,
	}
}

// CombineGatewayMounts deterministically merges baseMounts, legacy mounts, and
// all registered project mounts, resolving any NeedsManagedCLI requirement to
// the active <home>/VERSION binary, deduplicating identical mounts, and
// returning *GatewayMountCollision if two owners claim the same container
// target with different host sources or modes.
func CombineGatewayMounts(home string, baseMounts []GatewayVolumeMount, reg GatewayMountRegistry) ([]GatewayVolumeMount, error) {
	var (
		cliMountResolved bool
		cliMount         GatewayVolumeMount
	)
	resolveCLI := func() (GatewayVolumeMount, error) {
		if !cliMountResolved {
			m, err := activeManagedCLIMount(home)
			if err != nil {
				return GatewayVolumeMount{}, err
			}
			cliMount = m
			cliMountResolved = true
		}
		return cliMount, nil
	}

	var owned []GatewayOwnedMount
	for _, m := range baseMounts {
		owned = append(owned, GatewayOwnedMount{Owner: "managed provider", Mount: m})
	}
	if reg.LegacyNeedsManagedCLI {
		m, err := resolveCLI()
		if err != nil {
			return nil, err
		}
		owned = append(owned, GatewayOwnedMount{Owner: "pre-existing docker-compose.yml", Mount: m})
	}
	for _, m := range reg.Legacy {
		if isManagedCLIMount(home, m) {
			resolved, err := resolveCLI()
			if err != nil {
				return nil, err
			}
			m = resolved
		}
		owned = append(owned, GatewayOwnedMount{Owner: "pre-existing docker-compose.yml", Mount: m})
	}

	keys := make([]string, 0, len(reg.Projects))
	for k := range reg.Projects {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		entry := reg.Projects[k]
		owner := "project " + k
		if entry.Slug != "" {
			owner = fmt.Sprintf("project %s (%s)", entry.Slug, k)
		}
		if entry.NeedsManagedCLI {
			m, err := resolveCLI()
			if err != nil {
				return nil, err
			}
			owned = append(owned, GatewayOwnedMount{Owner: owner, Mount: m})
		}
		for _, m := range entry.Mounts {
			if isManagedCLIMount(home, m) {
				resolved, err := resolveCLI()
				if err != nil {
					return nil, err
				}
				m = resolved
			}
			owned = append(owned, GatewayOwnedMount{Owner: owner, Mount: m})
		}
	}
	combined, collision := mergeOwnedMounts(owned)
	if collision != nil {
		return nil, collision
	}
	return combined, nil
}

func mergeOwnedMounts(items []GatewayOwnedMount) ([]GatewayVolumeMount, *GatewayMountCollision) {
	byTarget := make(map[string]GatewayOwnedMount, len(items))
	out := make([]GatewayVolumeMount, 0, len(items))
	for _, item := range items {
		target := filepath.Clean(item.Mount.Target)
		if prev, exists := byTarget[target]; exists {
			if sameVolumeMount(prev.Mount, item.Mount) {
				continue
			}
			return nil, &GatewayMountCollision{
				Target: target,
				First:  prev,
				Second: item,
			}
		}
		byTarget[target] = item
		out = append(out, item.Mount)
	}
	return out, nil
}

// DiagnoseGatewayMounts validates container mount configuration for doctor:
// detects internal collisions inside docker-compose.yml, mount collisions across
// registered projects, legacy compose mounts, and the current project, as well
// as mismatches or missing mounts between the expected mounts and
// docker-compose.yml.
func DiagnoseGatewayMounts(root, home, slug string) GatewayMountsDiagnosis {
	home = gatewayHomeDir(home)
	arch := gatewayContainerCLIArch()
	var baseMounts []GatewayVolumeMount
	for _, m := range provider.ContainerMounts(&home, arch) {
		baseMounts = append(baseMounts, GatewayVolumeMount{Source: m.Source, Target: m.Target, Mode: "ro"})
	}

	projectMounts, hasManagedCLI, mountErr := GatewayProjectMounts(root, home)

	reg, regExists, regErr := LoadGatewayMountRegistry(home)
	if regErr != nil {
		return GatewayMountsDiagnosis{
			Severity: "ERROR",
			Message:  fmt.Sprintf("mcp-gateway mounts registry error: %v", regErr),
			Guidance: fmt.Sprintf("fix or remove %s and run ai-specs gateway up --recreate", GatewayMountsRegistryPath(home)),
		}
	}

	composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
	var (
		composeExists bool
		composeMounts []GatewayVolumeMount
	)
	if body, err := os.ReadFile(composePath); err == nil {
		composeExists = true
		composeMounts = ParseComposeAppVolumes(string(body))
	}

	if composeExists {
		composeOwned := make([]GatewayOwnedMount, 0, len(composeMounts))
		for _, cm := range composeMounts {
			composeOwned = append(composeOwned, GatewayOwnedMount{Owner: composePath, Mount: cm})
		}
		if _, internalCollision := mergeOwnedMounts(composeOwned); internalCollision != nil {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  internalCollision.Error(),
				Guidance: "run ai-specs gateway up --recreate to reconcile docker-compose.yml",
			}
		}
	}

	if !regExists && composeExists {
		SeedLegacyComposeMounts(home, &reg, baseMounts)
	}

	if _, existingErr := CombineGatewayMounts(home, baseMounts, reg); existingErr != nil {
		var collision *GatewayMountCollision
		if errors.As(existingErr, &collision) {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  collision.Error(),
				Guidance: "resolve the conflicting host paths for the same container target and run ai-specs gateway up --recreate",
			}
		}
		if mountErr == nil {
			mountErr = existingErr
		}
	}

	var combined []GatewayVolumeMount
	if mountErr == nil {
		expected := cloneMountRegistry(reg)
		SetRegistryProject(&expected, home, root, slug, projectMounts)
		var combineErr error
		combined, combineErr = CombineGatewayMounts(home, baseMounts, expected)
		if combineErr != nil {
			var collision *GatewayMountCollision
			if errors.As(combineErr, &collision) {
				return GatewayMountsDiagnosis{
					Severity: "ERROR",
					Message:  collision.Error(),
					Guidance: "resolve the conflicting host paths for the same container target and run ai-specs gateway up --recreate",
				}
			}
			mountErr = combineErr
		}
	} else {
		combined, _ = CombineGatewayMounts(home, baseMounts, reg)
	}

	if composeExists {
		for _, cm := range composeMounts {
			target := filepath.Clean(cm.Target)
			for _, want := range combined {
				if filepath.Clean(want.Target) == target && !sameVolumeMount(cm, want) {
					return GatewayMountsDiagnosis{
						Severity: "ERROR",
						Message: fmt.Sprintf(
							"mount mismatch in %s for container target %q: compose mounts %q (%s) while config requires %q (%s)",
							composePath, target, cm.Source, normalizeMountMode(cm.Mode), want.Source, normalizeMountMode(want.Mode),
						),
						Guidance: "run ai-specs gateway up --recreate to reconcile docker-compose.yml",
					}
				}
			}
		}
		if mountErr != nil {
			return GatewayMountsDiagnosis{
				Severity: "WARN",
				Message:  mountErr.Error(),
				Guidance: "fix CANONICAL_VAULT_PATH or the managed CLI artifact and run ai-specs gateway up --recreate",
			}
		}
		var missing []GatewayVolumeMount
		for _, want := range combined {
			if !containsSameMount(composeMounts, want) {
				missing = append(missing, want)
			}
		}
		if len(missing) > 0 {
			return GatewayMountsDiagnosis{
				Severity: "WARN",
				Message: fmt.Sprintf(
					"compose %s is missing %d configured mount(s), starting with %s:%s:%s",
					composePath, len(missing), missing[0].Source, missing[0].Target, normalizeMountMode(missing[0].Mode),
				),
				Guidance: "run ai-specs gateway up --recreate",
			}
		}
	} else if mountErr != nil {
		return GatewayMountsDiagnosis{
			Severity: "WARN",
			Message:  mountErr.Error(),
			Guidance: "fix CANONICAL_VAULT_PATH or the managed CLI artifact and run ai-specs gateway up",
		}
	}

	if len(combined) == 0 && !hasManagedCLI && !regExists && !composeExists {
		return GatewayMountsDiagnosis{}
	}
	return GatewayMountsDiagnosis{
		Severity: "OK",
		Message:  fmt.Sprintf("MetaMCP gateway mounts OK (%d mount(s), no collisions)", len(combined)),
	}
}

func cloneMountRegistry(reg GatewayMountRegistry) GatewayMountRegistry {
	out := GatewayMountRegistry{
		Version:               reg.Version,
		LegacyNeedsManagedCLI: reg.LegacyNeedsManagedCLI,
		Legacy:                append([]GatewayVolumeMount(nil), reg.Legacy...),
		Projects:              make(map[string]GatewayProjectMountEntry, len(reg.Projects)),
	}
	for k, v := range reg.Projects {
		out.Projects[k] = GatewayProjectMountEntry{
			Slug:            v.Slug,
			UpdatedAt:       v.UpdatedAt,
			NeedsManagedCLI: v.NeedsManagedCLI,
			Mounts:          append([]GatewayVolumeMount(nil), v.Mounts...),
		}
	}
	return out
}
