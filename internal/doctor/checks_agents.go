package doctor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/deps"
	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/toml"
)

// checkEnabledAgents is doctor._check_enabled_agents.
//
// Order is frozen: the `mcp` WARN (only when the manifest declares no
// [mcp.*] entries and no enabled recipe contributes an MCP preset), then
// `agents`, then per enabled agent in manifest order.
func (d *Doctor) checkEnabledAgents() {
	data := d.manifestData()
	var agents *toml.Table
	if data != nil {
		agents, _ = data.Table("agents")
	}
	var enabled []any
	if agents != nil {
		if raw, ok := agents.Get("enabled"); ok {
			enabled = asPlainList(raw)
		}
	}

	servers := d.mcpServerOAuth(data)
	serverConfigs := d.mcpServerConfigs(data)
	mcpCount, oauthCount := len(servers), 0
	for _, oauth := range servers {
		if sync.HasMCPOAuthClient(oauth) {
			oauthCount++
		}
	}
	if mcpCount == 0 {
		d.add(WARN, "mcp", "no [mcp.*] entries declared",
			"add MCP servers to ai-specs.toml if needed")
	}

	if len(enabled) == 0 {
		d.add(WARN, "agents", "no agents enabled in ai-specs.toml",
			"set [agents].enabled")
		return
	}

	names := make([]string, len(enabled))
	for i, item := range enabled {
		names[i] = pyStrValue(item)
	}
	d.add(OK, "agents", "enabled: "+strings.Join(names, ", "))

	for _, item := range enabled {
		agent := pyStrValue(item)
		plat, ok := platform[agent]
		if !ok {
			d.add(ERROR, "agents", "unsupported agent: "+agent,
				"supported: "+strings.Join(sortedPlatformAgents(), ", "))
			continue
		}
		if agent == "antigravity" {
			renderable := 0
			for _, cfg := range serverConfigs {
				if !sync.OmitsMCPServerForAgent(agent, cfg) {
					renderable++
				}
			}
			d.checkAgentOutputs(agent, plat, renderable)
		} else if sync.OmitsMCPOAuth(agent) {
			// Sync leaves OAuth servers out of this runtime, so its config
			// file exists only when another server remains.
			d.checkAgentOutputs(agent, plat, mcpCount-oauthCount)
		} else {
			d.checkAgentOutputs(agent, plat, mcpCount)
		}
	}
}

// mcpServerConfigs returns the effective config map per MCP server id (manifest
// overlaid on recipe presets), matching sync's merge semantics for skip checks.
func (d *Doctor) mcpServerConfigs(data *toml.Table) map[string]map[string]any {
	out := map[string]map[string]any{}
	d.forEachRecipePreset(data, func(p *schema.McpPreset) {
		cfg := map[string]any{}
		for k, v := range p.Config {
			cfg[k] = v
		}
		out[p.ID] = cfg
	})
	if data != nil {
		if mcp, ok := data.Table("mcp"); ok && mcp != nil {
			for _, name := range mcp.Keys() {
				cfg := out[name]
				if cfg == nil {
					cfg = map[string]any{}
				}
				if entry, ok := mcp.Table(name); ok && entry != nil {
					for k, v := range entry.Any() {
						cfg[k] = v
					}
				}
				out[name] = cfg
			}
		}
	}
	return out
}

func (d *Doctor) hasEnabledRuntimeHooks() bool {
	data := d.manifestData()
	if data == nil {
		return false
	}
	recipes, ok := data.Table("recipes")
	if !ok || recipes == nil {
		return false
	}
	for _, id := range recipes.Keys() {
		entry, ok := recipes.Table(id)
		if !ok {
			continue
		}
		if enabled, isBool := entry.Bool("enabled"); !isBool || !enabled {
			continue
		}
		if recipe, err := readCatalogRecipe(d.Home, id); err == nil && len(recipe.RuntimeHooks) > 0 {
			return true
		}
	}
	return false
}

