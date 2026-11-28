package agent

import (
	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
)

// SetQueryTools limits the agent's next query to the named tools, on top of
// every other narrowing (profile, persona, provider). It returns the names
// this build has; names it does not have are dropped. nil or no known names
// lift the limit.
func (a *Agent) SetQueryTools(names []string) []string {
	reg := tools.GetNewToolRegistry()
	var known []string
	set := make(map[string]struct{}, len(names))
	for name := range makeAllowedToolSet(names) {
		if _, ok := reg.Lookup(name); !ok {
			continue
		}
		set[name] = struct{}{}
		known = append(known, name)
	}
	a.queryToolsMu.Lock()
	defer a.queryToolsMu.Unlock()
	if len(known) == 0 {
		a.queryTools = nil
		return nil
	}
	a.queryTools = set
	return known
}

// queryToolAllowSet is the running query's tool limit, or nil for none.
func queryToolAllowSet(a *Agent) map[string]struct{} {
	if a == nil {
		return nil
	}
	a.queryToolsMu.RLock()
	defer a.queryToolsMu.RUnlock()
	return a.queryTools
}
