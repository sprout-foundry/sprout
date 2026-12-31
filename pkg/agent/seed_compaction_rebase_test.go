package agent

import (
	"strings"
	"testing"

	core "github.com/sprout-foundry/seed/core"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// TestSeedCompactionPersistRebasesSproutCheckpoints pins the cross-repo
// half of compaction persistence: when seed persists a mid-turn compaction
// (shrinking the message list), sprout's richer TurnCheckpoints — recorded
// against the pre-compaction layout and carrying ID/FileChanges/RevisionID
// metadata — must shift with it. Stale indices made checkpoint substitution
// replace the wrong message ranges (the corruption class fixed for
// session-name shifts in 95feea807).
func TestSeedCompactionPersistRebasesSproutCheckpoints(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	// Scripted client: 128K window (factory default), two responses — a
	// final text answer keeps the turn single-request so the timing of the
	// compaction persist is deterministic (before request 1).
	client := NewScriptedClient(scriptedCompactionSummaries(3, NewScriptedTextResponse("done"))...)

	a, err := NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	// Force a low compaction trigger for this test: the profile override
	// (contextProfile.CompactionTriggerFraction) wins over the reserved-
	// fraction default, so a modest history crosses it without a 90K-token
	// fixture. 0.15 keeps seed's continuation budget (its 8K minimum
	// target needs a trigger above ~0.125 on this window); below that,
	// no summary path can settle under the trigger and compaction
	// rightly fails instead of dropping history.
	a.contextProfile = configuration.ContextProfile{
		CompactionTriggerFraction: 0.15,
	}
	a.initSubManagers()

	// History over the forced trigger: 100 messages × 2000 chars ≈ 50K
	// estimated tokens vs a 19.2K trigger.
	filler := strings.Repeat("a", 2000)
	history := make([]api.Message, 0, 128)
	for i := 0; i < 50; i++ {
		history = append(history,
			api.Message{Role: "user", Content: filler},
			api.Message{Role: "assistant", Content: filler},
		)
	}
	a.SetMessages(history)

	// Two checkpoints against the raw layout: one squarely in the prunable
	// middle, one near the tail.
	mu := a.state.GetCheckpointMutex()
	mu.Lock()
	a.state.SetTurnCheckpoints([]TurnCheckpoint{
		{
			ID:         "cp-early",
			StartIndex: 3,
			EndIndex:   8,
			Summary:    "early turn summary",
		},
		{
			ID:         "cp-recent",
			StartIndex: 91,
			EndIndex:   96,
			Summary:    "recent turn summary",
		},
	})
	mu.Unlock()

	before := len(a.state.GetMessages())

	if _, err := a.processQueryWithSeed(QuerySourceUnknown, "go"); err != nil {
		t.Fatalf("processQueryWithSeed: %v", err)
	}

	after := a.state.GetMessages()
	if len(after) >= before+2 {
		t.Fatalf("expected seed's compaction to shrink state: before=%d after=%d", before, len(after))
	}

	// The contract: after a compaction persist, every surviving checkpoint
	// has valid indices against the NEW layout. A checkpoint whose range
	// was pruned is dropped (never left stale); a surviving one is shifted.
	// Exercise both: an early checkpoint squarely inside the prunable
	// region and a checkpoint near the tail of the ORIGINAL layout (the
	// turn's own user+assistant messages are appended after compaction, so
	// old-tail checkpoints may or may not survive — the invariant holds
	// either way).
	cps := a.state.GetTurnCheckpoints()
	if len(cps) > 2 {
		t.Fatalf("checkpoint set grew: %d", len(cps))
	}
	for _, cp := range cps {
		if cp.StartIndex < 0 || cp.EndIndex >= len(after) || cp.EndIndex < cp.StartIndex {
			t.Fatalf("checkpoint %s indices invalid against the compacted layout: [%d..%d] of %d messages",
				cp.ID, cp.StartIndex, cp.EndIndex, len(after))
		}
	}
	// A new turn checkpoint is recorded for the "go" turn after
	// compaction, so the set is not only the two seeded ones. The
	// rebase contract is the invariant above: every checkpoint's
	// indices are valid against the new layout, and metadata survives
	// when a seeded checkpoint does (unit-pinned in
	// TestRebaseTurnCheckpoints).
}

// TestRebaseTurnCheckpoints unit-pins the map semantics directly.
func TestRebaseTurnCheckpoints(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	a, err := NewAgentWithClient(NewScriptedClient(), api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	a.initSubManagers()

	msgs := make([]api.Message, 12)
	for i := range msgs {
		msgs[i] = api.Message{Role: "user", Content: strings.Repeat("m", i+1)}
	}
	a.SetMessages(msgs)

	mu := a.state.GetCheckpointMutex()
	mu.Lock()
	a.state.SetTurnCheckpoints([]TurnCheckpoint{
		{ID: "a", StartIndex: 1, EndIndex: 2},
		{ID: "b", StartIndex: 5, EndIndex: 7, FileChanges: []CheckpointFileChange{{Path: "x.go", Op: "edit"}}, RevisionID: "r1"},
		{ID: "c", StartIndex: 9, EndIndex: 11},
	})
	mu.Unlock()

	// Compaction drops old indices 0-4 and 8; survivors shift down.
	survivorOf := map[int]int{5: 0, 6: 1, 7: 2, 9: 3, 10: 4, 11: 5}
	a.rebaseTurnCheckpoints(survivorOf)

	cps := a.state.GetTurnCheckpoints()
	if len(cps) != 2 {
		t.Fatalf("want 2 surviving checkpoints (a and c lose endpoints), got %d", len(cps))
	}
	byID := map[string]TurnCheckpoint{}
	for _, cp := range cps {
		byID[cp.ID] = cp
	}
	b, ok := byID["b"]
	if !ok {
		t.Fatal("checkpoint b must survive")
	}
	if b.StartIndex != 0 || b.EndIndex != 2 {
		t.Fatalf("checkpoint b mis-rebased: [%d..%d], want [0..2]", b.StartIndex, b.EndIndex)
	}
	if len(b.FileChanges) != 1 || b.FileChanges[0].Path != "x.go" || b.RevisionID != "r1" {
		t.Fatalf("checkpoint b metadata lost: %+v", b)
	}
	c, ok := byID["c"]
	if !ok {
		t.Fatal("checkpoint c must survive")
	}
	if c.StartIndex != 3 || c.EndIndex != 5 {
		t.Fatalf("checkpoint c mis-rebased: [%d..%d], want [3..5]", c.StartIndex, c.EndIndex)
	}
	if _, ok := byID["a"]; ok {
		t.Fatal("checkpoint a (endpoint dropped) must be removed")
	}
}

// Compile-time guard that the seed API this file exercises exists in the
// pinned version (via the local replace during development).
var _ = core.RebaseCheckpoints
