package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/sprout-foundry/sprout/pkg/agent"
)

// Command represents a slash command
type Command interface {
	Name() string
	Description() string
	Execute(args []string, chatAgent *agent.Agent) error
}

// JSONCommand extends Command to support JSON output
type JSONCommand interface {
	Command
	ExecuteWithJSONOutput(args []string, chatAgent *agent.Agent, ctx *CommandContext) error
}

// CommandContext provides context for command execution
type CommandContext struct {
	OutputFormat OutputFormat
}

// OutputFormat defines output format for commands
type OutputFormat int

const (
	OutputText OutputFormat = iota
	OutputJSON
)

// UsageProvider is implemented by commands that want to surface a longer
// per-command help string via `/help <name>`.
type UsageProvider interface {
	Usage() string
}

// CompletableCommand is implemented by commands that support argument completion.
// Complete is only called when the cursor is at end-of-line.
type CompletableCommand interface {
	Command
	Complete(args []string, chatAgent *agent.Agent) []string
}

// SteerCapable is implemented by commands that can safely run mid-turn.
type SteerCapable interface {
	SafeDuringSteer() bool
}

// ArgAwareSteerCapable is implemented by commands whose steer safety depends on
// the invocation, not just the command. The steer gates consult it before
// falling back to SteerCapable.SafeDuringSteer, so a command with a safe
// non-interactive form and an unsafe interactive form can opt in per call.
type ArgAwareSteerCapable interface {
	SafeDuringSteerArgs(args []string) bool
}

// OutputCommand is implemented by commands that accept an output writer.
type OutputCommand interface {
	SetOutput(io.Writer)
}

var (
	defaultRegistry     *CommandRegistry
	defaultRegistryOnce sync.Once
)

// DefaultRegistry returns the process-wide default command registry.
func DefaultRegistry() *CommandRegistry {
	defaultRegistryOnce.Do(func() {
		defaultRegistry = NewCommandRegistry()
	})
	return defaultRegistry
}

// CommandRegistry manages all available slash commands
type CommandRegistry struct {
	commands map[string]Command
	aliases  map[string]string // short → canonical command name

	outputWriter io.Writer // when non-nil, passed to OutputCommand implementations

	candidatesOnce  sync.Once
	candidatesCache []string

	steerCandidatesOnce  sync.Once
	steerCandidatesCache []string
}

