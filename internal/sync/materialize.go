package sync

// Native materializer spine (GO-07 S14a, wired by S14c). The sync spine
// (sync.go), the standalone sync-agent fan-out and the per-target sync-agent
// fallback all call it in-process since S14c, so no pipeline call site spawns
// lib/_internal/recipe-materialize.py any more. The frozen stdout markers stay
// byte-identical to the Python authority lib/_internal/recipe-materialize.py
// materialize_recipes (:3858-4147) until S16 collapses them.
//
// WU1 owns the orchestration order up to and including the temp-document
// writes: cache ensure, manifest load and enabled filter, legacy-origin
// cleanup, the internal-test guard, deps/hooks init, the no-enabled branch,
// binding resolution plus witness, the stamp step, tag and primitive conflict
// checks, the recipe-MCP build, the provenance loop, orphan cleanup, the
// per-recipe frame (print + legacy-version warning + config merge) and the
// recipe-MCP / resolved-config / resolved-hooks documents.
//
// WU2 (T4) owns the per-recipe artifact actuation inside that frame, in
// materialize_loop.go: the project-owned config pass, bundled/dep skills,
// commands, templates, docs, sync-time hooks and runtime-hooks collection. The
// deliberate non-native delegation documented in materialize_loop.go is
// dependency-skill vendoring (its own card).
//
// The only decision logic in this file is the orchestration itself; every
// grader is the merged native authority: ResolveBindings, PlanReconcileStamps
// plus the promoted shared writer, PlanTagConflicts, shared.CheckPrimitiveConflicts,
// PlanMergeConfig, BuildRecipeMCP, CleanOrphans and BuildResolvedConfig.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/toml"
	shared "ai-specs.dev/worktree-gate/shared"
)

// MaterializeRequest mirrors the Python flags as optional fields. The three
// output paths are optional exactly as the Python None defaults; RefreshGates
// mirrors --refresh-gates. Stdout/Stderr receive the verbatim spine output.
type MaterializeRequest struct {
	ProjectRoot       string
	AISpecsHome       string
	RecipeMCPOut      *string
	ResolvedConfigOut *string
	ResolvedHooksOut  *string
	RefreshGates      bool
	// BootstrapOnly enables offline, cache-only, zero-dirty materialization for
	// `ai-specs sync --worktree-bootstrap`: no network git clone/fetch, no lock
	// or witness writes, no manifest stamps, and no tracked project files.
	BootstrapOnly bool
	// PrimaryRoot is the linked worktree's primary checkout root (used in
	// BootstrapOnly mode to reuse already-cached dep skills without network).
	PrimaryRoot string
	Stdout      io.Writer
	Stderr      io.Writer
	// SnapshotOut receives the snapshot the recipes resolve; the caller
	// publishes it once the whole run succeeds (R1-002/R3-001).
	SnapshotOut *pendingRuntimeSnapshot
}

// MaterializeResult carries the paths, documents and names the caller needs. A
// document is empty when its output path was absent (the recipe-MCP document is
// always serialized because the marker prints its temp path). PrintedRecipeIDs
// is the recipes that actually reached their `  ▸ recipe <id>` line, in print
// order: it is what the spine's RECIPE_NAMES line reports (Python greps the
// partial stdout for the same set), so a recipe that fails before the loop
// prints is enabled but NOT named.
type MaterializeResult struct {
	RecipeMCPPath          string
	RecipeMCPDocument      string
	ResolvedConfigPath     string
	ResolvedConfigDocument string
	ResolvedHooksPath      string
	ResolvedHooksDocument  string
	ResolvedBindings       map[string]string
	EnabledRecipeIDs       []string
	PrintedRecipeIDs       []string
	ActiveUserFiles        map[string]bool
}

// materializeFatal mirrors the Python fail() helper: "  ✗ <msg>" on stderr,
// then a returned error so the caller can exit non-zero. Python exits
// immediately, so only the first fatal is ever printed.
func materializeFatal(stderr io.Writer, msg string) error {
	fmt.Fprintf(stderr, "  ✗ %s\n", msg)
	return errors.New(msg)
}

