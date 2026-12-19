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
// supporting both short-form (`source:target[:mode]`) and long-form (`type: bind`)
// YAML entries, unquoting YAML scalars and unescaping Docker Compose `$$` -> `$`.
// Returns an error if any entry under services.app.volumes cannot be parsed or
// uses an unsupported volume type.
func ParseComposeAppVolumes(body string) ([]GatewayVolumeMount, error) {
	mounts, _, err := parseComposeAppVolumes(body)
	return mounts, err
}

func parseComposeAppVolumes(body string) (mounts []GatewayVolumeMount, hasApp bool, err error) {
	lines := strings.Split(body, "\n")
	rootIndent := -1
	inServices := false
	servicesIndent := -1
	servicesChildIndent := -1
	inApp := false
	appIndent := -1
	appChildIndent := -1
	inVolumes := false
	volumesIndent := -1
	seqDashIndent := -1
	var pending pendingComposeVolume

	flushPending := func() error {
		m, hasMount, err := pending.finalize()
		pending = pendingComposeVolume{}
		if err != nil {
			return err
		}
		if hasMount {
			mounts = append(mounts, m)
		}
		return nil
	}

	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingSpaces(line)
		if indent == 0 && isYAMLDocumentMarker(trimmed) {
			if inVolumes {
				if err := flushPending(); err != nil {
					return nil, false, err
				}
				inVolumes = false
				seqDashIndent = -1
			}
			inApp = false
			appChildIndent = -1
			inServices = false
			servicesChildIndent = -1
			continue
		}
		if rootIndent == -1 {
			rootIndent = indent
		}

		if inVolumes {
			if indent < volumesIndent || (indent == volumesIndent && !isYAMLListItem(trimmed)) {
				if err := flushPending(); err != nil {
					return nil, false, err
				}
				inVolumes = false
				seqDashIndent = -1
			} else if isYAMLListItem(trimmed) && (seqDashIndent == -1 || indent == seqDashIndent) {
				if err := flushPending(); err != nil {
					return nil, false, err
				}
				seqDashIndent = indent
				afterDash := trimmed[1:]
				spacesAfterDash := leadingSpaces(afterDash)
				rest := strings.TrimSpace(afterDash)
				if rest == "" {
					pending = pendingComposeVolume{active: true, dashIndent: indent, keyIndent: -1}
					continue
				}
				if strings.HasPrefix(rest, "#") {
					pending = pendingComposeVolume{active: true, dashIndent: indent, keyIndent: -1, commentOnly: true}
					continue
				}
				if key, rawVal, isKV := splitYAMLKeyValue(rest); isKV {
					pending = pendingComposeVolume{
						active:     true,
						dashIndent: indent,
						keyIndent:  indent + 1 + spacesAfterDash,
					}
					if err := pending.applyField(key, rawVal); err != nil {
						return nil, false, err
					}
					continue
				}
				if strings.HasPrefix(rest, "{") || strings.HasPrefix(rest, "[") {
					return nil, false, fmt.Errorf("unsupported flow-style volume entry %q in services.app.volumes", rest)
				}
				spec, ok := unquoteYAMLScalar(rest)
				if !ok {
					return nil, false, fmt.Errorf("invalid volume entry %q in services.app.volumes", rest)
				}
				spec, err := unescapeComposeVolumeString(spec)
				if err != nil {
					return nil, false, fmt.Errorf("invalid volume entry %q in services.app.volumes: %w", rest, err)
				}
				m, valid := parseVolumeSpec(spec)
				if !valid {
					return nil, false, fmt.Errorf("invalid volume specification %q in services.app.volumes", spec)
				}
				mounts = append(mounts, m)
				continue
			} else {
				if !pending.active {
					return nil, false, fmt.Errorf("unexpected entry %q in services.app.volumes", trimmed)
				}
				if indent <= pending.dashIndent {
					return nil, false, fmt.Errorf("invalid indentation for %q in services.app.volumes", trimmed)
				}
				if pending.keyIndent == -1 {
					pending.keyIndent = indent
				}
				if pending.inBindBlock {
					if indent > pending.keyIndent {
						if isYAMLListItem(trimmed) {
							return nil, false, fmt.Errorf("unexpected list item %q in bind options under services.app.volumes", trimmed)
						}
						if pending.bindKeyIndent == -1 {
							pending.bindKeyIndent = indent
						} else if indent != pending.bindKeyIndent {
							return nil, false, fmt.Errorf("invalid indentation for %q in bind options under services.app.volumes", trimmed)
						}
						bindKey, bindRawVal, isKV := splitYAMLKeyValue(trimmed)
						if !isKV {
							return nil, false, fmt.Errorf("expected key: value in bind options under services.app.volumes, got %q", trimmed)
						}
						if err := pending.applyBindOption(bindKey, bindRawVal); err != nil {
							return nil, false, err
						}
						continue
					}
					pending.inBindBlock = false
					pending.bindKeyIndent = -1
				}
				if indent != pending.keyIndent {
					return nil, false, fmt.Errorf("invalid indentation for %q in long-form volume under services.app.volumes", trimmed)
				}
				key, rawVal, isKV := splitYAMLKeyValue(trimmed)
				if !isKV {
					return nil, false, fmt.Errorf("expected key: value in long-form volume entry, got %q", trimmed)
				}
				if err := pending.applyField(key, rawVal); err != nil {
					return nil, false, err
				}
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
		if indent < rootIndent {
			return nil, false, fmt.Errorf("invalid indentation %d less than document root indentation %d at %q", indent, rootIndent, trimmed)
		}

		if !inServices {
			if !isYAMLListItem(trimmed) && indent == rootIndent {
				if k, rest, isKV := splitYAMLKeyValue(trimmed); isKV {
					if k == "<<" {
						return nil, false, fmt.Errorf("unsupported YAML merge key %q at document root (cannot safely migrate inherited services)", k)
					}
					if k == "services" {
						switch {
						case rest == "" || strings.HasPrefix(rest, "#"):
							inServices = true
							servicesIndent = indent
							servicesChildIndent = -1
						case isEmptyYAMLMapValue(rest):
							// Explicitly empty services map.
						default:
							return nil, false, fmt.Errorf("unsupported services value %q", rest)
						}
					}
				}
			}
			continue
		}
		if !inApp {
			if !isYAMLListItem(trimmed) {
				if k, rest, isKV := splitYAMLKeyValue(trimmed); isKV {
					if servicesChildIndent == -1 || indent < servicesChildIndent {
						servicesChildIndent = indent
					}
					if indent == servicesChildIndent {
						if k == "<<" {
							return nil, false, fmt.Errorf("unsupported YAML merge key %q under services (cannot safely migrate inherited service volumes)", k)
						}
						if k == "app" {
							switch {
							case rest == "" || strings.HasPrefix(rest, "#"):
								hasApp = true
								inApp = true
								appIndent = indent
								appChildIndent = -1
							case isEmptyYAMLMapValue(rest):
								// Explicitly empty app map.
								hasApp = true
							default:
								return nil, false, fmt.Errorf("unsupported services.app value %q", rest)
							}
						}
					}
				}
			}
			continue
		}
		if !isYAMLListItem(trimmed) {
			if k, rest, isKV := splitYAMLKeyValue(trimmed); isKV {
				if appChildIndent == -1 || indent < appChildIndent {
					appChildIndent = indent
				}
				if indent == appChildIndent {
					if k == "<<" || k == "extends" {
						return nil, false, fmt.Errorf("unsupported %q under services.app (cannot safely migrate inherited volumes)", k)
					}
					if k == "volumes" {
						switch {
						case rest == "" || strings.HasPrefix(rest, "#"):
							inVolumes = true
							volumesIndent = indent
							seqDashIndent = -1
						case rest == "[]" || strings.HasPrefix(rest, "[] ") || strings.HasPrefix(rest, "[]\t") || strings.HasPrefix(rest, "[]#"):
							// Explicitly empty volumes list.
						default:
							return nil, false, fmt.Errorf("unsupported services.app.volumes value %q", rest)
						}
					}
				}
			}
		}
	}
	if err := flushPending(); err != nil {
		return nil, false, err
	}
	return mounts, hasApp, nil
}

type pendingComposeVolume struct {
	active        bool
	commentOnly   bool
	dashIndent    int
	keyIndent     int
	inBindBlock   bool
	bindKeyIndent int
	hasType       bool
	volType       string
	hasSource     bool
	source        string
	hasTarget     bool
	target        string
	hasReadOnly   bool
	readOnly      bool
}

func (p *pendingComposeVolume) applyField(key, rawVal string) error {
	switch key {
	case "type":
		val, ok := unquoteYAMLScalar(rawVal)
		if !ok || strings.TrimSpace(val) == "" {
			return fmt.Errorf("invalid or empty volume type in services.app.volumes")
		}
		if val != "bind" {
			return fmt.Errorf("unsupported volume type %q in services.app.volumes (only \"bind\" is supported)", val)
		}
		p.hasType = true
		p.volType = val
	case "source":
		val, ok := unquoteYAMLScalar(rawVal)
		if !ok {
			return fmt.Errorf("invalid volume source %q in services.app.volumes", rawVal)
		}
		val, err := unescapeComposeVolumeString(val)
		if err != nil {
			return fmt.Errorf("invalid volume source in services.app.volumes: %w", err)
		}
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("empty volume source in services.app.volumes")
		}
		p.hasSource = true
		p.source = val
	case "target":
		val, ok := unquoteYAMLScalar(rawVal)
		if !ok {
			return fmt.Errorf("invalid volume target %q in services.app.volumes", rawVal)
		}
		val, err := unescapeComposeVolumeString(val)
		if err != nil {
			return fmt.Errorf("invalid volume target in services.app.volumes: %w", err)
		}
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("empty volume target in services.app.volumes")
		}
		p.hasTarget = true
		p.target = val
	case "read_only":
		val, ok := unquoteYAMLScalar(rawVal)
		if !ok {
			return fmt.Errorf("invalid read_only value %q in services.app.volumes", rawVal)
		}
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "true":
			p.hasReadOnly = true
			p.readOnly = true
		case "false":
			p.hasReadOnly = true
			p.readOnly = false
		default:
			return fmt.Errorf("invalid read_only value %q in services.app.volumes", val)
		}
	case "bind":
		if rawVal == "" || strings.HasPrefix(rawVal, "#") {
			p.inBindBlock = true
			p.bindKeyIndent = -1
		} else {
			return fmt.Errorf("unsupported inline bind value %q in services.app.volumes", rawVal)
		}
	case "consistency":
		return fmt.Errorf("unsupported volume field %q in services.app.volumes (short-form volume syntax cannot preserve consistency)", key)
	default:
		return fmt.Errorf("unsupported volume field %q in services.app.volumes", key)
	}
	return nil
}

