package commands

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// HelpCommand implements the /help slash command
type HelpCommand struct {
	registry *CommandRegistry
	stdout   io.Writer
	// cols overrides the terminal width the list is laid out for.
	cols int
}

func (h *HelpCommand) SetOutput(w io.Writer) { h.stdout = w }

func (h *HelpCommand) out() io.Writer {
	if h.stdout != nil {
		return h.stdout
	}
	return os.Stdout
}

// Name returns the command name
func (h *HelpCommand) Name() string {
	return "help"
}

// SafeDuringSteer returns true - /help is read-only
func (h *HelpCommand) SafeDuringSteer() bool {
	return true
}

// Description returns the command description
func (h *HelpCommand) Description() string {
	return "Show help information and available slash commands"
}

// Usage returns the detailed help text shown by `/help help`.
func (h *HelpCommand) Usage() string {
	return strings.Join([]string{
		"/help              List all slash commands.",
		"/help <command>    Show detailed help for a specific command.",
		"/help <alias>      Resolves aliases (e.g. /help m → /help model).",
		"",
		"Aliases: /h, /?",
	}, "\n")
}

// Execute prints the grouped command list, or with an argument the help
// for one command.
func (h *HelpCommand) Execute(args []string, chatAgent *agent.Agent) error {
	if len(args) > 0 {
		return h.printCommandHelp(strings.TrimPrefix(args[0], "/"))
	}
	cols := h.cols
	if cols <= 0 {
		cols = console.StdoutColumns()
	}
	h.writeCommandList(h.out(), cols)
	return nil
}

// Complete provides argument completions for /help. Suggests command
// names (canonical and aliases) from the registry.
func (h *HelpCommand) Complete(args []string, chatAgent *agent.Agent) []string {
	prefix := ""
	if len(args) > 0 {
		prefix = args[len(args)-1]
	}
	candidates := h.registry.CompletionCandidates()
	var matches []string
	for _, name := range candidates {
		if prefix == "" || strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	return matches
}

// printCommandHelp emits a single command's detailed help. Commands that
// implement UsageProvider supply their own multi-line usage text; others
// fall back to Description.
func (h *HelpCommand) printCommandHelp(name string) error {
	// Resolve aliases so /help m → /help models.
	resolved := name
	if canonical, ok := h.registry.aliases[name]; ok {
		resolved = canonical
	}

	cmd, exists := h.registry.GetCommand(resolved)
	if !exists {
		suggestions := h.registry.SuggestCommands(name, 2)
		if len(suggestions) > 0 {
			return fmt.Errorf("no such command: /%s — did you mean /%s?", name, strings.Join(suggestions, " or /"))
		}
		return fmt.Errorf("no such command: /%s", name)
	}

	fmt.Fprintln(h.out())
	console.GlyphInfo.Fprintf(h.out(), "/%s — %s", cmd.Name(), cmd.Description())
	fmt.Fprintln(h.out())

	aliases := h.registry.AliasesOf(cmd.Name())
	if len(aliases) > 0 {
		sort.Strings(aliases)
		aliasParts := make([]string, len(aliases))
		for i, a := range aliases {
			aliasParts[i] = "/" + a
		}
		fmt.Fprintf(h.out(), "Aliases: %s\n\n", strings.Join(aliasParts, ", "))
	}

	if u, ok := cmd.(UsageProvider); ok {
		fmt.Fprintln(h.out(), u.Usage())
	} else {
		fmt.Fprintln(h.out(), "(No additional usage details available.)")
	}
	fmt.Fprintln(h.out())
	return nil
}
