// Command sarifnew reports Qodana results whose baselineState is "new" and
// optionally appends some of them to the baseline.
//
// Usage:
//
//	sarifnew <qodana.sarif.json>
//	    Print new issues, numbered (#N), grouped by Qodana severity.
//	sarifnew --accept 1,3 <qodana.sarif.json> <baseline.sarif.json>
//	    Append the selected new results (report numbering) to the baseline so
//	    the next PR-mode scan treats them as unchanged.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// order is the Qodana severity scale (properties.qodanaSeverity), most severe first.
var order = []string{"Critical", "High", "Moderate", "Low", "Info"}

var levelFallback = map[string]string{"error": "High", "warning": "Moderate", "note": "Low", "none": "Info"}

type obj = map[string]any

type issue struct {
	raw                 obj
	severity, rule, msg string
	file, line          string
}

// str returns m[key] when it is a non-empty string, else "".
func str(m obj, key string) string {
	s, _ := m[key].(string)
	return s
}

func child(m obj, key string) obj {
	c, _ := m[key].(obj)
	return c
}

func newIssues(sarif obj) []issue {
	var issues []issue
	runs, _ := sarif["runs"].([]any)
	for _, r := range runs {
		results, _ := r.(obj)["results"].([]any)
		for _, item := range results {
			res, _ := item.(obj)
			props := child(res, "properties")
			// SARIF 2.1.0 puts baselineState at the top level (Qodana does too).
			state := str(res, "baselineState")
			if state == "" {
				state = str(props, "baselineState")
			}
			if state != "new" {
				continue
			}
			var first obj
			if locs, _ := res["locations"].([]any); len(locs) > 0 {
				first, _ = locs[0].(obj)
			}
			phys := child(first, "physicalLocation")
			sev := str(props, "qodanaSeverity")
			if sev == "" {
				if sev = levelFallback[str(res, "level")]; sev == "" {
					sev = "Info"
				}
			}
			rule, ok := res["ruleId"].(string)
			if !ok {
				rule = "?"
			}
			file, ok := child(phys, "artifactLocation")["uri"].(string)
			if !ok {
				file = "?"
			}
			line := "0"
			if n, ok := child(phys, "region")["startLine"].(json.Number); ok {
				line = n.String()
			}
			issues = append(issues, issue{
				raw: res, severity: sev, rule: rule, file: file, line: line,
				msg: strings.TrimSpace(str(child(res, "message"), "text")),
			})
		}
	}
	rank := func(s string) int {
		for i, o := range order {
			if o == s {
				return i
			}
		}
		return len(order)
	}
	lineNo := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	sort.SliceStable(issues, func(a, b int) bool {
		x, y := issues[a], issues[b]
		if rank(x.severity) != rank(y.severity) {
			return rank(x.severity) < rank(y.severity)
		}
		if x.file != y.file {
			return x.file < y.file
		}
		return lineNo(x.line) < lineNo(y.line)
	})
	return issues
}

func render(issues []issue) string {
	lines := []string{fmt.Sprintf("=== Qodana PR review: %d new issue(s) vs baseline ===", len(issues))}
	counts := map[string]int{}
	for _, i := range issues {
		counts[i.severity]++
	}
	var extra []string
	for sev := range counts {
		if !contains(order, sev) {
			extra = append(extra, sev)
		}
	}
	sort.Strings(extra)
	for _, sev := range append(append([]string{}, order...), extra...) {
		if counts[sev] > 0 {
			lines = append(lines, fmt.Sprintf("  %s: %d", sev, counts[sev]))
		}
	}
	for n, i := range issues {
		lines = append(lines, fmt.Sprintf("  #%d [%s] %s  %s:%s", n+1, i.severity, i.rule, i.file, i.line))
		if i.msg != "" {
			lines = append(lines, "          "+i.msg)
		}
	}
	if len(issues) == 0 {
		lines = append(lines, "  No new issues. Safe to open the PR.")
	}
	return strings.Join(lines, "\n")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// accept appends the selected new results (1-based report numbers) to the
// baseline and returns how many distinct results were added.
func accept(baseline, current obj, numbers []int) (int, error) {
	issues := newIssues(current)
	var bad []int
	for _, n := range numbers {
		if n < 1 || n > len(issues) {
			bad = append(bad, n)
		}
	}
	if len(bad) > 0 {
		return 0, fmt.Errorf("issue numbers out of range 1..%d: %v", len(issues), bad)
	}
	runs, _ := baseline["runs"].([]any)
	if len(runs) == 0 {
		runs = []any{obj{}}
		baseline["runs"] = runs
	}
	run, _ := runs[0].(obj)
	results, _ := run["results"].([]any)

	chosen := map[int]bool{}
	for _, n := range numbers {
		chosen[n] = true
	}
	picked := make([]int, 0, len(chosen))
	for n := range chosen {
		picked = append(picked, n)
	}
	sort.Ints(picked)
	for _, n := range picked {
		res := issues[n-1].raw
		delete(res, "baselineState")
		delete(child(res, "properties"), "baselineState")
		results = append(results, res)
	}
	run["results"] = results
	return len(picked), nil
}

func load(path string) (obj, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep numbers byte-exact when a result is copied into the baseline
	var doc obj
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

func save(path string, doc obj) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sarifnew:", err)
	os.Exit(1)
}

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 4 && args[0] == "--accept":
		var nums []int
		for _, x := range strings.Split(args[1], ",") {
			if strings.TrimSpace(x) == "" {
				continue
			}
			n, err := strconv.Atoi(strings.TrimSpace(x))
			if err != nil {
				fail(fmt.Errorf("invalid issue number %q", x))
			}
			nums = append(nums, n)
		}
		current, err := load(args[2])
		if err != nil {
			fail(err)
		}
		baseline, err := load(args[3])
		if err != nil {
			fail(err)
		}
		added, err := accept(baseline, current, nums)
		if err != nil {
			fail(err)
		}
		if err := save(args[3], baseline); err != nil {
			fail(err)
		}
		fmt.Printf("Added %d issue(s) to %s\n", added, args[3])
	case len(args) == 1 && args[0] != "--accept":
		current, err := load(args[0])
		if err != nil {
			fail(err)
		}
		fmt.Println("\n" + render(newIssues(current)))
	default:
		fmt.Fprintln(os.Stderr, "usage: sarifnew <qodana.sarif.json>\n       sarifnew --accept 1,3 <qodana.sarif.json> <baseline.sarif.json>")
		os.Exit(2)
	}
}
