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
