// Package agent: conversation state, tokens/cost, tasks, output, and file reading.
package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// GetMessages returns the current conversation messages
func (a *Agent) GetMessages() []api.Message {
	if a.state == nil {
		return nil
	}
	return a.state.GetMessages()
}

// SetMessages sets the conversation messages (for restore)
func (a *Agent) SetMessages(messages []api.Message) {
	if a.state != nil {
		a.state.SetMessages(messages)
	}
}

// AddMessage adds a single message to the conversation history
func (a *Agent) AddMessage(message api.Message) {
	if a.state != nil {
		a.state.AddMessage(message)
	}
}

// GetContextTokens returns the current and max token counts for the active model's context window.
func (a *Agent) GetContextTokens() (used, limit int) {
	if a == nil || a.state == nil {
		return 0, 0
	}
	return a.state.GetCurrentContextTokens(), a.state.GetMaxContextTokens()
}

// GetTotalCost returns the total cost of the conversation
func (a *Agent) GetTotalCost() float64 {
	return a.state.GetTotalCost()
}

// GetChargedCostTotal returns the total charged cost
func (a *Agent) GetChargedCostTotal() float64 {
	if a.state == nil {
		return 0
	}
	return a.state.GetChargedCostTotal()
}

// GetTokenCostTotal returns the total token-based cost
func (a *Agent) GetTokenCostTotal() float64 {
	if a.state == nil {
		return 0
	}
	return a.state.GetTokenCostTotal()
}

// GetRole returns the role whose model selection this agent's
// usage is attributed to (a configuration.Role* constant, "coder" for the
// primary agent). Empty when the agent was built before role stamping
// (callers bucket it under "unknown").
func (a *Agent) GetRole() string {
	return a.role
}

// SetRole sets the role the agent's model calls are attributed
// to. The primary constructor stamps the coder role (the main conversation
// loop is the coder's); entry points whose loop serves a different purpose
// re-stamp it here — e.g. the planning entry point stamps the planner role
// so the plan agent's metering is attributed to the planner, not the coder.
func (a *Agent) SetRole(role string) {
	if a == nil {
		return
	}
	a.role = role
}

// GetRoleUsage returns the per-role token/cost totals
// accumulated for this agent, sorted by role. Nil when no cost
// entry carried a role yet.
func (a *Agent) GetRoleUsage() []RoleUsage {
	if a.state == nil {
		return nil
	}
	return a.state.GetRoleUsage()
}

// GetTaskActions returns completed task actions
func (a *Agent) GetTaskActions() []TaskAction {
	mu := a.state.GetTaskActionsMutex()
	mu.RLock()
	defer mu.RUnlock()
	return a.state.GetTaskActions()
}

// IsInteractiveMode returns true if running in interactive mode
func (a *Agent) IsInteractiveMode() bool {
	return configuration.GetEnvSimple("INTERACTIVE") == "1" ||
		(a != nil && !a.IsSubagent())
}

// SetStatsUpdateCallback sets a callback for token/cost updates
func (a *Agent) SetStatsUpdateCallback(callback func(int, float64)) {
	a.statsUpdateCallback.Store(callback)
}

// OutputRouter returns the current output router (nil if not initialized)
func (a *Agent) OutputRouter() *OutputRouter { return a.output.GetOutputRouter() }

// SetTerminalWriter registers the terminal sink used for terminal messages.
// When set, every writeTerminalMessage path (including RouteTerminalOnly and
// the print-line fallback) routes here instead of raw stdout. ACP supplies a
// no-op sink to keep the protocol channel the only output.
func (a *Agent) SetTerminalWriter(fn func(string)) {
	if a == nil || a.output == nil {
		return
	}
	a.output.SetTerminalWriter(fn)
}

// PrintTerminalOnly writes text to the terminal without publishing to the event bus.
// Use this for output already published via a more specific event type.
func (a *Agent) PrintTerminalOnly(text string) {
	if a == nil {
		return
	}
	if a.output == nil {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		fmt.Print(text)
		return
	}
	router := a.output.GetOutputRouter()
	if router == nil {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		fmt.Print(text)
		return
	}
	router.RouteTerminalOnly(text)
}

// SetTraceSession sets the trace session for dataset collection
func (a *Agent) SetTraceSession(traceSession interface{}) {
	a.traceSession = traceSession
	a.state.SetTraceSession(traceSession)
}

// ReadFileContent reads the content of a file from the project folder.
// The path is resolved relative to the agent's project folder.
// Returns an error if the file does not exist or cannot be read.
func (a *Agent) ReadFileContent(path string) (string, error) {
	if a == nil {
		return "", agenterrors.NewValidation("agent is nil", nil)
	}
	projectFolder := a.currentProjectFolder()
	absPath := filepath.Join(projectFolder, path)
	data, err := os.ReadFile(absPath)
	if err != nil {
		return "", agenterrors.Wrap(err, fmt.Sprintf("failed to read file %s", path))
	}
	return string(data), nil
}
