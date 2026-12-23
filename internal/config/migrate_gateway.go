package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	GatewayRecipeID = "mcp-gateway"
	// GatewayProvider is the only provider of the mcp-gateway recipe.
	GatewayProvider          = "metamcp"
	GatewayDefaultServerName = "gateway"
)

// retiredGatewayProvider is what a retired provider rendered, frozen so the
// migrated [mcp.*] entry produces the same agent configs.
type retiredGatewayProvider struct {
	url, header, prefix string
	authRequired        bool
}

var retiredGatewayProviders = map[string]retiredGatewayProvider{
	"executor":       {"http://127.0.0.1:4312/mcp", "Authorization", "Bearer ", false},
	"executor-cloud": {"https://mcp.executor.sh/mcp", "Authorization", "Bearer ", true},
	"composio":       {"https://connect.composio.dev/mcp", "x-consumer-api-key", "", true},
	"custom":         {"", "Authorization", "Bearer ", false},
}

// RetiredGatewayProvider reports whether id named a provider that no longer exists.
func RetiredGatewayProvider(id string) bool {
	_, ok := retiredGatewayProviders[id]
	return ok
}

// gatewayAgentConfigs are the project MCP files sync renders.
var gatewayAgentConfigs = []string{
	".mcp.json", ".cursor/mcp.json", "opencode.json", ".codex/config.toml",
	".pi/mcp.json", ".omp/mcp.json", ".agents/plugins/ai-specs/mcp_config.json",
}

// GatewayMigration is what sync changes in ai-specs.toml for the mcp-gateway
// recipe. Provider names the retired provider; it is empty when the only change
// is writing provider = "metamcp" into a section that named none.
type GatewayMigration struct {
	Provider   string
	ServerName string
	URL        string
	Header     string // "" when the entry carries no credential
	Value      string
	// Declared: [mcp.<ServerName>] already exists and keeps winning.
	Declared bool
	// NeedsAuth: the retired provider required a credential and none was named.
	NeedsAuth bool
	// Undecided: the section names no provider and [mcp.<ServerName>] is the
	// user's own, so nothing tells a leftover from a new gateway. The manifest
	// file stays as it is; Content, without the section, is what sync applies.
	Undecided bool
	// Content is the migrated manifest.
	Content string
}

// PlanGatewayMigration computes, without writing, how an enabled
// [recipes.mcp-gateway] must change now that MetaMCP is the only provider. A
// retired provider (named, or implied by the old default) becomes a plain
// [mcp.<server_name>] entry and the recipe section is removed. It returns nil
// when nothing changes.
func PlanGatewayMigration(manifestPath string) (*GatewayMigration, error) {
	original, err := readManifestText(manifestPath)
	if err != nil {
		return nil, err
	}
	manifest, err := toml.Parse([]byte(original))
	if err != nil {
		return nil, err
	}
	_, enabled, cfg := RecipeConfigState(manifest, GatewayRecipeID)
	if !enabled {
		return nil, nil
	}
	value := func(key string) string {
		v, _ := LookupNestedConfig(cfg, key)
		s, _ := v.(string)
		return strings.TrimSpace(s)
	}
	provider, mode := value("provider"), value("mode")
	name := value("server_name")
	if name == "" {
		name = GatewayDefaultServerName
	}
	declared := false
	if servers, ok := manifest.Table("mcp"); ok && servers != nil {
		_, declared = servers.Get(name)
	}
	if provider == "" {
		// An empty provider = "" is the placeholder `recipe add` wrote, which
		// never synced: it has no executor connection to keep.
		_, placeholder := LookupNestedConfig(cfg, "provider")
		evidence := noEvidence
		if mode == "" {
			evidence = executorEvidence(filepath.Dir(filepath.Dir(manifestPath)), name, value("url"))
		}
		switch {
		case mode != "" && mode != "endpoint" && !placeholder:
			return nil, nil
		case evidence == lockEvidence && declared:
			plan := &GatewayMigration{ServerName: name, Declared: true, Undecided: true}
			if err := plan.rewrite(original, manifest); err != nil {
				return nil, fmt.Errorf("mcp-gateway: [recipes.mcp-gateway] names no provider and [mcp.%s] is your own entry; set provider = \"metamcp\" in its config to use MetaMCP, or remove the section. ai-specs.toml was not modified.", name)
			}
			return plan, nil
		case mode == "endpoint" && !placeholder, evidence != noEvidence:
			provider = "executor"
		case mode != "" && mode != "endpoint" && mode != "managed":
			return nil, nil
		default:
			return stampGatewayProvider(original), nil
		}
	}
	row, retired := retiredGatewayProviders[provider]
	// A retired provider in managed mode never worked: validation reports it.
	if !retired || mode == "managed" {
		return nil, nil
	}
	plan := &GatewayMigration{Provider: provider, ServerName: name, URL: value("url"), Declared: declared}
	if plan.URL == "" {
		plan.URL = row.url
	}
	if plan.URL == "" {
		return nil, fmt.Errorf("mcp-gateway: provider %s was retired and has no url, so there is no connection to keep; set [recipes.mcp-gateway.config] url, or remove [recipes.mcp-gateway]. ai-specs.toml was not modified.", provider)
	}
	if authEnv := value("auth_env"); authEnv != "" {
		plan.Header, plan.Value = row.header, row.prefix+"${"+authEnv+"}"
	} else {
		plan.NeedsAuth = row.authRequired
	}
	if err := plan.rewrite(original, manifest); err != nil {
		return nil, err
	}
	return plan, nil
}

