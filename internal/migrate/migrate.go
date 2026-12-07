// Package migrate moves a project's planning artifacts between the OpenSpec
// (SDD) layout and the ODD + plan-build-flow layout, in both directions
// (odd/tasks/migrate-sdd-odd.md S1-S6). The plan is computed in memory first;
// applying it moves the old tree into a backup under the Git common directory,
// writes the new tree and flips [recipes.plan-build-flow.config] mode. Nothing
// is deleted: the previous layout stays in the backup and in Git history.
package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ai-specs.dev/ai-specs/internal/planbuild"
)

// Targets accepted by --to.
const (
	ToOdd = "odd"
	ToSDD = "sdd"
)

// Report statuses.
const (
	StatusPlanned     = "planned"
	StatusApplied     = "applied"
	StatusNothingToDo = "nothing-to-do"
	StatusRefused     = "refused"
	StatusNeedAnswers = "needs-answers"
	// OptionAbort is the answer that stops the migration on purpose.
	OptionAbort = "abort"
)

// AnswerError is an answer that names no question or no option of it.
type AnswerError struct{ Reason string }

func (e *AnswerError) Error() string { return e.Reason }

// ErrPending is returned by --apply while questions have no explicit answer.
var ErrPending = errors.New("questions without an explicit answer: nothing was applied")

// Action is one planned effect, with repository-relative slash paths.
type Action struct {
	Op   string `json:"op"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Note string `json:"note,omitempty"`
}

// Option is one answer a question accepts.
type Option struct {
	ID     string `json:"id"`
	Effect string `json:"effect"`
}

// Question is a reconciliation point the migration will not decide alone
// (S11). The plan previews the recommended option, but --apply refuses while
// any question has no explicit answer.
type Question struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Context     string   `json:"context"`
	Options     []Option `json:"options"`
	Recommended string   `json:"recommended"`
	Answer      string   `json:"answer,omitempty"`
}

// Report is the whole outcome; the CLI prints it as text or JSON.
type Report struct {
	From      string     `json:"from"`
	To        string     `json:"to"`
	Root      string     `json:"root"`
	Apply     bool       `json:"apply"`
	Status    string     `json:"status"`
	Actions   []Action   `json:"actions"`
	Unmapped  []string   `json:"unmapped"`
	Warnings  []string   `json:"warnings"`
	Questions []Question `json:"questions"`
	Pending   int        `json:"pending"`
	Backup    string     `json:"backup,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// RefusalError marks a precondition the migration will not override.
type RefusalError struct{ Reason string }

func (e *RefusalError) Error() string { return e.Reason }

func refuse(format string, args ...any) error {
	return &RefusalError{Reason: fmt.Sprintf(format, args...)}
}

// layout names the two planning trees by their mode.
type layout struct {
	name string // "sdd" or "odd"
	mode string // plan-build-flow mode value
	dir  string // top-level planning directory
}

var (
	sddLayout = layout{name: ToSDD, mode: planbuild.ModeOpenspec, dir: "openspec"}
	oddLayout = layout{name: ToOdd, mode: planbuild.ModeOdd, dir: "odd"}
)

// plan is the computed migration before any write.
type plan struct {
	files   map[string][]byte // target rel path -> content
	order   []string
	actions []Action
	report  *Report
	answers map[string]string
	used    map[string]bool
	aborted []string
	// sources keeps, per generated plan, the OpenSpec change files it came
	// from, so a conflict with an existing ODD plan can merge them verbatim.
	sources map[string][]namedFile
	// readErr is the first source file that could not be read: an unreadable
	// file must refuse the migration, never become an empty copy.
	readErr error
}

func (p *plan) read(base, rel string) []byte {
	data, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil && p.readErr == nil {
		p.readErr = refuse("cannot read %s: %v; nothing was written", filepath.Join(base, filepath.FromSlash(rel)), err)
	}
	return data
}

type namedFile struct {
	name    string
	content string
}

// ask records a question and returns the option the plan follows: the explicit
// answer, else the recommendation (previewed, never applied while pending).
// An answer may name the exact id or the whole kind as "<kind>:*".
func (p *plan) ask(q Question) string {
	answer, ok := p.answers[q.ID]
	if ok {
		p.used[q.ID] = true
	} else if a, kindOK := p.answers[q.Kind+":*"]; kindOK && hasOption(q, a) {
		answer, ok = a, true
		p.used[q.Kind+":*"] = true
	}
	if ok {
		q.Answer = answer
	}
	p.report.Questions = append(p.report.Questions, q)
	if !ok {
		p.report.Pending++
		return q.Recommended
	}
	if answer == OptionAbort {
		p.aborted = append(p.aborted, q.ID)
	}
	return answer
}

func hasOption(q Question, id string) bool {
	for _, o := range q.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}

func (p *plan) add(rel string, content []byte) {
	if _, dup := p.files[rel]; !dup {
		p.order = append(p.order, rel)
	}
	p.files[rel] = content
}

func (p *plan) act(op, from, to, note string) {
	p.actions = append(p.actions, Action{Op: op, From: from, To: to, Note: note})
}

// Run plans the migration to `to` with the given explicit answers and, when
// apply is set and no question is pending, performs it. A refused precondition
// returns a *RefusalError, an answer naming nothing an *AnswerError, and
// pending questions under apply ErrPending; the report is filled either way.
func Run(root, to string, apply bool, answers map[string]string) (*Report, error) {
	report := &Report{To: to, Root: root, Apply: apply, Actions: []Action{}, Unmapped: []string{}, Warnings: []string{}, Questions: []Question{}}
	var src, dst layout
	switch to {
	case ToOdd:
		src, dst = sddLayout, oddLayout
	case ToSDD:
		src, dst = oddLayout, sddLayout
	default:
		return fail(report, fmt.Errorf("--to must be %q or %q, got %q", ToOdd, ToSDD, to))
	}
	report.From = src.name

	abs, err := filepath.Abs(root)
	if err != nil {
		return fail(report, err)
	}
	root = abs
	report.Root = root
	if err := preflight(root, src, dst); err != nil {
		if errors.Is(err, errNothingToDo) {
			report.Status = StatusNothingToDo
			return report, nil
		}
		return fail(report, err)
	}

	if answers == nil {
		answers = map[string]string{}
	}
	p := &plan{files: map[string][]byte{}, report: report, answers: answers, used: map[string]bool{}, sources: map[string][]namedFile{}}
	declare := false
	if !recipeDeclared(root) {
		choice := p.ask(Question{
			ID: "manifest:plan-build-flow", Kind: "manifest",
			Context: fmt.Sprintf("%s does not declare [recipes.%s]; the mode resolves %q by inference. The migration needs the mode declared.", planbuild.ManifestRelPath, planbuild.RecipeID, src.mode),
			Options: []Option{
				{ID: "declare", Effect: fmt.Sprintf("append [recipes.%s] enabled = true and its config mode = %q to the manifest", planbuild.RecipeID, dst.mode)},
				{ID: OptionAbort, Effect: "stop; declare the recipe by hand first"},
			},
			Recommended: "declare",
		})
		declare = choice == "declare"
	}
	if to == ToOdd {
		err = planToOdd(root, p)
	} else {
		err = planToSDD(root, p)
	}
	if err == nil {
		err = p.readErr
	}
	if err == nil {
		err = checkTargetPaths(root, p)
	}
	if err != nil {
		return fail(report, err)
	}
	reconcileConflicts(root, p)
	if err := checkAnswers(p); err != nil {
		report.Actions = p.actions
		return fail(report, err)
	}
	if isDir(filepath.Join(root, src.dir)) {
		p.act("backup", src.dir+"/", "", "moved whole into the backup directory, never deleted")
	}
	modeNote := fmt.Sprintf("[recipes.%s.config] mode = %q", planbuild.RecipeID, dst.mode)
	if declare {
		modeNote = fmt.Sprintf("declare [recipes.%s] enabled = true with config mode = %q", planbuild.RecipeID, dst.mode)
	}
	p.act("mode", planbuild.ManifestRelPath, "", modeNote)
	report.Actions = p.actions
	staleBrief(root, src, report)
	canonicalMoveNotice(src, p, report)
	if len(p.aborted) > 0 {
		return fail(report, refuse("aborted by the answer to %s; nothing was written", strings.Join(p.aborted, ", ")))
	}
	if !apply {
		report.Status = StatusPlanned
		if report.Pending > 0 {
			report.Status = StatusNeedAnswers
		}
		return report, nil
	}
	if report.Pending > 0 {
		report.Status = StatusNeedAnswers
		report.Error = fmt.Sprintf("%d question(s) without an explicit answer: nothing was applied; answer each with --answer <id>=<option>", report.Pending)
		return report, ErrPending
	}
	backup, err := applyPlan(root, src, dst, p, declare)
	report.Backup = backup
	if err != nil {
		return fail(report, err)
	}
	report.Status = StatusApplied
	return report, nil
}

// staleBrief warns when the root AGENTS.md, which sync preserves once the user
// edited it, still points agents at the source layout (S8).
func staleBrief(root string, src layout, report *Report) {
	data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		return
	}
	for _, tree := range []string{src.dir + "/changes/", src.dir + "/specs/"} {
		if n := strings.Count(string(data), tree); n > 0 {
			report.Warnings = append(report.Warnings, fmt.Sprintf("AGENTS.md names %s %d time(s); after the migration run `ai-specs sync` (or `ai-specs sync --adopt-brief` when sync preserves a user-edited AGENTS.md) or update it by hand", tree, n))
		}
	}
}

