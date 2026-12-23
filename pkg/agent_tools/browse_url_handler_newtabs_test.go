package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// newTabBrowser is a structured-result mock for browse_url: like
// mockWebBrowserForBrowseURL, plus a LastBrowseResult the handler reads.
type newTabBrowser struct {
	output string
	browse *webcontent.BrowseResult
}

func (m *newTabBrowser) BrowseURL(_ context.Context, _ string, _ map[string]any) (string, error) {
	return m.output, nil
}

func (m *newTabBrowser) LastBrowseResult() *webcontent.BrowseResult {
	return m.browse
}

func TestBrowseURLHandler_NewTabURLsInOutput(t *testing.T) {
	browser := &newTabBrowser{
		output: "visible text\n",
		browse: &webcontent.BrowseResult{
			NewTabURLs: []string{"https://example.com/preview", "https://example.com/docs"},
		},
	}
	h := &browseURLHandler{}
	env := ToolEnv{WebBrowser: browser}

	result, err := h.Execute(context.Background(), env, map[string]any{
		"url":    "https://example.com/",
		"action": "text",
	})
	requireNoError(t, err)

	// The model only ever sees Output; the popup URL must be visible there.
	if !strings.Contains(result.Output, "new_tab_urls: https://example.com/preview, https://example.com/docs") {
		t.Errorf("Output missing new_tab_urls line: %q", result.Output)
	}
}

func TestBrowseURLHandler_NewTabURLsSkippedWhenOutputCarriesThem(t *testing.T) {
	// inspect/interact output already embeds the URL in the JSON dump; the
	// handler must not duplicate it.
	resultText := `{"final_url":"https://example.com/","new_tab_urls":["https://example.com/preview"]}`
	browser := &newTabBrowser{
		output: resultText,
		browse: &webcontent.BrowseResult{
			NewTabURLs: []string{"https://example.com/preview"},
		},
	}
	h := &browseURLHandler{}
	env := ToolEnv{WebBrowser: browser}

	result, err := h.Execute(context.Background(), env, map[string]any{
		"url":    "https://example.com/",
		"action": "inspect",
	})
	requireNoError(t, err)

	if result.Output != resultText {
		t.Errorf("Output changed: %q (want unchanged %q)", result.Output, resultText)
	}
}

func TestBrowseURLHandler_NoNewTabURLsNoExtraLine(t *testing.T) {
	browser := &newTabBrowser{
		output: "visible text\n",
		browse: &webcontent.BrowseResult{FinalURL: "https://example.com/"},
	}
	h := &browseURLHandler{}
	env := ToolEnv{WebBrowser: browser}

	result, err := h.Execute(context.Background(), env, map[string]any{
		"url":    "https://example.com/",
		"action": "text",
	})
	requireNoError(t, err)
	requireEqual(t, result.Output, "visible text\n", "Output")
}
