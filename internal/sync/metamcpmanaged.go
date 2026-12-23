package sync

// Managed mode of the mcp-gateway recipe: at sync time the CLI reconciles this
// project's MCP servers into a MetaMCP gateway and leaves every agent with one
// connection, the project endpoint.
//
// Ownership is narrow on purpose: sync owns only `<project_slug>-<name>` servers
// (marked in their description, see gatewayidentity.go) and their membership. Any
// other namespace member an operator added by hand is untouchable:
// reconciliation never removes or modifies it, and namespaces.update always
// carries the foreign members back.

import (
	"ai-specs.dev/ai-specs/internal/credentials"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	gatewayModeManaged = "managed"

	gatewayDefaultAdminEmailEnv    = "METAMCP_ADMIN_EMAIL"
	gatewayDefaultAdminPasswordEnv = "METAMCP_ADMIN_PASSWORD"
	gatewayDefaultAuthEnv          = "METAMCP_ENDPOINT_KEY"

	gatewayOwnerPrefix = "ai-specs mcp-gateway: scope=project project="
)

var (
	gatewayNonNameRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
	gatewayVarRefRe  = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// gatewayModeState validates the recipe's config, the one rule both entry points
// share. The returned config table is nil when the recipe is not enabled.
func gatewayModeState(manifest *toml.Table) (enabled bool, cfg *toml.Table, err error) {
	_, enabled, cfg = config.RecipeConfigState(manifest, gatewayRecipeID)
	if !enabled {
		return false, cfg, nil
	}
	provider := gatewayConfigString(cfg, "provider")
	if config.RetiredGatewayProvider(provider) {
		return true, cfg, fmt.Errorf(
			"mcp-gateway: provider %q was retired; set provider = %q in [recipes.mcp-gateway.config]", provider, gatewayMetaMCPProvider)
	}
	if provider != "" && provider != gatewayMetaMCPProvider {
		return true, cfg, fmt.Errorf("mcp-gateway: unknown provider %q (valid: %s)", provider, gatewayMetaMCPProvider)
	}
	switch mode := gatewayConfigString(cfg, "mode"); mode {
	case "", gatewayModeManaged:
	case "endpoint":
		return true, cfg, fmt.Errorf(`mcp-gateway: mode "endpoint" was retired; remove the mode line from [recipes.mcp-gateway.config]`)
	default:
		return true, cfg, fmt.Errorf("mcp-gateway: unknown mode %q (valid: %s)", mode, gatewayModeManaged)
	}
	runtime := gatewayConfigString(cfg, "runtime")
	if runtime != "" && runtime != gatewayRuntimeLocal && runtime != gatewayRuntimeContainer && runtime != gatewayRuntimeRemote {
		return true, cfg, fmt.Errorf("mcp-gateway: unknown runtime %q (valid: %s, %s, %s)",
			runtime, gatewayRuntimeLocal, gatewayRuntimeContainer, gatewayRuntimeRemote)
	}
	return true, cfg, nil
}

// gatewayManagedActive reports whether the managed reconciler owns this project.
// An invalid config stays inactive: the sync then fails with its error instead
// of half-registering anything.
func gatewayManagedActive(manifest *toml.Table) bool {
	enabled, _, err := gatewayModeState(manifest)
	return err == nil && enabled
}

// gatewayManagedManifestFile reports the same answer from the manifest file the
// render path already has.
func gatewayManagedManifestFile(manifestPath string) bool {
	manifest, _, err := gatewayEffectiveManifest(manifestPath)
	if err != nil {
		return false
	}
	return gatewayManagedActive(manifest)
}

// applyGatewayManaged reconciles the manifest's servers into the gateway and
// replaces the rendered set with the project endpoint. Nothing runs when the
// recipe is not enabled.
func applyGatewayManaged(merged *mcpObj, manifest *toml.Table, root, home string,
	stdout, stderr io.Writer) error {
	enabled, cfg, err := gatewayModeState(manifest)
	if err != nil || !enabled {
		return err
	}
	base := gatewayConfigString(cfg, "url")
	if base == "" {
		base = gatewayDefaultMetaMCPURL
	}
	emailEnv := gatewayConfigStringOr(cfg, "admin_email_env", gatewayDefaultAdminEmailEnv)
	passwordEnv := gatewayConfigStringOr(cfg, "admin_password_env", gatewayDefaultAdminPasswordEnv)
	email, password := gatewayEnvValue(root, emailEnv), gatewayEnvValue(root, passwordEnv)
	if email == "" || password == "" {
		return fmt.Errorf(
			"mcp-gateway: managed mode needs %s and %s (set them with `ai-specs credentials set <NAME>`, in ai-specs.env, or in the process environment)",
			emailEnv, passwordEnv)
	}

	slug := gatewayProjectSlug(manifest)
	client := newMetaMCPClient(base)
	if err := client.signIn(email, password); err != nil {
		return err
	}
	// A server whose preset carries an OAuth block bypasses the gateway: a
	// per-user interactive login cannot run there, and an unauthenticated
	// registration would be wrong. It renders directly in each runtime, so it
	// stays out of the gateway's desired set. An oauth naming no recognized key
	// is discarded, as the direct render does.
	direct, gatewayed := splitGatewayDirectAndManaged(merged, stderr)
	changes, err := reconcileGateway(client, gatewayed, direct.keys, root, slug, gatewayRuntimeValue(cfg), gatewayHomeDir(home), stderr)
	if err != nil {
		return err
	}

	// The project endpoint carries the gateway-held servers; the OAuth servers
	// render directly beside it.
	replaceWithGatewayManagedEndpoint(merged, direct, cfg, slug)
	fmt.Fprintf(stdout, "mcp-gateway managed: %d change(s)\n", changes)
	storeGatewayEndpointKey(client, root, gatewayConfigStringOr(cfg, "auth_env", gatewayDefaultAuthEnv), stdout, stderr)
	return nil
}

// storeGatewayEndpointKey copies the endpoint key of an already bootstrapped
// gateway into ai-specs.env when authEnv has no value: `gateway up` leaves a
// running gateway alone, so a later project would otherwise never get it. It
// never creates a key and never fails the sync.
func storeGatewayEndpointKey(client *metamcpClient, root, authEnv string, stdout, stderr io.Writer) {
	if gatewayEnvValue(root, authEnv) != "" {
		return
	}
	howTo := fmt.Sprintf("set it with `ai-specs credentials set %s` and a key from the MetaMCP UI", authEnv)
	key, err := client.findAPIKey(GatewayAPIKeyName)
	if err != nil {
		warnf(stderr, "%v; %s has no value: %s", err, authEnv, howTo)
		return
	}
	if key == "" {
		warnf(stderr, "mcp-gateway: %s has no value and the gateway has no %q key: %s", authEnv, GatewayAPIKeyName, howTo)
		return
	}
	path, _, err := MergeHarnessEnvMissing(root, map[string]string{authEnv: key})
	if err != nil {
		warnf(stderr, "mcp-gateway: cannot store %s: %v; %s", authEnv, err, howTo)
		return
	}
	fmt.Fprintf(stdout, "mcp-gateway: wrote the endpoint API key (%s) to %s\n", authEnv, path)
}

// splitGatewayDirectAndManaged partitions merged MCP servers into static-OAuth
// direct-bypass entries and gateway-managed entries.
func splitGatewayDirectAndManaged(merged *mcpObj, stderr io.Writer) (direct, gatewayed *mcpObj) {
	direct, gatewayed = newMCPObj(), newMCPObj()
	for _, name := range merged.keys {
		if cfg, isObj := merged.vals[name].(*mcpObj); isObj && cfg.has("oauth") {
			if _, client := mcpOAuthClient(cfg); client {
				direct.set(name, cfg)
				warnf(stderr, "mcp-gateway: server '%s' uses OAuth; rendered directly in each runtime, not through the gateway", name)
				continue
			}
			warnf(stderr, "mcp-gateway: server '%s': oauth names none of %s; registered through the gateway without it",
				name, strings.Join(mcpOAuthNeutralKeys, ", "))
		}
		gatewayed.set(name, merged.vals[name])
	}
	return direct, gatewayed
}

// replaceWithGatewayManagedEndpoint replaces merged with only the direct-bypass
// OAuth servers plus the managed gateway endpoint entry (no network calls).
func replaceWithGatewayManagedEndpoint(merged, direct *mcpObj, cfg *toml.Table, slug string) {
	base := gatewayConfigString(cfg, "url")
	if base == "" {
		base = gatewayDefaultMetaMCPURL
	}
	for _, key := range append([]string(nil), merged.keys...) {
		merged.del(key)
	}
	for _, name := range direct.keys {
		merged.set(name, direct.vals[name])
	}
	serverName := gatewayConfigString(cfg, "server_name")
	if serverName == "" {
		serverName = gatewayDefaultServerName
	}
	entry := newMCPObj()
	entry.set("type", "http")
	entry.set("url", mcpEndpointURL(base, slug))
	headers := newMCPObj()
	headers.set(gatewayMetaMCPAuthHeader, "${"+gatewayConfigStringOr(cfg, "auth_env", gatewayDefaultAuthEnv)+"}")
	entry.set("headers", headers)
	merged.set(serverName, entry)
}

// applyGatewayManagedOffline computes the managed gateway MCP shape purely from
// the manifest (no HTTP, Docker, or credential lookups) so BootstrapOnly never
// leaks raw [mcp.*] or recipe servers into linked-worktree configs.
func applyGatewayManagedOffline(merged *mcpObj, manifest *toml.Table, stderr io.Writer) error {
	enabled, cfg, err := gatewayModeState(manifest)
	if err != nil || !enabled {
		return err
	}
	direct, _ := splitGatewayDirectAndManaged(merged, stderr)
	replaceWithGatewayManagedEndpoint(merged, direct, cfg, gatewayProjectSlug(manifest))
	return nil
}

// reconcileGateway brings the gateway to the desired state and reports how many
// objects it created, updated or deleted. direct names the declared servers that
// bypass the gateway.
func reconcileGateway(client *metamcpClient, merged *mcpObj, direct []string, root, slug, runtime, home string, stderr io.Writer) (int, error) {
	desired, held := gatewayDesiredServers(merged, root, slug, runtime, home, stderr, map[string]bool{})
	existing, err := client.listServers()
	if err != nil {
		return 0, err
	}
	byName := make(map[string]metamcpServer, len(existing))
	for _, server := range existing {
		byName[server.Name] = server
	}

	// Both refusals come before the first write, so a refused sync changes nothing.
	id := gatewayProjectIdentity(root)
	if taken := gatewaySlugTaken(existing, slug, id); len(taken) > 0 {
		return 0, fmt.Errorf("%s; nothing was changed. To fix it, %s", GatewayNameTakenMessage(slug), GatewayNameTakenFix(taken))
	}
	for _, want := range desired {
		if owner, _, ok := gatewayParseMarker(byName[want.Name].Description); ok && owner != slug {
			return 0, fmt.Errorf("mcp-gateway: server %s already belongs to project %q in this gateway; nothing was changed. To fix it, rename the server, or set a different [project].name in ai-specs/ai-specs.toml, and sync again", want.Name, owner)
		}
	}

	changes := 0
	desiredUUIDs := make([]string, 0, len(desired))
	report := func(format string, args ...any) {
		warnf(stderr, "mcp-gateway: "+format, args...)
	}
	for _, want := range desired {
		have, present := byName[want.Name]
		want.Description = gatewayStampedMarker(slug, id)
		if _, stored, ok := gatewayParseMarker(have.Description); ok && !id.restamps(stored) {
			want.Description = have.Description
		}
		switch {
		case !present:
			uuid, createErr := client.createServer(want)
			if createErr != nil {
				return changes, createErr
			}
			changes++
			report("created server %s", want.Name)
			desiredUUIDs = append(desiredUUIDs, uuid)
		case gatewayServerDiffers(have, want):
			want.UUID = have.UUID
			if updateErr := client.updateServer(want); updateErr != nil {
				return changes, updateErr
			}
			changes++
			report("updated server %s", want.Name)
			desiredUUIDs = append(desiredUUIDs, have.UUID)
		default:
			desiredUUIDs = append(desiredUUIDs, have.UUID)
		}
	}

	// A legacy row has an unknown owner: it is this project's only if the project
	// declares its name, and is never deleted otherwise.
	declared := make(map[string]bool, len(desired)+len(held)+len(direct))
	for _, want := range desired {
		declared[want.Name] = true
	}
	for _, name := range held {
		declared[name] = true
	}
	for _, name := range direct {
		declared[gatewayServerName(slug, name)] = true
	}
	owned := make(map[string]bool, len(existing))
	for _, server := range existing {
		owner, stored, ok := gatewayParseMarker(server.Description)
		switch {
		case ok && owner != slug && stored.root != "" && id.sameProject(stored):
			// Not deleted: another branch or clone may still use that name.
			report("server %s belongs to this project under the name %q; if you renamed it, delete that server in MetaMCP to free the name", server.Name, owner)
		case !ok || owner != slug:
		case stored.root != "" || declared[server.Name]:
			owned[server.UUID] = true
		default:
			report("server %s was registered by an earlier version and this project does not declare it; it is left in place and agents still see its tools; delete it in MetaMCP if nobody uses it", server.Name)
		}
	}
	// A held server keeps its existing owned registration: it stays in the
	// namespace and is never deleted below.
	for _, name := range held {
		if have, present := byName[name]; present && owned[have.UUID] {
			desiredUUIDs = append(desiredUUIDs, have.UUID)
		}
	}

	namespaceChanges, err := reconcileGatewayNamespace(client, slug, desiredUUIDs, owned, stderr)
	if err != nil {
		return changes, err
	}
	changes += namespaceChanges

	for _, server := range existing {
		if !owned[server.UUID] || gatewayContainsUUID(desiredUUIDs, server.UUID) {
			continue
		}
		if err := client.deleteServer(server.UUID); err != nil {
			return changes, err
		}
		changes++
		report("deleted server %s", server.Name)
	}
	endpointChanges, err := reconcileGatewayEndpoint(client, slug, "", stderr)
	if err != nil {
		return changes, err
	}
	return changes + endpointChanges, nil
}

// reconcileGatewayNamespace keeps the project namespace in step without ever
// dropping a member this project does not own.
func reconcileGatewayNamespace(client *metamcpClient, slug string, desired []string, owned map[string]bool, stderr io.Writer) (int, error) {
	namespaces, err := client.listNamespaces()
	if err != nil {
		return 0, err
	}
	for _, ns := range namespaces {
		if ns.Name != slug {
			continue
		}
		full, getErr := client.getNamespace(ns.UUID)
		if getErr != nil {
			return 0, getErr
		}
		members := make([]string, 0, len(desired)+len(full.Servers))
		members = append(members, desired...)
		for _, member := range full.Servers {
			if owned[member.UUID] || gatewayContainsUUID(desired, member.UUID) {
				continue
			}
			members = append(members, member.UUID)
		}
		if gatewaySameUUIDSet(members, memberUUIDs(full.Servers)) {
			return 0, nil
		}
		if err := client.updateNamespace(ns.UUID, slug, members); err != nil {
			return 0, err
		}
		warnf(stderr, "mcp-gateway: updated namespace %s", slug)
		return 1, nil
	}
	if _, err := client.createNamespace(slug, desired); err != nil {
		return 0, err
	}
	warnf(stderr, "mcp-gateway: created namespace %s", slug)
	return 1, nil
}

// reconcileGatewayEndpoint guarantees the project endpoint exists and points at
// the project namespace.
func reconcileGatewayEndpoint(client *metamcpClient, slug, namespaceUUID string, stderr io.Writer) (int, error) {
	if namespaceUUID == "" {
		namespaces, err := client.listNamespaces()
		if err != nil {
			return 0, err
		}
		for _, ns := range namespaces {
			if ns.Name == slug {
				namespaceUUID = ns.UUID
			}
		}
	}
	if namespaceUUID == "" {
		return 0, fmt.Errorf("mcp-gateway: namespace %q not found after reconciliation", slug)
	}
	endpoints, err := client.listEndpoints()
	if err != nil {
		return 0, err
	}
	for _, endpoint := range endpoints {
		if endpoint.Name != slug {
			continue
		}
		if endpoint.namespaceUUID() == namespaceUUID {
			return 0, nil
		}
		warnf(stderr, "mcp-gateway: updated endpoint %s", slug)
		return 1, client.updateEndpoint(endpoint.UUID, slug, namespaceUUID)
	}
	warnf(stderr, "mcp-gateway: created endpoint %s", slug)
	return 1, client.createEndpoint(slug, namespaceUUID)
}

// gatewayDesiredServers turns the rendered server set into gateway rows.
// Servers incompatible with the runtime are held: warned, not returned, and
// named in held so an existing owned row survives reconciliation untouched.
func gatewayDesiredServers(merged *mcpObj, root, slug, runtime, home string, stderr io.Writer, warned map[string]bool) ([]metamcpServer, []string) {
	out := make([]metamcpServer, 0, len(merged.keys))
	var held []string
	for _, name := range merged.keys {
		cfg, ok := merged.vals[name].(*mcpObj)
		if !ok {
			continue
		}
		server := metamcpServer{
			Name: gatewayServerName(slug, name),
		}
		url, command := gatewayObjString(cfg, "url"), gatewayObjString(cfg, "command")
		if url != "" && (command == "" || mcpIsHTTPType(gatewayObjString(cfg, "type"))) {
			var secrets []string
			server.Type = metamcpServerHTTP
			server.URL = gatewayInterpolateURL(url, "url", root, stderr, warned, &secrets)
			server.Headers = gatewayResolvedHeaders(gatewayObjValue(cfg, "headers"), root, stderr, warned, &secrets)
			server.secrets = secrets
			out = append(out, server)
			continue
		}
		kind := gatewayServerKind(command)
		args := gatewayStringList(gatewayObjValue(cfg, "args"))
		var env map[string]string
		var secrets []string
		resolvedEnv := func() map[string]string {
			if env == nil {
				env = gatewayResolvedEnv(gatewayObjValue(cfg, "env"), gatewayObjValue(cfg, "env_optional"), root, stderr, warned, &secrets)
			}
			return env
		}
		var reason string
		if kind == gatewayKindManagedCLI && runtime == gatewayRuntimeContainer {
			// The vault mount check reads the resolved env, so resolve first;
			// local still goes through LookPath and remote stays unchecked
			// in gatewayServerIncompatible.
			reason = gatewayManagedCLIContainerReason(args, resolvedEnv(), home)
		} else {
			reason = gatewayServerIncompatible(runtime, kind, command, home)
		}
		if reason != "" {
			warnf(stderr, "mcp-gateway: server %s (%s %q) is incompatible with runtime %q: %s; not registered (an existing registration is left untouched)",
				server.Name, kind, command, runtime, reason)
			held = append(held, server.Name)
			continue
		}
		server.Type = metamcpServerSTDIO
		server.Command = command
		server.Args = args
		server.Env = resolvedEnv()
		server.secrets = secrets
		out = append(out, server)
	}
	return out, held
}

// gatewayInterpolateURL expands ${VAR}/$VAR references in an HTTP server URL
// and trims duplicate slash boundaries where a resolved value meets a literal
// "/" in the template, without altering scheme separators ("://"), query
// strings, fragments, or literal URLs without variables.
func gatewayInterpolateURL(value, label, root string, stderr io.Writer, warned map[string]bool, secrets *[]string) string {
	matches := gatewayVarRefRe.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return value
	}
	var b strings.Builder
	cursor := 0
	for _, idx := range matches {
		start, end := idx[0], idx[1]
		b.WriteString(value[cursor:start])
		varName := ""
		if idx[2] >= 0 {
			varName = value[idx[2]:idx[3]]
		} else if idx[4] >= 0 {
			varName = value[idx[4]:idx[5]]
		}
		if resolved := gatewayEnvValue(root, varName); resolved != "" {
			normalized := resolved
			if end < len(value) && value[end] == '/' {
				if trimmed := strings.TrimRight(normalized, "/"); !strings.HasSuffix(trimmed, ":") {
					normalized = trimmed
				}
			}
			if start > 0 && value[start-1] == '/' && !strings.HasSuffix(value[:start], "://") {
				normalized = strings.TrimLeft(normalized, "/")
			}
			if secrets != nil {
				*secrets = append(*secrets, resolved)
				if normalized != resolved && normalized != "" {
					*secrets = append(*secrets, normalized)
				}
			}
			b.WriteString(normalized)
		} else {
			if !warned[varName] {
				warned[varName] = true
				warnf(stderr, "mcp-gateway: %s references %s, which is neither in the environment, ai-specs.env nor ai-specs credentials; the gateway keeps the literal placeholder", label, varName)
			}
			b.WriteString(value[start:end])
		}
		cursor = end
	}
	b.WriteString(value[cursor:])
	return b.String()
}

