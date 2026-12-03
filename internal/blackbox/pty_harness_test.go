// Ported from tests/test_pty_harness.py: the regression for the staging helper
// itself. A child may print two prompt markers in one write; the harness must
// still answer the second one.
package blackbox

import (
	"strings"
	"testing"
	"time"
)

// ptyFixture writes both markers in a single write, then blocks on one line of
// input. It exits 0 only if something arrived, 3 if the read hit EOF.
const ptyFixture = `printf 'Skipped dep-tail\r\nWrite ai-specs.toml with these choices? (Y/n) '; ` +
	`IFS= read -r line || true; ` +
	`if [ -n "$line" ]; then exit 0; else exit 3; fi`

func TestPTYSecondMarkerInSameChunkStillFires(t *testing.T) {
	base := TempDir(t)

	result := RunPTY(t, PTYSpec{
		Argv:    []string{"/bin/sh", "-c", ptyFixture},
		Dir:     base,
		TmpDir:  base,
		Timeout: 10 * time.Second,
		Stages: []PTYStage{
			{Marker: "Skipped dep-tail", Payload: "qqq"},
			{Marker: "Write ai-specs", Payload: "\n"},
		},
	})

	if result.Code != 0 {
		t.Fatalf("the second stage never fired: exit %d, output:\n%q", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "Write ai-specs.toml") {
		t.Errorf("the child output is missing the second marker:\n%q", result.Output)
	}
}

func TestPTYChildGetsAControllingTerminal(t *testing.T) {
	base := TempDir(t)

	// `tty` prints the terminal path only when stdin is a tty, and fails when
	// it is not, so this is the cheapest proof the child really is on one.
	result := RunPTY(t, PTYSpec{
		Argv:    []string{"/bin/sh", "-c", "tty"},
		Dir:     base,
		TmpDir:  base,
		Timeout: 10 * time.Second,
	})

	if result.Code != 0 {
		t.Fatalf("the child did not see a terminal: exit %d, output:\n%q", result.Code, result.Output)
	}
	if !strings.Contains(result.Output, "/dev/") {
		t.Errorf("tty output does not name a device:\n%q", result.Output)
	}
}