// MigrateGatewayRecipe applies PlanGatewayMigration to the manifest file.
func MigrateGatewayRecipe(manifestPath string) (*GatewayMigration, error) {
	plan, err := PlanGatewayMigration(manifestPath)
	if err != nil || plan == nil {
		return nil, err
	}
	if plan.Undecided {
		return plan, nil
	}
	return plan, atomicWrite(manifestPath, plan.Content)
}

const (
	noEvidence   = iota
	urlEvidence  // a rendered agent config points at the executor
	lockEvidence // the lock records a rendered server of that name, whoever declared it
)

// executorEvidence tells a section synced when executor was the default (bare
// sections meant executor then) from a new one. The rendered agent configs
// decide; without them, the lock's record of the rendered server does.
func executorEvidence(root, serverName, url string) int {
	if url == "" {
		url = retiredGatewayProviders["executor"].url
	}
	metamcp := false
	for _, rel := range gatewayAgentConfigs {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue
		}
		if strings.Contains(string(body), url) {
			return urlEvidence
		}
		metamcp = metamcp || strings.Contains(string(body), "/metamcp/")
	}
	if metamcp {
		return noEvidence
	}
	lk, err := lock.LoadLock(filepath.Join(root, "ai-specs", ".ai-specs.lock"))
	if err != nil {
		return noEvidence
	}
	for _, servers := range lk.MCP {
		if _, ok := servers[serverName]; ok {
			return lockEvidence
		}
	}
	return noEvidence
}

