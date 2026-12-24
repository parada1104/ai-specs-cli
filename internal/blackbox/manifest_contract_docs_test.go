// Ported from tests/test_manifest_contract_docs.py: static contract reads of the manifest and recipe docs.
package blackbox

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	manifestDocsCommented = regexp.MustCompile(`^#\s*\[\[?(\w+)`)
	manifestDocsActive    = regexp.MustCompile(`^\[\[?(\w+)`)
)

func manifestDocsRead(t *testing.T, rel ...string) string {
	t.Helper()
	return ReadFile(t, filepath.Join(append([]string{repoRoot}, rel...)...))
}

func manifestDocsContainsAll(t *testing.T, haystack string, needles []string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			t.Errorf("missing %q", needle)
		}
	}
}

func manifestDocsRequireAbsent(t *testing.T, haystack, name string, tokens ...string) {
	t.Helper()
	for _, token := range tokens {
		if strings.Contains(haystack, token) {
			t.Errorf("%s must not contain %q", name, token)
		}
	}
}

// manifestDocsSectionKeys returns the ordered, de-duplicated first-component keys
// of every active or commented-out TOML section header in text.
func manifestDocsSectionKeys(text string) []string {
	var keys []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		stripped := strings.TrimSpace(line)
		m := manifestDocsCommented.FindStringSubmatch(stripped)
		if m == nil {
			m = manifestDocsActive.FindStringSubmatch(stripped)
		}
		if m != nil && !seen[m[1]] {
			seen[m[1]] = true
			keys = append(keys, m[1])
		}
	}
	return keys
}

func TestManifestReferenceListsCanonicalSurfaceAndCompatibilityRules(t *testing.T) {
	doc := manifestDocsRead(t, "docs", "ai-specs-toml.md")
	manifestDocsContainsAll(t, doc, []string{
		"`ai-specs/ai-specs.toml` in the project root is the ONLY V1 source of truth.",
		"- `[project]`",
		"- `[agents]`",
		"- `[[deps]]`",
		"- `[mcp.<name>]`",
		"- `[recipes.<id>]`",
		"- `[recipes.<id>.config]`",
		"- `[[bindings]]`",
		"- `[tool]`",
		"- Missing `[agents]`, `[[deps]]`, and `[mcp]` remain valid and normalize to stable defaults.",
		"- `project.subrepos` remains validated by the existing root target resolver.",
		"- MCP `env` is the canonical field name.",
		"- MCP `environment` is still accepted as a tolerated input alias and normalizes to `env`.",
	})
	manifestDocsRequireAbsent(t, manifestDocsRead(t, "ai-specs", "ai-specs.toml"), "ai-specs/ai-specs.toml", "[sdd]")
	manifestDocsRequireAbsent(t, manifestDocsRead(t, "templates", "ai-specs.toml.tmpl"), "templates/ai-specs.toml.tmpl", "[sdd]")
}

func TestManifestReferenceListsEveryV1FieldClassificationRow(t *testing.T) {
	manifestDocsContainsAll(t, manifestDocsRead(t, "docs", "ai-specs-toml.md"), []string{
		"| `[project]` | `name` | optional, default `\"\"` |",
		"| `[project]` | `subrepos` | optional, default `[]`, validated as root-relative target paths |",
		"| `[project]` | `repo_topology` | optional, default `auto`; `auto` / `standalone` / `monorepo-apps` / `monorepo-submodules` |",
		"| `[agents]` | `enabled` | optional, default `[]` |",
		"| `[[deps]]` | `id`, `source` | only required minimum fields |",
		"| `[[deps]]` | `path`, `scope`, `auto_invoke`, `license`, `vendor_attribution`, `version` | optional passthrough fields consumed by vendoring/rendering |",
		"| `[mcp.<name>]` | `command` | optional |",
		"| `[mcp.<name>]` | `args` | optional, default `[]` |",
		"| `[mcp.<name>]` | `env` | optional canonical field, default `{}` |",
		"| `[mcp.<name>]` | `environment` | tolerated input alias of `env` |",
		"| `[mcp.<name>]` | `timeout` | optional |",
		"| `[mcp.<name>]` | `enabled` | tolerated passthrough field |",
		"| `[recipes.<id>]` | `enabled` | required; boolean — must be `true` to materialize |",
		"| `[recipes.<id>]` | `version` | optional legacy; ignored with WARN — sync uses CLI catalog |",
		"| `[recipes.<id>.config]` | `<key> = <value>` | optional per-recipe overrides; unknown keys warn and are ignored |",
		"| `[[bindings]]` | `capability`, `recipe` | optional explicit capability binding |",
		"| `[tool]` | `version` | optional; exact CLI version pin (semver) |",
		"| `[tool]` | `min_version` | optional; minimum acceptable CLI version (semver); mutually exclusive with `version` |",
		"| `[tool]` | `policy` | optional; `exact` or `min` (inferred from which version field is set) |",
	})
}

func TestManifestReferenceMarksOutOfScopeItemsAsDeferred(t *testing.T) {
	manifestDocsContainsAll(t, manifestDocsRead(t, "docs", "ai-specs-toml.md"), []string{
		"Out of scope for this V1 contract (explicitly deferred to future changes):",
		"- precedence / merge policy beyond the currently implemented runtime behavior",
	})
}

func TestReadmeLinksToDedicatedManifestAndRecipeReferences(t *testing.T) {
	manifestDocsContainsAll(t, manifestDocsRead(t, "README.md"), []string{
		"[`docs/ai-specs-toml.md`](docs/ai-specs-toml.md)",
		"[`docs/recipe-schema.md`](docs/recipe-schema.md)",
		"[`docs/mcp-distribution.md`](docs/mcp-distribution.md)",
	})
}