// NewCommandRegistry creates a new command registry
func NewCommandRegistry() *CommandRegistry {
	registry := &CommandRegistry{
		commands: make(map[string]Command),
		aliases:  make(map[string]string),
	}

	// Register built-in commands
	registry.Register(&HelpCommand{registry: registry})
	registry.Register(&ModelsCommand{})
	registry.Register(&ProvidersCommand{})
	registry.Register(&SessionsCommand{})
	registry.Register(&ClearCommand{})
	registry.Register(&ForkCommand{})
	registry.Register(&InitCommand{})
	registry.Register(&ExitCommand{})
	registry.Register(&CommitCommand{})
	registry.Register(&ExecCommand{})
	registry.Register(&ShellCommand{})

	// Register subagent configuration commands
	registry.Register(&SubagentConfigCommand{configType: "provider"})
	registry.Register(&SubagentConfigCommand{configType: "model"})

	// Register subagent persona commands
	registry.Register(&SubagentPersonasCommand{})
	registry.Register(&SubagentPersonaCommand{})
	registry.Register(&PersonaCommand{})

	// Register change tracking commands
	registry.Register(&ChangesCommand{})
	registry.Register(&StatusCommand{})
	registry.Register(&LogCommand{})
	registry.Register(&RollbackCommand{})
	registry.Register(&RewindCommand{})

	// Register MCP commands
	registry.Register(&MCPCommand{})

	// Register code review command
	registry.Register(&ReviewCommand{})
	registry.Register(&ReviewDeepCommand{})

	// Register compaction command
	registry.Register(&CompactCommand{})

	// Register transcript / diagnostics command
	registry.Register(&TranscriptCommand{})

	// Register the language guard's "view original" command
	registry.Register(&OriginalCommand{})
	registry.RegisterAlias("orig", "original")

	// Register search command
	registry.Register(&SearchCommand{})

	// Register skill command
	registry.Register(&SkillCommand{})

	// Register edit command
	registry.Register(&EditCommand{})

	// Register extend command

	// risk profile management
	registry.Register(&RiskProfileCommand{})

	// economy mode (delegate more work to the cheaper worker model)
	registry.Register(&EconomyCommand{})

	// Low-Context Mode inspection and override
	registry.Register(&ContextCommand{})

	registry.Register(&SetupCommand{})

	// interactive settings browser
	registry.Register(&SettingsCommand{})

	// visual usage dashboard
	registry.Register(&UsageCommand{})

	// output verbosity and tool invocation display
	registry.Register(&VerboseCommand{})
	registry.Register(&MouseCommand{})
	registry.Register(&TasksCommand{})
	registry.Register(&TaskCommand{})
	registry.Register(&ToolsCommand{})

	// expand a collapsed tool result (SP-171d)
	registry.Register(&ExpandCommand{})

	// Credential management
	registry.Register(&KeysCommand{})
	registry.RegisterAlias("key", "keys")

	// Platform account sign-in (the same sign-in as `sprout login`)
	registry.Register(&LoginCommand{})
	registry.Register(&LogoutCommand{})
	registry.Register(&WhoamiCommand{})

	// Custom provider management (in-chat wrapper for `sprout custom`)
	registry.Register(&CustomCommand{})

	// Agent state overview
	registry.Register(&InfoCommand{})

	// Code intelligence graph management
	registry.Register(&CodegraphCommand{})

	// Short aliases for the most-used commands.
	registry.RegisterAlias("m", "model")
	registry.RegisterAlias("p", "provider")
	registry.RegisterAlias("x", "exit")
	registry.RegisterAlias("q", "exit")
	registry.RegisterAlias("?", "help")
	registry.RegisterAlias("h", "help")
	registry.RegisterAlias("stats", "usage")
	registry.RegisterAlias("c", "commit")
	registry.RegisterAlias("s", "search")
	registry.RegisterAlias("e", "edit")
	registry.RegisterAlias("r", "review")
	// SC-7: aliases for remaining high-frequency commands.
	registry.RegisterAlias("cl", "clear")
	registry.RegisterAlias("cp", "compact")
	registry.RegisterAlias("st", "status")
	registry.RegisterAlias("rb", "rollback")
	registry.RegisterAlias("rw", "rewind")
	registry.RegisterAlias("ch", "changes")
	registry.RegisterAlias("cg", "codegraph")
	// common alternative names for commands
	registry.RegisterAlias("new", "clear")
	registry.RegisterAlias("resume", "sessions")

	return registry
}

// RegisterAlias maps a short name to a canonical command name. Looking up
// the alias via GetCommand or Execute resolves transparently. Aliases also
// participate in tab completion and "did you mean" suggestions.
func (r *CommandRegistry) RegisterAlias(short, canonical string) {
	if short == "" || canonical == "" {
		return
	}
	r.aliases[short] = canonical
}

// AliasesOf returns the set of aliases that resolve to the given canonical
// command name. Used by /help <name> to show alternate spellings.
func (r *CommandRegistry) AliasesOf(canonical string) []string {
	var out []string
	for short, target := range r.aliases {
		if target == canonical {
			out = append(out, short)
		}
	}
	return out
}