func (p *pendingComposeVolume) applyBindOption(key, rawVal string) error {
	if key != "create_host_path" {
		return fmt.Errorf("unsupported bind option %q in services.app.volumes", key)
	}
	val, ok := unquoteYAMLScalar(rawVal)
	if !ok {
		return fmt.Errorf("invalid bind.create_host_path value %q in services.app.volumes", rawVal)
	}
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true":
		return nil
	case "false":
		return fmt.Errorf("unsupported bind.create_host_path: false in services.app.volumes (short-form volume syntax cannot preserve create_host_path: false)")
	default:
		return fmt.Errorf("invalid bind.create_host_path value %q in services.app.volumes", val)
	}
}

func (p *pendingComposeVolume) finalize() (GatewayVolumeMount, bool, error) {
	if !p.active {
		return GatewayVolumeMount{}, false, nil
	}
	if p.keyIndent == -1 && !p.hasType && !p.hasSource && !p.hasTarget && !p.hasReadOnly {
		if p.commentOnly {
			return GatewayVolumeMount{}, false, nil
		}
		return GatewayVolumeMount{}, false, fmt.Errorf("empty volume entry in services.app.volumes")
	}
	if !p.hasType {
		return GatewayVolumeMount{}, false, fmt.Errorf("long-form volume entry in services.app.volumes is missing required \"type\" field")
	}
	if p.volType != "bind" {
		return GatewayVolumeMount{}, false, fmt.Errorf("unsupported volume type %q in services.app.volumes (only \"bind\" is supported)", p.volType)
	}
	if !p.hasSource || strings.TrimSpace(p.source) == "" {
		return GatewayVolumeMount{}, false, fmt.Errorf("bind volume in services.app.volumes is missing required \"source\" field")
	}
	if !p.hasTarget || strings.TrimSpace(p.target) == "" {
		return GatewayVolumeMount{}, false, fmt.Errorf("bind volume in services.app.volumes is missing required \"target\" field")
	}
	mode := "rw"
	if p.hasReadOnly && p.readOnly {
		mode = "ro"
	}
	return GatewayVolumeMount{
		Source: p.source,
		Target: p.target,
		Mode:   mode,
	}, true, nil
}

