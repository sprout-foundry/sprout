package agent

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
)

// ToolUsage is how one tool, or one shell command, was used in a run: how
// often, how long it took and how much its results added to the
// conversation.
type ToolUsage struct {
	Name        string `json:"name"`
	Calls       int    `json:"calls"`
	DurationMs  int64  `json:"duration_ms"`
	ResultBytes int64  `json:"result_bytes"`
}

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
	u := m[key]
	if u == nil {
		u = &ToolUsage{Name: key}
		m[key] = u
	}
	u.Calls++
	u.DurationMs += ms
	u.ResultBytes += bytes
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

// shellCommandKey names what a shell command runs, for grouping: the first
// part of its first line that is not a cd, as up to three words with
// environment assignments and flags left out ("CI=1 npm test -- --run" is
// "npm test").
func shellCommandKey(command string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(command), "\n")
	for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == '&' || r == ';' || r == '|' }) {
		var words []string
		for _, w := range strings.Fields(part) {
			if strings.HasPrefix(w, "-") || (strings.Contains(w, "=") && len(words) == 0) {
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