// canonicalMoveNotice warns about canonical specs that leave the source tree
// with no byte-identical addition in the target: R-a pairs a pure move between
// the canonical trees (PR #760) but still refutes a deletion with no
// counterpart, which is what a spec the target already held becomes.
func canonicalMoveNotice(src layout, p *plan, report *Report) {
	var unpaired []string
	for _, a := range report.Actions {
		if a.Op != "copy" || !strings.HasPrefix(a.From, src.dir+"/specs/") {
			continue
		}
		if _, written := p.files[a.To]; !written {
			unpaired = append(unpaired, a.To)
		}
	}
	if len(unpaired) == 0 {
		return
	}
	report.Warnings = append(report.Warnings, fmt.Sprintf("R-a: %d canonical spec file(s) leave %s/specs without a byte-identical addition in this branch's diff, because the target already holds them (%s); "+
		"`gates premerge` and `changes status/next` grade that as a canonical spec change without a delta. The migration does not fabricate a delta or an archive to silence the rule.",
		len(unpaired), src.dir, strings.Join(unpaired, ", ")))
}

// checkAnswers rejects an answer that names no asked question or an option the
// question does not offer: a typo must never be read as a decision.
func checkAnswers(p *plan) error {
	byID := map[string]Question{}
	kinds := map[string]bool{}
	for _, q := range p.report.Questions {
		byID[q.ID] = q
		kinds[q.Kind] = true
	}
	var ids []string
	for id := range p.answers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		answer := p.answers[id]
		if kind, ok := strings.CutSuffix(id, ":*"); ok {
			if !kinds[kind] {
				return &AnswerError{Reason: fmt.Sprintf("--answer %s: no question of kind %q was asked", id, kind)}
			}
			valid := false
			for _, q := range p.report.Questions {
				if q.Kind == kind && hasOption(q, answer) {
					valid = true
				}
			}
			if !valid {
				return &AnswerError{Reason: fmt.Sprintf("--answer %s=%s: no %s question offers option %q", id, answer, kind, answer)}
			}
			continue
		}
		q, ok := byID[id]
		if !ok {
			return &AnswerError{Reason: fmt.Sprintf("--answer %s: no such question in this plan", id)}
		}
		if !hasOption(q, answer) {
			var opts []string
			for _, o := range q.Options {
				opts = append(opts, o.ID)
			}
			return &AnswerError{Reason: fmt.Sprintf("--answer %s=%s: option must be one of %s", id, answer, strings.Join(opts, ", "))}
		}
	}
	return nil
}