func isYAMLListItem(trimmed string) bool {
	return trimmed == "-" || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-\t")
}

func isYAMLDocumentMarker(trimmed string) bool {
	for _, marker := range []string{"---", "..."} {
		if trimmed == marker {
			return true
		}
		if strings.HasPrefix(trimmed, marker) {
			rest := strings.TrimSpace(trimmed[len(marker):])
			if rest == "" || strings.HasPrefix(rest, "#") {
				return true
			}
		}
	}
	return false
}

func hasNonBlankNonCommentYAMLLines(body string) bool {
	for _, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		return true
	}
	return false
}

func splitYAMLKeyValue(s string) (key, rawVal string, ok bool) {
	if s == "" || s[0] == '#' {
		return "", "", false
	}
	if s[0] == '"' || s[0] == '\'' {
		k, tail, parsed := parseYAMLQuotedScalarPrefix(s)
		if !parsed || k == "" {
			return "", "", false
		}
		j := 0
		for j < len(tail) && (tail[j] == ' ' || tail[j] == '\t') {
			j++
		}
		if j < len(tail) && tail[j] == ':' && (j+1 == len(tail) || tail[j+1] == ' ' || tail[j+1] == '\t') {
			return k, strings.TrimSpace(tail[j+1:]), true
		}
		return "", "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
			break
		}
		if s[i] == ':' && i > 0 && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
			key = strings.TrimSpace(s[:i])
			if key == "" {
				return "", "", false
			}
			return key, strings.TrimSpace(s[i+1:]), true
		}
	}
	return "", "", false
}