// mcpServerOAuth maps each MCP server sync renders, by id, to its effective
// oauth value (nil when none). A [mcp.<id>] entry and a recipe preset of the
// same id are one server; the preset's oauth fills an entry that sets none,
// as sync.BuildRecipeMCPFor merges them (the manifest wins per key).
func (d *Doctor) mcpServerOAuth(data *toml.Table) map[string]any {
	out := manifestMCPOAuth(data)
	d.forEachRecipePreset(data, func(p *schema.McpPreset) {
		if oauth := out[p.ID]; oauth == nil {
			out[p.ID] = p.Config["oauth"]
		}
	})
	return out
}

// manifestMCPOAuth maps each [mcp.*] entry to its own oauth value: every key
// of the [mcp] table, none for an absent / non-table value.
func manifestMCPOAuth(data *toml.Table) map[string]any {
	out := map[string]any{}
	if data == nil {
		return out
	}
	mcp, ok := data.Table("mcp")
	if !ok || mcp == nil {
		return out
	}
	for _, name := range mcp.Keys() {
		out[name] = nil
		if entry, ok := mcp.Table(name); ok {
			out[name], _ = entry.Get("oauth")
		}
	}
	return out
}

// recipeMcpCount counts the [[provides.mcp]] presets of enabled recipes read
// from the catalog that sync would render: a preset whose command is the
// "{dep:jinna}" marker counts only when that provider resolves (sync omits it
// otherwise, so no per-agent file exists).
func (d *Doctor) recipeMcpCount(data *toml.Table) int {
	count := 0
	d.forEachRecipePreset(data, func(*schema.McpPreset) { count++ })
	return count
}

// forEachRecipePreset calls fn for each [[provides.mcp]] preset of an enabled
// recipe that sync would render.
func (d *Doctor) forEachRecipePreset(data *toml.Table, fn func(*schema.McpPreset)) {
	if data == nil {
		return
	}
	recipes, ok := data.Table("recipes")
	if !ok || recipes == nil {
		return
	}
	for _, id := range recipes.Keys() {
		entry, ok := recipes.Table(id)
		if !ok {
			continue
		}
		if enabled, isBool := entry.Bool("enabled"); !isBool || !enabled {
			continue
		}
		if id == "playwright-ui-flow" && !playwrightMCPFlag(entry) {
			continue
		}
		if recipe, err := readCatalogRecipe(d.Home, id); err == nil {
			for _, preset := range recipe.McpPresetsFor(recipeConfigValues(entry)) {
				if d.presetRenders(recipe, preset) {
					fn(preset)
				}
			}
		}
	}
}

// playwrightMCPFlag mirrors sync's playwrightMCPOn (internal/sync/playwrightmcp.go):
// the playwright-ui-flow preset counts only when its config mcp is true.
func playwrightMCPFlag(entry *toml.Table) bool {
	cfg, _ := entry.Table("config")
	if cfg == nil {
		return false
	}
	v, ok := cfg.Get("mcp")
	return ok && fmt.Sprint(v) == "true"
}

// recipeConfigValues reads a manifest recipe entry's [config] table as the
// effective-config overlay schema.Recipe.McpPresetsFor takes; a missing table
// yields nil, so every field takes its default (as sync's recipeConfigFor does).
func recipeConfigValues(entry *toml.Table) map[string]any {
	cfg, ok := entry.Table("config")
	if !ok || cfg == nil {
		return nil
	}
	values := map[string]any{}
	for _, key := range cfg.Keys() {
		if v, ok := cfg.Get(key); ok {
			values[key] = v
		}
	}
	return values
}

// presetRenders mirrors sync's provider-marker rule: an unresolved or
// undeclared jinna provider drops the server.
func (d *Doctor) presetRenders(recipe *schema.Recipe, preset *schema.McpPreset) bool {
	if cmd, _ := preset.Config["command"].(string); cmd != "{dep:jinna}" {
		return true
	}
	for _, dep := range recipe.CliDeps {
		if dep.Binary == "jinna" {
			return deps.CheckOne(dep, recipe.ID, d.Home).OK
		}
	}
	return false
}

