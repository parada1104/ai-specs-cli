package migrate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func manifest(mode string) string {
	return "[project]\nname = \"fx\"\n\n[recipes.plan-build-flow]\nenabled = true\n[recipes.plan-build-flow.config]\nmode = \"" + mode + "\"\n"
}

// fixture writes files into a fresh committed Git repository.
func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "fixture")
	return root
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func assertAbsent(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
		t.Fatalf("%s must not exist", rel)
	}
}

const legacyDelta = "# Engine\n\n## Purpose\n\nRuns levels.\n\n## Requirements\n\n### Requirement: Tap verb\n\nThe engine SHALL accept a tap.\n\n#### Scenario: tap\n\n- WHEN tapped\n- THEN solved\n"

const legacyTasks = "# Tasks: Levels\n\n## Slice 1\n\n### 1.1 Engine\n\n- [x] write engine\n- [ ] wire scene\n"

func sddLegacy() map[string]string {
	return map[string]string{
		"ai-specs/ai-specs.toml":                             manifest("openspec"),
		"openspec/config.yaml":                               "schema: spec-driven\ncontext: |\n  tracker: trello\n",
		"openspec/specs/engine/spec.md":                      "# Engine\n\n## Requirements\n\n### Requirement: Old\n\nText.\n",
		"openspec/changes/archive/2026-01-02-first/tasks.md": "# Tasks\n\n- [x] done\n",
		"openspec/changes/levels/proposal.md":                "# Proposal: Levels\n\n## Intent\n\nRedesign levels.\n",
		"openspec/changes/levels/design.md":                  "# Design: Levels\n\n## Technical Approach\n\nData driven.\n",
		"openspec/changes/levels/tasks.md":                   legacyTasks,
		"openspec/changes/levels/apply-progress.md":          "# Progress\n\nSlice 1 done.\n",
		"openspec/changes/levels/specs/engine/spec.md":       legacyDelta,
		"src/app.go": "package app\n",
	}
}

var legacyAnswers = map[string]string{
	"config:openspec/config.yaml":              "inventory",
	"delta-format:levels/specs/engine/spec.md": "added",
	"proposal:levels/proposal.md":              "embed",
	"extra:levels/apply-progress.md":           "embed",
}

func TestToOddMapsALegacyChange(t *testing.T) {
	root := fixture(t, sddLegacy())
	report, err := Run(root, ToOdd, true, legacyAnswers)
	if err != nil {
		t.Fatalf("apply: %v (%+v)", err, report)
	}
	if report.Status != StatusApplied || report.Pending != 0 {
		t.Fatalf("status %s pending %d", report.Status, report.Pending)
	}
	delta := read(t, root, "odd/changes/levels/specs/engine/spec.md")
	if !strings.Contains(delta, "\n## ADDED Requirements\n") || strings.Contains(delta, "\n## Requirements\n") {
		t.Fatalf("delta not normalized:\n%s", delta)
	}
	plan := read(t, root, "odd/tasks/levels.md")
	for _, want := range []string{"## Specs", "- S1 `engine` Requirement: Tap verb", "## Tasks", "### Slice 1", "#### 1.1 Engine", "- [x] write engine", "- [ ] wire scene", "## Design", "### Technical Approach", "## Migrated from OpenSpec", "### proposal.md", "Redesign levels.", "### apply-progress.md", "## Log"} {
		if !strings.Contains(plan, want) {
			t.Errorf("plan lacks %q:\n%s", want, plan)
		}
	}
	if strings.Index(plan, "## Log") < strings.Index(plan, "## Migrated from OpenSpec") {
		t.Errorf("## Log must stay last")
	}
	if got := read(t, root, "odd/specs/engine/spec.md"); got != sddLegacy()["openspec/specs/engine/spec.md"] {
		t.Errorf("canonical spec changed: %q", got)
	}
	if got := read(t, root, "odd/changes/archive/2026-01-02-first/tasks.md"); got != "# Tasks\n\n- [x] done\n" {
		t.Errorf("archive changed: %q", got)
	}
	if !strings.Contains(read(t, root, "odd/openspec-config.md"), "tracker: trello") {
		t.Errorf("config inventory lost")
	}
	if !strings.Contains(read(t, root, "ai-specs/ai-specs.toml"), "mode = \"odd\"") {
		t.Errorf("mode not flipped")
	}
	assertAbsent(t, root, "openspec")
	if read(t, root, "src/app.go") != "package app\n" {
		t.Errorf("product file touched")
	}
	if report.Backup == "" || read(t, report.Backup, "openspec/changes/levels/tasks.md") != legacyTasks || !strings.Contains(read(t, report.Backup, "ai-specs.toml"), "mode = \"openspec\"") {
		t.Fatalf("backup incomplete at %q", report.Backup)
	}
	for _, w := range report.Warnings {
		if strings.Contains(w, "R-a") {
			t.Errorf("a pure canonical move needs no R-a warning (R-a pairs it since #760): %s", w)
		}
	}
	if phase(plan) != phase(legacyTasks) {
		t.Errorf("phase changed: %s vs %s", phase(plan), phase(legacyTasks))
	}
}

