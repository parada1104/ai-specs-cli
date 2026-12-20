package doctor

// Native port of the env_scaffold.py subset doctor._check_harness_env_layout
// needs: the harness env path/parsers, the managed .envrc block predicates, and
// collect_env_vars / collect_env_allowed over the enabled recipes' MCP env
// declarations. Byte-identical message surface; the parser semantics are the
// legacy ones (quoted values keep their body, inline comments are stripped only
// for unquoted values, `$VAR` references only, declaration order preserved).
//
// The dotenv parsers, the managed-block markers and the env-reference regex are
// DELEGATED to internal/sync as the single authority: sync's env step needs the
// same code, and sync cannot import doctor (doctor already imports sync), so
// the shared home is sync. The local names below are one-line wrappers keeping
// every caller and every test unchanged.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/schema"
	"ai-specs.dev/ai-specs/internal/sync"
	"ai-specs.dev/ai-specs/internal/toml"
)

const (
	// The managed block markers/body live in internal/sync; these aliases keep
	// doctor's names (and its tests) byte-identical while the algorithm stays
	// single-sourced. harnessEnvName names the file for the local tests.
	managedStart = sync.ManagedStart
	managedEnd   = sync.ManagedEnd
	managedBody  = sync.ManagedBody

	harnessEnvName = "ai-specs.env"
)

