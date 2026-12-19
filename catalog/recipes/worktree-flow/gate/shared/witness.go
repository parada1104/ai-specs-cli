package shared

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ai-specs.dev/worktree-gate/ledger"
)

// Durable tracker binding witness (A4). Moved from the gate main package
// (witness_write.go) as part of GO-07 S13 PR1 so the gate binary and the root
// native sync authority write one document through one writer.
//
// This is the Go producer for the witness the Python authority writes in
// recipe-materialize.write_tracker_witness: the already-resolved tracker binding,
// persisted at <git-common-dir>/ai-specs/ledger/witness.json. There is no verdict
// logic here — ResolveBindings stays the only binding producer, and an
// unresolved capability records candidate recipe ids instead of guessing a
// provider (D6). The ledger package owns the schema constants and the reader that
// accepts these bytes; the payload type is declared here because the ledger's own
// witness struct is deliberately unexported in its read-only package.

// WitnessPayload is the on-disk witness. Fields are declared in the sorted-key
// order Python's json.dump(sort_keys=True) emits, so the bytes match the Python
// writer key for key. Candidates is always a list, never null, so an empty
// candidate set stays `[]` exactly as Python writes it.
type WitnessPayload struct {
	Candidates []string `json:"candidates"`
	Capability string   `json:"capability"`
	Provider   string   `json:"provider,omitempty"`
	RecipeID   string   `json:"recipe_id"`
	State      string   `json:"state"`
	V          int      `json:"v"`
	WrittenAt  string   `json:"written_at"`
}

// WitnessOutcome is the best-effort durable write result. Path is empty when
// nothing was written (no repository, or a failed write); Warning is set only
// when a write was attempted and failed, and never turns into a process failure.
type WitnessOutcome struct {
	Path    string
	Warning string
}

// ReadTrackerBinding reads the tracker binding witness for gitCommonDir through
// the single authoritative ledger.ReadBinding parser.
func ReadTrackerBinding(gitCommonDir string) ledger.Binding {
	if gitCommonDir == "" {
		return ledger.Binding{State: ledger.WitnessUnbound, Reason: ledger.ReasonWitnessMissing}
	}
	return ledger.ReadBinding(ledger.WitnessPath(gitCommonDir))
}

// TrackerProvider reads config.provider from recipeID's config table in
// projectRoot's manifest. Returns fallback when unset, unreadable, or not present.
func TrackerProvider(projectRoot, recipeID, fallback string) string {
	manifest := readManifest(projectRoot)
	if manifest == nil {
		return fallback
	}
	recipes, ok := manifest.Table("recipes")
	if !ok || recipes == nil {
		return fallback
	}
	entry, ok := recipes.Table(recipeID)
	if !ok || entry == nil {
		return fallback
	}
	cfg, ok := entry.Table("config")
	if !ok || cfg == nil {
		return fallback
	}
	provider, ok := cfg.String("provider")
	if !ok || strings.TrimSpace(provider) == "" {
		return fallback
	}
	return strings.TrimSpace(provider)
}

// WitnessWrittenAt is the instant format the Python writer produces with
// strftime("%Y-%m-%dT%H:%M:%SZ"): UTC at second precision.
func WitnessWrittenAt(now time.Time) string {
	return now.UTC().Format("2006-01-02T15:04:05Z")
}

// TrackingDeclared reports whether the project declares a tracker where its mode
// keeps the declaration: the manifest's [tracking] table in odd mode, a top-level
// `tracking:` block of openspec/config.yaml otherwise. The declaration is supply,
// never activation (D6); it only separates declared-not-bound from plain unbound.
func TrackingDeclared(projectRoot string) bool {
	manifest := readManifest(projectRoot)
	if oddMode(projectRoot, manifest) {
		if manifest == nil {
			return false
		}
		_, ok := manifest.Table("tracking")
		return ok
	}
	data, err := os.ReadFile(filepath.Join(projectRoot, "openspec", "config.yaml"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "tracking:") {
			return true
		}
	}
	return false
}

// readManifest parses the project manifest, nil when it is absent or unreadable.
func readManifest(projectRoot string) *Table {
	data, err := os.ReadFile(filepath.Join(projectRoot, "ai-specs", "ai-specs.toml"))
	if err != nil {
		return nil
	}
	manifest, err := Parse(data)
	if err != nil {
		return nil
	}
	return manifest
}