func TestPendingQuestionBlocksApply(t *testing.T) {
	root := fixture(t, sddLegacy())
	before := read(t, root, "ai-specs/ai-specs.toml")
	report, err := Run(root, ToOdd, true, nil)
	if !errors.Is(err, ErrPending) {
		t.Fatalf("want ErrPending, got %v", err)
	}
	if report.Status != StatusNeedAnswers || report.Pending != 4 {
		t.Fatalf("status %s pending %d: %+v", report.Status, report.Pending, report.Questions)
	}
	for _, q := range report.Questions {
		if q.ID == "" || q.Context == "" || len(q.Options) < 2 || q.Recommended == "" || q.Answer != "" {
			t.Errorf("malformed question %+v", q)
		}
	}
	if s := git(t, root, "status", "--porcelain"); s != "" {
		t.Fatalf("pending apply wrote files:\n%s", s)
	}
	if read(t, root, "ai-specs/ai-specs.toml") != before {
		t.Fatal("manifest changed")
	}
	// One answer missing is still pending.
	partial := map[string]string{}
	for k, v := range legacyAnswers {
		partial[k] = v
	}
	delete(partial, "proposal:levels/proposal.md")
	if _, err := Run(root, ToOdd, true, partial); !errors.Is(err, ErrPending) {
		t.Fatalf("partial answers must stay pending, got %v", err)
	}
}

func TestDryRunWritesNothingAndPreviewsRecommendation(t *testing.T) {
	root := fixture(t, sddLegacy())
	report, err := Run(root, ToOdd, false, nil)
	if err != nil || report.Status != StatusNeedAnswers {
		t.Fatalf("dry run: %v %s", err, report.Status)
	}
	if s := git(t, root, "status", "--porcelain"); s != "" {
		t.Fatalf("dry run wrote:\n%s", s)
	}
	found := false
	for _, a := range report.Actions {
		if a.Op == "plan" && a.To == "odd/tasks/levels.md" {
			found = strings.Contains(a.Note, "1/2 done")
		}
	}
	if !found {
		t.Errorf("plan action with phase missing: %+v", report.Actions)
	}
}

func TestIdempotentAfterApply(t *testing.T) {
	root := fixture(t, sddLegacy())
	if _, err := Run(root, ToOdd, true, legacyAnswers); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "migrated")
	report, err := Run(root, ToOdd, true, nil)
	if err != nil || report.Status != StatusNothingToDo {
		t.Fatalf("rerun: %v %s", err, report.Status)
	}
	if s := git(t, root, "status", "--porcelain"); s != "" {
		t.Fatalf("rerun changed files:\n%s", s)
	}
}

const modernPlan = "# levels\n\nOne header line.\n\n## Specs\n\n- S1 \"tap solves\"\n\n## Tasks\n\n- [x] T1 engine\n- [ ] T2 scene\n\n## Log\n\n- L1 \"redesign the levels\"\n"