func leadingSpaces(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func isYAMLMapKey(trimmed, key string) bool {
	k, rest, ok := splitYAMLKeyValue(trimmed)
	return ok && k == key && (rest == "" || strings.HasPrefix(rest, "#"))
}

func stripYAMLInlineComment(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

func isEmptyYAMLMapValue(rawVal string) bool {
	if strings.HasPrefix(rawVal, "{}") {
		tail := strings.TrimSpace(rawVal[2:])
		return tail == "" || strings.HasPrefix(tail, "#")
	}
	v := stripYAMLInlineComment(rawVal)
	return v == "~" || strings.EqualFold(v, "null")
}

func parseYAMLQuotedScalarPrefix(s string) (val, tail string, ok bool) {
	if len(s) == 0 {
		return "", "", false
	}
	if s[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(s); i++ {
			ch := s[i]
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
				return b.String(), s[i+1:], true
			}
			b.WriteByte(ch)
		}
		return "", "", false
	}
	if s[0] == '\'' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				return b.String(), s[i+1:], true
			}
			b.WriteByte(ch)
		}
		return "", "", false
	}
	return "", "", false
}

func unquoteYAMLScalar(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return "", false
	}
	if raw[0] == '"' || raw[0] == '\'' {
		val, tail, ok := parseYAMLQuotedScalarPrefix(raw)
		if !ok {
			return "", false
		}
		tail = strings.TrimSpace(tail)
		if tail != "" && !strings.HasPrefix(tail, "#") {
			return "", false
		}
		return val, true
	}
	val := stripYAMLInlineComment(raw)
	if val == "" {
		return "", false
	}
	return val, true
}

