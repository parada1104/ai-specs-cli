package cli

import (
	"fmt"
	"io"
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/schema"
)

// runRecipeAddTree is the ROB-15 tree `recipe add` walks on a terminal for a
// recipe with branch keys (schema.Recipe.BranchKeys): the branch keys first
// (provider), then the CLI gate over the answered provider (deps.Gate's
// "Install <bin> now?" offer), then only the fields that provider applies,
// then the provider's MCP presets and their env. A cancelled prompt, a gate
// error or a declined gate writes nothing, with the tail's frozen wording.
// configured reports that the fields were answered and stored.
func runRecipeAddTree(tomlPath, target, recipeID string, loaded *schema.Recipe, seams recipeTailSeams, stdin io.Reader, stdout, stderr io.Writer) (configured bool) {
	const wizardFailed = "  ! could not open the configuration wizard"
	existing := map[string]any{}
	if data, err := config.LoadManifest(tomlPath); err == nil {
		existing = wizardExistingConfig(data, recipeID)
	}

	branchKeys := loaded.BranchKeys()
	branch := make(map[string]*schema.ConfigField, len(branchKeys))
	isBranch := make(map[string]bool, len(branchKeys))
	for _, key := range branchKeys {
		isBranch[key] = true
		if field, ok := loaded.ConfigSchema.Fields[key]; ok {
			branch[key] = field
		}
	}
	prompts, closeKeys, rc := seams.openWizard(stdin, stdout)
	if rc != 0 || prompts == nil || closeKeys == nil {
		fmt.Fprintln(stdout, wizardFailed)
		return
	}
	values, ok, err := runBranchConfigWizard(recipeID, loaded, branchKeys, branch, existing, prompts)
	closeKeys()
	if err != nil {
		fmt.Fprintln(stdout, wizardFailed)
		return
	}
	if !ok {
		return
	}
	effective := mergeRecipeConfig(existing, values)

	if len(loaded.CliDepsFor(effective)) > 0 {
		outcome := seams.depGate(loaded, effective)
		switch {
		case outcome.Err != nil:
			fmt.Fprintln(stdout, wizardFailed)
			return
		case !outcome.Proceed:
			fmt.Fprintf(stderr, "Skipped %s (CLI deps not ready)\n", recipeID)
			return
		}
	}

	rest := map[string]*schema.ConfigField{}
	for key, field := range loaded.ConfigSchema.Fields {
		if !isBranch[key] && loaded.FieldAppliesFor(key, effective) {
			// required_when resolves over the answered provider: linear's team_key
			// is asked as required and refuses an empty answer.
			scoped := *field
			scoped.Required = loaded.FieldRequiredFor(key, effective)
			rest[key] = &scoped
		}
	}
	prompts, closeKeys, rc = seams.openWizard(stdin, stdout)
	if rc != 0 || prompts == nil || closeKeys == nil {
		fmt.Fprintln(stdout, wizardFailed)
		return
	}
	more, ok, err := runConfigWizard(recipeID, &schema.ConfigSchema{Fields: rest}, existing, prompts)
	if err != nil || !ok {
		closeKeys()
		if err != nil {
			fmt.Fprintln(stdout, wizardFailed)
		}
		return
	}
	values = mergeRecipeConfig(values, more)
	effective = mergeRecipeConfig(existing, values)
	if len(values) > 0 {
		if _, refusal, uerr := config.UpdateRecipeConfig(tomlPath, recipeID, sortedWizardConfigValues(values)); uerr != nil || refusal != "" {
			closeKeys()
			fmt.Fprintln(stdout, wizardFailed)
			return
		}
	}

	configured = true

	var withEnv, envless []string
	for _, preset := range loaded.McpPresetsFor(effective) {
		if config.Truthy(preset.Config["env"]) {
			withEnv = append(withEnv, preset.ID)
		} else {
			envless = append(envless, preset.ID)
		}
	}
	configureEnv := false
	if len(withEnv) > 0 {
		answer, answered := prompts.Confirm(fmt.Sprintf("Configure the %s MCP now?", strings.Join(withEnv, ", ")), true)
		configureEnv = answered && answer
	}
	closeKeys()
	if len(envless) > 0 {
		fmt.Fprintf(stdout, "  ✓ MCP %s needs no environment variables; the next sync renders it\n", strings.Join(envless, ", "))
	}
	if len(withEnv) == 0 {
		return
	}
	if !configureEnv {
		fmt.Fprintln(stdout, "You can configure the MCP environment later with: ai-specs configure-recipes")
		return
	}
	if err := seams.envOffer(target, []string{recipeID}); err != nil {
		fmt.Fprintln(stdout, "  ! could not configure environment variables")
	}
	return
}

// branchDepsResolved reports whether every config key in field.RequiredWhen and
// field.WhenConfig has already been resolved in the branch-key pass.
func branchDepsResolved(field *schema.ConfigField, resolved map[string]bool) bool {
	for _, when := range []map[string]string{field.RequiredWhen, field.WhenConfig} {
		for dep := range when {
			if !resolved[dep] {
				return false
			}
		}
	}
	return true
}

// runBranchConfigWizard resolves loaded.BranchKeys() in dependency order:
// a branch key is prompted only once its required_when and when_config
// dependencies are resolved and FieldAppliesFor holds over the updated effective
// config, with Required resolved over that config (FieldRequiredFor).
func runBranchConfigWizard(recipeID string, loaded *schema.Recipe, branchKeys []string, branch map[string]*schema.ConfigField, existing map[string]any, prompts wizardPrompts) (map[string]any, bool, error) {
	values := map[string]any{}
	effective := mergeRecipeConfig(existing, values)
	resolved := make(map[string]bool, len(branchKeys))
	for _, key := range branchKeys {
		if _, ok := branch[key]; !ok {
			resolved[key] = true
		}
	}
	for len(resolved) < len(branchKeys) {
		progressed := false
		for _, key := range branchKeys {
			if resolved[key] {
				continue
			}
			field := branch[key]
			if !branchDepsResolved(field, resolved) {
				continue
			}
			resolved[key] = true
			progressed = true
			if !loaded.FieldAppliesFor(key, effective) {
				break
			}
			scoped := *field
			scoped.Required = loaded.FieldRequiredFor(key, effective)
			stepValues, ok, err := runConfigWizard(recipeID, &schema.ConfigSchema{Fields: map[string]*schema.ConfigField{key: &scoped}}, existing, prompts)
			if err != nil || !ok {
				return nil, ok, err
			}
			values = mergeRecipeConfig(values, stepValues)
			effective = mergeRecipeConfig(existing, values)
			break
		}
		if !progressed {
			return nil, false, fmt.Errorf("cyclic branch key dependencies in recipe %s", recipeID)
		}
	}
	return values, true, nil
}
