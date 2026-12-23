package deps

// The host needs of a project: every required tool of its enabled recipes for
// the active provider and mode, one entry per tool. Offline and bounded: the
// version probes run concurrently.

import (
	"slices"
	"strings"
	"sync"

	"ai-specs.dev/ai-specs/internal/schema"
)

// Need states.
const (
	StateOK         = "ok"
	StateMissing    = "missing"
	StateTooOld     = "too old"
	StateNotWorking = "not working"
	StateNotOnPath  = "not on PATH"
)

// Need is one host tool (or Playwright browser) the enabled recipes require.
type Need struct {
	Binary  string // the tool, or a browser's label
	State   string
	Result  Result // the probe that decided State; zero for a browser
	Recipes []string
	Dep     *schema.CliDep // the declaration behind Result; nil for a browser
	Browser *BrowserNeed
	Advice  string // the user's next step, when the generic plan would mislead
}

// ProjectNeeds probes the project. mcpArgs are the effective Playwright MCP
// args, nil when that MCP is off.
func ProjectNeeds(projectRoot, home string, mcpArgs []string) []Need {
	type probe struct {
		recipeID string
		dep      *schema.CliDep
		result   Result
	}
	var probes []*probe
	var wg sync.WaitGroup
	playwright, testsDir := false, projectRoot
	for _, entry := range enabledRecipes(projectRoot, home) {
		if entry.id == "playwright-ui-flow" {
			playwright, testsDir = true, playwrightTestsDir(projectRoot, entry.values["playwright_config"])
		}
		for _, dep := range entry.recipe.CliDepsFor(entry.values) {
			if !dep.Required {
				continue
			}
			p := &probe{recipeID: entry.id, dep: dep}
			probes = append(probes, p)
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.result = CheckOne(dep, p.recipeID, home)
			}()
		}
	}
	wg.Wait()

	var needs []Need
	index := map[string]int{}
	for _, p := range probes {
		i, seen := index[p.result.Binary]
		if !seen {
			i = len(needs)
			index[p.result.Binary] = i
			needs = append(needs, Need{Binary: p.result.Binary, State: StateOf(p.result), Result: p.result, Dep: p.dep})
		}
		need := &needs[i]
		if !slices.Contains(need.Recipes, p.recipeID) {
			need.Recipes = append(need.Recipes, p.recipeID)
		}
		// The recipe that asks for more decides.
		if need.State == StateOK && !p.result.OK {
			need.State, need.Result, need.Dep = StateOf(p.result), p.result, p.dep
		}
	}
	if playwright {
		for _, browser := range PlaywrightBrowsers(projectRoot, testsDir, mcpArgs) {
			state := StateMissing
			switch {
			case browser.OK:
				state = StateOK
			case len(browser.MissingLibs) > 0:
				state = StateNotWorking
			}
			needs = append(needs, Need{Binary: browser.Label, State: state, Recipes: []string{"playwright-ui-flow"}, Browser: &browser})
		}
	}
	return needs
}

// StateOf words a probe: a tool that is there but unusable is never "missing".
func StateOf(r Result) string {
	switch {
	case r.OK:
		return StateOK
	case strings.Contains(r.Detail, "< required"), strings.Contains(r.Detail, "on PATH, incompatible"):
		return StateTooOld
	case r.Found:
		return StateNotWorking
	case strings.HasSuffix(r.Detail, offPathDetail):
		return StateNotOnPath
	}
	return StateMissing
}

// Plan resolves how this need's tool could be installed.
func (n Need) Plan(home string) (Plan, error) {
	return ResolvePlan(RequestFor(n.Dep), home)
}
