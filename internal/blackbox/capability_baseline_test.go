// Ported from tests/test_capability_baseline.py: the provider-neutral capability
// baseline read straight from catalog recipe.toml files and docs/capabilities.md.
package blackbox

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const baselineVCSCapability = "vcs-pr-flow"

// baselineVCSAdapters holds the asset ids of the one vcs-flow provider recipe.
// The shared skill and command are provider-neutral; each host is an adapter
// file under that skill (ROB-6 C1), so there is no per-provider recipe id.
var baselineVCSAdapters = []struct{ recipe, skill, command string }{
	{"vcs-flow", "vcs-merge-workflow", "pr-create"},
}

// baselineVCSProviders are the adapter files of the vcs-merge-workflow skill.
var baselineVCSProviders = []string{"github", "gitlab", "bitbucket"}

// baselineConfigKeys is the shared config surface every vcs-pr-flow adapter exposes.
var baselineConfigKeys = []string{"base_branch", "expected_owner", "auto_switch_account"}

const baselineJinnaRecipe = "jinna-mcp-recipe"

// baselineRecipes reads every catalog recipe.toml, keyed by recipe dir name.
func baselineRecipes(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(repoRoot, "catalog", "recipes", "*", "recipe.toml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no catalog recipes found (err=%v)", err)
	}
	recipes := map[string]string{}
	for _, path := range paths {
		recipes[filepath.Base(filepath.Dir(path))] = ReadFile(t, path)
	}
	return recipes
}

var (
	baselineConfigHeader = regexp.MustCompile(`(?m)^\[\[?config\.([A-Za-z0-9_-]+)[.\]]`)
	baselineConfigTable  = regexp.MustCompile(`(?m)^\[config\.([A-Za-z0-9_-]+)\]$`)
	baselineRequiredKey  = regexp.MustCompile(`(?m)^required\s*=`)
	baselineMCPID        = regexp.MustCompile(`(?m)^\[\[provides\.mcp\]\]\nid = "([^"]+)"`)
)

// baselineConfigKeySet is the set of keys under the recipe's [config] table.
func baselineConfigKeySet(text string) map[string]bool {
	keys := map[string]bool{}
	for _, m := range baselineConfigHeader.FindAllStringSubmatch(text, -1) {
		keys[m[1]] = true
	}
	return keys
}

// baselineConfigFieldKeys lists the config entries that are standard fields:
// those carrying `required`, the schema's own detection rule.
func baselineConfigFieldKeys(t *testing.T, text string) map[string]bool {
	t.Helper()
	keys := map[string]bool{}
	for _, m := range baselineConfigTable.FindAllStringSubmatch(text, -1) {
		if baselineRequiredKey.MatchString(tomlSection(t, text, "[config."+m[1]+"]")) {
			keys[m[1]] = true
		}
	}
	return keys
}

// baselineProvideIDs lists the ids a recipe provides in one [provides] array.
func baselineProvideIDs(t *testing.T, text string, array *regexp.Regexp) map[string]bool {
	t.Helper()
	ids := map[string]bool{}
	for _, pair := range providedPairs(t, text, array) {
		ids[pair[0]] = true
	}
	return ids
}