func fail(report *Report, err error) (*Report, error) {
	report.Status = StatusRefused
	report.Error = err.Error()
	return report, err
}

var errNothingToDo = errors.New("nothing to do")

// preflight enforces S6: a git repository root, no multi-repo topology, the
// declared mode matching the source, and no uncommitted change on the paths
// the migration touches. A tree already in the target layout is nothing to do.
func preflight(root string, src, dst layout) error {
	if _, err := os.Stat(planbuild.ManifestPath(root)); err != nil {
		return refuse("not an ai-specs project: %s is missing under %s", planbuild.ManifestRelPath, root)
	}
	top, err := gitOut(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return refuse("%s is not inside a Git repository: the migration needs Git so the previous layout stays recoverable", root)
	}
	if !samePath(top, root) {
		return refuse("--root must be the repository root (%s), not a subdirectory", top)
	}
	if subs := planbuild.DeclaredSubrepos(root); len(subs) > 0 {
		return refuse("multi-repo topology ([project].subrepos = %v): the migration cannot split planning artifacts across repositories; migrate each repository on its own", subs)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitmodules")); err == nil {
		return refuse("multi-repo topology (.gitmodules present): the migration cannot split planning artifacts across submodules; migrate each repository on its own")
	}
	for _, dir := range []string{src.dir, dst.dir} {
		if info, err := os.Lstat(filepath.Join(root, dir)); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return refuse("%s/ is a symlink: the migration only moves a real directory tree", dir)
		}
	}
	mode := planbuild.ResolveRepo(root)
	srcFiles := countFiles(filepath.Join(root, src.dir))
	switch {
	case mode == dst.mode && srcFiles == 0:
		return errNothingToDo
	case mode == dst.mode:
		return refuse("project mode is already %q but %s/ still holds %d file(s): the tree is half-migrated; resolve it by hand (the mode does not match the requested source %s)", mode, src.dir, srcFiles, src.name)
	case mode != src.mode:
		return refuse("project mode is %q, which does not match the requested source %s (mode %q)", mode, src.name, src.mode)
	}

	status, err := gitOut(root, "status", "--porcelain", "--untracked-files=all", "--", src.dir, dst.dir, planbuild.ManifestRelPath)
	if err != nil {
		return refuse("git status failed: %v", err)
	}
	if strings.TrimSpace(status) != "" {
		return refuse("uncommitted changes in the paths the migration touches (%s/, %s/, %s); commit or stash them first:\n%s", src.dir, dst.dir, planbuild.ManifestRelPath, strings.TrimRight(status, "\n"))
	}
	return nil
}

var tableHeaderRe = regexp.MustCompile(`^\s*\[\s*recipes\.plan-build-flow(\.config)?\s*\]\s*(#.*)?$`)

func recipeDeclared(root string) bool {
	data, err := os.ReadFile(planbuild.ManifestPath(root))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if tableHeaderRe.MatchString(line) {
			return true
		}
	}
	return false
}

// ---- SDD -> ODD -------------------------------------------------------------

func planToOdd(root string, p *plan) error {
	base := filepath.Join(root, "openspec")
	files, err := listFiles(base)
	if err != nil {
		return err
	}
	changes := map[string][]string{} // slug -> files relative to the change folder
	var slugs []string
	for _, rel := range files {
		parts := strings.Split(rel, "/")
		switch {
		case parts[0] == "specs" || (parts[0] == "changes" && len(parts) > 2 && parts[1] == "archive"):
			p.add("odd/"+rel, p.read(base, rel))
			p.act("copy", "openspec/"+rel, "odd/"+rel, "")
		case parts[0] == "changes" && len(parts) > 2:
			slug := parts[1]
			if _, seen := changes[slug]; !seen {
				slugs = append(slugs, slug)
			}
			changes[slug] = append(changes[slug], strings.Join(parts[2:], "/"))
		case rel == "config.yaml":
			content := p.read(base, rel)
			doc := "# OpenSpec project config (migrated)\n\n" +
				"Kept verbatim by `ai-specs migrate --to odd`: ODD has no config.yaml. " +
				"`ai-specs migrate --to sdd` restores it from the block below.\n\n" +
				embedVerbatim(string(content), "yaml")
			to := "odd/openspec-config.md"
			options := []Option{{ID: "inventory", Effect: "keep it verbatim in odd/openspec-config.md; --to sdd restores it"}}
			if !exists(filepath.Join(root, "odd", "PROJECT-CONTEXT.md")) {
				options = append(options, Option{ID: "project-context", Effect: "keep it verbatim in a new odd/PROJECT-CONTEXT.md"})
			}
			options = append(options, Option{ID: "backup-only", Effect: "do not carry it; it stays only in the backup"})
			choice := p.ask(Question{
				ID: "config:openspec/config.yaml", Kind: "config",
				Context: "openspec/config.yaml has no ODD destination (odd mode reads no config.yaml; the tracker moves to [tracking] in the manifest). Its data must be relocated by a person.",
				Options: options, Recommended: "inventory",
			})
			if choice == "backup-only" {
				p.report.Unmapped = append(p.report.Unmapped, "openspec/config.yaml (kept only in the backup)")
				continue
			}
			if choice == "project-context" {
				to = "odd/PROJECT-CONTEXT.md"
			}
			p.add(to, []byte(doc))
			p.act("context", "openspec/config.yaml", to, "inventory kept verbatim; ODD has no config.yaml")
		default:
			carryUnmapped(p, "openspec/"+rel, "odd/"+rel, p.read(base, rel))
		}
	}
	for _, slug := range slugs {
		if err := changeToOdd(base, slug, changes[slug], p); err != nil {
			return err
		}
	}
	return nil
}