// checkAgentOutputs is doctor._check_agent_outputs: instructions symlink,
// skills dir, commands dir, then the MCP config (only when mcp_count > 0).
func (d *Doctor) checkAgentOutputs(agent string, plat platformInfo, mcpCount int) {
	// Instruction symlink
	if plat.instructionsPath != "" {
		instrPath := filepath.Join(d.Root, plat.instructionsPath)
		switch {
		case isSymlink(instrPath):
			target := resolvePy(instrPath)
			agentsMD := resolvePy(filepath.Join(d.Root, "AGENTS.md"))
			if target == agentsMD {
				d.add(OK, plat.instructionsPath, "symlink valid → AGENTS.md")
			} else {
				d.add(ERROR, plat.instructionsPath, "symlink points elsewhere",
					"run ai-specs sync")
			}
		case exists(instrPath):
			d.add(ERROR, plat.instructionsPath, "not a symlink", "run ai-specs sync")
		default:
			d.add(ERROR, plat.instructionsPath, "missing; run ai-specs sync", "ai-specs sync")
		}
	}

	// Skills
	if plat.skillsDir != "" {
		skillsPath := filepath.Join(d.Root, plat.skillsDir)
		if plat.skillsCopy {
			// OpenCode: copied skill dirs, not symlinks.
			if isDir(skillsPath) && dirNonEmpty(skillsPath) {
				d.add(OK, plat.skillsDir, "copied skill directory present")
			} else {
				d.add(ERROR, plat.skillsDir, "missing or empty", "ai-specs sync")
			}
		} else {
			d.checkSkillsSymlink(plat.skillsDir, skillsPath)
		}
	}

	// Commands
	if plat.commandsDir != "" {
		if plat.commandsCopy {
			d.checkAgentCommands(plat.commandsDir)
		} else {
			d.checkCommandsSymlink(plat.commandsDir, filepath.Join(d.Root, plat.commandsDir))
		}
	}

	// MCP config
	if plat.mcpConfigPath != "" && mcpCount > 0 {
		if isFile(filepath.Join(d.Root, plat.mcpConfigPath)) {
			d.add(OK, "mcp-"+agent, plat.mcpConfigPath+" present")
		} else {
			d.add(ERROR, "mcp-"+agent, plat.mcpConfigPath+" missing", "ai-specs sync")
		}
	}

	// Plugin manifest (Antigravity isolated bundle)
	if plat.pluginJSONPath != "" {
		pluginPath := filepath.Join(d.Root, plat.pluginJSONPath)
		if !isFile(pluginPath) {
			d.add(ERROR, plat.pluginJSONPath, "missing; run ai-specs sync", "ai-specs sync")
		} else {
			raw, err := os.ReadFile(pluginPath)
			var doc map[string]any
			if err != nil || json.Unmarshal(raw, &doc) != nil || doc["name"] != "ai-specs" {
				d.add(ERROR, plat.pluginJSONPath, "invalid plugin manifest (expected {\"name\": \"ai-specs\"})", "run ai-specs sync")
			} else {
				d.add(OK, plat.pluginJSONPath, "plugin manifest valid")
			}
		}
	}

	// Runtime hooks config (Antigravity plugin hooks.json)
	if plat.hooksConfigPath != "" && d.hasEnabledRuntimeHooks() {
		hooksPath := filepath.Join(d.Root, plat.hooksConfigPath)
		if !isFile(hooksPath) {
			d.add(ERROR, plat.hooksConfigPath, "missing; run ai-specs sync", "ai-specs sync")
		} else {
			raw, err := os.ReadFile(hooksPath)
			var doc map[string]any
			if err != nil || json.Unmarshal(raw, &doc) != nil {
				d.add(ERROR, plat.hooksConfigPath, "invalid JSON", "run ai-specs sync")
			} else {
				d.add(OK, plat.hooksConfigPath, "hooks config valid")
			}
		}
	}
}

