// Ported from tests/test_qodana_pr_review_report.py: the SARIF new-issue
// reporter of the qodana-pr-review skill, driven as the skill script drives it
// (`go run ./ai-specs/skills/qodana-pr-review/sarifnew`), with the same fixtures.
package blackbox

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// qodanaResult mirrors the Python fixture; state "" omits baselineState.
func qodanaResult(state, severity, uri string, line int, inProps bool) map[string]any {
	props := map[string]any{"qodanaSeverity": severity}
	res := map[string]any{
		"ruleId":  "GoUnhandledErrorResult",
		"level":   "warning",
		"message": map[string]any{"text": "Unhandled error"},
		"locations": []any{map[string]any{"physicalLocation": map[string]any{
			"artifactLocation": map[string]any{"uri": uri},
			"region":           map[string]any{"startLine": line},
		}}},
		"properties": props,
	}
	switch {
	case state == "":
	case inProps:
		props["baselineState"] = state
	default:
		res["baselineState"] = state // SARIF 2.1.0 / Qodana: top-level field
	}
	return res
}

func qodanaSarif(results ...map[string]any) map[string]any {
	rs := make([]any, len(results))
	for i, r := range results {
		rs[i] = r
	}
	return map[string]any{"runs": []any{map[string]any{"results": rs}}}
}

func qodanaWrite(t *testing.T, name string, doc map[string]any) string {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(TempDir(t), name)
	WriteFile(t, path, string(data))
	return path
}

func qodanaRun(t *testing.T, args ...string) Result {
	t.Helper()
	cmd := exec.Command("go", append([]string{"run", "./ai-specs/skills/qodana-pr-review/sarifnew"}, args...)...)
	cmd.Dir = repoRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run() // a non-zero exit is a result, not a harness failure
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
}

func qodanaReport(t *testing.T, doc map[string]any) string {
	t.Helper()
	r := qodanaRun(t, qodanaWrite(t, "qodana.sarif.json", doc))
	if r.Code != 0 {
		t.Fatalf("report exit %d: %s", r.Code, r.Output())
	}
	return r.Stdout
}

var qodanaIssueLine = regexp.MustCompile(`(?m)^  #\d+ \[(\w+)\] \S+  (\S+):(\d+)$`)

func TestQodanaPRReviewPortOnlyNewResultsAreReportedSortedBySeverity(t *testing.T) {
	out := qodanaReport(t, qodanaSarif(
		qodanaResult("unchanged", "High", "a.go", 1, false),
		qodanaResult("new", "Moderate", "b.go", 9, false),
		qodanaResult("new", "High", "c.go", 3, false),
		qodanaResult("absent", "High", "d.go", 4, false)))
	var got []string
	for _, m := range qodanaIssueLine.FindAllStringSubmatch(out, -1) {
		got = append(got, m[1]+" "+m[2]+":"+m[3])
	}
	if want := "High c.go:3,Moderate b.go:9"; strings.Join(got, ",") != want {
		t.Errorf("issues = %v, want %s\n%s", got, want, out)
	}
}

func TestQodanaPRReviewPortPropertiesBaselineStateIsAcceptedAsFallback(t *testing.T) {
	out := qodanaReport(t, qodanaSarif(qodanaResult("new", "High", "x.go", 2, true)))
	if !strings.Contains(out, "1 new issue(s)") || !strings.Contains(out, "x.go:2") {
		t.Errorf("properties.baselineState fallback not honored:\n%s", out)
	}
}

func TestQodanaPRReviewPortReportGroupsCountsBySeverity(t *testing.T) {
	out := qodanaReport(t, qodanaSarif(
		qodanaResult("new", "High", "c.go", 3, false),
		qodanaResult("new", "High", "c.go", 7, false),
		qodanaResult("new", "Moderate", "b.go", 9, false)))
	for _, want := range []string{"3 new issue(s)", "High: 2", "Moderate: 1", "c.go:7"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
}

func TestQodanaPRReviewPortEmptyReportSaysSafe(t *testing.T) {
	if out := qodanaReport(t, qodanaSarif()); !strings.Contains(out, "No new issues") {
		t.Errorf("empty report = %q", out)
	}
}

func TestQodanaPRReviewPortReportNumbersIssuesForSelection(t *testing.T) {
	out := qodanaReport(t, qodanaSarif(qodanaResult("new", "High", "c.go", 3, false)))
	if !strings.Contains(out, "#1 [High]") {
		t.Errorf("report missing #1 [High]:\n%s", out)
	}
}

func TestQodanaPRReviewPortAcceptAppendsOnlySelectedNewResultsToBaseline(t *testing.T) {
	baselinePath := qodanaWrite(t, "baseline.sarif.json", qodanaSarif(qodanaResult("", "High", "a.go", 1, false)))
	currentPath := qodanaWrite(t, "current.sarif.json", qodanaSarif(
		qodanaResult("unchanged", "High", "a.go", 1, false),
		qodanaResult("new", "Moderate", "b.go", 9, false),
		qodanaResult("new", "High", "c.go", 3, false)))

	// Report order: #1 = High c.go:3, #2 = Moderate b.go:9
	r := qodanaRun(t, "--accept", "2", currentPath, baselinePath)
	if r.Code != 0 {
		t.Fatalf("accept exit %d: %s", r.Code, r.Output())
	}
	if want := "Added 1 issue(s) to " + baselinePath; !strings.Contains(r.Stdout, want) {
		t.Errorf("stdout = %q, want %q", r.Stdout, want)
	}
	var baseline struct {
		Runs []struct {
			Results []map[string]any `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(ReadFile(t, baselinePath)), &baseline); err != nil {
		t.Fatal(err)
	}
	var uris []string
	for _, res := range baseline.Runs[0].Results {
		loc := res["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)
		uris = append(uris, loc["artifactLocation"].(map[string]any)["uri"].(string))
	}
	if strings.Join(uris, ",") != "a.go,b.go" {
		t.Fatalf("baseline uris = %v, want [a.go b.go]", uris)
	}
	if _, ok := baseline.Runs[0].Results[1]["baselineState"]; ok {
		t.Error("accepted result kept baselineState")
	}
}

func TestQodanaPRReviewPortAcceptRejectsOutOfRangeSelection(t *testing.T) {
	baselinePath := qodanaWrite(t, "baseline.sarif.json", qodanaSarif())
	before := ReadFile(t, baselinePath)
	currentPath := qodanaWrite(t, "current.sarif.json", qodanaSarif(qodanaResult("new", "High", "c.go", 3, false)))

	r := qodanaRun(t, "--accept", "2", currentPath, baselinePath)
	if r.Code == 0 {
		t.Errorf("out-of-range selection exited 0: %s", r.Output())
	}
	if !strings.Contains(r.Stderr, "issue numbers out of range 1..1: [2]") {
		t.Errorf("stderr = %q", r.Stderr)
	}
	if after := ReadFile(t, baselinePath); after != before {
		t.Errorf("baseline changed on rejection: %s", after)
	}
}
