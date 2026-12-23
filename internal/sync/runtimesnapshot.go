package sync

// CLI-served recipe runtime (cli-served-recipes T1/T2, S1/S2).
//
// The worktree-flow worktree-gate hooks are no longer distributed as a .sh
// launcher. Sync records the resolved worktree-flow runtime config in the
// project cache (projectcache.WriteRuntimeSnapshot) and every renderer wires the
// CLI verb `ai-specs worktree-gate --hook <id>` instead of a materialized
// script. The CLI reads only that snapshot, never ai-specs.toml (S2), and every
// other hook keeps its script until its own phase (F2/F3).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	aihome "ai-specs.dev/ai-specs/internal/home"
	"ai-specs.dev/ai-specs/internal/projectcache"
	"ai-specs.dev/ai-specs/internal/schema"
	shared "ai-specs.dev/worktree-gate/shared"
)

// worktreeGateLauncherScript is the retired launcher the worktree-flow hooks
// declare. The catalog ships no such file (T10.1); the declaration is the
// marker that selects the CLI-served route and the path sync prunes.
const worktreeGateLauncherScript = "worktree-gate.sh"

// trackerCardGateScript is the retired Tracker gate the trello recipe's hooks
// declare; `ai-specs tracker-card-gate` serves both of them (T6).
const trackerCardGateScript = "tracker-card-gate.sh"

// planBuildGateScript is the retired planning gate the plan-build-flow recipe's
// hook declares; `ai-specs plan-build-gate` serves it (T7).
const planBuildGateScript = "plan-build-gate.sh"

// worktreeGateHookVerb is the CLI verb the renderers invoke for the gate.
const worktreeGateHookVerb = "worktree-gate"

// cliServedHookCommand is the shell command that serves this hook, or "" when
// the hook keeps its materialized script. Every hook is CLI-served once its
// phase has landed: worktree-flow's worktree-gate (F1), tracker-flow's
// tracker-card-gate (F2) and plan-build-flow's plan-build-gate (F3).
func cliServedHookCommand(recipeID string, hook *schema.RuntimeHook) string {
	verb := ""
	script := filepath.Base(hook.Script)
	switch {
	case recipeID == "worktree-flow" && script == worktreeGateLauncherScript:
		// The id is shell-quoted: it is recipe data, so an id with spaces or shell
		// metacharacters must reach the CLI as one argument instead of as source.
		verb = worktreeGateHookVerb + " --hook " + shellQuote(hook.ID)
	case recipeID == "tracker-flow" && script == trackerCardGateScript:
		// Both hook matchers (path writes and shell) are one verb: the event on
		// stdin decides the checkpoint.
		verb = "tracker-card-gate"
	case recipeID == "plan-build-flow" && script == planBuildGateScript:
		// The planning gate hosts the work-start checkpoint and its own artifact
		// rule; the event on stdin carries everything it needs.
		verb = "plan-build-gate"
	default:
		return ""
	}
	// The launcher's resolution order, kept machine-independent: the CLI that
	// ran sync (AI_SPECS_HOME/dist) first, `ai-specs` on PATH second. A missing
	// CLI fails open with exit 0, exactly like the launcher did.
	prefix := `cli="${AI_SPECS_HOME:-$HOME/.ai-specs}/dist/ai-specs"; `
	if recipeID != "worktree-flow" {
		// R1-tracker-cli-provenance: pin the installation that ran sync. Reading
		// AI_SPECS_HOME at hook time is not equivalent — the agent may lack it
		// (silent no-op) or resolve another ai-specs on PATH (wrong grader). The
		// PATH fallback below still covers an install whose binary is gone.
		if exe, err := os.Executable(); err == nil {
			root := aihome.ResolveHome(exe, os.Getenv("AI_SPECS_HOME"))
			prefix = `cli=` + shellQuote(filepath.Join(root, "dist", "ai-specs")) + `; `
		}
	}
	return prefix +
		`[ -x "$cli" ] || cli=ai-specs; ` +
		`command -v "$cli" >/dev/null 2>&1 || exit 0; ` +
		`exec "$cli" ` + verb
}

// trackerRuntimeGateMode mirrors the tracker launcher's stamped hint: a
// configured gate_mode is used verbatim (Python's
// str(merged_cfg.get("gate_mode", "warn"))), and warn is the default.
func trackerRuntimeGateMode(cfg map[string]any) string {
	if value, ok := cfg["gate_mode"]; ok {
		return shared.PyConfigString(value)
	}
	return "warn"
}

