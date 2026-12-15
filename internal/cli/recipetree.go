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
func runRecipeAddTree(tomlPath, target, recipeID string, loaded *schema.Recipe, seams recipeTailSeams, stdin io.Reader, stdout, stderr io.Writer) {
	const wizardFailed = "  ! could not open the configuration wizard"
	existing := map[string]any{}
	if data, err := config.LoadManifest(tomlPath); err == nil {
		existing = wizardExistingConfig(data, recipeID)
	}

	branch := map[string]*schema.ConfigField{}
	for _, key := range loaded.BranchKeys() {
		if field, ok := loaded.ConfigSchema.Fields[key]; ok {
			branch[key] = field
		}
	}
	prompts, closeKeys, rc := seams.openWizard(stdin, stdout)
	if rc != 0 || prompts == nil || closeKeys == nil {
		fmt.Fprintln(stdout, wizardFailed)
		return
	}
	values, ok, err := runConfigWizard(recipeID, &schema.ConfigSchema{Fields: branch}, existing, prompts)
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
			fmt.Fprintf(stderr, "Skipped %s (missing CLI deps)\n", recipeID)
			return
		}
	}

	rest := map[string]*schema.ConfigField{}
	for key, field := range loaded.ConfigSchema.Fields {
		if _, isBranch := branch[key]; !isBranch && loaded.FieldAppliesFor(key, effective) {
			rest[key] = field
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
}
