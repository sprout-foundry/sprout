package cmd

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/agent"
)

// The tool use a run reports is read by name from --output-json.
func TestAgentResultMetrics_ToolUsageJSON(t *testing.T) {
	m := AgentResultMetrics{
		Tools:         []agent.ToolUsage{{Name: "shell_command", Calls: 2, DurationMs: 9000, ResultBytes: 4000}},
		ShellCommands: []agent.ToolUsage{{Name: "npm test", Calls: 2, DurationMs: 9000, ResultBytes: 4000}},
	}
	b, err := json.Marshal(m)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"tools":[{"name":"shell_command","calls":2,"duration_ms":9000,"result_bytes":4000}]`)
	assert.Contains(t, string(b), `"shell_commands":[{"name":"npm test","calls":2,"duration_ms":9000,"result_bytes":4000}]`)

	b, err = json.Marshal(AgentResultMetrics{})
	require.NoError(t, err)
	assert.NotContains(t, string(b), `"tools"`)
}
