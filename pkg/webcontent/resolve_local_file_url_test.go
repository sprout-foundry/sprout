package webcontent

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveLocalFileURL_MalformedHostIsPathSegment(t *testing.T) {
	abs, err := filepath.Abs("design/mockup.html")
	if err != nil {
		t.Fatal(err)
	}
	want := "file://" + filepath.ToSlash(abs)

	got := resolveLocalFileURL("file://design/mockup.html")
	assert.Equal(t, want, got)
}

func TestResolveLocalFileURL_ProperURLsUnchanged(t *testing.T) {
	for _, u := range []string{
		"file:///tmp/test.html",
		"file:///Users/alanp/x/y.html",
		"file://localhost/tmp/test.html",
		"file://127.0.0.1/tmp/test.html",
		"file://[::1]/tmp/test.html",
	} {
		assert.Equal(t, u, resolveLocalFileURL(u), "proper file URL must pass through")
	}
}

func TestResolveLocalFileURL_BareRelativeFilename(t *testing.T) {
	abs, err := filepath.Abs("mockup.html")
	if err != nil {
		t.Fatal(err)
	}
	want := "file://" + filepath.ToSlash(abs)
	assert.Equal(t, want, resolveLocalFileURL("file://mockup.html"))
}

func TestResolveLocalFileURL_CaseInsensitiveScheme(t *testing.T) {
	abs, err := filepath.Abs("design/mockup.html")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, "file://"+filepath.ToSlash(abs), resolveLocalFileURL("FILE://design/mockup.html"))
}

func TestBrowseURL_MalformedFileURL_GateStillApplies(t *testing.T) {
	// Without allow_file_url the gate must fire AFTER resolution, not before.
	_, err := BrowseURL("file://design/mockup.html", BrowseOptions{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "allow_file_url")
}

func TestBrowseURL_MalformedFileURL_ProceedsWithOptIn(t *testing.T) {
	// With opt-in the URL passes the scheme gate; the nop renderer (or the
	// missing browser) fails at the renderer, not the gate.
	_, err := BrowseURL("file://design/mockup.html", BrowseOptions{AllowFileURL: true})
	if err != nil {
		assert.NotContains(t, err.Error(), "must start with")
		assert.NotContains(t, err.Error(), "allow_file_url")
	}
}