// carryUnmapped asks how to carry a file with no counterpart in the target mode.
func carryUnmapped(p *plan, from, to string, content []byte) {
	choice := p.ask(Question{
		ID: "unmapped:" + from, Kind: "unmapped",
		Context: from + " has no counterpart in the target layout.",
		Options: []Option{
			{ID: "copy", Effect: "copy it as is to " + to},
			{ID: "backup-only", Effect: "do not carry it; it stays only in the backup"},
		},
		Recommended: "copy",
	})
	if choice == "backup-only" {
		p.report.Unmapped = append(p.report.Unmapped, from+" (kept only in the backup)")
		return
	}
	p.add(to, content)
	p.act("copy", from, to, "no counterpart; kept at the same relative path")
	p.report.Unmapped = append(p.report.Unmapped, from+" -> "+to+" (copied as is)")
}

func dedupeFiles(files []namedFile) []namedFile {
	seen := map[string]bool{}
	var out []namedFile
	for _, f := range files {
		if !seen[f.name] {
			seen[f.name] = true
			out = append(out, f)
		}
	}
	return out
}

// migratedBody renders files verbatim for the ## Migrated from OpenSpec section.
func migratedBody(files []namedFile) string {
	var b strings.Builder
	b.WriteString("\nContent of the OpenSpec change with no direct ODD destination, kept verbatim. `ai-specs migrate --to sdd` restores each file.\n")
	for _, f := range files {
		b.WriteString("\n### " + f.name + "\n\n" + embedVerbatim(f.content, "markdown"))
	}
	b.WriteString("\n")
	return b.String()
}

// insertBeforeLog places sections before ## Log (kept last), else at the end.
func insertBeforeLog(sections, extras []section) []section {
	if i := findSection(sections, "Log"); i >= 0 {
		return append(sections[:i:i], append(extras, sections[i:]...)...)
	}
	return append(sections, extras...)
}

// fileOrEmbed asks where a change file without a plan section goes.
func fileOrEmbed(p *plan, kind, slug, name, why string) string {
	return p.ask(Question{
		ID: kind + ":" + slug + "/" + name, Kind: kind,
		Context: "openspec/changes/" + slug + "/" + name + " " + why,
		Options: []Option{
			{ID: "embed", Effect: "keep it verbatim under ## " + migratedSection + " in odd/tasks/" + slug + ".md; --to sdd restores it"},
			{ID: "file", Effect: "copy it as is to odd/changes/" + slug + "/" + name},
		},
		Recommended: "embed",
	})
}