func TestRoundTripKeepsAModernChange(t *testing.T) {
	files := map[string]string{
		"ai-specs/ai-specs.toml":                       manifest("openspec"),
		"openspec/specs/engine/spec.md":                "# Engine\n\n## Requirements\n\n### Requirement: Old\n\nText.\n",
		"openspec/changes/levels/tasks.md":             modernPlan,
		"openspec/changes/levels/design.md":            "# Design: Levels\n\n## Technical Approach\n\nData driven.\n\n### Detail\n\nMore.\n",
		"openspec/changes/levels/proposal.md":          "# Proposal: Levels\n\n## Intent\n\nRedesign.\n",
		"openspec/changes/levels/specs/engine/spec.md": "# Delta\n\n## ADDED Requirements\n\n### Requirement: Tap\n\nSHALL tap.\n\n## MODIFIED Requirements\n\n### Requirement: Old\n\nNew text.\n",
	}
	root := fixture(t, files)
	if _, err := Run(root, ToOdd, true, map[string]string{"proposal:levels/proposal.md": "embed"}); err != nil {
		t.Fatal(err)
	}
	plan := read(t, root, "odd/tasks/levels.md")
	if !strings.HasPrefix(plan, "# levels\n\nOne header line.\n\n## Specs") || !strings.HasSuffix(plan, "## Log\n\n- L1 \"redesign the levels\"\n") {
		t.Fatalf("modern plan not kept as the ODD plan:\n%s", plan)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "odd")

	report, err := Run(root, ToSDD, true, nil)
	if err != nil {
		t.Fatalf("back to sdd: %v %+v", err, report.Questions)
	}
	for rel, want := range files {
		if rel == "ai-specs/ai-specs.toml" {
			continue
		}
		if got := read(t, root, rel); got != want {
			t.Errorf("%s differs after the round trip:\n--- got\n%s\n--- want\n%s", rel, got, want)
		}
	}
	if !strings.Contains(read(t, root, "ai-specs/ai-specs.toml"), "mode = \"openspec\"") {
		t.Error("mode not restored")
	}
	assertAbsent(t, root, "odd")
}

