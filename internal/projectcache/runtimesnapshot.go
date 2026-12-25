package projectcache

// Per-project runtime snapshot (cli-served-recipes T1, S2).
//
// `ai-specs sync` writes the recipe runtime config it resolved into the project
// cache, next to meta.toml and sync.lock. The CLI verbs a hook invokes later
// (`worktree-gate --hook`, `worktree-cleanup`) read THIS file and never
// ai-specs.toml: the manifest may have changed since the last sync, and the
// snapshot is the config that sync actually applied — the lock's companion.
//
// The file lives inside the cache root EnsureCache owns and is written
// atomically, behind the same containment guard.

import (
	"os"
	"path/filepath"
	"strings"

	"ai-specs.dev/ai-specs/internal/toml"
)

// RuntimeSnapshotFile is the snapshot's leaf name inside the project cache.
const RuntimeSnapshotFile = "runtime.toml"

// runtimeSnapshotTable is the worktree-flow table; runtimeSnapshotTrackerTable
// carries the tracker ledger's legacy gate_mode hint (T6).
const (
	runtimeSnapshotTable        = "worktree_gate"
	runtimeSnapshotTrackerTable = "tracker_gate"
)

// RuntimeSnapshot is the resolved recipe runtime config of the last sync. Every
// worktree-flow field is the exact value the retired launcher was stamped with;
// TrackerGateMode is the hint tracker-card-gate.sh was stamped with.
type RuntimeSnapshot struct {
	GateMode          string
	GateScope         string
	RepoTopology      string
	Protected         string
	WorktreesDir      string
	IntegrationBranch string
	SyncOnCreate      bool
	SyncOnCreateSet   bool
	InheritEnv        string
	InheritEnvSet     bool
	TrackerGateMode   string
	// AutoRemoveMergedSet is false for snapshots written before the field
	// existed; cleanup then removes nothing, so there is no default.
	AutoRemoveMerged    bool
	AutoRemoveMergedSet bool
}

// EffectiveSyncOnCreate returns the persisted sync_on_create setting, defaulting
// to true for snapshots written before the field existed.
func (snap RuntimeSnapshot) EffectiveSyncOnCreate() bool {
	if !snap.SyncOnCreateSet {
		return true
	}
	return snap.SyncOnCreate
}

// EffectiveInheritEnv returns the persisted inherit_env setting, defaulting to
// "ai-specs.env" for snapshots written before the field existed.
func (snap RuntimeSnapshot) EffectiveInheritEnv() string {
	if !snap.InheritEnvSet {
		return "ai-specs.env"
	}
	return snap.InheritEnv
}

// RuntimeSnapshotPath is the snapshot location for a project. It does not
// create the cache directory.
func RuntimeSnapshotPath(projectRoot, cliHome string) string {
	return filepath.Join(CacheRoot(projectRoot, cliHome), RuntimeSnapshotFile)
}

// WriteRuntimeSnapshot persists the snapshot atomically. It mirrors the cache
// writes EnsureCache performs: the cache root is created first and the
// destination is refused when it would resolve outside the CLI home.
func WriteRuntimeSnapshot(projectRoot, cliHome string, snap RuntimeSnapshot) (string, error) {
	cache, err := EnsureCache(projectRoot, cliHome)
	if err != nil {
		return "", err
	}
	path := filepath.Join(cache, RuntimeSnapshotFile)
	home := AISpecsHome(cliHome)
	if err := ContainWrite(home, path, true, true, false); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(cache, ".runtime-*.toml")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(renderRuntimeSnapshot(snap)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", err
	}
	return path, nil
}

// renderRuntimeSnapshot emits the TOML document in declaration order. Values
// are TOML strings, so the serializer owns the quoting. A snapshot with no
// worktree-flow policy (its recipe is disabled) writes no worktree table, so the
// worktree verbs never read zeroed values as a policy.
func renderRuntimeSnapshot(snap RuntimeSnapshot) string {
	var sb strings.Builder
	sb.WriteString("# ai-specs runtime snapshot — written by `ai-specs sync`; do not edit.\n")
	sb.WriteString("# The CLI verbs read this file instead of ai-specs.toml.\n\n")
	if snap.hasWorktreePolicy() {
		sb.WriteString("[" + runtimeSnapshotTable + "]\n")
		for _, field := range []struct{ key, value string }{
			{"gate_mode", snap.GateMode},
			{"gate_scope", snap.GateScope},
			{"repo_topology", snap.RepoTopology},
			{"protected", snap.Protected},
			{"worktrees_dir", snap.WorktreesDir},
			{"integration_branch", snap.IntegrationBranch},
		} {
			quoted, err := toml.TOMLValue(field.value)
			if err != nil {
				quoted = `""`
			}
			sb.WriteString(field.key + " = " + quoted + "\n")
		}
		if snap.SyncOnCreateSet {
			if snap.SyncOnCreate {
				sb.WriteString("sync_on_create = true\n")
			} else {
				sb.WriteString("sync_on_create = false\n")
			}
		}
		if snap.InheritEnvSet {
			quoted, err := toml.TOMLValue(snap.InheritEnv)
			if err != nil {
				quoted = `""`
			}
			sb.WriteString("inherit_env = " + quoted + "\n")
		}
		if snap.AutoRemoveMergedSet {
			if snap.AutoRemoveMerged {
				sb.WriteString("auto_remove_merged = true\n")
			} else {
				sb.WriteString("auto_remove_merged = false\n")
			}
		}
		sb.WriteString("\n")
	}
	sb.WriteString("[" + runtimeSnapshotTrackerTable + "]\n")
	quoted, err := toml.TOMLValue(snap.TrackerGateMode)
	if err != nil {
		quoted = `""`
	}
	sb.WriteString("gate_mode = " + quoted + "\n")
	return sb.String()
}