func changeToOdd(base, slug string, files []string, p *plan) error {
	folder := filepath.Join(base, "changes", slug)
	src := "openspec/changes/" + slug + "/"
	var deltas, mdExtras []string
	var reqs []string
	for _, rel := range files {
		switch {
		case strings.HasPrefix(rel, "specs/"):
			deltas = append(deltas, rel)
		case rel == "proposal.md" || rel == "design.md" || rel == "tasks.md":
		case !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".md"):
			mdExtras = append(mdExtras, rel)
		default:
			to := "odd/changes/" + slug + "/" + rel
			p.add(to, p.read(folder, rel))
			p.act("copy", src+rel, to, "no ODD counterpart; kept beside the deltas")
			p.report.Unmapped = append(p.report.Unmapped, src+rel+" -> "+to+" (copied as is)")
		}
	}
	for _, rel := range deltas {
		content := p.read(folder, rel)
		to := "odd/changes/" + slug + "/" + rel
		if strings.HasSuffix(rel, ".md") {
			text := string(content)
			normalized, legacy := normalizeDelta(text)
			names := requirementNames(text)
			note := ""
			switch {
			case legacy:
				choice := p.ask(Question{
					ID: "delta-format:" + slug + "/" + rel, Kind: "delta-format",
					Context: src + rel + " uses the old bare `## Requirements` heading; the promoter reads only ADDED/MODIFIED/REMOVED, so as is it would promote nothing.",
					Options: []Option{
						{ID: "added", Effect: "rewrite the heading to `## ADDED Requirements` (every requirement is new)"},
						{ID: "keep", Effect: "copy it unchanged; the promoter will ignore it"},
					},
					Recommended: "added",
				})
				if choice == "added" {
					text = normalized
					note = "## Requirements -> ## ADDED Requirements"
				}
			case len(names) == 0 && !deltaSectionRe.MatchString(text):
				choice := p.ask(Question{
					ID: "delta-unclear:" + slug + "/" + rel, Kind: "delta-unclear",
					Context: src + rel + " sits under specs/ but has no requirement operation (no `## ADDED|MODIFIED|REMOVED Requirements`, no `### Requirement:`).",
					Options: []Option{
						{ID: "copy", Effect: "copy it as a delta file anyway"},
						{ID: "beside", Effect: "copy it to odd/changes/" + slug + "/notes/" + rel + ", out of the delta tree"},
					},
					Recommended: "copy",
				})
				if choice == "beside" {
					to = "odd/changes/" + slug + "/notes/" + rel
					p.add(to, content)
					p.act("copy", src+rel, to, "not a delta; kept beside the change")
					continue
				}
			}
			domain := strings.Split(rel, "/")[1]
			for _, name := range names {
				reqs = append(reqs, "`"+domain+"` Requirement: "+name)
			}
			p.add(to, []byte(text))
			p.act("delta", src+rel, to, note)
			continue
		}
		p.add(to, content)
		p.act("copy", src+rel, to, "")
	}

	read := func(name string) (string, bool) {
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return "", false
		}
		return string(data), true
	}
	tasks, hasTasks := read("tasks.md")
	design, hasDesign := read("design.md")
	proposal, hasProposal := read("proposal.md")
	if hasDesign && strings.Contains(design, skeletonMarker) {
		hasDesign = false
	}
	if hasProposal && strings.Contains(proposal, skeletonMarker) {
		hasProposal = false
	}

	var sections []section
	if hasTasks && hasSection(tasks, "Tasks") {
		// A plan-shaped tasks.md (## Specs/## Tasks/## Log) is already an ODD plan.
		sections = splitSections(tasks)
	} else {
		specs := derivedMarker + "\n\n"
		if len(reqs) == 0 {
			specs += "- No delta requirements in this change.\n"
		}
		for i, r := range reqs {
			specs += fmt.Sprintf("- S%d %s\n", i+1, r)
		}
		taskBody := "\nNo tasks.md existed in the OpenSpec change.\n\n"
		if hasTasks {
			var fellBack bool
			taskBody, fellBack = toSectionBody("tasks.md", tasks)
			if fellBack {
				p.report.Warnings = append(p.report.Warnings, src+"tasks.md kept verbatim in a fenced block under ## Tasks: its headings could not shift one level")
			}
		}
		sections = []section{
			{Body: "# " + slug + "\n\nMigrated from `" + src + "` by `ai-specs migrate --to odd`.\n\n"},
			{Title: "Specs", Body: "\n" + specs + "\n"},
			{Title: "Tasks", Body: taskBody},
			{Title: "Log", Body: "\n- L1 Migrated from `" + src + "` (OpenSpec tasks.md without a ## Tasks plan section); the original request was not recorded in OpenSpec. Its proposal, if any, is kept under ## Migrated from OpenSpec.\n"},
		}
	}

	var extras []section
	var embeds []string
	if hasDesign {
		body, fellBack := toSectionBody("design.md", design)
		switch {
		case findSection(sections, "Design") < 0 && !fellBack:
			extras = append(extras, section{Title: "Design", Body: body})
		default:
			why := "does not fit the plan's ## Design section (its headings cannot shift one level)."
			if findSection(sections, "Design") >= 0 {
				why = "cannot become ## Design: the plan already has one."
			}
			if fileOrEmbed(p, "design", slug, "design.md", why) == "embed" {
				embeds = append(embeds, "design.md")
			} else {
				p.add("odd/changes/"+slug+"/design.md", []byte(design))
				p.act("copy", src+"design.md", "odd/changes/"+slug+"/design.md", "")
			}
		}
	}
	if hasProposal {
		if fileOrEmbed(p, "proposal", slug, "proposal.md", "has content but ODD has no proposal and no plan section for it.") == "embed" {
			embeds = append(embeds, "proposal.md")
		} else {
			p.add("odd/changes/"+slug+"/proposal.md", []byte(proposal))
			p.act("copy", src+"proposal.md", "odd/changes/"+slug+"/proposal.md", "")
		}
	}
	for _, name := range mdExtras {
		if fileOrEmbed(p, "extra", slug, name, "is not part of the OpenSpec change contract and has no plan section.") == "embed" {
			embeds = append(embeds, name)
		} else {
			p.add("odd/changes/"+slug+"/"+name, []byte(p.read(folder, name)))
			p.act("copy", src+name, "odd/changes/"+slug+"/"+name, "")
		}
	}
	mdExtras = embeds
	if len(mdExtras) > 0 {
		var files []namedFile
		for _, name := range mdExtras {
			content, _ := read(name)
			files = append(files, namedFile{name: name, content: content})
		}
		extras = append(extras, section{Title: migratedSection, Body: migratedBody(files)})
	}
	sections = insertBeforeLog(sections, extras)
	content := joinSections(sections)
	to := "odd/tasks/" + slug + ".md"
	p.add(to, []byte(content))
	for _, n := range append([]string{"proposal.md", "design.md", "tasks.md"}, embeds...) {
		if c, ok := read(n); ok && !strings.Contains(c, skeletonMarker) {
			p.sources[to] = append(p.sources[to], namedFile{name: n, content: c})
		}
	}
	p.sources[to] = dedupeFiles(p.sources[to])
	var from []string
	for _, n := range []string{"proposal.md", "design.md", "tasks.md"} {
		if _, ok := read(n); ok {
			from = append(from, n)
		}
	}
	from = append(from, embeds...)
	p.act("plan", src+"{"+strings.Join(dedupe(from), ",")+"}", to, "phase: "+phase(content))
	return nil
}

