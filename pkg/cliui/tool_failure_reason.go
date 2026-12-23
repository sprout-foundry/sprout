//go:build !js

package cliui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// minFailureReasonCols keeps a reason readable when the end line already
// fills the terminal; the row wraps rather than shrinking to a stub.
const minFailureReasonCols = 20

// toolFailureText is the error a failed tool call reported. Seed puts the
// handler's error in the result; "error" carries failures with no result.
func toolFailureText(data map[string]interface{}) string {
	if msg, _ := data["error"].(string); msg != "" {
		return msg
	}
	result, _ := data["result"].(string)
	return result
}

// toolFailureReason condenses an error chain to its last meaningful clause
// for the tool's end line, with absolute paths made relative to workDir or
// shortened. The full error stays in the tool result and /expand.
func toolFailureReason(errText, workDir string) string {
	line := firstNonEmptyLine(terminalEscape.ReplaceAllString(errText, ""))
	line = strings.TrimSpace(strings.TrimPrefix(line, "Error:"))
	line = shortenAbsPaths(line, workDir)
	clauses := strings.Split(line, ": ")
	for i := len(clauses) - 1; i >= 0; i-- {
		clause := strings.TrimSpace(clauses[i])
		if clause != "" && !isBarePath(clause) {
			return clause
		}
	}
	return line
}

// toolFailureSuffix renders the reason after an end line, truncated so the
// row fits within cols.
func toolFailureSuffix(line, reason string, cols int) string {
	if reason == "" {
		return ""
	}
	const sep = " · "
	budget := cols - runewidth.StringWidth(terminalEscape.ReplaceAllString(line, "")) - runewidth.StringWidth(sep)
	reason = runewidth.Truncate(reason, max(budget, minFailureReasonCols), "…")
	return " " + console.Esc(console.ColorDim) + "· " + console.Esc(console.ColorRed) + reason + console.Esc(console.ColorReset)
}

// toolWorkDir is the folder failure reasons show paths relative to.
func toolWorkDir(chatAgent *agent.Agent) string {
	if chatAgent != nil {
		if dir := chatAgent.GetProjectFolder(); dir != "" {
			return dir
		}
	}
	dir, _ := os.Getwd()
	return dir
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

func isBarePath(s string) bool {
	return !strings.ContainsAny(s, " \t") && strings.Contains(s, "/")
}

var absPathPattern = regexp.MustCompile(`(^|[\s"'(=\[])(/[^\s"'():,\]]+)`)

func shortenAbsPaths(s, workDir string) string {
	roots := pathRoots(workDir)
	home, _ := os.UserHomeDir()
	return absPathPattern.ReplaceAllStringFunc(s, func(m string) string {
		sub := absPathPattern.FindStringSubmatch(m)
		return sub[1] + shortenAbsPath(sub[2], roots, home)
	})
}

// pathRoots lists workDir both as given and with symlinks resolved, since
// errors often name the resolved form (/private/var vs /var on macOS).
func pathRoots(workDir string) []string {
	if workDir == "" {
		return nil
	}
	roots := []string{filepath.Clean(workDir)}
	if resolved, err := filepath.EvalSymlinks(workDir); err == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	return roots
}

func shortenAbsPath(p string, roots []string, home string) string {
	for _, root := range roots {
		if p == root {
			return "."
		}
		if rel, ok := strings.CutPrefix(p, root+string(filepath.Separator)); ok {
			return rel
		}
	}
	if home != "" {
		if rel, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
			return "~/" + rel
		}
	}
	return "…/" + filepath.Base(p)
}

// failedToolSuffix is the " · reason" a failed tool's end line ends with.
func failedToolSuffix(line string, data map[string]interface{}, chatAgent *agent.Agent) string {
	reason := toolFailureReason(toolFailureText(data), toolWorkDir(chatAgent))
	return toolFailureSuffix(line, reason, console.StdoutColumns())
}
