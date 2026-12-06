//go:build !js

package cmd

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/sprout-foundry/sprout/pkg/acp"
	"github.com/sprout-foundry/sprout/pkg/agent"
)

// runACPCommand serves the Agent Client Protocol over this process's stdio
// until the client disconnects. No REPL, WebUI, daemon or agent is started
// here: sessions and their agents are created lazily by the ACP server.
func runACPCommand(cmd *cobra.Command) error {
	if daemonMode {
		return usageErrorf(cmd, "--acp cannot be combined with --daemon")
	}
	if agentAutomateSessionFile != "" {
		return usageErrorf(cmd, "--acp cannot be combined with automation")
	}
	if agentWorkflowConfig != "" {
		return usageErrorf(cmd, "--acp cannot be combined with --workflow-config (scripted workflows are not supported in ACP mode)")
	}
	if agentAutomateRecordFile != "" {
		return usageErrorf(cmd, "--acp cannot be combined with --automate-record-file")
	}
	// Propagate the deterministic mock provider the way the CLI does: real
	// sessions use the project's configured provider unless --mock-llm is
	// asked for, in which case no network or API keys are needed (CI gate,
	// offline demos, protocol smoke tests).
	agent.UseMockLLM = agentMockLLM

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return acp.Serve(ctx, acp.ServerConfig{
		GlobalDir: resolveGlobalConfigDir(),
		// --provider and --model combine into the "provider:model" spec the
		// agent constructors accept, exactly as the interactive CLI does. Each
		// ACP session's agent resolves it through its own layered config.
		Model: providerModelSpec(agentProvider, agentModel),
	})
}
