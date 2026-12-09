package webcontent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBrowseResultRecord_KeyedByCaller pins the per-caller slot that carries
// the screenshot list from a browser run to the handler: two concurrent
// callers must not see each other's result.
func TestBrowseResultRecord_KeyedByCaller(t *testing.T) {
	t.Parallel()

	callerA := context.WithValue(context.Background(), struct{ name string }{"caller"}, "a")
	callerB := context.WithValue(context.Background(), struct{ name string }{"caller"}, "b")
	ClearLastBrowseResult(callerA)
	ClearLastBrowseResult(callerB)

	recordLastBrowseResult(callerA, &BrowseResult{ScreenshotPath: "/tmp/a.png"})
	recordLastBrowseResult(callerB, &BrowseResult{ScreenshotPath: "/tmp/b.png"})

	gotA, ok := TakeLastBrowseResult(callerA)
	require.True(t, ok)
	assert.Equal(t, "/tmp/a.png", gotA.ScreenshotPath)
	gotB, ok := TakeLastBrowseResult(callerB)
	require.True(t, ok)
	assert.Equal(t, "/tmp/b.png", gotB.ScreenshotPath)

	_, ok = TakeLastBrowseResult(callerA)
	assert.False(t, ok, "a taken result is forgotten")
}

func TestBrowseResultRecord_Clear(t *testing.T) {
	t.Parallel()

	caller := context.WithValue(context.Background(), struct{ name string }{"caller"}, "clear")
	ClearLastBrowseResult(caller)
	recordLastBrowseResult(caller, &BrowseResult{ScreenshotPath: "/tmp/stale.png"})
	ClearLastBrowseResult(caller)
	_, ok := TakeLastBrowseResult(caller)
	assert.False(t, ok, "a cleared result must not be handed out")
}

func TestBrowseResultRecord_NilCaller(t *testing.T) {
	t.Parallel()

	ClearLastBrowseResult(nil)
	recordLastBrowseResult(nil, &BrowseResult{ScreenshotPath: "/tmp/nil.png"})
	got, ok := TakeLastBrowseResult(nil)
	require.True(t, ok)
	assert.Equal(t, "/tmp/nil.png", got.ScreenshotPath)
}