// gatewayInterpolateString expands whole-value and embedded ${VAR}/$VAR
// references through gatewayEnvValue (process env > ai-specs.env > credentials).
// Missing variables keep their literal placeholder and warn once without
// logging any secret values.
func gatewayInterpolateString(value, label, root string, stderr io.Writer, warned map[string]bool, secrets *[]string) string {
	return gatewayVarRefRe.ReplaceAllStringFunc(value, func(match string) string {
		sub := gatewayVarRefRe.FindStringSubmatch(match)
		varName := sub[1]
		if varName == "" {
			varName = sub[2]
		}
		if resolved := gatewayEnvValue(root, varName); resolved != "" {
			if secrets != nil {
				*secrets = append(*secrets, resolved)
			}
			return resolved
		}
		if !warned[varName] {
			warned[varName] = true
			warnf(stderr, "mcp-gateway: %s references %s, which is neither in the environment, ai-specs.env nor ai-specs credentials; the gateway keeps the literal placeholder", label, varName)
		}
		return match
	})
}

// gatewayResolvedHeaders interpolates ${VAR}/$VAR references in every HTTP
// header value in deterministic key order.
func gatewayResolvedHeaders(raw any, root string, stderr io.Writer, warned map[string]bool, secrets *[]string) map[string]string {
	headers := gatewayStringMap(raw)
	if len(headers) == 0 {
		return headers
	}
	names := make([]string, 0, len(headers))
	for key := range headers {
		names = append(names, key)
	}
	sort.Strings(names)
	out := make(map[string]string, len(headers))
	for _, key := range names {
		out[key] = gatewayInterpolateString(headers[key], "header "+key, root, stderr, warned, secrets)
	}
	return out
}

