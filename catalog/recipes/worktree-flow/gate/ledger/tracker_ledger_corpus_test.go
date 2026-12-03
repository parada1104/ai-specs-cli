package ledger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// This file ports tests/test_tracker_ledger_parity.py: the pinned tracker corpus
// (identity + witness + evidence + mode + checkpoint -> verdict) is driven through
// the ai-specs binary's `worktree-gate --ledger` route against real Git fixtures,
// plus two host-bridge rows that prove `plan-build-gate` fails open.

var (
	trackerCorpusStampRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:?\d{2})$`)

	trackerCorpusLedgerAllowed = map[string]bool{
		"witness.json": true, "state.json": true, "state.json.lock": true,
		"state.json.v1-backup": true,
		// A predecessor that grew keeps the fresh bytes under a name of its own.
		"state.json.v1-backup.1": true, "state.json.v1-backup.2": true,
	}
	// The ledgers directory is read-only migration input: the gate never writes it.
	trackerCorpusLedgersAllowed = map[string]bool{
		"tracker.json": true, "tracker.json.lock": true, "tracker.json.v1-backup": true,
	}

	// Every design test-table row the corpus must pin: label prefix, row name.
	trackerCorpusDesignRows = []struct{ row, prefix, needle string }{
		{"dormant", "01-", "no witness is dormant"},
		{"empty_warn", "02-", "bound + empty store + warn"},
		{"empty_ask", "03-", "bound + empty store + ask"},
		{"empty_always", "04-", "bound + empty store + always"},
		{"consistent", "05-", "consistent evidence"},
		{"conflict_ask", "06-", "four-side disagreement ask"},
		{"conflict_block", "07-", "four-side disagreement block"},
		{"decide", "08-", "persisted adjudication"},
		{"opt_out", "09-", "opt-out covers the lifecycle"},
		{"branch_reuse", "10-", "closed item"},
		{"branch_reuse_open", "11-", "reused branch opens a new item"},
		{"two_open_warn", "12-", "two open items are a conflict"},
		{"two_open_always", "13-", "two open items block"},
		{"detached_always", "14-", "detached HEAD blocks"},
		{"detached_warn", "15-", "detached HEAD reports"},
		{"corrupt_warn", "16-", "corrupt store is unevaluable"},
		{"corrupt_always", "17-", "corrupt store fails open"},
		{"ambiguous", "18-", "ambiguous witness"},
		{"declared_not_bound", "19-", "declared-not-bound witness"},
		{"unbound", "20-", "unbound witness"},
		{"pr_review", "21-", "pr-review"},
		{"archive_close", "22-", "archive-close"},
		{"missing_binary", "23-", "missing binary"},
		{"openspec_path", "24-", "openspec/**"},
		{"write_open", "26-", "open-then-report"},
		{"write_code_conflict", "27-", "code-vs-ledger"},
		{"write_exempt", "28-", "tracker.none"},
		{"write_reopen", "29-", "local-only open remains non-compliant"},
		{"write_link_mismatch", "30-", "link mismatch"},
		{"write_same_second", "31-", "same-second"},
		{"write_ambiguous", "32-", "change-ambiguous"},
		{"write_failure", "33-", "write-failure"},
		{"write_stable_regrade", "34-", "byte-stable"},
	}
)

type trackerCorpusWriteExpect struct {
	Kind    string `json:"kind"`
	Applied bool   `json:"applied"`
	Reason  string `json:"reason"`
}

type trackerCorpusExpect struct {
	Decision   string                    `json:"decision"`
	Reason     string                    `json:"reason"`
	Active     bool                      `json:"active"`
	Conflict   bool                      `json:"conflict"`
	Exit       int                       `json:"exit"`
	Doctor     string                    `json:"doctor"`
	Write      *trackerCorpusWriteExpect `json:"write"`
	StdoutJSON *bool                     `json:"stdout_json"`
}

type trackerCorpusPin struct {
	Items     int     `json:"items"`
	UniqueIDs int     `json:"unique_ids"`
	OpenItems int     `json:"open_items"`
	Exemption *string `json:"exemption"`
	Change    *string `json:"change"`
}

// trackerCorpusCase is both a corpus file and, when it carries no "steps", its
// own single step.
type trackerCorpusCase struct {
	Label        string              `json:"label"`
	Kind         string              `json:"kind"`
	Branch       string              `json:"branch"`
	Detached     bool                `json:"detached"`
	Change       json.RawMessage     `json:"change"`
	TrackerNone  *string             `json:"tracker_none"`
	Witness      map[string]any      `json:"witness"`
	Store        json.RawMessage     `json:"store"`
	StorePin     *trackerCorpusPin   `json:"store_pin"`
	Steps        []trackerCorpusCase `json:"steps"`
	Checkpoint   string              `json:"checkpoint"`
	Mode         string              `json:"mode"`
	Evidence     json.RawMessage     `json:"evidence"`
	Decide       json.RawMessage     `json:"decide"`
	Write        json.RawMessage     `json:"write"`
	Expected     trackerCorpusExpect `json:"expected"`
	Scenario     string              `json:"scenario"`
	LedgerMode   string              `json:"ledger_mode"`
	ExpectedExit int                 `json:"expected_exit"`
}

type trackerCorpusFile struct {
	name string
	c    trackerCorpusCase
}

func trackerCorpusLoad(t *testing.T) (verdicts, bridges, all []trackerCorpusFile) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "tracker-ledger-corpus", "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("tracker corpus: glob = %v, err = %v", paths, err)
	}
	sort.Strings(paths)
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var c trackerCorpusCase
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		f := trackerCorpusFile{name: filepath.Base(p), c: c}
		all = append(all, f)
		switch c.Kind {
		case "", "verdict":
			verdicts = append(verdicts, f)
		case "bridge":
			bridges = append(bridges, f)
		}
	}
	return verdicts, bridges, all
}

// trackerCorpusBinary builds the ai-specs CLI the corpus is driven through.
func trackerCorpusBinary(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		data, readErr := os.ReadFile(filepath.Join(root, "go.mod"))
		if readErr == nil && strings.Contains(string(data), "module ai-specs.dev/ai-specs") {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("could not find root ai-specs.dev/ai-specs go.mod")
		}
		root = parent
	}
	bin := filepath.Join(t.TempDir(), "ai-specs")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/ai-specs")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build ai-specs CLI: %v\n%s", err, out)
	}
	return bin
}

func trackerCorpusGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func trackerCorpusWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func trackerCorpusInitRepo(t *testing.T, repo string) {
	t.Helper()
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	trackerCorpusGit(t, repo, "init", "-q")
	trackerCorpusGit(t, repo, "config", "user.email", "test@example.invalid")
	trackerCorpusGit(t, repo, "config", "user.name", "test")
	trackerCorpusWrite(t, filepath.Join(repo, "README.md"), []byte("fixture\n"))
	trackerCorpusGit(t, repo, "add", "-A")
	trackerCorpusGit(t, repo, "commit", "-qm", "fixture")
}

func trackerCorpusChanges(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		t.Fatalf("corpus change %s: %v", raw, err)
	}
	return many
}

// trackerCorpusBuild builds the Git fixture and writes the witness/store the case
// pins. It returns the repo and the ledger directory; the common dir is
// symlink-resolved so the identity key matches the one the gate derives.
func trackerCorpusBuild(t *testing.T, root string, c trackerCorpusCase) (repo, ledgerDir string) {
	t.Helper()
	repo = filepath.Join(root, "repo")
	trackerCorpusInitRepo(t, repo)
	branch := c.Branch
	if branch == "" {
		branch = "fixture"
	}
	trackerCorpusGit(t, repo, "checkout", "-q", "-B", branch)
	if c.Detached {
		trackerCorpusGit(t, repo, "checkout", "-q", "--detach")
	}

	changes := trackerCorpusChanges(t, c.Change)
	for _, slug := range changes {
		trackerCorpusWrite(t, filepath.Join(repo, "openspec", "changes", slug, "proposal.md"), []byte("# proposal\n"))
	}
	if len(changes) > 0 && c.TrackerNone != nil {
		// The human-authored exemption the host records, never creates.
		trackerCorpusWrite(t, filepath.Join(repo, "openspec", "changes", changes[0], "tracker.none"), []byte(*c.TrackerNone))
	}

	commonRaw := trackerCorpusGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	common, err := filepath.EvalSymlinks(commonRaw)
	if err != nil {
		t.Fatal(err)
	}
	ledgerDir = filepath.Join(common, "ai-specs", "ledger")

	if c.Witness != nil {
		payload := map[string]any{
			"v": 1, "capability": "tracker", "state": "bound",
			"recipe_id": "test-tracker-ledger", "candidates": []any{},
			"written_at": "2026-01-01T00:00:00Z",
		}
		for k, v := range c.Witness {
			payload[k] = v
		}
		body, _ := json.Marshal(payload)
		trackerCorpusWrite(t, filepath.Join(ledgerDir, "witness.json"), body)
	}

	if len(c.Store) > 0 && string(c.Store) != "null" {
		var corrupt string
		if json.Unmarshal(c.Store, &corrupt) == nil {
			if corrupt != "corrupt" {
				t.Fatalf("unknown corpus store %q", corrupt)
			}
			trackerCorpusWrite(t, filepath.Join(ledgerDir, "state.json"), []byte("{ not valid json\n"))
		} else {
			trackerCorpusWrite(t, filepath.Join(ledgerDir, "state.json"), trackerCorpusStoreBody(t, c.Store, common, branch))
		}
	}
	return repo, ledgerDir
}

func trackerCorpusStoreBody(t *testing.T, raw json.RawMessage, common, branch string) []byte {
	t.Helper()
	var spec struct {
		Items []struct {
			Slug      string  `json:"slug"`
			ID        string  `json:"id"`
			Status    string  `json:"status"`
			ItemID    *string `json:"item_id"`
			Exemption string  `json:"exemption"`
			Conflict  any     `json:"conflict"`
			Decisions []struct {
				At         string `json:"at"`
				Checkpoint string `json:"checkpoint"`
				Kind       string `json:"kind"`
				Choice     string `json:"choice"`
				Note       string `json:"note"`
			} `json:"decisions"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("corpus store %s: %v", raw, err)
	}
	if common == "" || branch == "" {
		t.Fatal("fixture identity must be non-empty")
	}
	items := []any{}
	for i, it := range spec.Items {
		index := i + 1
		id := it.ID
		if id == "" {
			id = fmt.Sprintf("item-%04d", index)
		}
		status := it.Status
		if status == "" {
			status = "open"
		}
		itemID := fmt.Sprintf("T-%d", index)
		if it.ItemID != nil {
			itemID = *it.ItemID
		}
		decisions := []any{}
		for _, d := range it.Decisions {
			at := d.At
			if at == "" {
				at = "2026-01-01T00:00:00Z"
			}
			decisions = append(decisions, map[string]any{
				"at": at, "checkpoint": d.Checkpoint, "kind": d.Kind, "choice": d.Choice, "note": d.Note,
			})
		}
		var conflict any
		if it.Conflict != nil && it.Conflict != false {
			conflict = map[string]any{"sides": map[string]any{}, "recorded_at": "2026-01-01T00:00:00Z"}
		}
		items = append(items, map[string]any{
			"id":          id,
			"identity":    map[string]any{"common_dir": common, "branch": branch, "change": it.Slug},
			"status":      status,
			"item_id":     itemID,
			"provider_id": "test-tracker-ledger",
			"native_type": "", "url": "", "state": "", "provider": map[string]any{},
			"exemption": it.Exemption,
			"conflict":  conflict,
			"decisions": decisions,
		})
	}
	body, err := json.Marshal(map[string]any{"v": 1, "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

type trackerCorpusResult struct {
	step     trackerCorpusCase
	code     int
	stdout   string
	stderr   string
	payload  map[string]any
	hasJSON  bool
	rawBytes []byte
}

func trackerCorpusSteps(c trackerCorpusCase) []trackerCorpusCase {
	if c.Steps != nil {
		return c.Steps
	}
	return []trackerCorpusCase{c}
}

func trackerCorpusCompact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func trackerCorpusRunStep(t *testing.T, bin, root, repo string, c, step trackerCorpusCase) trackerCorpusResult {
	t.Helper()
	mode := step.Mode
	if mode == "" {
		mode = "warn"
	}
	args := []string{
		"worktree-gate", "--ledger", "--checkpoint", step.Checkpoint,
		"--ledger-mode", mode, "--project-root", repo,
	}
	evidence := step.Evidence
	if len(evidence) == 0 || string(evidence) == "null" {
		evidence = c.Evidence
	}
	if len(evidence) > 0 && string(evidence) != "null" {
		path := filepath.Join(root, "evidence-"+step.Checkpoint+".json")
		trackerCorpusWrite(t, path, evidence)
		args = append(args, "--evidence", path)
	}
	if len(step.Decide) > 0 && string(step.Decide) != "null" {
		args = append(args, "--decide", trackerCorpusCompact(t, step.Decide))
	}
	if len(step.Write) > 0 && string(step.Write) != "null" {
		// One argv element, never eval'd.
		args = append(args, "--write", trackerCorpusCompact(t, step.Write))
	}
	cmd := exec.Command(bin, args...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run %v: %v", args, err)
		}
		code = ee.ExitCode()
	}
	res := trackerCorpusResult{step: step, code: code, stdout: out.String(), stderr: errOut.String()}
	if step.Expected.StdoutJSON != nil && !*step.Expected.StdoutJSON {
		return res
	}
	if err := json.Unmarshal([]byte(res.stdout), &res.payload); err != nil {
		t.Fatalf("stdout is not a JSON verdict: %v\nstdout: %q\nstderr: %q", err, res.stdout, res.stderr)
	}
	res.hasJSON = true
	return res
}

func trackerCorpusRunCase(t *testing.T, bin, root string, c trackerCorpusCase) (string, []trackerCorpusResult) {
	t.Helper()
	repo, ledgerDir := trackerCorpusBuild(t, root, c)
	var results []trackerCorpusResult
	for _, step := range trackerCorpusSteps(c) {
		results = append(results, trackerCorpusRunStep(t, bin, root, repo, c, step))
	}
	return ledgerDir, results
}

func trackerCorpusStr(m map[string]any, key string) (string, bool) {
	s, ok := m[key].(string)
	return s, ok
}

// trackerCorpusCheck returns every mismatch between a verdict and its pin.
func trackerCorpusCheck(res trackerCorpusResult, want trackerCorpusExpect) []string {
	var bad []string
	if res.code != want.Exit {
		bad = append(bad, fmt.Sprintf("exit = %d, want %d (stderr: %s)", res.code, want.Exit, res.stderr))
	}
	if want.StdoutJSON != nil && !*want.StdoutJSON {
		// A failed write emits no stdout JSON at all.
		if res.stdout != "" {
			bad = append(bad, "a failed write must print no verdict JSON")
		}
		return bad
	}
	p := res.payload
	if want.Write != nil {
		side, _ := p["write"].(map[string]any)
		if got, ok := trackerCorpusStr(side, "kind"); !ok || got != want.Write.Kind {
			bad = append(bad, fmt.Sprintf("write.kind = %v, want %q", side["kind"], want.Write.Kind))
		}
		if got, ok := side["applied"].(bool); !ok || got != want.Write.Applied {
			bad = append(bad, fmt.Sprintf("write.applied = %v, want %v", side["applied"], want.Write.Applied))
		}
		if got, ok := trackerCorpusStr(side, "reason"); !ok || got != want.Write.Reason {
			bad = append(bad, fmt.Sprintf("write.reason = %v, want %q", side["reason"], want.Write.Reason))
		}
	}
	if got, ok := trackerCorpusStr(p, "decision"); !ok || got != want.Decision {
		bad = append(bad, fmt.Sprintf("decision = %v, want %q", p["decision"], want.Decision))
	}
	if got, ok := trackerCorpusStr(p, "reason"); !ok || got != want.Reason {
		bad = append(bad, fmt.Sprintf("reason = %v, want %q", p["reason"], want.Reason))
	}
	if active, _ := p["active"].(bool); active != want.Active {
		bad = append(bad, fmt.Sprintf("active = %v, want %v", p["active"], want.Active))
	}
	if hasConflict := p["conflict"] != nil; hasConflict != want.Conflict {
		bad = append(bad, fmt.Sprintf("conflict = %v, want present=%v", p["conflict"], want.Conflict))
	}
	doctor, _ := p["doctor"].(map[string]any)
	if got, ok := trackerCorpusStr(doctor, "severity"); !ok || got != want.Doctor {
		bad = append(bad, fmt.Sprintf("doctor.severity = %v, want %q", doctor["severity"], want.Doctor))
	}
	if got, ok := trackerCorpusStr(p, "capability"); !ok || got != "tracker" {
		bad = append(bad, fmt.Sprintf("capability = %v, want tracker", p["capability"]))
	}
	return bad
}

// trackerCorpusSections returns the (worktree, tracker) rows of the ledger file in
// whatever shape it is: a v2 file has one section per capability, a v1 predecessor
// carries the same rows for both.
func trackerCorpusSections(t *testing.T, ledgerDir string) (worktree, tracker []map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ledgerDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	rows := func(v any) []map[string]any {
		section, _ := v.(map[string]any)
		list, _ := section["items"].([]any)
		var out []map[string]any
		for _, e := range list {
			m, _ := e.(map[string]any)
			out = append(out, m)
		}
		return out
	}
	if v, _ := data["v"].(float64); v == 2 {
		return rows(data["worktree"]), rows(data["tracker"])
	}
	all := rows(data)
	return all, all
}

// trackerCorpusAssertStorePin pins store-level invariants the verdict JSON cannot
// express: lifecycle (status) in the worktree section, the record in the tracker
// section, joined by id.
func trackerCorpusAssertStorePin(t *testing.T, ledgerDir string, pin trackerCorpusPin) {
	t.Helper()
	worktree, tracker := trackerCorpusSections(t, ledgerDir)
	if len(tracker) != pin.Items {
		t.Errorf("tracker rows = %d, want %d: %v", len(tracker), pin.Items, tracker)
	}
	ids := map[any]bool{}
	var exemptions, changes []string
	for _, row := range tracker {
		ids[row["id"]] = true
		e, _ := row["exemption"].(string)
		exemptions = append(exemptions, e)
		ident, _ := row["identity"].(map[string]any)
		c, _ := ident["change"].(string)
		changes = append(changes, c)
	}
	if len(ids) != pin.UniqueIDs {
		t.Errorf("unique item ids = %d, want %d: %v", len(ids), pin.UniqueIDs, tracker)
	}
	open := 0
	for _, row := range worktree {
		if row["status"] == "open" {
			open++
		}
	}
	if open != pin.OpenItems {
		t.Errorf("open worktree items = %d, want %d", open, pin.OpenItems)
	}
	if pin.Exemption != nil && !trackerCorpusContains(exemptions, *pin.Exemption) {
		t.Errorf("exemption %q not in %q", *pin.Exemption, exemptions)
	}
	if pin.Change != nil && !trackerCorpusContains(changes, *pin.Change) {
		t.Errorf("change %q not in %q", *pin.Change, changes)
	}
}

func trackerCorpusContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// trackerCorpusNormalize replaces clock-derived values (RFC3339 stamps and the
// item id, a digest of identity + opened-at) so two fresh runs compare equal.
func trackerCorpusNormalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = trackerCorpusNormalize(e)
		}
		if item, ok := out["item"].(map[string]any); ok {
			if _, isStr := item["id"].(string); isStr {
				item["id"] = "<item-id>"
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = trackerCorpusNormalize(e)
		}
		return out
	case string:
		if trackerCorpusStampRE.MatchString(x) {
			return "<stamp>"
		}
	}
	return v
}