// MaterializeRecipes is the native materializer spine. It returns the paths and
// documents the caller needs; all user-visible output goes to the request's
// writers through the frozen verbatim lines.
func MaterializeRecipes(req MaterializeRequest) (MaterializeResult, error) {
	var result MaterializeResult
	stdout := req.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := req.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	catalogDir := filepath.Join(req.AISpecsHome, "catalog", "recipes")
	manifestPath := materializeManifestPath(req.ProjectRoot)
	cliHome := req.AISpecsHome

	if _, err := projectcache.EnsureCache(req.ProjectRoot, cliHome); err != nil {
		return result, materializeFatal(stderr, err.Error())
	}

	manifest, retiredGateway, err := gatewayEffectiveManifest(manifestPath)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}

	recipes := loadMaterializeRecipes(manifest)
	enabled := make([]materializeRecipe, 0, len(recipes))
	for _, recipe := range recipes {
		if recipe.Enabled {
			enabled = append(enabled, recipe)
		}
	}
	enabledIDs := materializeRecipeIDs(enabled)
	result.EnabledRecipeIDs = enabledIDs

	projectcache.RemoveLegacyOrigin(req.ProjectRoot, cliHome, stdout, stderr)

	allowInternal := os.Getenv("AI_SPECS_ALLOW_INTERNAL_TEST_RECIPES") == "1"
	blocked := []string{}
	for _, recipe := range enabled {
		if strings.HasPrefix(recipe.ID, "test-") {
			blocked = append(blocked, recipe.ID)
		}
	}
	sort.Strings(blocked)
	if len(blocked) > 0 && !allowInternal {
		msg := fmt.Sprintf(
			"Recipe '%s' is an internal test fixture and is not part of the public catalog.",
			blocked[0],
		)
		return result, materializeFatal(stderr, msg)
	}

	// Runtime hooks collected across enabled recipes (for hooks-render.py).
	// The per-recipe loop appends one entry per runtime hook; the no-enabled
	// branch above still writes the empty list the spine starts with.
	resolvedHooks := []any{}
	result.ActiveUserFiles = map[string]bool{}

	expectedDepIDs := materializeStringSet(loadManifestDepIDs(manifest))

	if len(enabled) == 0 && retiredGateway == nil {
		if !req.BootstrapOnly {
			projectcache.RemoveRecipeCommandLeftovers(req.ProjectRoot, cliHome, nil, nil, stdout, stderr)
			planInput, roots := materializeOrphanInputs(req.ProjectRoot, cliHome, []string{}, materializeSortedSet(expectedDepIDs))
			if _, err := cleanOrphansNative(planInput, roots, nil, req.ProjectRoot, cliHome, stdout); err != nil {
				return result, materializeFatal(stderr, err.Error())
			}
		}
		binding := ResolveBindings(BindingRequest{
			EnabledRecipeIDs: []string{},
			CatalogDir:       catalogDir,
			Bindings:         nil,
			ProjectRoot:      req.ProjectRoot,
			WriteWitness:     !req.BootstrapOnly,
		})
		if fatal := materializeBindingWarnings(stderr, binding); fatal != nil {
			return result, materializeFatal(stderr, fatal.Error())
		}
		fmt.Fprintln(stdout, "  (no [recipes.*] enabled — skipping)")
		if req.ResolvedConfigOut != nil {
			resolved, err := BuildResolvedConfig(ResolvedConfigRequest{ProjectRoot: req.ProjectRoot})
			if err != nil {
				return result, materializeFatal(stderr, err.Error())
			}
			document, err := materializeResolvedConfigDocument(resolved)
			if err != nil {
				return result, materializeFatal(stderr, err.Error())
			}
			if err := writeMaterializeDocument(*req.ResolvedConfigOut, document); err != nil {
				return result, materializeFatal(stderr, err.Error())
			}
			result.ResolvedConfigPath = *req.ResolvedConfigOut
			result.ResolvedConfigDocument = document
			fmt.Fprintln(stdout, "  ✓ wrote resolved-config (0 enabled recipe(s))")
		}
		if req.ResolvedHooksOut != nil {
			document := materializeResolvedHooksDocument(enabledAgentNames(manifest), []any{})
			if err := writeMaterializeDocument(*req.ResolvedHooksOut, document); err != nil {
				return result, materializeFatal(stderr, err.Error())
			}
			result.ResolvedHooksPath = *req.ResolvedHooksOut
			result.ResolvedHooksDocument = document
			fmt.Fprintln(stdout, "  ✓ wrote resolved-hooks (0 hook(s))")
		}
		return result, nil
	}

	manifestBindings := loadManifestBindings(manifest)

	binding := ResolveBindings(BindingRequest{
		EnabledRecipeIDs: enabledIDs,
		CatalogDir:       catalogDir,
		Bindings:         manifestBindings,
		ProjectRoot:      req.ProjectRoot,
		WriteWitness:     !req.BootstrapOnly,
	})
	if fatal := materializeBindingWarnings(stderr, binding); fatal != nil {
		return result, materializeFatal(stderr, fatal.Error())
	}
	for _, conflict := range binding.Conflicts {
		recipes := strings.Join(conflict.Recipes, ", ")
		if conflict.Severity == "fatal" {
			msg := fmt.Sprintf(
				"capability conflict: %s.id='%s' claimed by %s. Resolve manually in ai-specs.toml.",
				conflict.Type, conflict.ID, recipes,
			)
			return result, materializeFatal(stderr, msg)
		}
		warnf(stderr, "capability ambiguity: %s.id='%s' declared by %s. Add an explicit [[bindings]] entry to resolve.", conflict.Type, conflict.ID, recipes)
	}

	if !req.BootstrapOnly {
		if err := stampReconcileDefaults(manifestPath, catalogDir, enabledIDs, stderr); err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
	}

	tagConflicts, err := PlanTagConflicts(catalogDir, enabledIDs)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	for _, conflict := range tagConflicts {
		recipes := strings.Join(conflict.Recipes, ", ")
		if conflict.Severity == "fatal" {
			warnf(stderr, "tag conflict: recipes %s share tag '%s' and declare an explicit conflicts_with. Review whether both should be enabled.", recipes, conflict.Tag)
		} else {
			warnf(stderr, "tag overlap: recipes %s share tag '%s' (same capability category).", recipes, conflict.Tag)
		}
	}

	primitives, err := shared.LoadRecipePrimitives(catalogDir, enabledIDs)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	if conflicts := shared.CheckPrimitiveConflicts(primitives); len(conflicts) > 0 {
		conflict := conflicts[0]
		msg := fmt.Sprintf(
			"recipe conflict: %s.id='%s' claimed by %s. Resolve manually in ai-specs.toml.",
			conflict.Type, conflict.ID, strings.Join(conflict.Recipes, ", "),
		)
		return result, materializeFatal(stderr, msg)
	}

	manifestMCP := mcpReadServers(manifest)
	// A connection still to be migrated renders in the recipe's place, not the
	// manifest's, so a path that cannot write keeps the order sync had.
	if retiredGateway != nil && !retiredGateway.Declared {
		mcpObjDelete(manifestMCP, retiredGateway.ServerName)
	}
	mcpRecipeIDs, manifestMCP := playwrightMCPInputs(enabledIDs, manifest, manifestMCP, stderr)
	recipeMCP, err := BuildRecipeMCPFor(catalogDir, mcpRecipeIDs, manifest, manifestMCP, &cliHome, stderr)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	applyRetiredGateway(recipeMCP, retiredGateway, stderr)
	if !req.BootstrapOnly {
		err = applyGatewayManaged(recipeMCP, manifest, req.ProjectRoot, cliHome, stdout, stderr)
	} else {
		err = applyGatewayManagedOffline(recipeMCP, manifest, stderr)
	}
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	commandSources, depSkillIDs, err := recipeCommandSources(catalogDir, enabled)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	for _, id := range depSkillIDs {
		expectedDepIDs[id] = true
	}

	if !req.BootstrapOnly {
		planInput, roots := materializeOrphanInputs(req.ProjectRoot, cliHome, enabledIDs, materializeSortedSet(expectedDepIDs))
		// Per-skill orphans of an enabled recipe (T7, S3) ride the same orphan plan:
		// the dropped skill's cache copy is gone before the flatten step collects
		// the resolved set, so `<cache>/resolved-skills/<skill>` stops being
		// regenerated too.
		skillOrphans := planRecipeSkillOrphans(roots.RecipeSkills, catalogDir, enabled)
		if _, err := cleanOrphansNative(planInput, roots, skillOrphans, req.ProjectRoot, cliHome, stdout); err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		projectcache.RemoveRecipeCommandLeftovers(req.ProjectRoot, cliHome, nil, commandSources, stdout, stderr)
	}

	for _, recipe := range enabled {
		fmt.Fprintf(stdout, "  ▸ recipe %s\n", recipe.ID)
		result.PrintedRecipeIDs = append(result.PrintedRecipeIDs, recipe.ID)
		if recipe.Version != "" {
			warnf(stderr, "recipe '%s' has legacy version='%s' in ai-specs.toml; pins are ignored — sync uses the installed CLI catalog", recipe.ID, recipe.Version)
		}
		merge, err := PlanMergeConfig(MergeConfigRequest{
			RecipePath:   filepath.Join(catalogDir, recipe.ID, "recipe.toml"),
			ManifestPath: manifestPath,
			RecipeID:     recipe.ID,
		})
		if err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		for _, warning := range merge.Warnings {
			warnf(stderr, "%s", warning)
		}
		if merge.Error != "" {
			return result, materializeFatal(stderr, merge.Error)
		}
		// WU2 (T4): the per-recipe artifact actuation — project-owned config
		// pass, bundled/dep skills, commands, templates, docs, sync-time hooks,
		// and runtime-hooks collection.
		hooks, activeUF, err := materializeRecipeArtifacts(materializeArtifactRequest{
			ProjectRoot:   req.ProjectRoot,
			AISpecsHome:   cliHome,
			CatalogDir:    catalogDir,
			Recipe:        recipe,
			Merge:         merge,
			RefreshGates:  req.RefreshGates,
			BootstrapOnly: req.BootstrapOnly,
			PrimaryRoot:   req.PrimaryRoot,
			Stdout:        stdout,
			Stderr:        stderr,
			SnapshotOut:   req.SnapshotOut,
		})
		if err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		resolvedHooks = append(resolvedHooks, hooks...)
		for _, ufTarget := range activeUF {
			result.ActiveUserFiles[ufTarget] = true
		}
	}

	mcpStripServerMeta(recipeMCP)
	recipeMCPDocument, err := mcpJSONDumpsIndent2(recipeMCP)
	if err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	recipeMCPDocument += "\n"
	recipeMCPPath := ""
	recipeMCPTemporary := req.RecipeMCPOut == nil
	if req.RecipeMCPOut != nil {
		recipeMCPPath = *req.RecipeMCPOut
	} else {
		temp, err := materializeTempFile("ai-specs-recipe-mcp-*.json")
		if err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		recipeMCPPath = temp
	}
	if err := writeMaterializeDocument(recipeMCPPath, recipeMCPDocument); err != nil {
		return result, materializeFatal(stderr, err.Error())
	}
	result.RecipeMCPPath = recipeMCPPath
	result.RecipeMCPDocument = recipeMCPDocument
	fmt.Fprintf(stdout, "  ✓ wrote recipe MCP temp (%d server(s))\n", recipeMCP.len())
	if recipeMCPTemporary {
		fmt.Fprintf(stdout, "RECIPE_MCP_TEMP:%s\n", recipeMCPPath)
	}

	if req.ResolvedConfigOut != nil {
		resolved, err := BuildResolvedConfig(ResolvedConfigRequest{ProjectRoot: req.ProjectRoot})
		if err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		resolved.Bindings = binding.Bindings
		document, err := materializeEnrichedResolvedConfigDocument(resolved, catalogDir)
		if err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		if err := writeMaterializeDocument(*req.ResolvedConfigOut, document); err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		result.ResolvedConfigPath = *req.ResolvedConfigOut
		result.ResolvedConfigDocument = document
		result.ResolvedBindings = binding.Bindings
		fmt.Fprintf(stdout, "  ✓ wrote resolved-config (%d recipe(s))\n", len(resolved.Recipes))
	}

	if req.ResolvedHooksOut != nil {
		document := materializeResolvedHooksDocument(enabledAgentNames(manifest), resolvedHooks)
		if err := writeMaterializeDocument(*req.ResolvedHooksOut, document); err != nil {
			return result, materializeFatal(stderr, err.Error())
		}
		result.ResolvedHooksPath = *req.ResolvedHooksOut
		result.ResolvedHooksDocument = document
		fmt.Fprintf(stdout, "  ✓ wrote resolved-hooks (%d hook(s))\n", len(resolvedHooks))
	}

	return result, nil
}