// gatewayResolvedEnv resolves whole-value ${VAR} references to their values, so
// the MCP runs inside the gateway with the environment the harness declared.
// Variables declared in env_optional are omitted when unset instead of sending
// a literal placeholder or emitting a warning. One warning per missing
// required variable, however many servers reference it.
func gatewayResolvedEnv(raw, optionalRaw any, root string, stderr io.Writer, warned map[string]bool, secrets *[]string) map[string]string {
	env := gatewayStringMap(raw)
	if len(env) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(env))
	names := make([]string, 0, len(env))
	for key := range env {
		names = append(names, key)
	}
	sort.Strings(names)
	for _, key := range names {
		value := env[key]
		varEnv, isReference := mcpEnvVarRefName(value)
		if !isReference {
			out[key] = value
			continue
		}
		if resolved := gatewayEnvValue(root, varEnv); resolved != "" {
			if secrets != nil {
				*secrets = append(*secrets, resolved)
			}
			out[key] = resolved
			continue
		}
		if schema.EnvOptional(optionalRaw, varEnv) {
			continue
		}
		out[key] = value
		if !warned[varEnv] {
			warned[varEnv] = true
			warnf(stderr, "mcp-gateway: env %s references %s, which is neither in the environment, ai-specs.env nor ai-specs credentials; the gateway keeps the literal placeholder", key, varEnv)
		}
	}
	return out
}