const migratedSection = "Migrated from OpenSpec"

// ---- ODD -> SDD -------------------------------------------------------------

var archiveEntryRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-(.+)$`)

func planToSDD(root string, p *plan) error {
	base := filepath.Join(root, "odd")
	files, err := listFiles(base)
	if err != nil {
		return err
	}
	changeFiles := map[string][]string{}
	var slugs []string
	plans := map[string]string{}
	archives := map[string]string{} // slug -> archive entry name
	for _, rel := range files {
		parts := strings.Split(rel, "/")
		switch {
		case parts[0] == "specs":
			p.add("openspec/"+rel, p.read(base, rel))
			p.act("copy", "odd/"+rel, "openspec/"+rel, "")
		case parts[0] == "changes" && len(parts) > 2 && parts[1] == "archive":
			p.add("openspec/"+rel, p.read(base, rel))
			p.act("copy", "odd/"+rel, "openspec/"+rel, "")
			if len(parts) > 3 {
				if m := archiveEntryRe.FindStringSubmatch(parts[2]); m != nil {
					archives[m[1]] = parts[2]
				}
			}
		case parts[0] == "changes" && len(parts) > 2:
			slug := parts[1]
			if _, seen := changeFiles[slug]; !seen {
				slugs = append(slugs, slug)
			}
			changeFiles[slug] = append(changeFiles[slug], strings.Join(parts[2:], "/"))
		case parts[0] == "tasks" && len(parts) == 2 && strings.HasSuffix(rel, ".md"):
			plans[strings.TrimSuffix(parts[1], ".md")] = string(p.read(base, rel))
		case rel == "openspec-config.md":
			content := string(p.read(base, rel))
			lines := splitLines(content)
			restored := false
			for i := range lines {
				if c, info, _, ok := unembed(lines[i:]); ok && info == "yaml" {
					p.add("openspec/config.yaml", []byte(c))
					p.act("context", "odd/"+rel, "openspec/config.yaml", "restored verbatim")
					restored = true
					break
				}
			}
			if !restored {
				p.add("openspec/"+rel, []byte(content))
				p.act("copy", "odd/"+rel, "openspec/"+rel, "no config block found; copied as is")
			}
		default:
			carryUnmapped(p, "odd/"+rel, "openspec/"+rel, p.read(base, rel))
		}
	}
	for slug := range plans {
		if _, active := changeFiles[slug]; !active {
			slugs = append(slugs, slug)
		}
	}
	sort.Strings(slugs)
	for _, slug := range slugs {
		folder := "openspec/changes/" + slug + "/"
		if _, active := changeFiles[slug]; !active {
			if entry, archived := archives[slug]; archived {
				// The plan of an archived change joins its archive entry.
				to := "openspec/changes/archive/" + entry + "/tasks.md"
				if _, taken := p.files[to]; taken {
					to = "openspec/changes/archive/" + entry + "/odd-plan.md"
				}
				p.add(to, []byte(plans[slug]))
				p.act("plan", "odd/tasks/"+slug+".md", to, "plan of an archived change, kept with its archive entry")
				continue
			}
			done, open := taskCounts(plans[slug])
			recommended := "history"
			why := ""
			if open > 0 {
				recommended = "active"
			}
			if bridged(plans[slug]) {
				recommended = "active"
				why = " It embeds the tasks.md of an OpenSpec change that was active before a migration to ODD."
			}
			history := "openspec/odd-plans/" + slug + ".md"
			choice := p.ask(Question{
				ID: "orphan-plan:" + slug, Kind: "orphan-plan",
				Context: fmt.Sprintf("odd/tasks/%s.md has no change folder and no archive entry (%d done, %d open checkboxes). OpenSpec keeps finished work only in a dated archive.%s", slug, done, open, why),
				Options: []Option{
					{ID: "active", Effect: "make it the active OpenSpec change " + folder + " (tasks.md plus proposal/design skeletons)"},
					{ID: "history", Effect: "keep it verbatim as " + history + ", outside the change tree"},
				},
				Recommended: recommended,
			})
			if choice == "history" {
				p.add(history, []byte(plans[slug]))
				p.act("copy", "odd/tasks/"+slug+".md", history, "finished plan kept as history")
				continue
			}
		}
		for _, rel := range changeFiles[slug] {
			content := p.read(filepath.Join(base, "changes", slug), rel)
			p.add(folder+rel, content)
			op := "copy"
			if strings.HasPrefix(rel, "specs/") && strings.HasSuffix(rel, ".md") {
				op = "delta"
			}
			p.act(op, "odd/changes/"+slug+"/"+rel, folder+rel, "")
		}
		planText, hasPlan := plans[slug]
		if !hasPlan {
			p.report.Warnings = append(p.report.Warnings, "odd/changes/"+slug+"/ has no plan odd/tasks/"+slug+".md: "+folder+"tasks.md is not generated")
		}
		planToChange(slug, planText, hasPlan, p)
	}
	return nil
}

// planToChange splits one ODD plan into tasks.md, design.md and proposal.md.
func planToChange(slug, planText string, hasPlan bool, p *plan) {
	folder := "openspec/changes/" + slug + "/"
	from := "odd/tasks/" + slug + ".md"
	restored := map[string]bool{}
	if hasPlan {
		sections := splitSections(planText)
		embeddedDesign := false
		if i := findSection(sections, migratedSection); i >= 0 {
			embeddedDesign = strings.Contains("\n"+sections[i].Body, "\n### design.md\n")
		}
		_, designFile := p.files[folder+"design.md"]
		var keep []section
		for _, s := range sections {
			switch {
			case strings.EqualFold(s.Title, "Design") && !embeddedDesign && !designFile:
				p.add(folder+"design.md", []byte(fromSectionBody(s.Body, "# Design: "+slug)))
				p.act("design", from+"#Design", folder+"design.md", "")
				restored["design.md"] = true
			case s.Title == migratedSection:
				rest := restoreEmbedded(s.Body, folder, from, p, restored)
				if strings.TrimSpace(rest) != "" {
					keep = append(keep, section{Title: s.Title, Body: rest})
				}
			default:
				keep = append(keep, s)
			}
		}
		// Sections removed from the end leave their separating blank line behind.
		content := strings.TrimRight(joinSections(keep), "\n") + "\n"
		if restored["tasks.md"] {
			// The OpenSpec tasks.md came back verbatim; the ODD plan stays beside it.
			p.add(folder+"odd-plan.md", []byte(content))
			p.act("tasks", from, folder+"odd-plan.md", "the original tasks.md was restored; the ODD plan is kept beside it")
		} else {
			p.add(folder+"tasks.md", []byte(content))
			p.act("tasks", from, folder+"tasks.md", "phase: "+phase(content))
		}
	}
	for _, name := range []string{"proposal.md", "design.md"} {
		if _, real := p.files[folder+name]; restored[name] || real {
			continue
		}
		kind := strings.TrimSuffix(name, ".md")
		title := strings.ToUpper(kind[:1]) + kind[1:]
		body := "# " + title + ": " + slug + "\n\n" + skeletonMarker + "\n\n" +
			"> **To complete.** ODD has no " + name + ", so `ai-specs migrate --to sdd` generated this skeleton. " +
			"The user or the agent must write it from the plan and the deltas; nothing here was inferred.\n"
		if kind == "proposal" {
			body += "\n## Intent\n\nTODO\n\n## Scope\n\nTODO\n"
		} else {
			body += "\n## Technical Approach\n\nTODO\n\n## Architecture Decisions\n\nTODO\n"
		}
		p.add(folder+name, []byte(body))
		p.act("skeleton", "", folder+name, "generated skeleton: must be completed")
		p.report.Warnings = append(p.report.Warnings, folder+name+" is a generated skeleton: the user or the agent must complete it")
	}
}

// bridged reports a plan that embeds the tasks.md of a migrated OpenSpec change.
func bridged(plan string) bool {
	i := findSection(splitSections(plan), migratedSection)
	return i >= 0 && strings.Contains(splitSections(plan)[i].Body, "\n### tasks.md\n")
}

// restoreEmbedded writes back every `### <file>` fenced block of the migrated
// section and returns whatever text it could not attribute to a file.
func restoreEmbedded(body, folder, from string, p *plan, restored map[string]bool) string {
	lines := splitLines(body)
	var rest []string
	for i := 0; i < len(lines); i++ {
		name, isFile := strings.CutPrefix(lines[i], "### ")
		if isFile && !strings.ContainsAny(name, "/\\") && name != ".." && i+2 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
			if content, info, used, ok := unembed(lines[i+2:]); ok && info == "markdown" {
				p.add(folder+name, []byte(content))
				p.act("restore", from+"#"+migratedSection, folder+name, "restored verbatim")
				restored[name] = true
				i += 1 + used
				continue
			}
		}
		rest = append(rest, lines[i])
	}
	text := joinLines(rest)
	if strings.Contains(text, "`ai-specs migrate --to sdd` restores each file.") && strings.Count(strings.TrimSpace(text), "\n") == 0 {
		return ""
	}
	return text
}