// shellQuote renders value as one POSIX sh single-quoted word.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// recipeContributesRuntimeSnapshot reports whether a CLI-served recipe's verbs
// read the per-project snapshot. plan-build-flow's gate reads none, so a
// plan-build-only project keeps the "no sync snapshot" policy (S6) instead of
// publishing an empty one.
func recipeContributesRuntimeSnapshot(recipeID string) bool {
	switch recipeID {
	case "worktree-flow", "tracker-flow":
		return true
	}
	return false
}

// pendingRuntimeSnapshot is the snapshot a run resolved while materializing but
// must not publish yet: it becomes live only when the whole run succeeds, so a
// later failure leaves the previous policy in place (R1-002/R3-001). The spine
// owns the value, the materializer fills it, `(*runner).run` writes it once.
type pendingRuntimeSnapshot struct {
	Snapshot projectcache.RuntimeSnapshot
	Found    bool
}

// runtimeSnapshotFromConfig resolves the snapshot fields exactly as the retired
// launcher's stamps were resolved: the same merged-config keys, the same
// defaults and the same enum refusals (verbatim messages).
func runtimeSnapshotFromConfig(cfg map[string]any) (projectcache.RuntimeSnapshot, error) {
	syncOnCreate, err := runtimeBool(cfg, "sync_on_create", true)
	if err != nil {
		return projectcache.RuntimeSnapshot{}, err
	}
	autoRemoveMerged, err := runtimeBool(cfg, "auto_remove_merged", true)
	if err != nil {
		return projectcache.RuntimeSnapshot{}, err
	}
	inheritEnvRaw := "ai-specs.env"
	if value, ok := cfg["inherit_env"]; ok {
		inheritEnvRaw = shared.PyConfigString(value)
	}
	inheritEnv, err := CanonicalInheritEnv(inheritEnvRaw)
	if err != nil {
		return projectcache.RuntimeSnapshot{}, err
	}
	snap := projectcache.RuntimeSnapshot{
		AutoRemoveMerged:    autoRemoveMerged,
		AutoRemoveMergedSet: true,

		GateMode:          runtimeGateMode(cfg),
		GateScope:         shared.TemplateConfigOr(cfg, "gate_scope", "auto"),
		RepoTopology:      shared.TemplateConfigOr(cfg, "repo_topology", "auto"),
		Protected:         shared.TemplateConfigOr(cfg, "WORKTREE_GATE_PROTECTED", "main development"),
		WorktreesDir:      shared.TemplateConfigOr(cfg, "worktrees_dir", ".worktrees"),
		IntegrationBranch: shared.TemplateConfigOr(cfg, "integration_branch", "main"),
		SyncOnCreate:      syncOnCreate,
		SyncOnCreateSet:   true,
		InheritEnv:        inheritEnv,
		InheritEnvSet:     true,
	}
	switch snap.GateScope {
	case "auto", "superrepo", "subrepo":
	default:
		return projectcache.RuntimeSnapshot{}, fmt.Errorf(
			"invalid gate_scope '%s'; allowed: auto | superrepo | subrepo", snap.GateScope)
	}
	switch snap.RepoTopology {
	case "auto", "standalone", "monorepo-apps", "monorepo-submodules":
	default:
		return projectcache.RuntimeSnapshot{}, fmt.Errorf(
			"invalid repo_topology '%s'; allowed: auto | standalone | monorepo-apps | monorepo-submodules",
			snap.RepoTopology)
	}
	return snap, nil
}

// runtimeBool reads a boolean setting given as a bool or a "true"/"false" string.
func runtimeBool(cfg map[string]any, key string, fallback bool) (bool, error) {
	value, ok := cfg[key]
	if !ok {
		return fallback, nil
	}
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return false, fmt.Errorf("invalid %s '%s'; allowed: true | false", key, v)
	}
	return false, fmt.Errorf("invalid %s '%v'; allowed: true | false", key, value)
}

// runtimeGateMode mirrors the launcher's stamped gate mode: a configured value
// is used verbatim (Python's str(merged_cfg.get("gate_mode", "always"))).
func runtimeGateMode(cfg map[string]any) string {
	if value, ok := cfg["gate_mode"]; ok {
		return shared.PyConfigString(value)
	}
	return "always"
}