// gatewayObjString reads one string field of a rendered server entry.
func gatewayObjString(cfg *mcpObj, key string) string {
	raw, ok := cfg.get(key)
	if !ok {
		return ""
	}
	text, _ := raw.(string)
	return text
}

// gatewayObjValue reads one field of a rendered server entry in its raw shape.
func gatewayObjValue(cfg *mcpObj, key string) any {
	raw, _ := cfg.get(key)
	return raw
}

// gatewayServerDiffers compares only the fields this CLI writes.
func gatewayServerDiffers(have, want metamcpServer) bool {
	if have.Type != want.Type || have.Description != want.Description {
		return true
	}
	if want.Type == metamcpServerSTDIO {
		return have.Command != want.Command ||
			!gatewaySameStrings(have.Args, want.Args) ||
			!gatewaySameStringMap(have.Env, want.Env)
	}
	return have.URL != want.URL || !gatewaySameStringMap(have.Headers, want.Headers)
}

// gatewayOwnerMarker starts the description of every server this CLI writes;
// anything without it belongs to the operator.
func gatewayOwnerMarker(slug string) string { return gatewayOwnerPrefix + slug }

// gatewayServerName is the gateway name of one project server.
func gatewayServerName(slug, name string) string {
	return gatewayNonNameRe.ReplaceAllString(slug+"-"+name, "-")
}