func TestTrackerLedgerCorpusEveryVerdictMatchesItsPin(t *testing.T) {
	bin := trackerCorpusBinary(t)
	verdicts, _, _ := trackerCorpusLoad(t)
	base := t.TempDir()
	for _, f := range verdicts {
		t.Run(f.name, func(t *testing.T) {
			root := filepath.Join(base, strings.TrimSuffix(f.name, ".json"))
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			ledgerDir, results := trackerCorpusRunCase(t, bin, root, f.c)
			for i, res := range results {
				for _, msg := range trackerCorpusCheck(res, res.step.Expected) {
					t.Errorf("step %d: %s", i+1, msg)
				}
			}
			if f.c.StorePin != nil {
				trackerCorpusAssertStorePin(t, ledgerDir, *f.c.StorePin)
			}
		})
	}
}

func TestTrackerLedgerCorpusNoStoreResidueAndNoUnexpectedLedgerFiles(t *testing.T) {
	bin := trackerCorpusBinary(t)
	verdicts, _, _ := trackerCorpusLoad(t)
	base := t.TempDir()
	for _, f := range verdicts {
		t.Run(f.name, func(t *testing.T) {
			root := filepath.Join(base, "residue-"+strings.TrimSuffix(f.name, ".json"))
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			ledgerDir, _ := trackerCorpusRunCase(t, bin, root, f.c)
			for _, d := range []struct {
				dir     string
				allowed map[string]bool
			}{
				{ledgerDir, trackerCorpusLedgerAllowed},
				{filepath.Join(filepath.Dir(ledgerDir), "ledgers"), trackerCorpusLedgersAllowed},
			} {
				entries, err := os.ReadDir(d.dir)
				if err != nil {
					continue
				}
				for _, e := range entries {
					if !d.allowed[e.Name()] {
						t.Errorf("unexpected ledger file %s in %s", e.Name(), d.dir)
					}
				}
			}
		})
	}
}

