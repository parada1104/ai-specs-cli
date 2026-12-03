package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// result builds one SARIF result; state "" omits baselineState.
func result(state, severity, uri string, line int, inProps bool) string {
	top, props := "", ""
	if state != "" {
		if inProps {
			props = fmt.Sprintf(`,"baselineState":%q`, state)
		} else {
			top = fmt.Sprintf(`"baselineState":%q,`, state)
		}
	}
	return fmt.Sprintf(`{%s"ruleId":"GoUnhandledErrorResult","level":"warning",`+
		`"message":{"text":"Unhandled error"},`+
		`"locations":[{"physicalLocation":{"artifactLocation":{"uri":%q},"region":{"startLine":%d}}}],`+
		`"properties":{"qodanaSeverity":%q%s}}`, top, uri, line, severity, props)
}

func sarif(t *testing.T, results ...string) obj {
	t.Helper()
	path := t.TempDir() + "/s.json"
	if err := os.WriteFile(path, []byte(`{"runs":[{"results":[`+strings.Join(results, ",")+`]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestOnlyNewResultsAreReportedSortedBySeverity(t *testing.T) {
	issues := newIssues(sarif(t,
		result("unchanged", "High", "a.go", 1, false),
		result("new", "Moderate", "b.go", 9, false),
		result("new", "High", "c.go", 3, false),
		result("absent", "High", "d.go", 4, false)))
	var got []string
	for _, i := range issues {
		got = append(got, fmt.Sprintf("%s %s:%s", i.severity, i.file, i.line))
	}
	if want := []string{"High c.go:3", "Moderate b.go:9"}; !slices.Equal(got, want) {
		t.Errorf("issues = %v, want %v", got, want)
	}
}

func TestPropertiesBaselineStateIsAcceptedAsFallback(t *testing.T) {
	if n := len(newIssues(sarif(t, result("new", "High", "x.go", 2, true)))); n != 1 {
		t.Errorf("issues = %d, want 1", n)
	}
}

func TestReportGroupsCountsBySeverity(t *testing.T) {
	text := render(newIssues(sarif(t,
		result("new", "High", "c.go", 3, false),
		result("new", "High", "c.go", 7, false),
		result("new", "Moderate", "b.go", 9, false))))
	for _, want := range []string{"3 new issue(s)", "High: 2", "Moderate: 1", "c.go:7"} {
		if !strings.Contains(text, want) {
			t.Errorf("report missing %q:\n%s", want, text)
		}
	}
}

func TestEmptyReportSaysSafe(t *testing.T) {
	if text := render(nil); !strings.Contains(text, "No new issues") {
		t.Errorf("empty report = %q", text)
	}
}

func TestReportNumbersIssuesForSelection(t *testing.T) {
	text := render(newIssues(sarif(t, result("new", "High", "c.go", 3, false))))
	if !strings.Contains(text, "#1 [High]") {
		t.Errorf("report missing #1 [High]:\n%s", text)
	}
}

func TestAcceptAppendsOnlySelectedNewResultsToBaseline(t *testing.T) {
	baseline := sarif(t, result("", "High", "a.go", 1, false))
	current := sarif(t,
		result("unchanged", "High", "a.go", 1, false),
		result("new", "Moderate", "b.go", 9, false),
		result("new", "High", "c.go", 3, false))
	// Report order: #1 = High c.go:3, #2 = Moderate b.go:9
	added, err := accept(baseline, current, []int{2})
	if err != nil || added != 1 {
		t.Fatalf("accept = %d, %v; want 1, nil", added, err)
	}
	raw, _ := json.Marshal(baseline)
	results := baseline["runs"].([]any)[0].(obj)["results"].([]any)
	if len(results) != 2 || !strings.Contains(string(raw), `"b.go"`) || strings.Contains(string(raw), `"c.go"`) {
		t.Errorf("baseline = %s", raw)
	}
	if _, ok := results[1].(obj)["baselineState"]; ok {
		t.Error("accepted result kept baselineState")
	}
}

func TestAcceptRejectsOutOfRangeSelection(t *testing.T) {
	baseline := sarif(t)
	current := sarif(t, result("new", "High", "c.go", 3, false))
	if _, err := accept(baseline, current, []int{2}); err == nil || !strings.Contains(err.Error(), "out of range 1..1: [2]") {
		t.Errorf("err = %v", err)
	}
	if n := len(baseline["runs"].([]any)[0].(obj)["results"].([]any)); n != 0 {
		t.Errorf("baseline gained %d results", n)
	}
}
