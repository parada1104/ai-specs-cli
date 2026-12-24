package cli

// `changes prepush` reports to the tracker observer only and never blocks a push.

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The flags installed hooks may still pass change nothing.
func TestChangesPrepushNeverBlocks(t *testing.T) {
	t.Setenv("WORKTREE_FLOW_PRE_PUSH_RUNNING", "")
	root := workstreamRepo(t)
	flowWrite(t, root, "odd/changes/thing/specs/cap/spec.md", "# cap\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--strict", "--change", "thing"}, ""},
		{[]string{"--change=thing", "--json"}, "[]\n"},
	} {
		code, stdout, stderr := runChangesCLI(t, append([]string{"changes", "prepush", "--root", root}, tc.args...)...)
		if code != 0 || stdout != tc.want || stderr != "" {
			t.Errorf("%v = (%d, %q, %q), want (0, %q, \"\")", tc.args, code, stdout, stderr, tc.want)
		}
	}
}

func TestChangesPrepushUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"--root"}, {"--root", ".", "--nope"}, {"--root", ".", "extra"}} {
		code, stdout, _ := runChangesCLI(t, append([]string{"changes", "prepush"}, args...)...)
		if code != 2 || stdout != "" {
			t.Errorf("%v = (%d, %q), want the usage exit", args, code, stdout)
		}
	}
}

func TestChangesPrepushDirectDoesNotReadOpenStdin(t *testing.T) {
	bin, _ := smokeSetup(t)
	repo := coverageRepo(t)
	t.Setenv("WORKTREE_FLOW_PRE_PUSH_RUNNING", "")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "changes", "prepush", "--root", repo)
	cmd.Stdin = read
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err = cmd.Run(); err != nil || stdout.String() != "" || stderr.String() != "" {
		t.Fatalf("direct prepush err=%v context=%v stdout=%q stderr=%q", err, ctx.Err(), stdout.String(), stderr.String())
	}
}