// hasWorktreePolicy reports whether any worktree-flow field is set. sync leaves
// them all empty when worktree-flow is not enabled.
func (snap RuntimeSnapshot) hasWorktreePolicy() bool {
	return snap.GateMode != "" || snap.GateScope != "" || snap.RepoTopology != "" ||
		snap.Protected != "" || snap.WorktreesDir != "" || snap.IntegrationBranch != ""
}

// CheckRuntimeSnapshotRemovable reports the refusal RemoveRuntimeSnapshot makes,
// without removing anything, so a caller can fail before it mutates other state.
func CheckRuntimeSnapshotRemovable(projectRoot, cliHome string) error {
	return ContainWrite(AISpecsHome(cliHome), RuntimeSnapshotPath(projectRoot, cliHome), true, true, false)
}

// RemoveRuntimeSnapshot deletes the snapshot once no recipe contributes to it
// (ROB-5 S4). A missing snapshot is a no-op. A symlinked one is refused, so the
// removal never reaches outside the CLI home.
func RemoveRuntimeSnapshot(projectRoot, cliHome string) error {
	if err := CheckRuntimeSnapshotRemovable(projectRoot, cliHome); err != nil {
		return err
	}
	path := RuntimeSnapshotPath(projectRoot, cliHome)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ReadTrackerGateMode reads only the tracker hint, so it survives a snapshot
// with no worktree table (worktree-flow disabled, the tracker recipe enabled).
// found is false when the snapshot is absent or unparseable; a snapshot without
// the tracker table is found with an empty hint.
func ReadTrackerGateMode(projectRoot, cliHome string) (string, bool) {
	data, err := os.ReadFile(RuntimeSnapshotPath(projectRoot, cliHome))
	if err != nil {
		return "", false
	}
	root, err := toml.Parse(data)
	if err != nil {
		return "", false
	}
	if trackerVal, ok := root.Get(runtimeSnapshotTrackerTable); ok {
		if trackerTable, ok := trackerVal.(*toml.Table); ok {
			if value, ok := trackerTable.Get("gate_mode"); ok {
				mode, _ := value.(string)
				return mode, true
			}
		}
	}
	return "", true
}

// ReadRuntimeSnapshot loads the snapshot. found is false when the project has
// no snapshot yet (the fail-open S6 path) and when the file is unparseable or
// incomplete; error is reserved for a read failure that is not "absent".
func ReadRuntimeSnapshot(projectRoot, cliHome string) (RuntimeSnapshot, bool, error) {
	data, err := os.ReadFile(RuntimeSnapshotPath(projectRoot, cliHome))
	if err != nil {
		if os.IsNotExist(err) {
			return RuntimeSnapshot{}, false, nil
		}
		return RuntimeSnapshot{}, false, err
	}
	root, err := toml.Parse(data)
	if err != nil {
		return RuntimeSnapshot{}, false, nil
	}
	tableVal, ok := root.Get(runtimeSnapshotTable)
	if !ok {
		return RuntimeSnapshot{}, false, nil
	}
	table, ok := tableVal.(*toml.Table)
	if !ok {
		return RuntimeSnapshot{}, false, nil
	}
	snap := RuntimeSnapshot{}
	fields := []struct {
		key  string
		dest *string
	}{
		{"gate_mode", &snap.GateMode},
		{"gate_scope", &snap.GateScope},
		{"repo_topology", &snap.RepoTopology},
		{"protected", &snap.Protected},
		{"worktrees_dir", &snap.WorktreesDir},
		{"integration_branch", &snap.IntegrationBranch},
	}
	for _, field := range fields {
		value, present := table.Get(field.key)
		text, isString := value.(string)
		if !present || !isString {
			return RuntimeSnapshot{}, false, nil
		}
		*field.dest = text
	}
	// Optional bootstrap fields added after v1.0.0; older snapshots omit them
	// and retain defaults via EffectiveSyncOnCreate / EffectiveInheritEnv.
	if raw, present := table.Get("sync_on_create"); present {
		if b, isBool := raw.(bool); isBool {
			snap.SyncOnCreate = b
			snap.SyncOnCreateSet = true
		}
	}
	if raw, present := table.Get("inherit_env"); present {
		if s, isString := raw.(string); isString {
			snap.InheritEnv = s
			snap.InheritEnvSet = true
		}
	}
	if raw, present := table.Get("auto_remove_merged"); present {
		if b, isBool := raw.(bool); isBool {
			snap.AutoRemoveMerged = b
			snap.AutoRemoveMergedSet = true
		}
	}
	// The tracker table is optional: a snapshot written before T6 has no hint,
	// and the ledger then resolves from env and the manifest as it always did.
	if trackerVal, ok := root.Get(runtimeSnapshotTrackerTable); ok {
		if trackerTable, ok := trackerVal.(*toml.Table); ok {
			if text, isString := trackerTable.Get("gate_mode"); isString {
				snap.TrackerGateMode, _ = text.(string)
			}
		}
	}
	return snap, true, nil
}