func TestRecipeReferenceCoversCurrentV2ContractAndBoundaries(t *testing.T) {
	manifestDocsContainsAll(t, manifestDocsRead(t, "docs", "recipe-schema.md"), []string{
		"[`docs/ai-specs-toml.md`](ai-specs-toml.md)",
		"A table without `required` is not a field: it is kept as a section of its own.",
		"The current validator treats\n`type` as descriptive metadata",
		"| `condition` | string | no | `\"not_exists\"` (default) — never replace a file the user has or edited |",
		"Only `source` and `target` are part of the supported docs contract.",
		"## Reference recipe: `tracker-flow`",
	})
}

func TestRecipeDocDoesNotContainManifestV2Additions(t *testing.T) {
	// Manifest-level bindings and config overrides belong in ai-specs-toml.md.
	manifestDocsRequireAbsent(t, manifestDocsRead(t, "docs", "recipe-schema.md"), "docs/recipe-schema.md",
		"## Manifest V2 Additions",
		"## `[[bindings]]` table",
		"## `[recipes.<id>.config]` override syntax",
	)
}

func TestRecipeDocHasNoRetiredSDDSurface(t *testing.T) {
	manifestDocsRequireAbsent(t, manifestDocsRead(t, "docs", "recipe-schema.md"), "docs/recipe-schema.md",
		"## `[sdd]` recipe metadata",
		"threshold",
	)
}

func TestNoRetiredCeremonyTokensInLiveSurfaces(t *testing.T) {
	// Archives and the changelog are exempt (historical).
	retired := []string{
		"sdd-adaptive-contract",
		"openspec-sdd-decision",
		"sdd.decision_matrix",
		"sdd.threshold",
	}
	surfaces := [][]string{
		{"docs", "legacy", "openspec-config.yaml"},
		{"docs", "recipe-schema.md"},
		{"docs", "recipes-catalog.md"},
		{"catalog", "recipes", "tracker-flow", "README.md"},
	}
	for _, surface := range surfaces {
		manifestDocsRequireAbsent(t, manifestDocsRead(t, surface...), filepath.Join(surface...), retired...)
	}
}

func TestTemplateListsSameSurfaceAndEveryFieldClassification(t *testing.T) {
	manifestDocsContainsAll(t, manifestDocsRead(t, "templates", "ai-specs.toml.tmpl"), []string{
		"# This is the ONLY V1 source of truth for the project.",
		"#   [project]       optional section",
		"#   [agents]        optional section (default: enabled = [])",
		"#   [[deps]]        optional repeated section (required per entry: id, source)",
		"#   [mcp.<name>]    optional repeated section",
		"#   [[bindings]]    optional repeated section (per entry: capability, recipe)",
		"#   [recipes.<id>]  optional — named bundles of skills, commands, templates,",
		"# name is optional; default: \"\"",
		"# subrepos is optional; default: []. Accepts root-relative paths only.",
		"# repo_topology is optional; default: \"auto\".",
		"# enabled is optional; default: []. Only these agents receive configs.",
		"#   id                  (req) target directory under skills/",
		"#   source              (req) git URL (anything `git clone` accepts)",
		"#   path                (opt) subdirectory inside the repo where SKILL.md lives",
		"#   scope               (opt) default [\"root\"]",
		"#   auto_invoke         (opt) trigger phrases for the AGENTS.md Auto-invoke table",
		"#   license             (opt) SPDX identifier",
		"#   vendor_attribution  (opt) upstream author/org, cited in skill description",
		"#   version             (opt) semantic version for metadata.version",
		"#   capability         (req) capability ID to bind",
		"#   recipe             (req) recipe ID that provides the capability",
		"#   command      optional; string or list",
		"#   args         optional; default []",
		"#   env          optional canonical field; default {}",
		"#   environment  tolerated input alias of `env`; not the canonical name",
		"#   timeout      optional; default null",
		"#   enabled      tolerated passthrough; does not extend the V1 contract",
	})
}

func TestTemplateSurfaceDoesNotClaimStaleDeferrals(t *testing.T) {
	// The template no longer claims doctor/memory are deferred and omits [sdd] from the surface listing.
	manifestDocsRequireAbsent(t, manifestDocsRead(t, "templates", "ai-specs.toml.tmpl"), "templates/ai-specs.toml.tmpl",
		"# V1 NO agrega precedence, doctor ni [memory]; quedan deferidos a cambios futuros.",
		"deferidos",
		"#   [sdd]",
	)
}

func TestTemplateIsSubsetOfGeneratedTOML(t *testing.T) {
	templateKeys := manifestDocsSectionKeys(manifestDocsRead(t, "templates", "ai-specs.toml.tmpl"))
	generatedKeys := manifestDocsSectionKeys(manifestDocsRead(t, "ai-specs", "ai-specs.toml"))

	generatedOrder := map[string]int{}
	for i, key := range generatedKeys {
		generatedOrder[key] = i
	}

	// Every section type in the template must appear in the generated TOML.
	var shared []string
	for _, key := range templateKeys {
		if _, ok := generatedOrder[key]; !ok {
			t.Errorf("Template section %q not found in generated ai-specs.toml", key)
			continue
		}
		shared = append(shared, key)
	}

	// Shared keys keep the same relative order.
	for i := 0; i+1 < len(shared); i++ {
		a, b := shared[i], shared[i+1]
		if generatedOrder[a] >= generatedOrder[b] {
			t.Errorf("Order mismatch: %q should come before %q in generated TOML", a, b)
		}
	}
}
