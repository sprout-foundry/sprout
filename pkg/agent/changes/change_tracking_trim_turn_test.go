package changes

import (
	"fmt"
	"testing"
)

// Evicting old entries keeps the current turn's edits visible: a turn that
// opened after earlier edits still reports its own once the buffer trims.
func TestTrimKeepsTheTurnsChanges(t *testing.T) {
	SetTrackedChangeCaps(4, 0)
	t.Cleanup(func() { SetTrackedChangeCaps(5000, 64*1024*1024) })
	ct := NewTrackerForTesting("rev-trim")
	for i := 0; i < 3; i++ {
		if err := ct.TrackFileEdit(fmt.Sprintf("/ws/old%d.go", i), "a", "b"); err != nil {
			t.Fatal(err)
		}
	}
	ct.MarkTurnStart()
	for i := 0; i < 3; i++ {
		if err := ct.TrackFileEdit(fmt.Sprintf("/ws/new%d.go", i), "a", "b"); err != nil {
			t.Fatal(err)
		}
	}
	got := ct.TurnChangedPaths()
	if len(got) != 3 {
		t.Fatalf("turn changed paths = %v, want the turn's 3 edits", got)
	}
}

// A trim keeps the changes made since the last checkpoint in the next
// checkpoint's manifest, and the commit position on the entry it stood at.
func TestTrimKeepsCheckpointAndCommitPositions(t *testing.T) {
	SetTrackedChangeCaps(4, 0)
	t.Cleanup(func() { SetTrackedChangeCaps(5000, 64*1024*1024) })
	ct := NewTrackerForTesting("rev-trim-positions")
	for i := 0; i < 3; i++ {
		if err := ct.TrackFileEdit(fmt.Sprintf("/ws/old%d.go", i), "a", "b"); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := ct.CollectFileChangesForCheckpoint(); len(got) != 3 {
		t.Fatalf("first checkpoint = %d changes, want 3", len(got))
	}
	ct.mu.Lock()
	ct.committedChangeCount = 3
	ct.mu.Unlock()
	for i := 0; i < 3; i++ {
		if err := ct.TrackFileEdit(fmt.Sprintf("/ws/new%d.go", i), "a", "b"); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := ct.CollectFileChangesForCheckpoint()
	if len(got) != 3 {
		t.Fatalf("checkpoint after the trim = %v, want the 3 new changes", got)
	}
	ct.mu.Lock()
	committed, kept := ct.committedChangeCount, len(ct.changes)
	ct.mu.Unlock()
	if kept-committed != 3 {
		t.Fatalf("after the trim %d of %d kept changes are uncommitted, want the 3 new ones", kept-committed, kept)
	}
}