// baselineProviders lists the recipes declaring capability, sorted.
func baselineProviders(recipes map[string]string, capability string) []string {
	var out []string
	for id, text := range recipes {
		if slices.Contains(capabilityIDs(text), capability) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func TestCapabilityBaselineVcsFlowProvidesVcsPrFlow(t *testing.T) {
	recipes := baselineRecipes(t)
	providers := baselineProviders(recipes, baselineVCSCapability)
	for _, adapter := range baselineVCSAdapters {
		if !slices.Contains(providers, adapter.recipe) {
			t.Errorf("%s must declare capability %s", adapter.recipe, baselineVCSCapability)
		}
	}
	// S6: the three per-provider recipes are retired; the baseline has one provider.
	for _, retired := range []string{"git-pr-flow", "gitlab-mr-flow", "bitbucket-pr-flow"} {
		if _, ok := recipes[retired]; ok {
			t.Errorf("retired recipe %s must not remain in the catalog", retired)
		}
	}
}

func TestCapabilityBaselineEveryProviderExposesSharedConfigKeys(t *testing.T) {
	recipes := baselineRecipes(t)
	providers := baselineProviders(recipes, baselineVCSCapability)
	if len(providers) == 0 {
		t.Fatal("no provider discovered for vcs-pr-flow")
	}
	for _, id := range providers {
		fields := baselineConfigFieldKeys(t, recipes[id])
		var missing []string
		for _, key := range baselineConfigKeys {
			if !fields[key] {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			t.Errorf("%s is missing shared baseline config keys %v", id, missing)
		}
	}
}

func TestCapabilityBaselineKeysAreSharedAcrossAllProviders(t *testing.T) {
	recipes := baselineRecipes(t)
	var shared map[string]bool
	for _, id := range baselineProviders(recipes, baselineVCSCapability) {
		keys := baselineConfigFieldKeys(t, recipes[id])
		if shared == nil {
			shared = keys
			continue
		}
		for key := range shared {
			if !keys[key] {
				delete(shared, key)
			}
		}
	}
	for _, key := range baselineConfigKeys {
		if !shared[key] {
			t.Errorf("baseline key %s must be common to every vcs-pr-flow provider", key)
		}
	}
}

func TestCapabilityBaselineAdapterAssetIDsStayProviderNeutral(t *testing.T) {
	recipes := baselineRecipes(t)
	for _, adapter := range baselineVCSAdapters {
		text := recipes[adapter.recipe]
		if !baselineProvideIDs(t, text, providesCommands)[adapter.command] {
			t.Errorf("%s command %s not provided", adapter.recipe, adapter.command)
		}
		if !baselineProvideIDs(t, text, providesSkills)[adapter.skill] {
			t.Errorf("%s skill %s not provided", adapter.recipe, adapter.skill)
		}
	}
	// The provider-specific part is one adapter file per host under the shared skill.
	for _, provider := range baselineVCSProviders {
		rel := filepath.Join("catalog", "recipes", "vcs-flow", "skills", "vcs-merge-workflow", "adapters", provider+".md")
		if _, err := os.Stat(filepath.Join(repoRoot, rel)); err != nil {
			t.Errorf("provider adapter %s missing: %v", rel, err)
		}
	}
}

func TestCapabilityBaselineCapabilityIDIsNeverPromotedIntoAnAssetID(t *testing.T) {
	recipes := baselineRecipes(t)
	for _, id := range baselineProviders(recipes, baselineVCSCapability) {
		if baselineProvideIDs(t, recipes[id], providesCommands)[baselineVCSCapability] ||
			baselineProvideIDs(t, recipes[id], providesSkills)[baselineVCSCapability] {
			t.Errorf("%s must not reuse the capability id as a command/skill id", id)
		}
	}
}

func baselineJinna(t *testing.T) string {
	t.Helper()
	text, ok := baselineRecipes(t)[baselineJinnaRecipe]
	if !ok {
		t.Fatalf("catalog recipe %s not found", baselineJinnaRecipe)
	}
	return text
}

func TestJinnaStandaloneRemainsMCPOnly(t *testing.T) {
	if _, ok := baselineRecipes(t)[baselineJinnaRecipe]; ok {
		t.Fatalf("retired recipe %s must not remain in catalog", baselineJinnaRecipe)
	}
	text, ok := baselineRecipes(t)["tracker-flow"]
	if !ok {
		t.Fatal("catalog recipe tracker-flow not found")
	}
	var ids []string
	for _, m := range baselineMCPID.FindAllStringSubmatch(text, -1) {
		ids = append(ids, m[1])
	}
	if !slices.Contains(ids, "jinna") {
		t.Errorf("tracker-flow provides.mcp ids = %v, want jinna included", ids)
	}
}

func TestJinnaStandaloneDoesNotDeclareTrackerCapability(t *testing.T) {
	if _, ok := baselineRecipes(t)[baselineJinnaRecipe]; ok {
		t.Fatalf("retired recipe %s must not remain in catalog (folded into tracker-flow)", baselineJinnaRecipe)
	}
}

func TestJinnaStandaloneDeclaresNoLedgerAdapterConfig(t *testing.T) {
	if _, ok := baselineRecipes(t)[baselineJinnaRecipe]; ok {
		t.Fatalf("retired recipe %s must not remain in catalog (folded into tracker-flow)", baselineJinnaRecipe)
	}
}

var (
	baselineHeading    = regexp.MustCompile(`^(#{2,6})\s+(.*)$`)
	baselineAnyHeading = regexp.MustCompile(`^(#{1,6})\s+`)
)

// baselineSection returns the body of the first heading whose title mentions
// "baseline", up to the next heading of the same or a higher level.
func baselineSection(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	start, level := -1, 0
	for i, line := range lines {
		if m := baselineHeading.FindStringSubmatch(line); m != nil && strings.Contains(strings.ToLower(m[2]), "baseline") {
			start, level = i, len(m[1])
			break
		}
	}
	if start < 0 {
		return "", false
	}
	var body []string
	for _, line := range lines[start+1:] {
		if m := baselineAnyHeading.FindStringSubmatch(line); m != nil && len(m[1]) <= level {
			break
		}
		body = append(body, line)
	}
	return strings.Join(body, "\n"), true
}

func baselineDoc(t *testing.T) (text, section string) {
	t.Helper()
	text = ReadFile(t, filepath.Join(repoRoot, "docs", "capabilities.md"))
	section, ok := baselineSection(text)
	if !ok {
		t.Fatal("docs/capabilities.md must document a capability baseline")
	}
	return text, section
}

func TestCapabilityBaselineDocHasABaselineContractSection(t *testing.T) {
	baselineDoc(t)
}

func TestCapabilityBaselineDocSectionUsesVcsPrFlowAsThePrecedent(t *testing.T) {
	_, section := baselineDoc(t)
	requireContains(t, section, baselineVCSCapability)
}

func TestCapabilityBaselineDocSectionNamesEverySharedConfigKey(t *testing.T) {
	_, section := baselineDoc(t)
	for _, key := range baselineConfigKeys {
		requireContains(t, section, "`"+key+"`")
	}
}

func TestCapabilityBaselineDocKeepsAdapterAssetIDsOutOfTheCapabilityContract(t *testing.T) {
	_, section := baselineDoc(t)
	for _, adapter := range baselineVCSAdapters {
		requireContains(t, section, "`"+adapter.command+"`")
		requireContains(t, section, "`"+adapter.skill+"`")
	}
}

func TestCapabilityBaselineDocPreservesTheTrackerLedgerSection(t *testing.T) {
	text, _ := baselineDoc(t)
	requireContains(t, text, "## Tracker lifecycle: the Tracker Ledger")
}
