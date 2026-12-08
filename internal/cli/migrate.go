package cli

// Native `ai-specs migrate --to odd|sdd` (odd/tasks/migrate-sdd-odd.md S1-S6,
// S11): moves the planning artifacts between the OpenSpec and the ODD layout.
// The plan, the reconciliation questions and the apply live in
// internal/migrate; this file only parses flags and renders the report.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"ai-specs.dev/ai-specs/internal/migrate"
)

const migrateUsage = `Usage: ai-specs migrate --to odd|sdd [--root <dir>] [--dry-run | --apply]
                       [--answer <id>=<option>]... [--answers <file>] [--json]

Migrate the planning artifacts between SDD (OpenSpec: openspec/specs,
openspec/changes/<change>/{proposal.md,design.md,tasks.md,specs}) and ODD +
plan-build-flow (odd/specs, odd/changes/<change>/specs, odd/tasks/<change>.md),
and set [recipes.plan-build-flow.config] mode to the target.

The default is a dry run: it prints the plan and writes nothing. Points the
command cannot decide alone are printed as questions with options and a
recommendation; --apply refuses (exit 3) until every question has an explicit
answer. The recommendation is never assumed.

--apply never deletes: the previous tree is moved into
<git-common-dir>/ai-specs/migrate-backup/<UTC>-to-<target>/ with a copy of the
manifest, and the path is reported. A tree already in the target layout is
"nothing to do" (exit 0).

Options:
  --to odd|sdd             Target layout (required)
  --root <dir>             Repository root (default: the current directory)
  --dry-run                Print the plan only (default)
  --apply                  Perform the migration
  --answer <id>=<option>   Answer one question; repeatable. <kind>:*=<option>
                           answers every question of that kind
  --answers <file>         JSON object {"<id>": "<option>"} with answers
  --json                   Print the report as JSON
  --help, -h               Show this help

Exit codes: 0 planned, applied or nothing to do; 1 refused (mode mismatch,
uncommitted changes, conflict abort, multi-repo topology); 2 usage or an answer
that names no question or option; 3 --apply with unanswered questions.
`

func runMigrate(args []string, stdout, stderr io.Writer) int {
	to, root, answersFile := "", "", ""
	apply, dryRun, asJSON := false, false, false
	answers := map[string]string{}
	usageError := func(message string) int {
		fmt.Fprintln(stderr, "ERROR: "+message)
		fmt.Fprintln(stderr, "Run 'ai-specs migrate --help' for usage.")
		return 2
	}
	addAnswer := func(raw string) error {
		id, option, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(id) == "" || strings.TrimSpace(option) == "" {
			return fmt.Errorf("--answer expects <id>=<option>, got %q", raw)
		}
		answers[strings.TrimSpace(id)] = strings.TrimSpace(option)
		return nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		takesValue := name == "--to" || name == "--root" || name == "--answer" || name == "--answers"
		value := inline
		if takesValue && !hasInline {
			if i+1 >= len(args) {
				return usageError(name + " requires a value")
			}
			i++
			value = args[i]
		}
		switch {
		case arg == "--help" || arg == "-h":
			fmt.Fprint(stdout, migrateUsage)
			return 0
		case arg == "--apply":
			apply = true
		case arg == "--dry-run":
			dryRun = true
		case arg == "--json":
			asJSON = true
		case name == "--to":
			to = value
		case name == "--root":
			root = value
		case name == "--answers":
			answersFile = value
		case name == "--answer":
			if err := addAnswer(value); err != nil {
				return usageError(err.Error())
			}
		case strings.HasPrefix(arg, "-"):
			return usageError("unknown flag: " + arg)
		default:
			return usageError("unexpected positional argument: " + arg)
		}
	}
	if apply && dryRun {
		return usageError("--apply and --dry-run are mutually exclusive")
	}
	if to != migrate.ToOdd && to != migrate.ToSDD {
		return usageError("--to must be odd or sdd")
	}
	if answersFile != "" {
		data, err := os.ReadFile(answersFile)
		if err != nil {
			return usageError("--answers: " + err.Error())
		}
		var fromFile map[string]string
		if err := json.Unmarshal(data, &fromFile); err != nil {
			return usageError("--answers must be a JSON object of strings: " + err.Error())
		}
		for id, option := range fromFile {
			if _, explicit := answers[id]; !explicit {
				answers[id] = option
			}
		}
	}
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "ERROR: "+err.Error())
			return 1
		}
		root = wd
	}

	report, err := migrate.Run(root, to, apply, answers)
	code := 0
	var answerErr *migrate.AnswerError
	switch {
	case err == nil:
	case errors.As(err, &answerErr):
		code = 2
	case errors.Is(err, migrate.ErrPending):
		code = 3
	default:
		code = 1
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return code
	}
	renderMigrate(report, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "ERROR: "+err.Error())
	}
	return code
}

func renderMigrate(r *migrate.Report, w io.Writer) {
	mode := "dry-run"
	if r.Apply {
		mode = "apply"
	}
	fmt.Fprintf(w, "ai-specs migrate: %s -> %s (%s) at %s\n", r.From, r.To, mode, r.Root)
	if r.Status == migrate.StatusNothingToDo {
		fmt.Fprintln(w, "nothing to do: the project already uses the target layout")
		return
	}
	counts := map[string]int{}
	for _, a := range r.Actions {
		counts[a.Op]++
		line := fmt.Sprintf("  %-8s %s", a.Op, a.From)
		if a.To != "" {
			if a.From != "" {
				line += " -> "
			}
			line += a.To
		}
		if a.Note != "" {
			line += "  (" + a.Note + ")"
		}
		fmt.Fprintln(w, line)
	}
	if len(counts) > 0 {
		var ops []string
		for op, n := range counts {
			ops = append(ops, fmt.Sprintf("%s=%d", op, n))
		}
		sort.Strings(ops)
		fmt.Fprintln(w, "summary: "+strings.Join(ops, " "))
	}
	if len(r.Unmapped) > 0 {
		fmt.Fprintln(w, "not mapped to a native destination:")
		for _, u := range r.Unmapped {
			fmt.Fprintln(w, "  - "+u)
		}
	}
	if len(r.Warnings) > 0 {
		fmt.Fprintln(w, "warnings:")
		for _, m := range r.Warnings {
			fmt.Fprintln(w, "  - "+m)
		}
	}
	if len(r.Questions) > 0 {
		fmt.Fprintf(w, "questions (%d, %d without an answer):\n", len(r.Questions), r.Pending)
		for _, q := range r.Questions {
			state := "PENDING"
			if q.Answer != "" {
				state = "answered: " + q.Answer
			}
			fmt.Fprintf(w, "  [%s] %s\n    %s\n", state, q.ID, q.Context)
			for _, o := range q.Options {
				mark := ""
				if o.ID == q.Recommended {
					mark = " (recommended)"
				}
				fmt.Fprintf(w, "      %s%s: %s\n", o.ID, mark, o.Effect)
			}
		}
	}
	switch r.Status {
	case migrate.StatusApplied:
		fmt.Fprintln(w, "applied; previous layout backed up at "+r.Backup)
	case migrate.StatusPlanned:
		fmt.Fprintln(w, "dry run: nothing written. Run again with --apply to migrate.")
	case migrate.StatusNeedAnswers:
		fmt.Fprintln(w, "answer every question with --answer <id>=<option> (or --answers <file>) before --apply; nothing written.")
	}
}