// ---- apply ------------------------------------------------------------------

// checkTargetPaths refuses a target path that crosses a symlink already in the
// tree: writing through it would create files outside the repository.
func checkTargetPaths(root string, p *plan) error {
	for _, rel := range p.order {
		parts := strings.Split(rel, "/")
		cur := root
		for _, part := range parts {
			cur = filepath.Join(cur, part)
			info, err := os.Lstat(cur)
			if err != nil {
				break
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				return refuse("%s crosses the symlink %s: the migration never writes through a symlink", rel, cur)
			}
		}
	}
	return nil
}

// reconcileConflicts skips target files that already hold the same bytes and
// asks about every one that holds different bytes.
func reconcileConflicts(root string, p *plan) {
	kept := p.order[:0]
	for _, rel := range p.order {
		existing, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		switch {
		case err == nil && bytes.Equal(existing, p.files[rel]):
			delete(p.files, rel)
			continue
		case err == nil || !errors.Is(err, fs.ErrNotExist):
			options := []Option{
				{ID: OptionAbort, Effect: "stop; reconcile the two files by hand first"},
				{ID: "keep-target", Effect: "keep the existing " + rel + "; the migrated version stays only in the backup"},
			}
			recommended := OptionAbort
			sources := p.sources[rel]
			context := rel + " already exists in the target layout with different content."
			if len(sources) > 0 {
				options = append(options, Option{ID: "merge", Effect: "keep the existing plan and add the OpenSpec change files verbatim under its ## " + migratedSection + " section"})
				for _, f := range sources {
					if strings.Contains(f.content, rel) {
						recommended = "merge"
						context += " The OpenSpec change names it as its authoritative plan (" + f.name + " mentions " + rel + ")."
						break
					}
				}
			}
			choice := p.ask(Question{ID: "conflict:" + rel, Kind: "conflict", Context: context, Options: options, Recommended: recommended})
			switch choice {
			case "keep-target":
				delete(p.files, rel)
				p.act("keep", "", rel, "existing target kept; migrated version only in the backup")
				continue
			case "merge":
				sections := insertBeforeLog(splitSections(string(existing)), []section{{Title: migratedSection, Body: migratedBody(sources)}})
				p.files[rel] = []byte(joinSections(sections))
				p.act("merge", "", rel, "existing ODD plan kept; OpenSpec change files added verbatim")
			}
		}
		kept = append(kept, rel)
	}
	p.order = kept
}

