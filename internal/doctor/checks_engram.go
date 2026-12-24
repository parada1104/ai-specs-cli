package doctor

import (
	"strings"

	"ai-specs.dev/ai-specs/internal/config"
	"ai-specs.dev/ai-specs/internal/engram"
)

// engramHost is the user the check looks at; tests replace it.
var engramHost = engram.NewHost

// checkEngramMemory reports, for each agent of the project, whether Engram's own
// integration is complete, and any second copy of it. The user fixes both.
func (d *Doctor) checkEngramMemory() {
	d.loadManifest()
	if _, enabled, _ := config.RecipeConfigState(d.manifest.data, engram.RecipeID); !enabled {
		return
	}
	host, err := engramHost()
	if err != nil {
		return
	}
	const name = "engram-memory"
	ids, _ := config.EnabledAgents(d.manifestPath())
	var without []string
	for _, id := range ids {
		agent, ok := engram.Find(id)
		if !ok {
			without = append(without, id)
			continue
		}
		status := host.Inspect(agent)
		switch {
		case status.Ready() && id == "codex":
			d.add(OK, name, "codex: set up; its hooks run only after you approve them with /hooks in Codex")
		case status.Ready():
			d.add(OK, name, id+": set up")
		case status.Installed:
			d.add(WARN, name, id+": incomplete, lacks "+strings.Join(status.Missing, ", "), "ai-specs setup")
		default:
			d.add(WARN, name, id+": not set up", "ai-specs setup")
		}
		for _, duplicate := range status.Duplicates {
			d.add(WARN, name, duplicate.What, "to keep one: "+duplicate.Fix)
		}
	}
	if servers, ok := d.manifest.data.Table("mcp"); ok {
		if _, ok := servers.Table("engram"); ok {
			d.add(WARN, name, "[mcp.engram] gives the agents a second Engram", "remove it from ai-specs/ai-specs.toml and run ai-specs sync")
		}
	}
	if len(without) > 0 {
		d.add(INFO, name, strings.Join(without, ", ")+": no memory, Engram's hooks do not run there")
	}
}