// gatewayProjectSlug derives the project slug every gateway object is named
// after.
func gatewayProjectSlug(manifest *toml.Table) string {
	name := ""
	if project, ok := manifest.Table("project"); ok && project != nil {
		if raw, ok := project.Get("name"); ok {
			name, _ = raw.(string)
		}
	}
	slug := strings.Trim(gatewayNonNameRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		return "project"
	}
	return slug
}

// gatewayEnvValue resolves a variable with the strict precedence process
// environment > the project's ai-specs.env > the global credentials store
// (`ai-specs credentials`). A blank value at one level does not shadow the next.
func gatewayEnvValue(root, name string) string {
	if name == "" {
		return ""
	}
	// Blank is detected by trimming; the value itself is returned intact, since
	// significant spaces in a secret are part of it.
	if value := os.Getenv(name); strings.TrimSpace(value) != "" {
		return value
	}
	if value := LoadHarnessEnv(root)[name]; strings.TrimSpace(value) != "" {
		return value
	}
	return credentials.Lookup(name)
}

func gatewayConfigStringOr(cfg *toml.Table, key, fallback string) string {
	if value := gatewayConfigString(cfg, key); value != "" {
		return value
	}
	return fallback
}

func gatewayStringMap(raw any) map[string]string {
	out := map[string]string{}
	switch v := raw.(type) {
	case *mcpObj:
		for _, key := range v.keys {
			if text, ok := v.vals[key].(string); ok {
				out[key] = text
			}
		}
	case map[string]any:
		for key, value := range v {
			if text, ok := value.(string); ok {
				out[key] = text
			}
		}
	}
	return out
}