func applyPlan(root string, src, dst layout, p *plan, declare bool) (string, error) {
	common := planbuild.CommonDir(root)
	if common == "" {
		return "", refuse("cannot resolve the Git common directory for the backup")
	}
	parent := filepath.Join(common, "ai-specs", "migrate-backup")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	backup, err := os.MkdirTemp(parent, time.Now().UTC().Format("20060102T150405Z")+"-to-"+dst.name+"-")
	if err != nil {
		return "", err
	}
	manifest := planbuild.ManifestPath(root)
	original, err := os.ReadFile(manifest)
	if err != nil {
		return backup, err
	}
	if err := os.WriteFile(filepath.Join(backup, "ai-specs.toml"), original, 0o644); err != nil {
		return backup, err
	}
	srcDir := filepath.Join(root, src.dir)
	moved := false
	if isDir(srcDir) {
		if err := os.Rename(srcDir, filepath.Join(backup, src.dir)); err != nil {
			return backup, err
		}
		moved = true
	}
	var written []string
	previous := map[string][]byte{} // bytes of target files a merge answer rewrites
	rollback := func(cause error) (string, error) {
		for i := len(written) - 1; i >= 0; i-- {
			if old, ok := previous[written[i]]; ok {
				_ = os.WriteFile(written[i], old, 0o644)
				continue
			}
			_ = os.Remove(written[i])
		}
		_ = os.WriteFile(manifest, original, 0o644)
		if moved {
			if err := os.Rename(filepath.Join(backup, src.dir), srcDir); err != nil {
				return backup, fmt.Errorf("%v; the previous layout could not be moved back and stays in %s: %v", cause, backup, err)
			}
		}
		return backup, fmt.Errorf("%v; rolled back, the previous layout is in place", cause)
	}
	for _, rel := range p.order {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return rollback(err)
		}
		if old, err := os.ReadFile(path); err == nil {
			previous[path] = old
		}
		if err := os.WriteFile(path, p.files[rel], 0o644); err != nil {
			return rollback(err)
		}
		written = append(written, path)
	}
	if err := setMode(manifest, string(original), dst.mode, declare); err != nil {
		return rollback(err)
	}
	if got := planbuild.ResolveRepo(root); got != dst.mode {
		return rollback(fmt.Errorf("the manifest still resolves mode %q after the edit", got))
	}
	return backup, nil
}

// setMode rewrites only the mode line of [recipes.plan-build-flow.config],
// inserting the key or the table when absent; every other byte is kept.
func setMode(manifest, text, mode string, declare bool) error {
	lines := strings.Split(text, "\n")
	line := fmt.Sprintf("mode = %q", mode)
	cfg, recipe := -1, -1
	for i, l := range lines {
		if m := tableHeaderRe.FindStringSubmatch(l); m != nil {
			if m[1] != "" {
				cfg = i
			} else {
				recipe = i
			}
		}
	}
	nextHeader := func(from int) int {
		for i := from + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
				return i
			}
		}
		return len(lines)
	}
	modeRe := regexp.MustCompile(`^\s*mode\s*=`)
	switch {
	case cfg >= 0:
		end := nextHeader(cfg)
		for i := cfg + 1; i < end; i++ {
			if modeRe.MatchString(lines[i]) {
				lines[i] = line
				return os.WriteFile(manifest, []byte(strings.Join(lines, "\n")), 0o644)
			}
		}
		lines = append(lines[:cfg+1], append([]string{line}, lines[cfg+1:]...)...)
	case recipe >= 0:
		end := nextHeader(recipe)
		insert := []string{"[recipes." + planbuild.RecipeID + ".config]", line, ""}
		if end > 0 && strings.TrimSpace(lines[end-1]) != "" {
			insert = append([]string{""}, insert...)
		}
		lines = append(lines[:end], append(insert, lines[end:]...)...)
	case declare:
		tail := ""
		if !strings.HasSuffix(text, "\n") {
			tail = "\n"
		}
		block := fmt.Sprintf("%s\n[recipes.%s]\nenabled = true\n\n[recipes.%s.config]\n%s\n", tail, planbuild.RecipeID, planbuild.RecipeID, line)
		return os.WriteFile(manifest, []byte(text+block), 0o644)
	default:
		return fmt.Errorf("[recipes.%s] is not declared", planbuild.RecipeID)
	}
	return os.WriteFile(manifest, []byte(strings.Join(lines, "\n")), 0o644)
}

// ---- helpers ----------------------------------------------------------------

func listFiles(base string) ([]string, error) {
	var out []string
	if !isDir(base) {
		return nil, nil
	}
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return refuse("%s is a symlink: the migration only moves regular files", path)
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(base, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

var deltaSectionRe = regexp.MustCompile(`(?mi)^##[ \t]+(added|modified|removed|renamed)[ \t]+requirements[ \t]*$`)

func countFiles(base string) int {
	files, _ := listFiles(base)
	return len(files)
}

func isDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func gitOut(root string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func dedupe(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		if !seen[it] {
			seen[it] = true
			out = append(out, it)
		}
	}
	return out
}