func TestToSDDGeneratesMarkedSkeletons(t *testing.T) {
	root := fixture(t, map[string]string{
		"ai-specs/ai-specs.toml":                             manifest("odd"),
		"odd/tasks/feat.md":                                  modernPlan,
		"odd/changes/feat/specs/engine/spec.md":              "## ADDED Requirements\n\n### Requirement: Tap\n\nSHALL tap.\n",
		"odd/tasks/old.md":                                   "# old\n\n## Tasks\n\n- [x] done\n",
		"odd/tasks/wip.md":                                   "# wip\n\n## Tasks\n\n- [ ] open\n",
		"odd/changes/archive/2026-01-01-shipped/archived.md": "# archived: shipped\n",
		"odd/tasks/shipped.md":                               "# shipped\n\n## Tasks\n\n- [x] t\n",
	})
	report, err := Run(root, ToSDD, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := map[string]string{}
	for _, q := range report.Questions {
		rec[q.ID] = q.Recommended
	}
	if rec["orphan-plan:old"] != "history" || rec["orphan-plan:wip"] != "active" || len(rec) != 2 {
		t.Fatalf("orphan-plan questions: %v", rec)
	}
	if _, err := Run(root, ToSDD, true, map[string]string{"orphan-plan:*": "history", "orphan-plan:wip": "active"}); err != nil {
		t.Fatal(err)
	}
	if read(t, root, "openspec/changes/feat/tasks.md") != modernPlan {
		t.Error("tasks.md must carry the plan")
	}
	if !strings.Contains(read(t, root, "openspec/changes/feat/specs/engine/spec.md"), "## ADDED Requirements") {
		t.Error("delta operation must stay readable by the promoter")
	}
	for _, rel := range []string{"openspec/changes/feat/proposal.md", "openspec/changes/feat/design.md", "openspec/changes/wip/proposal.md"} {
		body := read(t, root, rel)
		if !strings.Contains(body, skeletonMarker) || !strings.Contains(body, "must write it") {
			t.Errorf("%s is not a marked skeleton:\n%s", rel, body)
		}
	}
	if read(t, root, "openspec/odd-plans/old.md") != "# old\n\n## Tasks\n\n- [x] done\n" {
		t.Error("finished orphan plan not kept as history")
	}
	if read(t, root, "openspec/changes/archive/2026-01-01-shipped/tasks.md") != "# shipped\n\n## Tasks\n\n- [x] t\n" {
		t.Error("archived plan not kept with its archive entry")
	}
	warned := 0
	for _, w := range report.Warnings {
		if strings.Contains(w, "skeleton") {
			warned++
		}
	}
	if warned == 0 {
		t.Error("skeletons must be reported as warnings")
	}
}

func TestRefusals(t *testing.T) {
	t.Run("mode mismatch", func(t *testing.T) {
		files := sddLegacy()
		files["odd/tasks/x.md"] = "# x\n"
		root := fixture(t, files)
		_, err := Run(root, ToSDD, false, nil)
		var refusal *RefusalError
		if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "does not match the requested source") {
			t.Fatalf("got %v", err)
		}
		// Already in the target layout with nothing in the source tree.
		clean := fixture(t, sddLegacy())
		report, err := Run(clean, ToSDD, true, nil)
		if err != nil || report.Status != StatusNothingToDo {
			t.Fatalf("got %v %s", err, report.Status)
		}
	})
	t.Run("uncommitted changes", func(t *testing.T) {
		root := fixture(t, sddLegacy())
		if err := os.WriteFile(filepath.Join(root, "openspec/changes/levels/tasks.md"), []byte("edited\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Run(root, ToOdd, true, legacyAnswers)
		if err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("multi-repo topology", func(t *testing.T) {
		files := sddLegacy()
		files["ai-specs/ai-specs.toml"] = strings.Replace(manifest("openspec"), "name = \"fx\"", "name = \"fx\"\nsubrepos = [\"api\"]", 1)
		root := fixture(t, files)
		_, err := Run(root, ToOdd, false, nil)
		if err == nil || !strings.Contains(err.Error(), "multi-repo") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("conflict aborts by answer", func(t *testing.T) {
		files := sddLegacy()
		files["odd/tasks/levels.md"] = "# levels\n\nan existing plan\n"
		root := fixture(t, files)
		report, err := Run(root, ToOdd, false, legacyAnswers)
		if err != nil {
			t.Fatal(err)
		}
		var conflict *Question
		for i := range report.Questions {
			if report.Questions[i].ID == "conflict:odd/tasks/levels.md" {
				conflict = &report.Questions[i]
			}
		}
		if conflict == nil || conflict.Recommended != OptionAbort {
			t.Fatalf("conflict question: %+v", conflict)
		}
		answers := map[string]string{"conflict:odd/tasks/levels.md": OptionAbort}
		for k, v := range legacyAnswers {
			answers[k] = v
		}
		_, err = Run(root, ToOdd, true, answers)
		var refusal *RefusalError
		if !errors.As(err, &refusal) || git(t, root, "status", "--porcelain") != "" {
			t.Fatalf("abort must refuse and write nothing: %v", err)
		}
	})
	t.Run("answer to no question", func(t *testing.T) {
		root := fixture(t, sddLegacy())
		_, err := Run(root, ToOdd, false, map[string]string{"proposal:nope/proposal.md": "embed"})
		var answerErr *AnswerError
		if !errors.As(err, &answerErr) {
			t.Fatalf("got %v", err)
		}
		_, err = Run(root, ToOdd, false, map[string]string{"proposal:levels/proposal.md": "shred"})
		if !errors.As(err, &answerErr) || !strings.Contains(err.Error(), "one of embed, file") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestConflictWithBridgedPlanRecommendsMerge(t *testing.T) {
	files := map[string]string{
		"ai-specs/ai-specs.toml":           "[project]\nname = \"fx\"\n",
		"openspec/changes/bridge/tasks.md": "# Bridge\n\n- Authoritative task file: `odd/tasks/bridge.md`\n",
		"odd/tasks/bridge.md":              "# bridge\n\n## Tasks\n\n- [x] T1\n\n## Log\n\n- L1 \"x\"\n",
	}
	root := fixture(t, files)
	report, err := Run(root, ToOdd, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, q := range report.Questions {
		got[q.ID] = q.Recommended
	}
	if got["conflict:odd/tasks/bridge.md"] != "merge" || got["manifest:plan-build-flow"] != "declare" {
		t.Fatalf("recommendations: %v", got)
	}
	if _, err := Run(root, ToOdd, true, map[string]string{"conflict:odd/tasks/bridge.md": "merge", "manifest:plan-build-flow": "declare"}); err != nil {
		t.Fatal(err)
	}
	plan := read(t, root, "odd/tasks/bridge.md")
	if !strings.HasPrefix(plan, "# bridge\n\n## Tasks\n\n- [x] T1\n") || !strings.Contains(plan, "Authoritative task file") || !strings.HasSuffix(plan, "## Log\n\n- L1 \"x\"\n") {
		t.Fatalf("merge:\n%s", plan)
	}
	toml := read(t, root, "ai-specs/ai-specs.toml")
	if !strings.HasPrefix(toml, "[project]\nname = \"fx\"\n") || !strings.Contains(toml, "[recipes.plan-build-flow]\nenabled = true\n\n[recipes.plan-build-flow.config]\nmode = \"odd\"\n") {
		t.Fatalf("manifest:\n%s", toml)
	}
}

func TestSectionBodyRoundTrip(t *testing.T) {
	for _, content := range []string{
		"# Design: X\n\n## A\n\ntext\n\n```\n## not a heading\n```\n",
		"# T\n\n## A\n\n###### six\n",
		"no title\n\n## A\n",
		"# Only title\n",
	} {
		body, _ := toSectionBody("design.md", content)
		fallback := "# Design: x"
		want := content
		if !strings.HasPrefix(content, "# ") {
			want = fallback + "\n\n" + content
		}
		if got := fromSectionBody(body, fallback); got != want {
			t.Errorf("round trip of %q:\n got %q\nwant %q", content, got, want)
		}
	}
}

func TestBridgedChangeComesBackActiveAndVerbatim(t *testing.T) {
	bridge := "# Bridge\n\n- Authoritative task file: `odd/tasks/bridge.md`\n"
	files := map[string]string{
		"ai-specs/ai-specs.toml":           manifest("openspec"),
		"AGENTS.md":                        "- Only omit a card by writing openspec/changes/<slug>/tracker.none\n",
		"openspec/changes/bridge/tasks.md": bridge,
		"odd/tasks/bridge.md":              "# bridge\n\n## Tasks\n\n- [x] T1\n",
	}
	root := fixture(t, files)
	report, err := Run(root, ToOdd, true, map[string]string{"conflict:odd/tasks/bridge.md": "merge"})
	if err != nil {
		t.Fatal(err)
	}
	warned := false
	for _, w := range report.Warnings {
		warned = warned || strings.Contains(w, "AGENTS.md names openspec/changes/ 1 time(s)")
	}
	if !warned {
		t.Errorf("stale AGENTS.md not reported: %v", report.Warnings)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "odd")
	plan, err := Run(root, ToSDD, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Questions) != 1 || plan.Questions[0].ID != "orphan-plan:bridge" || plan.Questions[0].Recommended != "active" {
		t.Fatalf("questions: %+v", plan.Questions)
	}
	if _, err := Run(root, ToSDD, true, map[string]string{"orphan-plan:bridge": "active"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "openspec/changes/bridge/tasks.md"); got != bridge {
		t.Errorf("bridge tasks.md not restored verbatim: %q", got)
	}
	if got := read(t, root, "openspec/changes/bridge/odd-plan.md"); got != "# bridge\n\n## Tasks\n\n- [x] T1\n" {
		t.Errorf("ODD plan not kept beside it: %q", got)
	}
}

// Verifier B1: a proposal or design answered "file" must survive the round trip.
func TestRoundTripKeepsFilesAnsweredFile(t *testing.T) {
	root := fixture(t, map[string]string{
		"ai-specs/ai-specs.toml":                manifest("openspec"),
		"openspec/changes/c1/tasks.md":          "# c1\n\n## Specs\n\n- S1 x\n\n## Tasks\n\n- [ ] T1\n\n## Log\n\n- L1\n",
		"openspec/changes/c1/proposal.md":       "# Proposal: c1\n\nREAL INTENT.\n",
		"openspec/changes/c1/design.md":         "# Design: c1\n\n# Second H1\n\nREAL DESIGN.\n",
		"openspec/changes/c1/specs/eng/spec.md": "## ADDED Requirements\n\n### Requirement: B\n\nY.\n",
	})
	if _, err := Run(root, ToOdd, true, map[string]string{"proposal:c1/proposal.md": "file", "design:c1/design.md": "file"}); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "odd")
	if _, err := Run(root, ToSDD, true, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "openspec/changes/c1/proposal.md"); got != "# Proposal: c1\n\nREAL INTENT.\n" {
		t.Errorf("proposal lost: %q", got)
	}
	if got := read(t, root, "openspec/changes/c1/design.md"); got != "# Design: c1\n\n# Second H1\n\nREAL DESIGN.\n" {
		t.Errorf("design lost: %q", got)
	}
}

// Verifier B2: a plan's own ## Design plus a design.md must both survive.
func TestRoundTripKeepsNativeDesignSection(t *testing.T) {
	tasks := "# c1\n\n## Specs\n\n- S1 x\n\n## Tasks\n\n- [ ] T1\n\n## Design\n\nNATIVE.\n\n## Log\n\n- L1\n"
	root := fixture(t, map[string]string{
		"ai-specs/ai-specs.toml":                manifest("openspec"),
		"openspec/changes/c1/tasks.md":          tasks,
		"openspec/changes/c1/design.md":         "# Design: c1\n\nFILE.\n",
		"openspec/changes/c1/specs/eng/spec.md": "## ADDED Requirements\n\n### Requirement: B\n\nY.\n",
	})
	if _, err := Run(root, ToOdd, true, map[string]string{"design:c1/design.md": "embed"}); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "odd")
	if _, err := Run(root, ToSDD, true, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "openspec/changes/c1/design.md"); got != "# Design: c1\n\nFILE.\n" {
		t.Errorf("design.md: %q", got)
	}
	if got := read(t, root, "openspec/changes/c1/tasks.md"); got != tasks {
		t.Errorf("tasks.md lost its own ## Design:\n%s", got)
	}
}

func TestSymlinksAreRefused(t *testing.T) {
	t.Run("source tree is a symlink", func(t *testing.T) {
		files := sddLegacy()
		root := fixture(t, files)
		real := filepath.Join(t.TempDir(), "openspec")
		if err := os.Rename(filepath.Join(root, "openspec"), real); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(root, "openspec")); err != nil {
			t.Fatal(err)
		}
		git(t, root, "add", "-A")
		git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "link")
		_, err := Run(root, ToOdd, true, legacyAnswers)
		if err == nil || !strings.Contains(err.Error(), "openspec/ is a symlink") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("target path crosses a symlink", func(t *testing.T) {
		root := fixture(t, sddLegacy())
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "odd"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, "odd", "changes")); err != nil {
			t.Fatal(err)
		}
		git(t, root, "add", "-A")
		git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "link")
		_, err := Run(root, ToOdd, true, legacyAnswers)
		if err == nil || !strings.Contains(err.Error(), "never writes through a symlink") {
			t.Fatalf("got %v", err)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Fatalf("wrote outside the repository: %v", entries)
		}
	})
}

// Since #760 R-a pairs a deleted canonical spec with a byte-identical addition in
// the other tree; a spec the target already held is a deletion with no counterpart.
func TestCanonicalMoveWarnsOnlyForUnpairedDeletions(t *testing.T) {
	files := sddLegacy()
	files["odd/specs/engine/spec.md"] = files["openspec/specs/engine/spec.md"]
	root := fixture(t, files)
	report, err := Run(root, ToOdd, false, legacyAnswers)
	if err != nil {
		t.Fatal(err)
	}
	var notices []string
	for _, w := range report.Warnings {
		if strings.Contains(w, "R-a") {
			notices = append(notices, w)
		}
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "R-a: 1 canonical spec file(s) leave openspec/specs without a byte-identical addition") || !strings.Contains(notices[0], "odd/specs/engine/spec.md") {
		t.Fatalf("notices: %v", notices)
	}
}