func gatewayStringList(raw any) []string {
	out := []string{}
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}

func gatewaySameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func gatewaySameStringMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func gatewayContainsUUID(uuids []string, uuid string) bool {
	for _, candidate := range uuids {
		if candidate == uuid {
			return true
		}
	}
	return false
}

func gatewaySameUUIDSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]bool, len(a))
	for _, uuid := range a {
		seen[uuid] = true
	}
	for _, uuid := range b {
		if !seen[uuid] {
			return false
		}
	}
	return true
}

func memberUUIDs(servers []struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}) []string {
	out := make([]string, 0, len(servers))
	for _, server := range servers {
		out = append(out, server.UUID)
	}
	return out
}

// GatewayManagedConfig is what a host (doctor) needs to report on managed mode
// without duplicating the recipe defaults.
type GatewayManagedConfig struct {
	// Invalid is the validation error of an enabled recipe whose config is
	// wrong (unknown mode or runtime, bad pairs); Active is then false.
	Invalid string
	// Retired is set, with Invalid, while the section waits for something: a
	// sync that retires its provider, or the user's choice. RetiredFix says what.
	Retired     string
	RetiredFix  string
	Active      bool
	Base        string
	Runtime     string
	Image       string
	EmailEnv    string
	PasswordEnv string
	Slug        string
	AuthEnv     string
}

