//go:build !js

package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestAgentACPFlagIsRegistered(t *testing.T) {
	flag := agentCmd.Flags().Lookup("acp")
	if flag == nil {
		t.Fatal("--acp is not registered on agentCmd")
	}
	if flag.DefValue != "false" {
		t.Errorf("--acp default = %q, want false", flag.DefValue)
	}
	if flag.Value.Type() != "bool" {
		t.Errorf("--acp type = %q, want bool", flag.Value.Type())
	}
	if flag.Hidden {
		t.Error("--acp is hidden, but it is documented in the agent's help")
	}
	if !strings.Contains(flag.Usage, "Agent Client Protocol") {
		t.Errorf("--acp usage = %q, want it to name the Agent Client Protocol", flag.Usage)
	}
}

func TestAgentACPFlagBindsModeVar(t *testing.T) {
	original := agentACPMode
	t.Cleanup(func() {
		agentACPMode = original
		if err := agentCmd.Flags().Set("acp", "false"); err != nil {
			t.Errorf("reset --acp: %v", err)
		}
	})

	if err := agentCmd.Flags().Set("acp", "true"); err != nil {
		t.Fatalf("set --acp: %v", err)
	}
	if !agentACPMode {
		t.Error("setting --acp did not enable ACP mode")
	}
}

func TestRunACPCommandRejectsDaemonMode(t *testing.T) {
	originalDaemon := daemonMode
	t.Cleanup(func() { daemonMode = originalDaemon })
	daemonMode = true

	err := runACPCommand(agentCmd)
	if err == nil {
		t.Fatal("--acp --daemon was accepted")
	}
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Errorf("error = %T, want a usage error", err)
	}
	if !strings.Contains(err.Error(), "--daemon") {
		t.Errorf("error = %q, want it to name --daemon", err)
	}
}

func TestRunACPCommandRejectsAutomation(t *testing.T) {
	originalDaemon := daemonMode
	originalSessionFile := agentAutomateSessionFile
	t.Cleanup(func() {
		daemonMode = originalDaemon
		agentAutomateSessionFile = originalSessionFile
	})
	daemonMode = false
	agentAutomateSessionFile = "/tmp/session.json"

	err := runACPCommand(agentCmd)
	if err == nil {
		t.Fatal("--acp with an automation session file was accepted")
	}
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Errorf("error = %T, want a usage error", err)
	}
	if !strings.Contains(err.Error(), "automation") {
		t.Errorf("error = %q, want it to name automation", err)
	}
}
