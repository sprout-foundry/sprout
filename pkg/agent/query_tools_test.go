package agent

import (
	"sort"
	"testing"
)

func TestQueryTools_LimitTheRegistryAndTheDefinitions(t *testing.T) {
	agent := newTestAgent(t)
	defer agent.Shutdown()

	known := agent.SetQueryTools([]string{"read_file", "shell_command", "no_such_tool"})
	sort.Strings(known)
	if len(known) != 2 || known[0] != "read_file" || known[1] != "shell_command" {
		t.Fatalf("known %v, want the two tools this build has", known)
	}

	names := seedToolNames(NewSeedToolRegistry(agent))
	if len(names) != 2 || !names["read_file"] || !names["shell_command"] {
		t.Fatalf("registry %v, want only read_file and shell_command", names)
	}
	for _, def := range agent.getOptimizedToolDefinitions(nil) {
		if n := def.Function.Name; n != "read_file" && n != "shell_command" {
			t.Errorf("tool %q offered outside the query's tools", n)
		}
	}

	agent.SetQueryTools(nil)
	if names := seedToolNames(NewSeedToolRegistry(agent)); !names["write_file"] {
		t.Fatal("lifting the limit did not bring the other tools back")
	}
}

func TestQueryTools_NoKnownNamesIsNoLimit(t *testing.T) {
	agent := newTestAgent(t)
	defer agent.Shutdown()

	if known := agent.SetQueryTools([]string{"no_such_tool"}); known != nil {
		t.Fatalf("known %v, want none", known)
	}
	if names := seedToolNames(NewSeedToolRegistry(agent)); !names["write_file"] {
		t.Fatal("a list naming no tool this build has must not limit the agent")
	}
}

func TestQueryTools_KeepAPatternThatAdmitsATool(t *testing.T) {
	agent := newTestAgent(t)
	defer agent.Shutdown()

	known := agent.SetQueryTools([]string{"read_*", "zz_none_*"})
	if len(known) != 1 || known[0] != "read_*" {
		t.Fatalf("known %v, want the pattern that admits a tool", known)
	}
	names := seedToolNames(NewSeedToolRegistry(agent))
	if !names["read_file"] || names["write_file"] {
		t.Fatalf("registry %v, want read_ tools only", names)
	}
}