// GatewayManagedConfigFor resolves managed mode for one project root.
func GatewayManagedConfigFor(root string) GatewayManagedConfig {
	path := materializeManifestPath(root)
	manifest, retired, err := gatewayEffectiveManifest(path)
	if err != nil {
		// A manifest that parses but cannot be migrated carries the reason.
		if _, loadErr := loadMaterializeManifest(path); loadErr == nil {
			return GatewayManagedConfig{Invalid: err.Error()}
		}
		return GatewayManagedConfig{}
	}
	if retired != nil && retired.Undecided {
		msg := gatewayUndecided(retired)
		return GatewayManagedConfig{Retired: msg, RetiredFix: gatewayUndecidedFix, Invalid: msg}
	}
	if retired != nil {
		msg := "mcp-gateway: provider " + retired.Provider + " was retired; run ai-specs sync"
		return GatewayManagedConfig{Retired: msg, RetiredFix: "run ai-specs sync to move the connection into [mcp.*]", Invalid: msg}
	}
	enabled, cfg, err := gatewayModeState(manifest)
	if err != nil {
		return GatewayManagedConfig{Invalid: err.Error()}
	}
	if !enabled {
		return GatewayManagedConfig{}
	}
	base := gatewayConfigString(cfg, "url")
	if base == "" {
		base = gatewayDefaultMetaMCPURL
	}
	return GatewayManagedConfig{
		Active:      true,
		Base:        base,
		Runtime:     gatewayRuntimeValue(cfg),
		Image:       gatewayImageValue(cfg),
		EmailEnv:    gatewayConfigStringOr(cfg, "admin_email_env", gatewayDefaultAdminEmailEnv),
		PasswordEnv: gatewayConfigStringOr(cfg, "admin_password_env", gatewayDefaultAdminPasswordEnv),
		Slug:        gatewayProjectSlug(manifest),
		AuthEnv:     gatewayConfigStringOr(cfg, "auth_env", gatewayDefaultAuthEnv),
	}
}