// checkSkillsSymlink is the symlink half of _check_agent_outputs' skills
// branch, ported faithfully from the legacy acceptance rule.
//
// A symlink target (already resolved, like Path.resolve()) is accepted when
// ANY of these hold against one of the three candidate roots: ai-specs/skills;
// ai-specs/.internal/resolved-skills (legacy in-project layout); or the
// per-project CLI cache {cache}/resolved-skills.
//
// Acceptance rule (any one is enough):
//
//  1. resolved target equals the candidate (string equality);
//  2. both exist and os.SameFile reports them identical (inode/dev, tolerating
//     macOS /var vs /private/var and symlinked cache roots);
//  3. their realpaths compare equal; or
//  4. (extra legacy fallback) the target exists and its path segments contain
//     "cache" and "projects" and its basename is "resolved-skills", which
//     accepts any existing cache resolved-skills target even when the computed
//     cache key differs.
//
// A target failing all four is an ERROR with `run ai-specs sync` guidance.
func (d *Doctor) checkSkillsSymlink(name, skillsPath string) {
	if isSymlink(skillsPath) {
		target := resolvePy(skillsPath)
		aiSpecsSkills := resolvePy(filepath.Join(d.Root, "ai-specs", "skills"))
		resolvedSkills := resolvePy(filepath.Join(d.Root, "ai-specs", ".internal", "resolved-skills"))
		cacheResolved := resolvePy(d.resolvedSkillsDir())
		candidates := []string{aiSpecsSkills, resolvedSkills, cacheResolved}

		matched := false
		for _, candidate := range candidates {
			if target == candidate {
				matched = true
				break
			}
			tInfo, tErr := os.Stat(target)
			cInfo, cErr := os.Stat(candidate)
			if tErr == nil && cErr == nil && os.SameFile(tInfo, cInfo) {
				matched = true
				break
			}
			if rt, err := filepath.EvalSymlinks(target); err == nil {
				if rc, err2 := filepath.EvalSymlinks(candidate); err2 == nil && rt == rc {
					matched = true
					break
				}
			}
		}
		if !matched && exists(target) {
			parts := strings.Split(filepath.ToSlash(target), "/")
			if containsString(parts, "cache") && containsString(parts, "projects") &&
				filepath.Base(target) == "resolved-skills" {
				matched = true
			}
		}

		if matched {
			display := target
			if isRelativeTo(d.Root, target) {
				display = relTo(d.Root, target)
			}
			d.add(OK, name, "symlink valid → "+display)
		} else {
			d.add(ERROR, name, "symlink points elsewhere", "run ai-specs sync")
		}
		return
	}
	if exists(skillsPath) {
		d.add(ERROR, name, "not a symlink", "run ai-specs sync")
		return
	}
	d.add(ERROR, name, "missing; run ai-specs sync", "ai-specs sync")
}

// checkCommandsSymlink validates that an agent's commands path is a directory
// symlink pointing to the project's merged-commands cache (or ai-specs/commands
// for a subrepo mirror), matching checkSkillsSymlink.
func (d *Doctor) checkCommandsSymlink(name, commandsPath string) {
	if isSymlink(commandsPath) {
		target := resolvePy(commandsPath)
		aiSpecsCommands := resolvePy(filepath.Join(d.Root, "ai-specs", "commands"))
		cacheMerged := resolvePy(d.mergedCommandsDir())
		candidates := []string{aiSpecsCommands, cacheMerged}

		matched := false
		for _, candidate := range candidates {
			if target == candidate {
				matched = true
				break
			}
			tInfo, tErr := os.Stat(target)
			cInfo, cErr := os.Stat(candidate)
			if tErr == nil && cErr == nil && os.SameFile(tInfo, cInfo) {
				matched = true
				break
			}
			if rt, err := filepath.EvalSymlinks(target); err == nil {
				if rc, err2 := filepath.EvalSymlinks(candidate); err2 == nil && rt == rc {
					matched = true
					break
				}
			}
		}
		if !matched && exists(target) {
			parts := strings.Split(filepath.ToSlash(target), "/")
			if containsString(parts, "cache") && containsString(parts, "projects") &&
				filepath.Base(target) == "merged-commands" {
				matched = true
			}
		}

		if matched {
			display := target
			if isRelativeTo(d.Root, target) {
				display = relTo(d.Root, target)
			}
			d.add(OK, name, "symlink valid → "+display)
		} else {
			d.add(ERROR, name, "symlink points elsewhere", "run ai-specs sync")
		}
		return
	}
	if exists(commandsPath) {
		d.add(ERROR, name, "not a symlink", "run ai-specs sync")
		return
	}
	d.add(ERROR, name, "missing; run ai-specs sync", "ai-specs sync")
}

