//go:build !js

package cmd

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/sprout-foundry/sprout/pkg/buildinfo"
)

// versionCmd represents the version command
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version information",
	Long: `Print detailed version information including:
• Application version
• Go runtime version
• Build information
• Git commit hash (if available)

This command supports both --version and -v flags as well as the standalone version command.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		printVersionInfo()
		return nil
	},
}

// versionInfo holds the build-time version information
var (
	// Set at build time via -ldflags into pkg/buildinfo (shared with the
	// WebUI bootstrap payload and the update checker).
	version   = buildinfo.Version // Semantic version (e.g., "v1.0.0")
	buildDate = buildinfo.Date    // Build timestamp
	gitCommit = buildinfo.Commit  // Git commit hash
	gitTag    = buildinfo.Tag     // Git tag (if building from tag)
	goVersion = runtime.Version()
)

// init adds flags and sets up the version command
func init() {
	// Add version command to root
	rootCmd.AddCommand(versionCmd)

	// Add --version and -v flags to root command
	rootCmd.Flags().BoolP("version", "v", false, "Print version information and exit")
	rootCmd.Flags().BoolVar(&agentLogin, "login", false, "Run the interactive login flow (provider selection + API key setup) and exit")

	// Hook into the root command's pre-run to handle version flags
	originalPreRunE := rootCmd.PersistentPreRunE
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		// Check if version flag is set
		if versionFlag, _ := cmd.Flags().GetBool("version"); versionFlag {
			printVersionInfo()
			os.Exit(0)
		}

		// Call original pre-run if it exists
		if originalPreRunE != nil {
			return originalPreRunE(cmd, args)
		}
		return nil
	}
}

// printVersionInfo prints comprehensive version information
func printVersionInfo() {
	fmt.Printf("sprout version %s\n", version)

	// Add build information if available
	if buildDate != "unknown" {
		fmt.Printf("Build date: %s\n", buildDate)
	}

	// Add git information if available
	if gitCommit != "" {
		fmt.Printf("Git commit: %s\n", gitCommit)
		if gitTag != "" && gitTag != version {
			fmt.Printf("Git tag: %s\n", gitTag)
		}
	}

	fmt.Printf("Go version: %s\n", goVersion)

	// Add module information from build info
	if info, ok := debug.ReadBuildInfo(); ok {
		fmt.Printf("Module: %s\n", info.Main.Path)
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			fmt.Printf("Module version: %s\n", info.Main.Version)
		}
	}

	fmt.Printf("Platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
}
