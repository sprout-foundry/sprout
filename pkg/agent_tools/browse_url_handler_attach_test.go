package tools

import (
	"context"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// structuredBrowseMock is a WebBrowser that also reports the structured
// result of its last call, the way the real adapter does.
type structuredBrowseMock struct {
	mockWebBrowserForBrowseURL
	result *webcontent.BrowseResult
}

func (m *structuredBrowseMock) BrowseURL(ctx context.Context, url string, opts map[string]any) (string, error) {
	out, err := m.mockWebBrowserForBrowseURL.BrowseURL(ctx, url, opts)
	return out, err
}

func (m *structuredBrowseMock) LastBrowseResult() *webcontent.BrowseResult {
	return m.result
}

func TestBrowseURLHandler_AttachesScreenshotForAnyAction(t *testing.T) {
	t.Parallel()

	shot := makeTestPNG(t)
	for _, action := range []string{"inspect", "text", "dom", "interact", "snapshot"} {
		t.Run(action, func(t *testing.T) {
			mock := &structuredBrowseMock{
				mockWebBrowserForBrowseURL: mockWebBrowserForBrowseURL{returnResult: "ok"},
				result:                     &webcontent.BrowseResult{ScreenshotPath: shot},
			}
			h := &browseURLHandler{}

			result, err := h.Execute(context.Background(), ToolEnv{WebBrowser: mock}, map[string]any{
				"url":             "https://example.com",
				"action":          action,
				"screenshot_path": shot,
			})
			requireNoError(t, err)
			requireFalse(t, result.IsError, "IsError")
			if len(result.Images) != 1 {
				t.Fatalf("action=%s: expected the run's screenshot attached, got %d images", action, len(result.Images))
			}
			if _, ok := result.StructuredOut.(*webcontent.BrowseResult); !ok {
				t.Errorf("action=%s: structured browse result should be surfaced, got %T", action, result.StructuredOut)
			}
		})
	}
}

func TestBrowseURLHandler_AttachesElementScreenshots(t *testing.T) {
	t.Parallel()

	first := makeTestPNG(t)
	second := makeTestPNG(t)
	mock := &structuredBrowseMock{
		mockWebBrowserForBrowseURL: mockWebBrowserForBrowseURL{returnResult: "ok"},
		result: &webcontent.BrowseResult{
			ScreenshotPath:     first,
			ElementScreenshots: []string{second},
		},
	}
	h := &browseURLHandler{}

	result, err := h.Execute(context.Background(), ToolEnv{WebBrowser: mock}, map[string]any{
		"url":    "https://example.com",
		"action": "inspect",
	})
	requireNoError(t, err)
	if len(result.Images) != 2 {
		t.Fatalf("expected the page screenshot and the element screenshot attached, got %d", len(result.Images))
	}
}

func TestBrowseURLHandler_AttachmentCap(t *testing.T) {
	t.Parallel()

	paths := make([]string, 0, maxBrowseAttachments+2)
	for i := 0; i < maxBrowseAttachments+2; i++ {
		paths = append(paths, makeTestPNG(t))
	}
	mock := &structuredBrowseMock{
		mockWebBrowserForBrowseURL: mockWebBrowserForBrowseURL{returnResult: "ok"},
		result: &webcontent.BrowseResult{
			ScreenshotPath:     paths[0],
			ElementScreenshots: paths[1:],
		},
	}
	h := &browseURLHandler{}

	result, err := h.Execute(context.Background(), ToolEnv{WebBrowser: mock}, map[string]any{
		"url":    "https://example.com",
		"action": "inspect",
	})
	requireNoError(t, err)
	if len(result.Images) != maxBrowseAttachments {
		t.Fatalf("expected the attachment count capped at %d, got %d", maxBrowseAttachments, len(result.Images))
	}
}

func TestBrowseURLHandler_MissingElementScreenshotSkipped(t *testing.T) {
	t.Parallel()

	shot := makeTestPNG(t)
	mock := &structuredBrowseMock{
		mockWebBrowserForBrowseURL: mockWebBrowserForBrowseURL{returnResult: "ok"},
		result: &webcontent.BrowseResult{
			ElementScreenshots: []string{"/tmp/nonexistent_element_shot_abc123.png", shot},
		},
	}
	h := &browseURLHandler{}

	result, err := h.Execute(context.Background(), ToolEnv{WebBrowser: mock}, map[string]any{
		"url":    "https://example.com",
		"action": "inspect",
	})
	requireNoError(t, err)
	if len(result.Images) != 1 {
		t.Fatalf("a missing screenshot file must be skipped, not fail: got %d images", len(result.Images))
	}
}

func TestBrowseURLHandler_SnapshotActionRequiresNoScreenshotPath(t *testing.T) {
	t.Parallel()

	mock := &mockWebBrowserForBrowseURL{returnResult: `{"elements":[]}`}
	h := &browseURLHandler{}

	result, err := h.Execute(context.Background(), ToolEnv{WebBrowser: mock}, map[string]any{
		"url":    "https://example.com",
		"action": "snapshot",
	})
	requireNoError(t, err)
	requireFalse(t, result.IsError, "IsError")
	if mock.lastOpts["action"] != "snapshot" {
		t.Errorf("action passed to the browser = %v, want snapshot", mock.lastOpts["action"])
	}
}