// loadMaterializeManifest reads the manifest exactly as the Python
// load_recipes_from_manifest path does. A missing manifest is a fatal
// acquisition error.
//
// A pending vault MCP migration reads as already applied, so the worktree
// bootstrap, which may not write the manifest, renders what a full sync renders.
func loadMaterializeManifest(path string) (*toml.Table, error) {
	manifest, err := config.LoadManifest(path)
	if err != nil {
		return nil, err
	}
	if !vaultMCPPending(filepath.Dir(filepath.Dir(path)), manifest) {
		return manifest, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseWithVaultMCP(path, string(raw))
}

// parseWithVaultMCP parses manifest text, the file's own or another in-memory
// migration's, with a pending vault MCP migration applied.
func parseWithVaultMCP(path, text string) (*toml.Table, error) {
	manifest, err := toml.Parse([]byte(text))
	if err != nil {
		return nil, err
	}
	if vaultMCPPending(filepath.Dir(filepath.Dir(path)), manifest) {
		return config.ManifestWithRecipeConfig(text, vaultMCPRecipeID, vaultMCPOnValue)
	}
	return manifest, nil
}

// materializeBindingWarnings prints the best-effort warnings carried by a
// binding resolution and returns the first resolution error as a fatal, or nil
// when resolution succeeded. This reproduces the Python order: envelope
// warnings are emitted before _bindings_from_envelope raises the first error.
func materializeBindingWarnings(stderr io.Writer, resolution shared.BindingResolution) error {
	for _, warning := range resolution.Warnings {
		warnf(stderr, "%s", warning)
	}
	if len(resolution.Errors) > 0 {
		return errors.New(resolution.Errors[0])
	}
	return nil
}

// stampReconcileDefaults mirrors stamp_recipe_reconcile_defaults: plan once
// with the shared authority, then write each planned stamp through the promoted
// shared writer. A write failure warns (never fails the sync), mirroring the
// Python authority's per-entry try/except. S8: a key the project's
// [recipes.<id>.config] already sets to a different value is never written; sync
// keeps it and prints one notice pointing at the configuration wizard. The
// notice repeats on every run only while the value still differs — no ownership
// record exists for stamped values, so remembering it in the lock would make a
// recipe whose declared default changed silently recapture the project value.
func stampReconcileDefaults(manifestPath, catalogDir string, enabledIDs []string, stderr io.Writer) error {
	// A manifest that cannot be read keeps the previous behavior: plan and let
	// the writer report per recipe.
	manifest, err := config.LoadManifest(manifestPath)
	if err != nil {
		manifest = nil
	}
	for _, entry := range PlanReconcileStampsForManifest(catalogDir, enabledIDs, manifest) {
		ordered, err := materializeStampOrdered(entry)
		if err != nil {
			warnReconcileStampFailure(stderr, catalogDir, entry.ID, err)
			continue
		}
		values, kept, err := splitReconcileStamp(manifest, entry.ID, ordered)
		if err != nil {
			warnReconcileStampFailure(stderr, catalogDir, entry.ID, err)
			continue
		}
		for _, key := range kept {
			warnf(stderr, "recipe '%s': config '%s' differs from the declared value; kept your value, review it with `ai-specs configure-recipes`",
				reconcileStampRecipeName(catalogDir, entry.ID), key)
		}
		_, refusal, err := shared.ApplyRecipeConfigWrite(manifestPath, entry.ID, values)
		if err != nil {
			warnReconcileStampFailure(stderr, catalogDir, entry.ID, err)
			continue
		}
		if refusal != "" {
			warnReconcileStampFailure(stderr, catalogDir, entry.ID, errors.New(refusal))
			continue
		}
	}
	return nil
}

// warnReconcileStampFailure mirrors the Python warning shape:
// recipe '<name>': reconcile defaults not stamped (<Type>: <exc>).
func warnReconcileStampFailure(stderr io.Writer, catalogDir, recipeID string, err error) {
	name := recipeID
	if loaded := reconcileStampRecipeName(catalogDir, recipeID); loaded != "" {
		name = loaded
	}
	warnf(stderr, "recipe '%s': reconcile defaults not stamped (RuntimeError: %v)", name, err)
}

// cleanOrphansNative runs the shared orphan plan/apply through the root
// CleanOrphans boundary, which owns the lock read, the success lines and the
// stale-lock prune. The lock path is the project lock.
func cleanOrphansNative(planInput shared.OrphanPlanInput, roots shared.OrphanApplyRoots, recipeSkillOrphans map[string][]string, projectRoot, cliHome string, stdout io.Writer) (shared.OrphanApplyOutcome, error) {
	lockPath := filepath.Join(projectRoot, "ai-specs", ".ai-specs.lock")
	return CleanOrphans(OrphanCleanupInput{
		PlanInput:          planInput,
		Roots:              roots,
		LockPath:           lockPath,
		Output:             stdout,
		ProjectRoot:        projectRoot,
		CLIHome:            cliHome,
		RecipeSkillOrphans: recipeSkillOrphans,
	}, os.RemoveAll)
}

// materializeRecipeIDs returns the enabled recipe ids in manifest order.
func materializeRecipeIDs(recipes []materializeRecipe) []string {
	out := make([]string, 0, len(recipes))
	for _, recipe := range recipes {
		out = append(out, recipe.ID)
	}
	return out
}

// materializeStringSet build a membership set from a slice.
func materializeStringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

// materializeSortedSet returns the sorted keys of a membership set.
func materializeSortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// writeMaterializeDocument writes one serialized document byte for byte.
func writeMaterializeDocument(path, document string) error {
	return os.WriteFile(path, []byte(document), 0o644)
}

// materializeTempFile creates an empty temp file with the Python mkstemp naming
// shape and returns its path.
func materializeTempFile(pattern string) (string, error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		return "", err
	}
	return name, nil
}
