package commands

import (
	"io"
	"sort"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/sprout-foundry/sprout/pkg/console"
)

// helpGroups orders the /help listing by topic. Registered commands missing
// from every group are listed under helpOtherGroup, so a new command shows
// up even before it is placed here.
var helpGroups = []struct {
	title string
	names []string
}{
	{"Conversation", []string{"clear", "sessions", "search", "fork", "rewind", "compact", "edit", "expand", "original", "transcript"}},
	{"Code & git", []string{"commit", "review", "review-deep", "changes", "log", "rollback", "init", "codegraph", "exec", "shell", "task", "tasks"}},
	{"Model & agents", []string{"model", "provider", "persona", "subagent-provider", "subagent-model", "economy", "context"}},
	{"Settings", []string{"settings", "setup", "keys", "custom", "mcp", "skill", "risk-profile", "verbose", "tools", "mouse"}},
	{"Status & account", []string{"info", "status", "usage", "login", "logout", "whoami"}},
}

const helpOtherGroup = "Other"

// helpUnlisted are commands without a row: legacy spellings of another
// command, and the ones the closing lines cover.
var helpUnlisted = map[string]bool{"subagent-persona": true, "subagent-personas": true, "help": true, "exit": true}

const (
	helpIndent      = "  "
	helpGap         = "  "
	helpMaxLabelW   = 24
	helpMinDescW    = 20
	helpDefaultCols = 80
)

type helpRow struct{ label, desc string }

type helpSection struct {
	title string
	rows  []helpRow
}

// helpSections groups every registered command for the /help listing.
func (h *HelpCommand) helpSections() []helpSection {
	grouped := make(map[string]bool)
	var sections []helpSection
	for _, g := range helpGroups {
		var rows []helpRow
		for _, name := range g.names {
			if cmd, ok := h.registry.GetCommand(name); ok {
				rows = append(rows, helpRow{h.helpLabel(name), cmd.Description()})
				grouped[name] = true
			}
		}
		if len(rows) > 0 {
			sections = append(sections, helpSection{g.title, rows})
		}
	}

	var other []helpRow
	for _, cmd := range h.registry.ListCommands() {
		name := cmd.Name()
		if grouped[name] || helpUnlisted[name] {
			continue
		}
		other = append(other, helpRow{h.helpLabel(name), cmd.Description()})
	}
	if len(other) > 0 {
		sort.Slice(other, func(i, j int) bool { return other[i].label < other[j].label })
		sections = append(sections, helpSection{helpOtherGroup, other})
	}
	return sections
}

// helpLabel is "/name (/alias, …)", shortest alias first.
func (h *HelpCommand) helpLabel(name string) string {
	aliases := h.registry.AliasesOf(name)
	if len(aliases) == 0 {
		return "/" + name
	}
	sort.Slice(aliases, func(i, j int) bool {
		if len(aliases[i]) != len(aliases[j]) {
			return len(aliases[i]) < len(aliases[j])
		}
		return aliases[i] < aliases[j]
	})
	return "/" + name + " (/" + strings.Join(aliases, ", /") + ")"
}

// writeCommandList prints the grouped two-column command list, wrapping
// descriptions under their column to fit cols.
func (h *HelpCommand) writeCommandList(w io.Writer, cols int) {
	if cols <= 0 {
		cols = helpDefaultCols
	}
	sections := h.helpSections()

	labelW := 0
	for _, s := range sections {
		for _, r := range s.rows {
			labelW = max(labelW, runewidth.StringWidth(r.label))
		}
	}
	labelW = min(labelW, helpMaxLabelW)
	descCol := len(helpIndent) + labelW + len(helpGap)
	descW := cols - descCol
	if descW < helpMinDescW {
		// Too narrow for two columns: descriptions go on their own rows.
		descCol = len(helpIndent) * 2
		descW = max(cols-descCol, 1)
	}
	pad := strings.Repeat(" ", descCol)

	var b strings.Builder
	b.WriteString("\n")
	console.GlyphInfo.Fprintln(&b, "Slash commands")
	for _, s := range sections {
		b.WriteString("\n" + s.title + "\n")
		for _, r := range s.rows {
			desc := console.WrapWords(r.desc, descW)
			head := helpIndent + r.label
			if headW := runewidth.StringWidth(head); headW+len(helpGap) <= descCol {
				b.WriteString(head + strings.Repeat(" ", descCol-headW) + desc[0] + "\n")
				desc = desc[1:]
			} else {
				b.WriteString(runewidth.Truncate(head, cols, "…") + "\n")
			}
			for _, line := range desc {
				b.WriteString(pad + line + "\n")
			}
		}
	}

	b.WriteString("\n")
	for _, line := range []string{
		"/help <command> for details · ? for keyboard shortcuts",
		"Exit with /exit, Ctrl+D, or by typing exit",
	} {
		b.WriteString(strings.Join(console.WrapWords(line, cols), "\n") + "\n")
	}
	b.WriteString("\n")
	_, _ = io.WriteString(w, b.String())
}