// GatewayEnvValue resolves one variable: process environment, then
// ai-specs.env, then the global credentials store.
func GatewayEnvValue(root, name string) string { return gatewayEnvValue(root, name) }

// GatewayReachable reports whether the gateway answers at all, without needing a
// session.
func GatewayReachable(base string) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(strings.TrimRight(base, "/") + metamcpTRPCPrefix + metamcpServerProc + ".list?input=%7B%7D")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode < 500
}

// GatewayManagedEndpointExists signs in and reports whether the project endpoint
// is registered. signInError is non-nil when the credential was rejected. takenBy
// lists the servers showing that slug belongs to a project other than the one at
// root.
func GatewayManagedEndpointExists(base, email, password, slug, root string) (exists bool, takenBy []string, signInError, callError error) {
	client := newMetaMCPClient(base)
	if err := client.signIn(email, password); err != nil {
		return false, nil, err, nil
	}
	servers, err := client.listServers()
	if err != nil {
		return false, nil, nil, err
	}
	takenBy = gatewaySlugTaken(servers, slug, gatewayProjectIdentity(root))
	endpoints, err := client.listEndpoints()
	if err != nil {
		return false, nil, nil, err
	}
	for _, endpoint := range endpoints {
		if endpoint.Name == slug {
			return true, takenBy, nil, nil
		}
	}
	return false, takenBy, nil, nil
}
