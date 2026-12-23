package doctor

// The two host checks a version probe cannot answer: whether the provider CLI
// holds a login, and whether the Docker daemon answers.

import (
	"context"
	"os/exec"
	"time"

	"ai-specs.dev/ai-specs/internal/deps"
)

// checkHostTools runs for the tools the enabled recipes declare and the version
// probe accepted (the daemon question also applies to a Docker without Compose).
func (d *Doctor) checkHostTools(results []depResult) {
	seen := map[string]bool{}
	for _, r := range results {
		if !r.Found || seen[r.Binary] {
			continue
		}
		seen[r.Binary] = true
		switch r.Binary {
		case "docker":
			d.checkDockerDaemon()
		case "gh", "glab":
			if r.OK {
				d.checkLogin(r.Binary)
			}
		}
	}
}

func (d *Doctor) checkLogin(binary string) {
	switch deps.CheckLogin(binary, d.Root) {
	case deps.LoggedOut:
		d.add(WARN, "cli-login", binary+" is installed but not logged in", "run "+deps.LoginCommand(binary))
	case deps.LoginUnknown:
		d.add(INFO, "cli-login", "the "+binary+" login could not be checked", "if it fails, run "+deps.LoginCommand(binary))
	}
}

func (d *Doctor) checkDockerDaemon() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}")
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		d.add(WARN, "docker", "the Docker daemon does not answer", "start Docker and check it with: docker info")
		return
	}
	d.add(OK, "docker", "the Docker daemon answers")
}
