//go:build !js

package cmd

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/sprout-foundry/sprout/pkg/history"
	"github.com/sprout-foundry/sprout/pkg/secretdetect"
	"github.com/sprout-foundry/sprout/pkg/utils"
	"golang.org/x/term"
)

var rawLog bool // Flag to indicate if raw verbose log should be displayed

var logCmd = &cobra.Command{
	Use:   "log",
	Short: "Show the file-change revisions sprout has made in this project",
	Long: `Show every file-change revision sprout has recorded in this project, so you
can review, revert, or restore them. Pass --raw-log to print the internal log file.

To prune stored revisions, use 'sprout history clear'.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if rawLog {
			displayVerboseLog()
			return nil
		}
		// Non-interactive (piped/closed stdin) — print every revision and
		// exit, like the /log slash command's non-terminal fallback. The
		// interactive loop spins forever on a closed stdin.
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			out, err := history.PrintRevisionHistoryBuffer()
			if err != nil {
				return err
			}
			fmt.Print(out)
			return nil
		}
		return history.PrintRevisionHistory()
	},
}

func init() {
	logCmd.Flags().BoolVar(&rawLog, "raw-log", false, "Display the raw verbose internal log file (.sprout/project.log)")
}

// displayVerboseLog reads and displays the verbose log to a buffer for seamless console experience
func displayVerboseLog() {
	// The log file path is hardcoded in pkg/utils/logger.go
	// We need to ensure the .sprout directory exists before trying to open the log file.
	logDirPath := ".sprout"
	if _, err := os.Stat(logDirPath); os.IsNotExist(err) {
		fmt.Printf("Log directory %s does not exist. No log entries yet.\n", logDirPath)
		return
	}

	utils.AdoptProjectLog()
	logFilePath := utils.ProjectLogPath

	file, err := os.Open(logFilePath)
	if os.IsNotExist(err) {
		fmt.Printf("Verbose log file not found at %s. No log entries yet.\n", logFilePath)
		return
	}
	if err != nil {
		log.Fatalf("Failed to open verbose log file %s: %v", logFilePath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		log.Fatalf("Failed to read verbose log file: %v", err)
	}

	if len(lines) == 0 {
		fmt.Println("Verbose log file is empty.")
		return
	}

	// Get the last 20000 lines
	const maxLinesToDisplay = 20000
	startIndex := 0
	if len(lines) > maxLinesToDisplay {
		startIndex = len(lines) - maxLinesToDisplay
	}
	displayLines := lines[startIndex:]

	// Write to buffer instead of interactive display
	var buffer strings.Builder
	buffer.WriteString(fmt.Sprintf("Displaying last %d lines of %s (total %d lines available):\n", len(displayLines), logFilePath, len(lines)))
	buffer.WriteString(strings.Repeat("=", 80) + "\n")

	for _, line := range displayLines {
		// Redact credential patterns from log lines
		redactedLine := secretdetect.RedactOpaque(line)
		buffer.WriteString(redactedLine + "\n")
	}

	buffer.WriteString(strings.Repeat("=", 80) + "\n")

	// Output the entire buffer at once
	fmt.Print(buffer.String())
}