// checkAgentCommands is the commands branch of _check_agent_outputs for agents
// that consume a synced directory copy (opencode). Expected commands come from
// project sources, enabled recipes and the bundled cache.
func (d *Doctor) checkAgentCommands(name string) {
	commandsPath := filepath.Join(d.Root, name)
	if !isDir(commandsPath) {
		d.add(WARN, name, "directory missing", "ai-specs sync")
		return
	}
	expected := map[string]bool{}
	if aiSpecsCommands := filepath.Join(d.Root, "ai-specs", "commands"); isDir(aiSpecsCommands) {
		for k := range mdNames(aiSpecsCommands) {
			expected[k] = true
		}
	}
	if live, err := sync.RecipeCommandNames(d.Root, d.Home); err == nil {
		for k := range live {
			expected[k] = true
		}
	} else {
		for k := range d.cacheCommandNames() {
			expected[k] = true
		}
	}
	for k := range d.bundledCacheCommandNames() {
		expected[k] = true
	}
	actual := mdNames(commandsPath)
	missing := setDiff(expected, actual)
	extra := setDiff(actual, expected)
	known, managed := sync.StaleRecipeCommandNames(d.Root, d.Home), d.loadManagedOverrides()
	for _, file := range sortedSet(extra) {
		rel := filepath.Join(name, file)
		if managed[rel]["kind"] == sync.RecipeCommandKind {
			continue
		}
		if known[file] && managed[rel] == nil {
			d.add(WARN, "commands", sync.StaleRecipeCommandWarning(rel))
		}
		delete(extra, file)
	}

	switch {
	case len(expected) == 0 && len(extra) == 0:
		d.add(OK, name, "no commands configured")
	case len(actual) == 0:
		d.add(WARN, name, "directory empty", "ai-specs sync to populate")
	case len(missing) > 0:
		d.add(ERROR, name,
			fmt.Sprintf("missing %d command(s): %s", len(missing), strings.Join(sortedSet(missing), ", ")),
			"run ai-specs sync")
	case len(extra) > 0:
		d.add(WARN, name,
			fmt.Sprintf("%d stale command(s): %s", len(extra), strings.Join(sortedSet(extra), ", ")),
			"run ai-specs sync")
	default:
		d.add(OK, name, fmt.Sprintf("%d command(s) in sync", len(expected)))
	}
}

// cacheCommandNames is doctor._cache_command_names: the .md filenames in the
// per-project CLI cache commands dir.
func (d *Doctor) cacheCommandNames() map[string]bool {
	return mdNames(d.commandsDir())
}

// bundledCacheCommandNames is doctor._bundled_command_names: the .md filenames
// flattened into {cache}/.bundled/commands/.
func (d *Doctor) bundledCacheCommandNames() map[string]bool {
	return mdNames(d.bundledCommandsRoot())
}

// --- small helpers --------------------------------------------------------

// isSymlink mirrors Path.is_symlink (Lstat: true even for a broken link).
func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// dirNonEmpty mirrors `any(dir.iterdir())`.
func dirNonEmpty(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) > 0
}

// asPlainList mirrors `isinstance(x, list)` for the values internal/toml can
// produce.
func asPlainList(raw any) []any {
	switch x := raw.(type) {
	case []any:
		return x
	case []*toml.Table:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out
	}
	return nil
}

// pyStrValue mirrors Python str(value) for the TOML value types: strings pass
// through, a wide integer is its exact decimal digits, and a date/time is the
// ISO form. Only composites fall back to repr composition (Python str(list)
// == repr(list)).
func pyStrValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if bi, ok := v.(toml.BigInt); ok {
		return string(bi)
	}
	if dt, ok := v.(toml.DateTime); ok {
		return dt.PyStr()
	}
	return pythonRepr(v)
}

// sortedPlatformAgents is sorted(PLATFORM) for the unsupported-agent guidance.
func sortedPlatformAgents() []string {
	names := make([]string, 0, len(platform))
	for name := range platform {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// isRelativeTo mirrors PurePath.is_relative_to: a lexical containment test.
func isRelativeTo(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// setDiff returns the keys present in a but not b.
func setDiff(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		if !b[k] {
			out[k] = true
		}
	}
	return out
}

// sortedSet returns the keys in ascending order.
func sortedSet(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
