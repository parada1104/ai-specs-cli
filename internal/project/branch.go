package project

import (
	"os/exec"
	"strings"
)

// Branch is the current branch name, born or unborn; "" when HEAD is detached.
// symbolic-ref answers an unborn branch, where rev-parse --abbrev-ref fails.
func Branch(root string) string {
	out, err := exec.Command("git", "-C", root, "symbolic-ref", "--short", "-q", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
