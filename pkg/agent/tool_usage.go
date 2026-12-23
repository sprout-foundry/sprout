package agent

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/sprout-foundry/sprout/pkg/agent/subagents"
)

type ToolUsage = subagents.ToolUsage

// maxShellCommandUsage bounds the shell commands a run reports: the costly
// ones, not every one-off.
const maxShellCommandUsage = 15

const shellToolName = "shell_command"

// toolUsageRecorder tallies tool_start/tool_end events by tool, and shell
// commands by what they run ("npm test", "go test ./...").
type toolUsageRecorder struct {
	mu       sync.Mutex
	tools    map[string]*ToolUsage
	commands map[string]*ToolUsage
	pending  map[string]string // tool call id → command key
}

func (a *Agent) toolUsageRecorder() *toolUsageRecorder {
	a.toolUsageOnce.Do(func() { a.toolUsage = newToolUsageRecorder() })
	return a.toolUsage
}

// ToolUsage is how the run used its tools and, among its shell commands,
// the costliest ones, longest first.
func (a *Agent) ToolUsage() (tools, commands []ToolUsage) {
	if a == nil {
		return nil, nil
	}
	return a.toolUsageRecorder().usage()
}

func newToolUsageRecorder() *toolUsageRecorder {
	return &toolUsageRecorder{
		tools:    map[string]*ToolUsage{},
		commands: map[string]*ToolUsage{},
		pending:  map[string]string{},
	}
}

func (r *toolUsageRecorder) start(payload map[string]interface{}) {
	if r == nil || payload["tool_name"] != shellToolName {
		return
	}
	id, _ := payload["tool_call_id"].(string)
	raw, _ := payload["arguments"].(string)
	var args struct {
		Command string `json:"command"`
	}
	if id == "" || json.Unmarshal([]byte(raw), &args) != nil {
		return
	}
	if key := shellCommandKey(args.Command); key != "" {
		r.mu.Lock()
		r.pending[id] = key
		r.mu.Unlock()
	}
}

func (r *toolUsageRecorder) end(payload map[string]interface{}) {
	if r == nil {
		return
	}
	name, _ := payload["tool_name"].(string)
	if name == "" {
		return
	}
	id, _ := payload["tool_call_id"].(string)
	ms := int64Of(payload["duration_ms"])
	bytes := int64Of(payload["result_length"])
	r.mu.Lock()
	defer r.mu.Unlock()
	add(r.tools, name, ms, bytes)
	if key, ok := r.pending[id]; ok {
		delete(r.pending, id)
		add(r.commands, key, ms, bytes)
	}
}

// merge adds another run's usage, a subagent's, to this one.
func (r *toolUsageRecorder) merge(tools, commands []ToolUsage) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range tools {
		addUsage(r.tools, u)
	}
	for _, u := range commands {
		addUsage(r.commands, u)
	}
}

// usage returns the tools and the costliest shell commands, longest first.
func (r *toolUsageRecorder) usage() (tools, commands []ToolUsage) {
	if r == nil {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tools = sortedUsage(r.tools)
	commands = sortedUsage(r.commands)
	if len(commands) > maxShellCommandUsage {
		commands = commands[:maxShellCommandUsage]
	}
	return tools, commands
}

func add(m map[string]*ToolUsage, key string, ms, bytes int64) {
	addUsage(m, ToolUsage{Name: key, Calls: 1, DurationMs: ms, ResultBytes: bytes})
}

func addUsage(m map[string]*ToolUsage, more ToolUsage) {
	u := m[more.Name]
	if u == nil {
		u = &ToolUsage{Name: more.Name}
		m[more.Name] = u
	}
	u.Calls += more.Calls
	u.DurationMs += more.DurationMs
	u.ResultBytes += more.ResultBytes
}

func sortedUsage(m map[string]*ToolUsage) []ToolUsage {
	out := make([]ToolUsage, 0, len(m))
	for _, u := range m {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DurationMs != out[j].DurationMs {
			return out[i].DurationMs > out[j].DurationMs
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func int64Of(v interface{}) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

// shellRedirect matches a redirection ("2>&1", ">/dev/null", "< in.txt"),
// which says nothing about what a command runs.
var shellRedirect = regexp.MustCompile(`[0-9]*(>>?|<)(&[0-9-]+|\s*[^\s&;|]+)?`)

// commandWrappers run the command that follows them; "timeout" also takes
// a duration first.
var commandWrappers = map[string]bool{"time": true, "env": true, "sudo": true, "nohup": true, "exec": true, "command": true, "nice": true, "timeout": true}

// shellCommandKey names what a shell command runs, for grouping: the first
// part of its first line that is not a cd, as up to three words with
// redirections, environment assignments, wrappers and flags left out
// ("CI=1 time npm test -- --run 2>&1" is "npm test").
func shellCommandKey(command string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(command), "\n")
	line = shellRedirect.ReplaceAllString(line, " ")
	for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == '&' || r == ';' || r == '|' }) {
		var words []string
		afterTimeout := false
		for _, w := range strings.Fields(part) {
			leading := len(words) == 0
			wasTimeout := afterTimeout
			afterTimeout = false
			switch {
			case strings.HasPrefix(w, "-"):
				continue
			case leading && strings.Contains(w, "="):
				continue
			case leading && wasTimeout && strings.TrimRight(w, "0123456789.smhd") == "":
				continue
			case leading && commandWrappers[w]:
				afterTimeout = w == "timeout"
				continue
			}
			if len(w) > 60 {
				w = w[:60]
			}
			words = append(words, w)
			if len(words) == 3 {
				break
			}
		}
		if len(words) == 0 || words[0] == "cd" {
			continue
		}
		return strings.Join(words, " ")
	}
	return ""
}
