package agent

import (
	"testing"

	core "github.com/sprout-foundry/seed/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/events"
)

func TestShellCommandKey(t *testing.T) {
	for command, want := range map[string]string{
		"npm test":               "npm test",
		"CI=1 npm test -- --run": "npm test",
		"cd /work/app && npm run build 2>&1 | tail": "npm run build",
		"go test ./pkg/... -count=1":                "go test ./pkg/...",
		"node .sprout/checks/app-check.mjs\necho":   "node .sprout/checks/app-check.mjs",
		"npm test 2>&1":                             "npm test",
		"npm test >/dev/null 2>&1 || true":          "npm test",
		"time npm test":                             "npm test",
		"env CI=1 npm test":                         "npm test",
		"sudo -E npm test":                          "npm test",
		"timeout 300 npm test":                      "npm test",
		"go test ./... > /tmp/out.txt 2>&1":         "go test ./...",
		"cd /work/app":                              "",
		"":                                          "",
	} {
		assert.Equal(t, want, shellCommandKey(command), command)
	}
}

// Tool events tally by tool and shell commands by what they run, longest
// first; an end without a start still counts for its tool.
func TestRichEventPublisherTalliesToolUsage(t *testing.T) {
	a := newTestAgent(t)
	p := newRichEventPublisher(events.NewEventBus(), a)
	run := func(id, tool, args string, ms, bytes int) {
		p.Publish(core.EventTypeToolStart, map[string]interface{}{"tool_call_id": id, "tool_name": tool, "arguments": args})
		p.Publish(core.EventTypeToolEnd, map[string]interface{}{"tool_call_id": id, "tool_name": tool, "duration_ms": int64(ms), "result_length": bytes})
	}
	run("1", "shell_command", `{"command":"npm test"}`, 9000, 4000)
	run("2", "shell_command", `{"command":"CI=1 npm test -- --run"}`, 8000, 3000)
	run("3", "shell_command", `{"command":"ls src"}`, 100, 200)
	run("4", "read_file", `{"path":"src/App.tsx"}`, 5, 1500)
	p.Publish(core.EventTypeToolEnd, map[string]interface{}{"tool_call_id": "5", "tool_name": "read_file", "duration_ms": int64(5), "result_length": 500})

	tools, commands := a.ToolUsage()
	require.Equal(t, []ToolUsage{
		{Name: "shell_command", Calls: 3, DurationMs: 17100, ResultBytes: 7200},
		{Name: "read_file", Calls: 2, DurationMs: 10, ResultBytes: 2000},
	}, tools)
	require.Equal(t, []ToolUsage{
		{Name: "npm test", Calls: 2, DurationMs: 17000, ResultBytes: 7000},
		{Name: "ls src", Calls: 1, DurationMs: 100, ResultBytes: 200},
	}, commands)
}

func TestToolUsageKeepsTheCostliestCommands(t *testing.T) {
	r := newToolUsageRecorder()
	for i := 0; i < maxShellCommandUsage+5; i++ {
		id := string(rune('a' + i))
		r.start(map[string]interface{}{"tool_call_id": id, "tool_name": "shell_command", "arguments": `{"command":"step ` + id + `"}`})
		r.end(map[string]interface{}{"tool_call_id": id, "tool_name": "shell_command", "duration_ms": float64(i)})
	}
	_, commands := r.usage()
	require.Len(t, commands, maxShellCommandUsage)
	assert.Equal(t, int64(maxShellCommandUsage+4), commands[0].DurationMs)
}

func TestSubagentToolUsageAddsToTheParents(t *testing.T) {
	a := newTestAgent(t)
	a.toolUsageRecorder().merge([]ToolUsage{{Name: "read_file", Calls: 1, DurationMs: 5, ResultBytes: 100}}, nil)
	a.RollupSubagentUsage(&SubagentResult{
		Tools:         []ToolUsage{{Name: "read_file", Calls: 2, DurationMs: 10, ResultBytes: 300}, {Name: "shell_command", Calls: 1, DurationMs: 900}},
		ShellCommands: []ToolUsage{{Name: "npm test", Calls: 1, DurationMs: 900}},
	})

	tools, commands := a.ToolUsage()
	require.Equal(t, []ToolUsage{
		{Name: "shell_command", Calls: 1, DurationMs: 900},
		{Name: "read_file", Calls: 3, DurationMs: 15, ResultBytes: 400},
	}, tools)
	require.Equal(t, []ToolUsage{{Name: "npm test", Calls: 1, DurationMs: 900}}, commands)
}