// oddMode mirrors the CLI's mode resolver (internal/planbuild Resolve): an explicit
// `mode` of the plan-build-flow recipe wins, and anything else follows the Gentle AI
// state directory of the git common dir. shortcut: it reads the manifest at
// projectRoot only, so it ignores the subrepo artifact scope; upgrade when a
// subrepo-scoped project needs the central manifest here.
func oddMode(projectRoot string, manifest *Table) bool {
	if manifest != nil {
		if recipes, ok := manifest.Table("recipes"); ok {
			if recipe, ok := recipes.Table("plan-build-flow"); ok {
				if config, ok := recipe.Table("config"); ok {
					if mode, ok := config.String("mode"); ok && (mode == "odd" || mode == "openspec") {
						return mode == "odd"
					}
				}
			}
		}
	}
	common := GitCommonDir(projectRoot)
	if common == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(common, "gentle-ai"))
	return err == nil && info.IsDir()
}

// TrackerWitnessPayload describes the already-resolved tracker binding, mirroring
// recipe-materialize.tracker_witness_payload. A bound capability names its
// resolved recipe and records no candidate; otherwise every enabled recipe
// declaring the tracker capability becomes a candidate in enabled order, and only
// more than one of them is ambiguous.
func TrackerWitnessPayload(enabledIDs []string, capsByRecipe map[string][]string, resolved map[string]string, declared bool, writtenAt string) WitnessPayload {
	recipeID := resolved[ledger.CapabilityTracker]
	candidates := []string{}
	state := ledger.WitnessBound
	if recipeID == "" {
		for _, rid := range enabledIDs {
			// A recipe the acquisition seam could not read declares nothing and
			// contributes no candidate, exactly as the Python loader swallows a
			// recipe it cannot read.
			for _, capability := range capsByRecipe[rid] {
				if capability == ledger.CapabilityTracker {
					candidates = append(candidates, rid)
					break
				}
			}
		}
		switch {
		case len(candidates) > 1:
			state = ledger.WitnessAmbiguous
		case declared:
			state = ledger.WitnessDeclaredNotBound
		default:
			state = ledger.WitnessUnbound
		}
	}
	return WitnessPayload{
		Candidates: candidates,
		Capability: ledger.CapabilityTracker,
		RecipeID:   recipeID,
		State:      state,
		V:          ledger.WitnessVersion,
		WrittenAt:  writtenAt,
	}
}

// MarshalTrackerWitness renders the payload exactly as the Python writer's
// json.dump(indent=2, sort_keys=True) plus a trailing newline. The struct is
// declared in sorted-key order, HTML escaping is off (Python escapes nothing),
// and the encoder appends the newline.
func MarshalTrackerWitness(payload WitnessPayload) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(payload); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteTrackerWitness persists the payload under projectRoot's Git common dir. It
// is best-effort by contract: outside a repository there is no common dir and
// nothing is written, silently; a write error is reported as a warning and leaves
// the ledger dormant (a missing witness) instead of failing the caller.
func WriteTrackerWitness(projectRoot string, payload WitnessPayload) WitnessOutcome {
	// The absolute-form lookup then the fallback is the Python
	// git_common_dir order; realpath makes a linked worktree and its main
	// checkout agree on one shared directory (A2).
	commonDir := GitCommonDir(projectRoot)
	if commonDir == "" {
		return WitnessOutcome{}
	}
	// The repository belongs to another ai-specs project: writing would replace its
	// binding with this project's.
	if top := EnclosingProject(projectRoot); top != "" {
		return WitnessOutcome{Warning: "tracker witness not written: " + EnclosingReason(projectRoot, top)}
	}
	data, err := MarshalTrackerWitness(payload)
	if err != nil {
		return WitnessOutcome{Warning: WitnessWriteWarning(err)}
	}
	target := ledger.WitnessPath(RealPath(commonDir))
	if err := writeFileAtomic(target, data); err != nil {
		return WitnessOutcome{Warning: WitnessWriteWarning(err)}
	}
	return WitnessOutcome{Path: target}
}

// WitnessWriteWarning is the dormant-ledger warning carrying the write error. The
// ledger never re-derives bindings, so an unwritable witness must be visible and
// non-fatal, not silently bound.
func WitnessWriteWarning(err error) string {
	return fmt.Sprintf("tracker witness not written (%v); ledger stays dormant", err)
}

// writeFileAtomic writes data to target through a sibling temporary file: create,
// write, fsync, then rename over the target, so a reader never observes a partial
// witness. The temporary file is removed on any failure and shares the target
// directory, so the rename stays within one filesystem.
func writeFileAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "witness.json.tmp.*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	// fsync before the rename: a crash must not leave a renamed but empty witness.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