func TestTrackerLedgerCorpusIsStableAcrossTwoFreshRuns(t *testing.T) {
	bin := trackerCorpusBinary(t)
	verdicts, _, _ := trackerCorpusLoad(t)
	base := t.TempDir()
	for _, f := range verdicts {
		t.Run(f.name, func(t *testing.T) {
			var outputs [2][]any
			for run := 0; run < 2; run++ {
				// Same absolute fixture path both times so identity.common_dir and
				// key match; only stamps and item ids are normalized.
				root := filepath.Join(base, "stable-"+strings.TrimSuffix(f.name, ".json"))
				if run == 1 {
					if err := os.RemoveAll(root); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Mkdir(root, 0o755); err != nil {
					t.Fatal(err)
				}
				_, results := trackerCorpusRunCase(t, bin, root, f.c)
				for _, res := range results {
					var payload any
					if res.hasJSON {
						payload = trackerCorpusNormalize(res.payload)
					}
					outputs[run] = append(outputs[run], payload)
				}
			}
			if !reflect.DeepEqual(outputs[0], outputs[1]) {
				t.Fatalf("two fresh runs differ:\n%v\n%v", outputs[0], outputs[1])
			}
		})
	}
}

// TestTrackerLedgerCorpusRejectsADivergentPin is the mutation guard: the pinned
// expectations run against a deliberately wrong decision must fail, so a runner
// that silently allows everything cannot pass this suite.
func TestTrackerLedgerCorpusRejectsADivergentPin(t *testing.T) {
	bin := trackerCorpusBinary(t)
	verdicts, _, _ := trackerCorpusLoad(t)
	if len(verdicts) == 0 {
		t.Fatal("no verdict case")
	}
	root := filepath.Join(t.TempDir(), "mutation")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	_, results := trackerCorpusRunCase(t, bin, root, verdicts[0].c)
	res := results[0]
	if bad := trackerCorpusCheck(res, res.step.Expected); len(bad) != 0 {
		t.Fatalf("the genuine pin must hold before it is mutated: %v", bad)
	}
	wrong := res.step.Expected
	wrong.Decision = "allow"
	if res.step.Expected.Decision == "allow" {
		wrong.Decision = "block"
	}
	if len(trackerCorpusCheck(res, wrong)) == 0 {
		t.Fatalf("a divergent decision %q passed the pin check", wrong.Decision)
	}
}

func TestTrackerLedgerCorpusCoversEveryDesignRow(t *testing.T) {
	_, _, all := trackerCorpusLoad(t)
	for _, r := range trackerCorpusDesignRows {
		t.Run(r.row, func(t *testing.T) {
			var matching []trackerCorpusFile
			for _, f := range all {
				if strings.HasPrefix(f.name, r.prefix) {
					matching = append(matching, f)
				}
			}
			if len(matching) != 1 {
				t.Fatalf("%s: expected one %s* case, got %d", r.row, r.prefix, len(matching))
			}
			if !strings.Contains(matching[0].c.Label, r.needle) {
				t.Fatalf("%s: label %q lacks %q", r.row, matching[0].c.Label, r.needle)
			}
		})
	}
}

// trackerCorpusEnv is the process environment minus drop, plus add.
func trackerCorpusEnv(drop []string, add ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		skip := false
		for _, d := range drop {
			if strings.HasPrefix(kv, d+"=") {
				skip = true
			}
		}
		if !skip {
			env = append(env, kv)
		}
	}
	return append(env, add...)
}