var (
	gatewayHeaderRe   = regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*["']?mcp-gateway["']?\s*[.\]]`)
	gatewayConfigRe   = regexp.MustCompile(`^\s*\[\s*recipes\s*\.\s*["']?mcp-gateway["']?\s*\.\s*config\s*\]`)
	gatewayProviderRe = regexp.MustCompile(`^\s*provider\s*=`)
	// The retired default mode goes with the stamp.
	gatewayEndpointModeRe = regexp.MustCompile(`^\s*mode\s*=\s*["']endpoint["']`)
	gatewayBindingRe      = regexp.MustCompile(`(?m)^\s*recipe\s*=\s*["']mcp-gateway["']`)
	bindingsRe            = regexp.MustCompile(`^\s*\[\[\s*bindings\s*\]\]`)
	bareKeyRe             = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// stampGatewayProvider writes provider = "metamcp" so the section is never read
// as an old executor one again. It returns nil when the section's shape does not
// allow a surgical insert: the default is metamcp either way.
func stampGatewayProvider(original string) *GatewayMigration {
	const line = `provider = "` + GatewayProvider + "\"\n"
	segments := splitSegments(original)
	at, config := -1, false
	for i, seg := range segments {
		if !seg.hasHeader || !gatewayHeaderRe.MatchString(seg.header) || config {
			continue
		}
		at, config = i, gatewayConfigRe.MatchString(seg.header)
	}
	if at < 0 {
		return nil
	}
	lines := append([]string(nil), segments[at].lines...)
	if !strings.HasSuffix(lines[len(lines)-1], "\n") {
		lines[len(lines)-1] += "\n"
	}
	if config {
		kept := []string{lines[0], line}
		for _, l := range lines[1:] {
			if !gatewayProviderRe.MatchString(l) && !gatewayEndpointModeRe.MatchString(l) {
				kept = append(kept, l)
			}
		}
		lines = kept
	} else {
		end := len(lines)
		for end > 1 && strings.TrimSpace(lines[end-1]) == "" {
			end--
		}
		lines = append(lines[:end:end], append([]string{"\n[recipes." + GatewayRecipeID + ".config]\n", line}, lines[end:]...)...)
	}
	segments[at].lines = lines
	content := joinSegments(segments)
	parsed, err := toml.Parse([]byte(content))
	if err != nil {
		return nil
	}
	_, _, cfg := RecipeConfigState(parsed, GatewayRecipeID)
	if v, _ := LookupNestedConfig(cfg, "provider"); v != GatewayProvider {
		return nil
	}
	return &GatewayMigration{Content: content}
}

// entry is the [mcp.<name>] section of the retired connection.
func (p *GatewayMigration) entry() (string, error) {
	key := p.ServerName
	if !bareKeyRe.MatchString(key) {
		key = `"` + key + `"`
	}
	url, err := toml.TOMLValue(p.URL)
	if err != nil {
		return "", err
	}
	text := "[mcp." + key + "]\ntype = \"http\"\nurl = " + url + "\n"
	if p.Header != "" {
		value, err := toml.TOMLValue(p.Value)
		if err != nil {
			return "", err
		}
		text += "headers = { " + p.Header + " = " + value + " }\n"
	}
	return text, nil
}

// rewrite removes the recipe's sections and its bindings, putting the entry
// where the recipe was. Comments inside and after the removed sections stay.
func (p *GatewayMigration) rewrite(original string, manifest *toml.Table) error {
	added := ""
	if !p.Declared {
		text, err := p.entry()
		if err != nil {
			return err
		}
		added = text
	}
	var sb strings.Builder
	placed := false
	for _, seg := range splitSegments(original) {
		binding := seg.hasHeader && bindingsRe.MatchString(seg.header) && gatewayBindingRe.MatchString(strings.Join(seg.lines, ""))
		if !binding && !(seg.hasHeader && gatewayHeaderRe.MatchString(seg.header)) {
			for _, l := range seg.lines {
				sb.WriteString(l)
			}
			continue
		}
		if !binding && !placed {
			placed = true
			sb.WriteString(added)
			if added != "" {
				sb.WriteString("\n")
			}
		}
		// Keep the comments, and the blank lines that separate the next section.
		tail := len(seg.lines)
		for tail > 1 && isBlankOrComment(seg.lines[tail-1]) {
			tail--
		}
		for i, l := range seg.lines[1:] {
			comment := strings.HasPrefix(strings.TrimSpace(l), "#")
			if comment || (i+1 >= tail && !strings.HasSuffix(sb.String(), "\n\n")) {
				sb.WriteString(l)
			}
		}
	}
	p.Content = strings.TrimRight(sb.String(), "\n") + "\n"

	manual := fmt.Errorf("mcp-gateway: cannot rewrite [recipes.mcp-gateway] automatically (provider %s was retired): replace it by hand with [mcp.%s] (url = %q). ai-specs.toml was not modified.", p.Provider, p.ServerName, p.URL)
	parsed, err := toml.Parse([]byte(p.Content))
	if err != nil {
		return manual
	}
	want, got := manifest.Any(), parsed.Any()
	if recipes, ok := want["recipes"].(map[string]any); ok {
		delete(recipes, GatewayRecipeID)
	}
	if added != "" {
		servers, ok := want["mcp"].(map[string]any)
		if !ok {
			servers = map[string]any{}
			want["mcp"] = servers
		}
		entry := map[string]any{"type": "http", "url": p.URL}
		if p.Header != "" {
			entry["headers"] = map[string]any{p.Header: p.Value}
		}
		servers[p.ServerName] = entry
	}
	for _, doc := range []map[string]any{want, got} {
		if recipes, ok := doc["recipes"].(map[string]any); ok && len(recipes) == 0 {
			delete(doc, "recipes")
		}
		delete(doc, "bindings")
	}
	if !reflect.DeepEqual(want, got) {
		return manual
	}
	return nil
}

func isBlankOrComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "#")
}