// CompletionCandidates returns all valid slash-command names (canonical
// plus aliases) sorted alphabetically. Used by the tab-completion
// CompletionProvider in the input reader. The result is cached since
// the registry is immutable after construction.
func (r *CommandRegistry) CompletionCandidates() []string {
	r.candidatesOnce.Do(func() {
		out := make([]string, 0, len(r.commands)+len(r.aliases))
		for name := range r.commands {
			out = append(out, name)
		}
		for alias := range r.aliases {
			out = append(out, alias)
		}
		sort.Strings(out)
		r.candidatesCache = out
	})
	return r.candidatesCache
}

// SteerCompletionCandidates returns the slash-command names (canonical
// plus aliases) that are safe to run mid-turn, sorted alphabetically.
// A command qualifies when it implements SteerCapable and reports
// SafeDuringSteer() == true — the same gate the steer panel's execution
// path uses. Aliases resolve through their canonical command. The result
// is cached since the registry is immutable after construction.
func (r *CommandRegistry) SteerCompletionCandidates() []string {
	r.steerCandidatesOnce.Do(func() {
		out := make([]string, 0, len(r.commands)+len(r.aliases))
		for name, cmd := range r.commands {
			if sc, ok := cmd.(SteerCapable); ok && sc.SafeDuringSteer() {
				out = append(out, name)
			}
		}
		for alias, canonical := range r.aliases {
			if cmd, ok := r.commands[canonical]; ok {
				if sc, ok := cmd.(SteerCapable); ok && sc.SafeDuringSteer() {
					out = append(out, alias)
				}
			}
		}
		sort.Strings(out)
		r.steerCandidatesCache = out
	})
	return r.steerCandidatesCache
}

// Register adds a command to the registry
func (r *CommandRegistry) Register(cmd Command) {
	r.commands[cmd.Name()] = cmd
}

// SetOutput sets the output writer for subsequent command executions.
// Only commands implementing OutputCommand will use it. When nil,
// commands default to os.Stdout (their normal behavior).
func (r *CommandRegistry) SetOutput(w io.Writer) {
	r.outputWriter = w
	if w == nil {
		// Clear any writer retained by a previously executed command so a
		// reused registry falls back to normal CLI output.
		for _, cmd := range r.commands {
			if oc, ok := cmd.(OutputCommand); ok {
				oc.SetOutput(nil)
			}
		}
	}
}

// Execute processes a slash command input
// Supports both / and ! prefixes (e.g. /exec ls or !exec ls)
func (r *CommandRegistry) Execute(input string, chatAgent *agent.Agent) error {
	trimmed := strings.TrimSpace(input)

	// Check for slash or bang prefix
	var prefix string
	if strings.HasPrefix(trimmed, "/") {
		prefix = "/"
	} else if strings.HasPrefix(trimmed, "!") {
		prefix = "!"
	} else {
		return errors.New("not a valid command (must start with / or !)")
	}

	// Parse command and arguments
	parts := strings.Fields(trimmed[1:]) // Remove leading prefix
	if len(parts) == 0 {
		return errors.New("empty command")
	}

	commandName := parts[0]
	args := parts[1:]

	// If using ! as prefix, default to exec command (to match other tools that use ! for shell commands)
	if prefix == "!" && commandName != "exec" {
		// Reconstruct the full command after the bang as exec arguments
		fullCommand := strings.Join(parts, " ")
		args = []string{fullCommand}
		commandName = "exec"
	}

	// Resolve aliases before dispatching.
	if canonical, ok := r.aliases[commandName]; ok {
		commandName = canonical
	}

	// Find and execute command
	cmd, exists := r.commands[commandName]
	if !exists {
		// did-you-mean suggestions in the error message.
		suggestions := r.SuggestCommands(commandName, 2)
		if len(suggestions) > 0 {
			return fmt.Errorf("%w /%s — did you mean /%s?", ErrUnknownCommand, commandName, strings.Join(suggestions, " or /"))
		}
		return fmt.Errorf("%w /%s", ErrUnknownCommand, commandName)
	}

	// Wire the agent's interrupt context into commands that support
	// SetContext, so Stop/Ctrl+C can abort long-running LLM calls.
	if contextSetter, ok := cmd.(interface{ SetContext(context.Context) }); ok && chatAgent != nil {
		contextSetter.SetContext(chatAgent.InterruptCtx())
	}

	// Wire the output writer if the command supports it.
	if r.outputWriter != nil {
		if oc, ok := cmd.(OutputCommand); ok {
			oc.SetOutput(r.outputWriter)
		}
	}

	// Check if command supports JSON output (--json flag is in args)
	if jsonCmd, ok := cmd.(JSONCommand); ok && contains(args, "--json") {
		ctx := &CommandContext{
			OutputFormat: OutputJSON,
		}
		// Filter out --json flag for the command
		filteredArgs := filterArgs(args, "--json")
		return jsonCmd.ExecuteWithJSONOutput(filteredArgs, chatAgent, ctx)
	}

	// Default execution for commands without context support
	return cmd.Execute(args, chatAgent)
}