func TestTrackerLedgerCorpusBridgeRowsFailOpenAndNeverBlockOpenspec(t *testing.T) {
	bin := trackerCorpusBinary(t)
	_, bridges, _ := trackerCorpusLoad(t)
	base := t.TempDir()
	for _, f := range bridges {
		c := f.c
		t.Run(f.name, func(t *testing.T) {
			root := filepath.Join(base, "bridge-"+strings.TrimSuffix(f.name, ".json"))
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			repo := filepath.Join(root, "repo")
			trackerCorpusInitRepo(t, repo)
			mode := c.LedgerMode
			if mode == "" {
				mode = "always"
			}
			trackerCorpusWrite(t, filepath.Join(repo, "ai-specs", "ai-specs.toml"), []byte(
				"[project]\nname = 'bridge'\n\n"+
					"[recipes.trello-mcp-workflow]\nenabled = true\n"+
					"[recipes.trello-mcp-workflow.config]\n"+
					fmt.Sprintf("ledger_mode = %q\n", mode)))
			stubLog := filepath.Join(root, "stub.log")
			change := filepath.Join(repo, "openspec", "changes", "fixture-change")
			trackerCorpusWrite(t, filepath.Join(change, "tasks.md"), []byte("# tasks\n"))

			var env []string
			var target string
			if c.Scenario == "missing-binary" {
				env = trackerCorpusEnv([]string{"TRACKER_LEDGER_MODE", "WORKTREE_GATE_BIN"},
					"AI_SPECS_HOME="+filepath.Join(root, "cold-home"))
				target = filepath.Join(repo, "src", "app.py")
				trackerCorpusWrite(t, target, []byte("x\n"))
			} else {
				stub := filepath.Join(root, "blocking-gate.sh")
				trackerCorpusWrite(t, stub, []byte("#!/usr/bin/env bash\nprintf \"called\\n\" >> \"$STUB_LOG\"\nexit 2\n"))
				if err := os.Chmod(stub, 0o755); err != nil {
					t.Fatal(err)
				}
				env = trackerCorpusEnv([]string{"TRACKER_LEDGER_MODE"}, "WORKTREE_GATE_BIN="+stub, "STUB_LOG="+stubLog)
				target = filepath.Join(change, "tasks.md")
			}
			event, _ := json.Marshal(map[string]any{
				"event": "pre-tool-use", "tool_name": "Write",
				"tool_input": map[string]any{"file_path": target}, "cwd": repo,
			})
			cmd := exec.Command(bin, "plan-build-gate")
			cmd.Stdin = bytes.NewReader(event)
			cmd.Env = env
			var errOut strings.Builder
			cmd.Stderr = &errOut
			code := 0
			if err := cmd.Run(); err != nil {
				ee, ok := err.(*exec.ExitError)
				if !ok {
					t.Fatal(err)
				}
				code = ee.ExitCode()
			}
			if code != c.ExpectedExit {
				t.Fatalf("%s: exit = %d, want %d: %s", c.Label, code, c.ExpectedExit, errOut.String())
			}
			if c.Scenario == "openspec-path" {
				if _, err := os.Stat(stubLog); err == nil {
					t.Fatal("openspec/** must exit before the ledger binary is invoked")
				}
			}
		})
	}
}
