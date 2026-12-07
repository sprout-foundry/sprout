//go:build !js

package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestAgentLoginFlagIsRegistered(t *testing.T) {
	flag := agentCmd.Flags().Lookup("login")
	if flag == nil {
		t.Fatal("--login is not registered on agentCmd")
	}
	if flag.DefValue != "false" {
		t.Errorf("--login default = %q, want false", flag.DefValue)
	}
	if flag.Value.Type() != "bool" {
		t.Errorf("--login type = %q, want bool", flag.Value.Type())
	}
	if flag.Hidden {
		t.Error("--login is hidden, but it is the login entry point clients launch")
	}
	if !strings.Contains(flag.Usage, "--login") && !strings.Contains(flag.Usage, "interactive login flow") {
		t.Errorf("--login usage = %q, want it to name the interactive login flow", flag.Usage)
	}

	rootFlag := rootCmd.Flags().Lookup("login")
	if rootFlag == nil {
		t.Fatal("--login is not registered on rootCmd")
	}
	if rootFlag.DefValue != "false" {
		t.Errorf("--login default = %q, want false", rootFlag.DefValue)
	}
}

func TestAgentLoginFlagBindsModeVar(t *testing.T) {
	original := agentLogin
	t.Cleanup(func() {
		agentLogin = original
		_ = agentCmd.Flags().Set("login", "false")
		_ = rootCmd.Flags().Set("login", "false")
	})

	if err := agentCmd.Flags().Set("login", "true"); err != nil {
		t.Fatalf("set --login on agentCmd: %v", err)
	}
	if !agentLogin {
		t.Error("setting --login on agentCmd did not enable the login flow")
	}

	if err := rootCmd.Flags().Set("login", "true"); err != nil {
		t.Fatalf("set --login on rootCmd: %v", err)
	}
	if !agentLogin {
		t.Error("setting --login on rootCmd did not enable the login flow")
	}
}

func TestRunLoginFlowRejectsNonTTYStdin(t *testing.T) {
	// Deliberately not parallel: replaces os.Stdin globally.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}
	oldStdin := os.Stdin
	os.Stdin = r
	if err := w.Close(); err != nil {
		t.Fatalf("close write end: %v", err)
	}
	t.Cleanup(func() {
		os.Stdin = oldStdin
		_ = r.Close()
	})

	err = runLoginFlow()
	if err == nil {
		t.Fatal("runLoginFlow() with non-TTY stdin succeeded")
	}
	if !strings.Contains(err.Error(), "--login") {
		t.Errorf("error = %q, want it to name the --login flag", err)
	}
}