// IsSlashCommand checks if input starts with a slash or bang
func (r *CommandRegistry) IsSlashCommand(input string) bool {
	trimmed := strings.TrimSpace(input)
	if strings.HasPrefix(trimmed, "!") {
		return len(strings.TrimSpace(trimmed[1:])) > 0
	}
	if !strings.HasPrefix(trimmed, "/") {
		return false
	}

	remainder := strings.TrimSpace(trimmed[1:])
	if remainder == "" {
		return false
	}

	commandName := strings.Fields(remainder)[0]
	if strings.Contains(commandName, "/") || strings.Contains(commandName, "\\") {
		return false
	}
	if !isLikelySlashCommandName(commandName) {
		return false
	}
	return true
}

func isLikelySlashCommandName(name string) bool {
	for _, r := range name {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// GetCommand returns a command by name. If name matches an alias, the
// canonical command is returned.
func (r *CommandRegistry) GetCommand(name string) (Command, bool) {
	if canonical, ok := r.aliases[name]; ok {
		name = canonical
	}
	cmd, exists := r.commands[name]
	return cmd, exists
}

// ListCommands returns all available commands
func (r *CommandRegistry) ListCommands() []Command {
	commands := make([]Command, 0, len(r.commands))
	for _, cmd := range r.commands {
		commands = append(commands, cmd)
	}
	return commands
}

// Helper functions for working with args and output

// contains checks if a string is in a slice
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// filterArgs removes specified items from a slice
func filterArgs(slice []string, item string) []string {
	filtered := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != item {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

// OutputWriter captures and buffers output
type OutputWriter struct {
	Buffer bytes.Buffer
}

// Write implements io.Writer
func (ow *OutputWriter) Write(p []byte) (n int, err error) {
	return ow.Buffer.Write(p)
}

// String returns the captured output
func (ow *OutputWriter) String() string {
	return ow.Buffer.String()
}

// WriteToOutput writes a string to os.Stdout
func WriteToOutput(output string) {
	os.Stdout.WriteString(output)
}

// WriteJSON writes an indented JSON representation of value to w.
func WriteJSON(w io.Writer, value interface{}) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// WriteJSONToOutput writes a JSON representation of value to stdout
func WriteJSONToOutput(value interface{}) error {
	return WriteJSON(os.Stdout, value)
}

// IsSafeDuringSteer reports whether cmd may run mid-turn for this invocation.
// A command that implements ArgAwareSteerCapable decides per call; otherwise
// SteerCapable.SafeDuringSteer applies. Commands implementing neither are
// unsafe. All steer gates must go through this so they cannot disagree.
func IsSafeDuringSteer(cmd Command, args []string) bool {
	if a, ok := cmd.(ArgAwareSteerCapable); ok {
		return a.SafeDuringSteerArgs(args)
	}
	if sc, ok := cmd.(SteerCapable); ok {
		return sc.SafeDuringSteer()
	}
	return false
}