// unescapeComposeVolumeString unescapes Docker Compose `$$` -> `$` and rejects
// any unpaired `$` (variable interpolation such as `${VAR}` or `$VAR`).
func unescapeComposeVolumeString(raw string) (string, error) {
	if !strings.ContainsRune(raw, '$') {
		return raw, nil
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] != '$' {
			b.WriteByte(raw[i])
			continue
		}
		if i+1 < len(raw) && raw[i+1] == '$' {
			b.WriteByte('$')
			i++
			continue
		}
		return "", fmt.Errorf("Docker Compose variable interpolation ('$') in volume mount %q cannot be safely migrated without altering the mount path", raw)
	}
	return b.String(), nil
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
	mounts, err := ParseComposeAppVolumes(string(body))
	if err != nil {
		return false
	}
	want := GatewayVolumeMount{Source: source, Target: target, Mode: mode}
	for _, m := range mounts {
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
func SeedLegacyComposeMounts(home string, reg *GatewayMountRegistry, baseMounts []GatewayVolumeMount) error {
	composePath := filepath.Join(home, "metamcp", "docker-compose.yml")
	body, err := os.ReadFile(composePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	content := string(body)
	mounts, hasApp, err := parseComposeAppVolumes(content)
	if err != nil {
		return fmt.Errorf("cannot migrate legacy volumes from %s: %w", composePath, err)
	}
	if !hasApp && hasNonBlankNonCommentYAMLLines(content) {
		return fmt.Errorf("cannot migrate legacy volumes from %s: file is non-empty but has no recognized services.app block", composePath)
	}
	for _, m := range mounts {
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
	return nil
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
		mounts, parseErr := ParseComposeAppVolumes(string(body))
		if parseErr != nil {
			return false
		}
		for _, m := range mounts {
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
	body, err := os.ReadFile(composePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  fmt.Sprintf("cannot read %s: %v", composePath, err),
				Guidance: fmt.Sprintf("fix permissions or restore %s and run ai-specs gateway up --recreate", composePath),
			}
		}
	} else {
		composeExists = true
		var (
			hasApp   bool
			parseErr error
		)
		composeMounts, hasApp, parseErr = parseComposeAppVolumes(string(body))
		if parseErr != nil {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  fmt.Sprintf("invalid volumes in %s: %v", composePath, parseErr),
				Guidance: fmt.Sprintf("fix or remove the unsupported volume entries under services.app.volumes in %s and run ai-specs gateway up --recreate", composePath),
			}
		}
		if !hasApp && hasNonBlankNonCommentYAMLLines(string(body)) {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  fmt.Sprintf("cannot inspect legacy volumes in %s: file is non-empty but has no recognized services.app block", composePath),
				Guidance: fmt.Sprintf("inspect %s and fix services.app or remove the file, then run ai-specs gateway up --recreate", composePath),
			}
		}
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
		if err := SeedLegacyComposeMounts(home, &reg, baseMounts); err != nil {
			return GatewayMountsDiagnosis{
				Severity: "ERROR",
				Message:  err.Error(),
				Guidance: fmt.Sprintf("fix or remove the unsupported volume entries under services.app.volumes in %s and run ai-specs gateway up --recreate", composePath),
			}
		}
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
		var extra []GatewayVolumeMount
		for _, cm := range composeMounts {
			if containsSameMount(baseMounts, cm) || containsSameMount(combined, cm) {
				continue
			}
			extra = append(extra, cm)
		}
		if len(extra) > 0 {
			return GatewayMountsDiagnosis{
				Severity: "WARN",
				Message: fmt.Sprintf(
					"compose %s has %d leftover mount(s) no longer configured, starting with %s:%s:%s",
					composePath, len(extra), extra[0].Source, extra[0].Target, normalizeMountMode(extra[0].Mode),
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
	} else if len(combined) > 0 {
		return GatewayMountsDiagnosis{
			Severity: "WARN",
			Message:  fmt.Sprintf("compose %s is missing while %d configured mount(s) are expected", composePath, len(combined)),
			Guidance: "run ai-specs gateway up --recreate",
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
