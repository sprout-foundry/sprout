//go:build !js

package webcontent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBrowseStepFill_InputAndTextarea exercises the fill step against a real
// page: a plain input and a <textarea>. The test skips without a browser.
func TestBrowseStepFill_InputAndTextarea(t *testing.T) {
	page := newEvalTestPage(t)
	require.NoError(t, page.Navigate(`data:text/html,<html><head><title>Fill</title></head><body>
<form id="f">
  <input id="name" type="text" value="">
  <textarea id="chat"></textarea>
</form>
</body></html>`))
	require.NoError(t, page.WaitLoad())

	timeout := 5 * time.Second

	require.NoError(t, browseStepFill(page, BrowseStep{Action: "fill", Selector: "#name", Value: "QA item"}, timeout, func(string) {}, nil))
	out, textErr := page.Eval(scriptAsStatement(`document.getElementById('name').value`))
	require.NoError(t, textErr)
	assert.Equal(t, "QA item", out.Value.Str())

	require.NoError(t, browseStepFill(page, BrowseStep{Action: "fill", Selector: "#chat", Value: "line one\nline two"}, timeout, func(string) {}, nil))
	out, textErr = page.Eval(scriptAsStatement(`document.getElementById('chat').value`))
	require.NoError(t, textErr)
	assert.Equal(t, "line one\nline two", out.Value.Str())
}

// TestBrowseStepFill_NonFormElementFailsClearly — fill on a non-input/textarea
// must fail with a clear message, not a raw Illegal invocation.
func TestBrowseStepFill_NonFormElementFailsClearly(t *testing.T) {
	page := newEvalTestPage(t)
	require.NoError(t, page.Navigate(`data:text/html,<html><head><title>Fill</title></head><body>
<span id="x">hi</span>
</body></html>`))
	require.NoError(t, page.WaitLoad())

	err := browseStepFill(page, BrowseStep{Action: "fill", Selector: "#x", Value: "nope"}, 5*time.Second, func(string) {}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fill requires an <input> or <textarea>")
}