var (
	// envExportRe mirrors env_scaffold._EXPORT_RE (leading whitespace, `export `,
	// then a shell-style assignment); parseExports keeps it local for the
	// export-line reads the U4d-2 migration ports still make.
	envExportRe = regexp.MustCompile(`^\s*export\s+([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	// envReferenceRe mirrors recipe-init.ENV_REFERENCE_RE (whole-value `$VAR` /
	// `${env:VAR}` only), shared with the internal/sync authority.
	envReferenceRe = sync.EnvReferenceRe
)

// harnessEnvPath delegates to internal/sync, the single dotenv-path authority.
func harnessEnvPath(projectRoot string) string {
	return sync.HarnessEnvPath(projectRoot)
}

// unquoteEnvValue delegates to internal/sync, the single dotenv authority.
func unquoteEnvValue(raw string) string {
	return sync.UnquoteEnvValue(raw)
}

// pySplitLines mirrors Python str.splitlines() for the line boundaries that can
// appear in a dotenv / export / SHA256SUMS file. A trailing break yields no
// extra empty element, exactly as Python's splitlines does.
func pySplitLines(text string) []string {
	if text == "" {
		return nil
	}
	runes := []rune(text)
	var out []string
	start := 0
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\r' {
			out = append(out, string(runes[start:i]))
			if i+1 < len(runes) && runes[i+1] == '\n' {
				i++
			}
			start = i + 1
			continue
		}
		if pyLineBreak(r) {
			out = append(out, string(runes[start:i]))
			start = i + 1
		}
	}
	if start < len(runes) {
		out = append(out, string(runes[start:]))
	}
	return out
}

// pyLineBreak reports the non-CR line boundaries Python's splitlines uses.
func pyLineBreak(r rune) bool {
	switch r {
	case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x85', '\u2028', '\u2029':
		return true
	}
	return false
}

// parseDotenv delegates to internal/sync, the single dotenv authority.
func parseDotenv(text string) map[string]string {
	return sync.ParseDotenv(text)
}

// parseExports mirrors env_scaffold._parse_exports (used by the legacy
// migration paths; kept here as part of the ported env_scaffold subset).
func parseExports(text string) map[string]string {
	out := map[string]string{}
	for _, line := range pySplitLines(text) {
		match := envExportRe.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		out[match[1]] = unquoteEnvValue(match[2])
	}
	return out
}

// loadHarnessEnv delegates to internal/sync, the single dotenv authority.
func loadHarnessEnv(projectRoot string) map[string]string {
	return sync.LoadHarnessEnv(projectRoot)
}

// hasManagedBlock delegates to internal/sync, the single managed-block authority.
func hasManagedBlock(text string) bool {
	return sync.HasManagedBlock(text)
}

// managedBlockIsCurrent mirrors env_scaffold.managed_block_is_current: the
// markers exist and the FIRST body between them matches the canonical body.
func managedBlockIsCurrent(text string) bool {
	if !hasManagedBlock(text) {
		return false
	}
	start := strings.Index(text, managedStart)
	rest := text[start+len(managedStart):]
	end := strings.Index(rest, managedEnd)
	if end < 0 {
		return false
	}
	return strings.TrimSpace(rest[:end]) == managedBody
}

// mcpEnvDeclaration mirrors one tuple from env_scaffold._mcp_env_declarations.
// declared/allowed keep declaration order so first-declaration-wins and the
// purpose text match the legacy dict insertion order.
type mcpEnvDeclaration struct {
	recipeID     string
	presetID     string
	declaredKeys []string
	declared     map[string]string
	allowedKeys  []string
	allowed      map[string][]string
	// optional marks the referenced variables the preset lists in env_optional.
	optional map[string]bool
}

// mcpEnvDeclarations mirrors env_scaffold._mcp_env_declarations: one entry per
// [[provides.mcp]] preset of an enabled recipe whose env table references
// `$VAR` values. The catalog root is the CLI install root (AI_SPECS_HOME).
func mcpEnvDeclarations(projectRoot, home string) []mcpEnvDeclaration {
	manifest := filepath.Join(projectRoot, "ai-specs", "ai-specs.toml")
	if !isFile(manifest) {
		return nil
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return nil
	}
	data, err := toml.Parse(raw)
	if err != nil {
		return nil
	}
	recipes, _ := data.Table("recipes")
	if recipes == nil {
		return nil
	}
	var declarations []mcpEnvDeclaration
	for _, recipeID := range recipes.Keys() {
		entry, ok := recipes.Table(recipeID)
		if !ok {
			continue
		}
		if enabled, isBool := entry.Bool("enabled"); !isBool || !enabled {
			continue
		}
		recipe, err := readCatalogRecipe(home, recipeID)
		if err != nil {
			continue
		}
		for _, preset := range recipe.McpPresetsFor(recipeConfigValues(entry)) {
			envRaw, ok := preset.Config["env"]
			if !ok {
				continue
			}
			envTbl, isTbl := envRaw.(*toml.Table)
			if !isTbl {
				continue
			}
			declared := map[string]string{}
			optional := map[string]bool{}
			var declaredKeys []string
			for _, key := range envTbl.Keys() {
				value, _ := envTbl.Get(key)
				s, isStr := value.(string)
				if !isStr {
					continue
				}
				match := envReferenceRe.FindStringSubmatch(strings.TrimSpace(s))
				if match == nil {
					continue
				}
				declared[key] = match[1]
				optional[match[1]] = schema.EnvOptional(preset.Config["env_optional"], match[1])
				declaredKeys = append(declaredKeys, key)
			}
			if len(declared) == 0 {
				continue
			}
			allowed := map[string][]string{}
			var allowedKeys []string
			if allowedRaw, ok := preset.Config["env_allowed"]; ok {
				if allowedTbl, isTbl := allowedRaw.(*toml.Table); isTbl {
					for _, akey := range allowedTbl.Keys() {
						variable, ok := declared[akey]
						if !ok {
							continue
						}
						avalue, _ := allowedTbl.Get(akey)
						list, isList := avalue.([]any)
						if !isList {
							continue
						}
						valid := []string{}
						for _, item := range list {
							s, isStr := item.(string)
							if isStr && strings.TrimSpace(s) != "" {
								valid = append(valid, s)
							}
						}
						if len(valid) == 0 {
							continue
						}
						allowed[variable] = valid
						allowedKeys = append(allowedKeys, variable)
					}
				}
			}
			declarations = append(declarations, mcpEnvDeclaration{
				recipeID:     recipeID,
				presetID:     preset.ID,
				declaredKeys: declaredKeys,
				declared:     declared,
				allowedKeys:  allowedKeys,
				allowed:      allowed,
				optional:     optional,
			})
		}
	}
	return declarations
}

// collectEnvVars mirrors env_scaffold.collect_env_vars: {VAR_NAME: purpose},
// first declaration wins for the purpose text.
func collectEnvVars(projectRoot, home string) map[string]string {
	collected := map[string]string{}
	for _, decl := range mcpEnvDeclarations(projectRoot, home) {
		for _, key := range decl.declaredKeys {
			variable := decl.declared[key]
			verb := "required by "
			if decl.optional[variable] {
				verb = "optional for "
			}
			purpose := verb + decl.presetID + " (" + decl.recipeID + ")"
			existing, ok := collected[variable]
			if !ok {
				collected[variable] = purpose
				continue
			}
			if !strings.Contains(existing, decl.recipeID) {
				collected[variable] = existing + "; also " + decl.presetID + " (" + decl.recipeID + ")"
			}
		}
	}
	return collected
}

// requiredEnvVars is the set of variables with at least one declaration that
// does not list them in env_optional.
func requiredEnvVars(projectRoot, home string) map[string]bool {
	required := map[string]bool{}
	for _, decl := range mcpEnvDeclarations(projectRoot, home) {
		for _, variable := range decl.declared {
			if !decl.optional[variable] {
				required[variable] = true
			}
		}
	}
	return required
}

// collectEnvAllowed mirrors env_scaffold.collect_env_allowed: {VAR_NAME:
// [allowed values]}, first declaration wins.
func collectEnvAllowed(projectRoot, home string) map[string][]string {
	collected := map[string][]string{}
	for _, decl := range mcpEnvDeclarations(projectRoot, home) {
		for _, variable := range decl.allowedKeys {
			if _, ok := collected[variable]; !ok {
				collected[variable] = decl.allowed[variable]
			}
		}
	}
	return collected
}

// checkHarnessEnvPerms warns when ai-specs.env (secrets) grants group/other
// access. It only reports: the fix is the user's `chmod 600`.
// In a linked worktree inheriting primaryRoot's ai-specs.env (via symlink or
// fallback), it checks the effective target file and reports its real path.
func (d *Doctor) checkHarnessEnvPerms() {
	info := sync.InspectHarnessEnv(d.Root)
	path := info.LocalEnvPath
	label := "ai-specs.env"
	if info.EnvSymlinkToPrimary && info.PrimaryEnvPath != "" {
		path = info.PrimaryEnvPath
		label = fmt.Sprintf("ai-specs.env (inherited from %s)", info.PrimaryEnvPath)
	} else if !info.HasLocalRegularEnv && !info.HasLocalEnvSymlink && info.HasPrimaryEnv {
		path = info.PrimaryEnvPath
		label = fmt.Sprintf("ai-specs.env (inherited from %s)", info.PrimaryEnvPath)
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 == 0 {
		return
	}
	d.add(WARN, "harness-env-perms",
		fmt.Sprintf("%s is accessible to group/other (mode %o)", label, fi.Mode().Perm()),
		"chmod 600 "+path)
}

// checkHarnessEnvLayout is doctor._check_harness_env_layout. The legacy
// `_load_env_scaffold()` None guard is unreachable for a compiled binary (the
// module is not loadable), so only the empty-declaration early return remains.
func (d *Doctor) checkHarnessEnvLayout() {
	defer d.checkHarnessEnvPerms()
	varsMap := collectEnvVars(d.Root, d.Home)
	if len(varsMap) == 0 {
		return
	}

	if whichBinary("direnv") {
		d.add(OK, "direnv", "direnv available on PATH")
	} else {
		d.add(WARN, "direnv",
			"direnv not on PATH (needed to load harness MCP env for shells)",
			"brew install direnv && direnv allow  # or see https://direnv.net")
	}

	envInfo := sync.InspectHarnessEnv(d.Root)
	envrc := filepath.Join(d.Root, ".envrc")
	envrcText := ""
	isCurrent := false
	if isFile(envrc) {
		if raw, err := os.ReadFile(envrc); err == nil {
			envrcText = string(raw)
		}
		isCurrent = managedBlockIsCurrent(envrcText)
	}
	parentEnvrcCurrent := false
	parentEnvrcPath := ""
	if envInfo.Worktree.IsLinked && envInfo.Worktree.PrimaryRoot != "" {
		parentEnvrcPath = filepath.Join(envInfo.Worktree.PrimaryRoot, ".envrc")
		if isFile(parentEnvrcPath) {
			if raw, err := os.ReadFile(parentEnvrcPath); err == nil {
				parentEnvrcCurrent = managedBlockIsCurrent(string(raw))
			}
		}
	}
	switch {
	case isCurrent:
		d.add(OK, "envrc-managed", "project-root .envrc has ai-specs managed block")
	case envInfo.Worktree.IsLinked && envInfo.Worktree.IsNested && envrcText == "" && parentEnvrcCurrent:
		d.add(OK, "envrc-managed",
			fmt.Sprintf("inheriting parent .envrc managed block from %s", parentEnvrcPath))
	case envInfo.Worktree.IsLinked && !envInfo.Worktree.IsNested && envrcText == "" && parentEnvrcCurrent && !sync.IsGitIgnored(d.Root, ".envrc"):
		d.add(OK, "envrc-managed",
			fmt.Sprintf("no local .envrc (.envrc is not gitignored); primary .envrc has managed block at %s", parentEnvrcPath))
	default:
		stale := envrcText != "" && hasManagedBlock(envrcText)
		message := "project-root .envrc missing ai-specs managed block"
		if stale {
			message = "project-root .envrc has stale ai-specs managed block"
		}
		d.add(WARN, "envrc-managed", message,
			"run ai-specs configure-recipes to ensure root .envrc")
	}

	present := loadHarnessEnv(d.Root)
	required := requiredEnvVars(d.Root, d.Home)
	var missing []string
	for variable := range required {
		if strings.TrimSpace(present[variable]) == "" {
			missing = append(missing, variable)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		d.add(WARN, "harness-env",
			"missing/empty in ai-specs.env: "+strings.Join(missing, ", "),
			"run ai-specs configure-recipes to set harness env values")
	} else {
		msg := fmt.Sprintf("ai-specs.env has %d required MCP env key(s)", len(required))
		switch {
		case envInfo.EnvSymlinkToPrimary && envInfo.PrimaryEnvPath != "":
			msg = fmt.Sprintf("ai-specs.env has %d required MCP env key(s) (symlinked from %s)", len(required), envInfo.PrimaryEnvPath)
		case envInfo.InheritedFromPrimary && envInfo.PrimaryEnvPath != "":
			msg = fmt.Sprintf("ai-specs.env has %d required MCP env key(s) (inherited from %s)", len(required), envInfo.PrimaryEnvPath)
		}
		d.add(OK, "harness-env", msg)
	}

	allowedMap := collectEnvAllowed(d.Root, d.Home)
	allowedVars := make([]string, 0, len(allowedMap))
	for variable := range allowedMap {
		allowedVars = append(allowedVars, variable)
	}
	sort.Strings(allowedVars)
	for _, variable := range allowedVars {
		choices := allowedMap[variable]
		configured := strings.TrimSpace(present[variable])
		if configured == "" {
			continue
		}
		valid := false
		for _, choice := range choices {
			if strings.EqualFold(choice, configured) {
				valid = true
				break
			}
		}
		if !valid {
			d.add(WARN, "harness-env-value",
				"invalid value for "+variable+" in ai-specs.env (allowed: "+strings.Join(choices, ", ")+")",
				"run ai-specs configure-recipes to pick a valid value")
		}
	}
}
