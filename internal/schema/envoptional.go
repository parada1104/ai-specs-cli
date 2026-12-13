package schema

import "strings"

// EnvOptional is the one predicate deciding whether a recipe MCP preset
// declares the environment variable optional: envOptional is the preset's raw
// `env_optional` value (a list of variable names; nil when absent). Every
// variable not named there is required. Doctor and the env scaffold both call
// it, so they can never disagree.
func EnvOptional(envOptional any, variable string) bool {
	switch list := envOptional.(type) {
	case []any:
		for _, item := range list {
			if s, ok := item.(string); ok && strings.TrimSpace(s) == variable {
				return true
			}
		}
	case []string:
		for _, s := range list {
			if strings.TrimSpace(s) == variable {
				return true
			}
		}
	}
	return false
}

// validateEnvOptional rejects an `env_optional` that is not a list of
// non-empty strings.
func validateEnvOptional(raw any, itemCtx string) error {
	list, ok := asList(raw)
	if !ok {
		return ve("%s.env_optional: expected list, got %s", itemCtx, pyTypeName(raw))
	}
	for i, item := range list {
		if s, isStr := item.(string); !isStr || strings.TrimSpace(s) == "" {
			return ve("%s.env_optional[%d]: expected non-empty string, got %s", itemCtx, i, pyTypeName(item))
		}
	}
	return nil
}
